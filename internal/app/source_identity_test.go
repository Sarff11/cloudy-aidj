package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/nya-owo/cloudy/internal/download"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/store/legacy"
	"github.com/nya-owo/cloudy/internal/testmusic"
)

// Opening another source's playlist must leave the same-numbered page in history.
func TestSourceRouteIdentity(t *testing.T) {
	a := newTestApp()
	first := route{page: pagePlaylist, ref: neteaseRef(42)}
	a.route = first
	other := &testmusic.Source{ID: "other"}
	second := route{page: pagePlaylist, ref: music.Ref{Source: other.Info().ID, ID: "42"}}
	a.open(second)
	if a.route != second || len(a.history) != 1 || a.history[0] != first || a.route.neteaseID() != 0 {
		t.Fatalf("opened %+v, history %+v", a.route, a.history)
	}
}

// Queue additions drop the repeated song only within its source.
func TestSourceQueueIdentity(t *testing.T) {
	a := newTestApp()
	first, second := testmusic.Track("42"), testmusic.TrackFrom("other", "42")
	a.pl.Cue([]music.Track{first})
	if n := a.pl.AddToQueue([]music.Track{first, second, second}); n != 1 {
		t.Fatalf("added %d", n)
	}
	if q := a.pl.Queue(); len(q) != 2 || q[0].Ref() != first.Ref() || q[1].Ref() != second.Ref() {
		t.Fatalf("queue %+v", q)
	}
}

// Existing own lyrics must be found under their old truncated SHA-1 names.
func TestOwnLyricsFileNames(t *testing.T) {
	check := func(track music.Track, name string) {
		t.Helper()
		if got := ownLyricsPath("own-lyrics", track); got != filepath.Join("own-lyrics", name) {
			t.Errorf("path %q, want %q", got, name)
		}
	}
	check(fixtureSong(186016), "43760869520360f86748.lrc")
	if runtime.GOOS == "windows" {
		check(fixtureTrack(-1, music.Track{LocalPath: `D:\Music\Song.flac`}), "6024dd95cdd0948be6ab.lrc")
	} else {
		check(fixtureTrack(-1, music.Track{LocalPath: "/music/song.flac"}), "7b4cd8c455792651a57e.lrc")
	}
}

type writingSource struct {
	testmusic.Source
	liked, playlist string
	added           []string
}

func (s *writingSource) Like(_ context.Context, id string, on bool) error {
	if on {
		s.liked = id
	}
	return nil
}
func (s *writingSource) AddToPlaylist(_ context.Context, id string, tracks []string) error {
	s.playlist = id
	s.added = append(s.added, tracks...)
	return nil
}

// Same-numbered songs go to their own source, and mixed additions fail before any write.
func TestSourceWriteIdentity(t *testing.T) {
	old := sources
	sources = &music.Sources{}
	defer func() { sources = old }()
	first, other := &writingSource{}, &writingSource{}
	other.ID = "other"
	sources.Set(first)
	sources.Set(other)
	song := testmusic.TrackFrom("other", "42")
	list := music.Ref{Source: "other", ID: "9"}
	if err := sourceLike(song, true); err != nil {
		t.Fatal(err)
	}
	if err := sourceEditTracks(list, []music.Track{song}, true); err != nil {
		t.Fatal(err)
	}
	if err := sourceEditTracks(list, []music.Track{song, testmusic.Song(42)}, true); err != music.ErrWrongSource {
		t.Fatalf("mixed selection: %v", err)
	}
	if first.liked != "" || first.playlist != "" || other.liked != "42" || other.playlist != "9" || !slices.Equal(other.added, []string{"42"}) {
		t.Fatal("writes crossed sources or a mixed selection was partially added")
	}
	if err := likeSong(testmusic.Song(42), true); err != nil {
		t.Fatal(err)
	}
	if err := addToPlaylist(neteaseRef(9), []music.Track{testmusic.Song(42)}); err != nil {
		t.Fatal(err)
	}
	if first.liked != "42" || first.playlist != "9" || !slices.Equal(first.added, []string{"42"}) {
		t.Fatal("missing NetEase writes")
	}
}

// A reply for a NetEase playlist must not clear another source's pending request or error.
func TestSourcePlaylistCacheIdentity(t *testing.T) {
	a := newTestApp()
	first := neteaseRef(42)
	other := music.Ref{Source: "other", ID: "42"}
	a.loadingPl[first], a.loadingPl[other] = true, true
	a.plErr[other] = "offline"
	a.playlistAnswered(a.accountGen, neteaseRef(42), nil, music.ErrUnavailable)
	if a.loadingPl[first] || !a.loadingPl[other] || a.plErr[other] != "offline" || a.plErr[first] == "" {
		t.Fatalf("loading %v, errors %v", a.loadingPl, a.plErr)
	}
}

// A source with no library or threads cannot start a reorder or open a comment drawer.
func TestSourceMissingExtensions(t *testing.T) {
	old := sources
	sources = &music.Sources{}
	defer func() { sources = old }()
	sources.Set(&testmusic.Source{})
	if _, err := uploadToCloud(t.Context(), "", music.UploadMeta{}, nil); err != music.ErrUnsupported {
		t.Fatalf("upload: %v", err)
	}
	if _, err := recognizeSong(t.Context(), 0, nil); err != music.ErrUnsupported {
		t.Fatalf("recognition: %v", err)
	}
	a, _, _ := orderTestApp(t)
	a.route = route{page: pagePlaylist, ref: neteaseRef(10)}
	pl := a.playlists[a.route.ref]
	if a.orderable(pl.Tracks) != nil || a.pageThread() != "" {
		t.Fatal("unsupported page action enabled")
	}
	a.moveSongs(neteaseRef(10), strIDs(1), "")
	if a.orderEdits[a.route.ref] != nil || pl.Tracks[0].ID != "1" {
		t.Fatal("unsupported move changed playlist")
	}
}

// Removing a queue row must not select a same-ID song or another episode sharing the audio.
func TestSourceQueueRemoval(t *testing.T) {
	a := newTestApp()
	other := testmusic.TrackFrom("other", "42")
	songs := []music.Track{testmusic.Track("1"), testmusic.Track("42"), other, testmusic.Episode("2", "3", "42"), testmusic.Episode("2", "4", "42")}
	a.pl.Cue(songs)
	a.queueTakeOut = []music.Track{other, songs[4]}
	a.settleQueueTakeOut()
	if q := a.pl.Queue(); len(q) != 3 || q[1].Key() != songs[1].Key() || q[2].EpisodeID != "3" {
		t.Fatalf("remaining queue %+v", q)
	}
}

type playlistSource struct{ testmusic.Source }

func (s *playlistSource) Playlist(_ context.Context, id string) (*music.Playlist, error) {
	return &music.Playlist{ID: id, Name: s.Info().ID, Tracks: []music.Track{testmusic.Track("42")}}, nil
}

// Two playlists with the same ID must enqueue each owner's copy of a song.
func TestSourcePlaylistQueue(t *testing.T) {
	old := sources
	sources = &music.Sources{}
	defer func() { sources = old }()
	a := newTestApp()
	for _, name := range []string{"netease", "other"} {
		src := &playlistSource{}
		src.ID = name
		sources.Set(src)
		pl, err := sourcePlaylist(music.Ref{Source: name, ID: "9"})
		if err != nil || pl.Name != name {
			t.Fatalf("playlist for %q: %+v, %v", name, pl, err)
		}
		a.addAllToQueue(pl.Tracks)
	}
	if q := a.pl.Queue(); len(q) != 2 || q[0].Source != "netease" || q[1].Source != "other" {
		t.Fatalf("queued %+v", q)
	}
}

// A song of another source with NetEase's number of one is its own row:
// picked, liked and played next apart from it.
func TestSourceRowIdentity(t *testing.T) {
	a := newTestApp()
	mine := namedSong(42, "网易")
	other := testmusic.TrackFrom("other", "42")
	tracks := []music.Track{mine, other}
	a.batch = batchSelection{on: true, selected: map[music.TrackKey]bool{}}
	a.clickBatch(tracks, 1, 0)
	if got := a.chosenOf(tracks); len(got) != 1 || got[0].Ref() != other.Ref() {
		t.Errorf("picked %+v", got)
	}
	a.liked = map[music.Ref]bool{neteaseRef(42): true}
	if !a.isLiked(&mine) || a.isLiked(&other) || heartless(&mine) || !heartless(&other) {
		t.Error("the other source's song shares NetEase's heart")
	}
	a.likedPrograms = map[music.Ref]bool{neteaseRef(42): true}
	episode := other
	episode.EpisodeID = "42"
	if a.isLiked(&episode) {
		t.Error("another source inherited an episode like")
	}
	a.pl.Cue([]music.Track{mine})
	if cur := a.pl.Current(); cur == nil || cur.Ref() != mine.Ref() {
		t.Fatalf("playing %+v", cur)
	}
	if acts := a.nextActions(other); len(acts) != 1 || acts[0].label != "下一首播放" {
		t.Errorf("the other source's song is taken for the one playing: %+v", acts)
	}
}

// A privilege reply refreshes the ledger's week rows, and those made again
// after, without changing the plays it keeps.
func TestPagePrivileges(t *testing.T) {
	a := newTestApp()
	r := &weekReport{songs: []songStat{{Track: withRights(fixtureSong(42), 1, nil)}}}
	first := a.weekTracks(r)
	if !first[0].Unavailable || &first[0] != &a.weekTracks(r)[0] {
		t.Fatal("unchanged list was not reused")
	}
	a.listen.reports = map[int64]*weekReport{0: r}
	a.privilegesCame(a.accountGen, rights(map[int64]fixturePrivilege{42: {Pl: 320000}}), nil)
	if a.weekTracks(r)[0].Unavailable || !r.songs[0].Track.Unavailable {
		t.Fatal("privilege was missed or written into the kept plays")
	}
	if again := (&weekReport{songs: r.songs}); a.weekTracks(again)[0].Unavailable {
		t.Fatal("a report made again lost the privilege")
	}
}

type albumSource struct {
	testmusic.Source
	asked chan string
}

func (s *albumSource) Album(_ context.Context, id string) (*music.AlbumPage, error) {
	s.asked <- id
	return &music.AlbumPage{Album: music.Album{ID: id, Name: s.ID}, Tracks: []music.Track{testmusic.Track("42")}}, nil
}

// Opening an album with the same number asks the other source and keeps both pages.
func TestSourceAlbumPage(t *testing.T) {
	src := &albumSource{asked: make(chan string, 2)}
	src.ID = "second-album"
	sources.Set(src)
	defer sources.Remove(src.ID)
	a := newTestApp()
	first := neteaseRef(42)
	other := music.Ref{Source: src.ID, ID: "42"}
	kept := &albumData{album: fixtureAlbumPage(fixtureAlbum(music.Album{ID: "42", Thread: "R_AL_3_" + "42"}))}
	a.albums[first] = kept
	a.open(route{page: pageAlbum, ref: other})
	if id := wait(t, src.asked, "album"); id != "42" || a.albums[first] != kept || a.albums[other] == nil || !a.albums[other].loading {
		t.Fatalf("album %s, pages %+v", id, a.albums)
	}
	page, err := sourceAlbum(other)
	if err != nil || page.Tracks[0].Ref() != other {
		t.Fatalf("album %+v, error %v", page, err)
	}
}

// A renewal updates the matching online song alone, even in a mixed queue.
func TestSourcePrivilegeIdentity(t *testing.T) {
	a := newTestApp()
	song := withRights(namedSong(7, "song"), 1, nil)
	other := song
	other.Source = "other"
	episode := song
	episode.EpisodeID = "7"
	a.pl.Cue([]music.Track{song, other, episode})
	a.privilegesCame(a.accountGen, rights(map[int64]fixturePrivilege{7: {Pl: 320000}}), nil)
	q := a.pl.Queue()
	if q[0].Unavailable || !q[1].Unavailable || !q[2].Unavailable {
		t.Fatal("renewal crossed a source or episode boundary")
	}
}

// Playlists of two sources with one ID are two pages: each loads from its
// own source, plays its own songs, keeps its own cover key, and another
// source's offers none of the account's saving or editing.
func TestSourcePlaylistPages(t *testing.T) {
	old := sources
	sources = &music.Sources{}
	defer func() { sources = old }()
	for _, name := range []string{music.NetEase, "other"} {
		src := &playlistSource{}
		src.ID = name
		sources.Set(src)
	}
	a := editTestApp()
	mine, other := neteaseRef(10), music.Ref{Source: "other", ID: "10"}
	for _, ref := range []music.Ref{mine, other} {
		pl, err := fetchPlaylist(ref)
		a.playlistAnswered(a.accountGen, ref, pl, err)
	}
	if a.playlists[mine] == a.playlists[other] || a.playlists[mine].Name != music.NetEase || a.playlists[other].Name != "other" {
		t.Fatalf("pages %+v, %+v", a.playlists[mine], a.playlists[other])
	}
	if a.editable(other) != nil || a.savable(other, a.playlists[other]) || a.editable(mine) == nil {
		t.Fatal("another source's playlist is taken for the account's")
	}
	a.loadPlaylist(other, true)
	if q := a.pl.Queue(); len(q) != 1 || q[0].Source != "other" {
		t.Fatalf("played %+v", q)
	}
	if ownPlaylistKey(mine) != "playlist:10" || ownPlaylistKey(other) == ownPlaylistKey(mine) {
		t.Fatalf("cover keys %q, %q", ownPlaylistKey(mine), ownPlaylistKey(other))
	}
	a.route = route{page: pagePlaylist, ref: other}
	a.startBatch(other)
	if a.batchActive(mine) || !a.batchActive(other) {
		t.Fatal("the selection is of the other page")
	}
}

type artistSource struct {
	testmusic.Source
	asked, followed chan string
}

func (s *artistSource) Artist(_ context.Context, id string) (*music.ArtistPage, error) {
	s.asked <- id
	return &music.ArtistPage{
		Artist: music.Artist{ID: id, Name: "别处歌手"},
		Tracks: []music.Track{{ID: "1", Name: "别处的歌", Source: music.NetEase}},
		Albums: []music.Album{{ID: "8", Name: "别处专辑"}},
	}, nil
}

func (s *artistSource) FollowArtist(_ context.Context, id string, on bool) error {
	s.followed <- id
	return nil
}

// An artist of another source with a NetEase artist's number is their
// own page: loaded, followed and linked to their albums at that source,
// with only the tabs it has.
func TestSourceArtistPage(t *testing.T) {
	src := &artistSource{asked: make(chan string, 2), followed: make(chan string, 2)}
	src.ID = "second-artist"
	sources.Set(src)
	defer sources.Remove(src.ID)
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1"}
	first, other := neteaseRef(12), music.Ref{Source: src.ID, ID: "12"}
	kept := &artistData{page: &music.ArtistPage{Artist: music.Artist{ID: "12", Name: "网易云歌手"}}}
	a.artists[first] = kept
	a.open(route{page: pageArtist, ref: other})
	if id := wait(t, src.asked, "artist"); id != "12" || a.artists[first] != kept || a.artists[other] == kept {
		t.Fatalf("artist %s, pages %+v", id, a.artists)
	}
	page, err := sourceArtist(other)
	<-src.asked
	if err != nil || page.Tracks[0].Ref() != (music.Ref{Source: src.ID, ID: "1"}) {
		t.Fatalf("artist %+v, error %v", page, err)
	}
	// As the answer lands, which post drops without a window.
	d := a.artists[other]
	d.loading, d.page, d.albums, d.albumsPage = false, page, page.Albums, paged{loaded: true}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if tt.HasText("最新") || tt.HasText("动态") || !tt.HasText("热门") {
		t.Fatalf("tabs of a source without a library or listeners: %q", tt.Texts())
	}
	if err := tt.Click("关注"); err != nil {
		t.Fatal(err)
	}
	if id := wait(t, src.followed, "the follow"); id != "12" || kept.page.Artist.Following {
		t.Fatalf("followed %s, NetEase's artist followed %v", id, kept.page.Artist.Following)
	}
	tt.Frame()
	if err := tt.Click("专辑"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("别处专辑"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pageAlbum, ref: music.Ref{Source: src.ID, ID: "8"}}) {
		t.Fatalf("the album opened %+v", a.route)
	}
}

// Without Discover or a library at the account's source, the home page has
// nothing to load, the radars and suggestions are left out, and nothing
// reaches NetEase.
func TestSourceDiscoverMissing(t *testing.T) {
	old := sources
	sources = &music.Sources{}
	defer func() { sources = old }()
	if r := fetchHome(true); r.err != music.ErrNoSource || r.featured != nil {
		t.Fatalf("home without a source %+v", r)
	}
	sources.Set(&testmusic.Source{ID: accountSource()})
	if r := fetchHome(true); r.err != music.ErrUnsupported || r.featured != nil {
		t.Fatalf("home of a source that discovers nothing %+v", r)
	}
	if lists, err := categoryPlaylists("华语", 30); err != music.ErrUnsupported || lists != nil {
		t.Fatalf("category %v %v", lists, err)
	}
	if res, err := searchSuggest("春"); err != nil || len(suggestionList(res)) != 0 {
		t.Fatalf("suggestions %+v %v", res, err)
	}
	a := newTestApp()
	a.profile = &music.Account{ID: "1"}
	a.loadRadars()
	if a.radar.loading || a.deckHas(deckRadar) {
		t.Fatal("the radars load without a library")
	}
}

// A song of another source with the same ID as a NetEase download is not
// downloaded, does not play from that file, is not pending, and has no own
// lyrics or history of NetEase's song's.
func TestSourceDownloadIdentity(t *testing.T) {
	a := newTestApp()
	tempHistory(t)
	a.recent.loaded = false
	ours, theirs := namedSong(7, "七"), testmusic.TrackFrom("other", "7")
	path := filepath.Join(t.TempDir(), "7.mp3")
	if err := os.WriteFile(path, []byte("ID3"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.dl.items = []download.Item{{Track: ours, Path: path}}
	a.noteDownloads()
	if !a.downloaded(ours.Ref()) || a.localFileFor(ours) != path {
		t.Fatal("NetEase's download is not known")
	}
	if a.downloaded(theirs.Ref()) || a.localFileFor(theirs) != "" {
		t.Fatal("another source's song took NetEase's download")
	}
	a.dl.queue.add(fixtureSong(8))
	if a.downloadPending(music.Ref{Source: "other", ID: "8"}) || !a.downloadPending(neteaseRef(8)) {
		t.Fatal("pending downloads mixed sources")
	}
	if ownLyricsKey(ours) != "song:7" || ownLyricsKey(theirs) != "" {
		t.Fatalf("own lyrics keys %q %q", ownLyricsKey(ours), ownLyricsKey(theirs))
	}
	a.remember(ours, historyAfter, false)
	a.remember(theirs, historyAfter, false)
	if p := a.recent.played; len(p) != 1 || p[0].Track.Ref() != ours.Ref() {
		t.Fatalf("history %+v", p)
	}
}

// The drive deletes a song by its own file's ID, and a same-numbered song
// of another source is not on it.
func TestSourceCloudFiles(t *testing.T) {
	a := newTestApp()
	ours, theirs := namedSong(7, "七"), testmusic.TrackFrom("other", "7")
	a.cloud.drive = &music.CloudDrive{
		Tracks: []music.Track{ours}, Files: []music.CloudFile{{ID: "70", Size: 5 << 20}},
		Used: 8 << 20, Max: 60 << 30,
	}
	a.confirmCloudDelete([]music.Track{theirs})
	if a.cloud.deletion.open {
		t.Fatal("another source's song would leave the drive")
	}
	a.route = route{page: pageCloud}
	offers := func(tr music.Track) bool {
		return slices.ContainsFunc(a.songActions(&tr, music.Ref{}), func(g []menuAction) bool {
			return slices.ContainsFunc(g, func(m menuAction) bool { return m.label == "从云盘删除" })
		})
	}
	if offers(theirs) || !offers(ours) {
		t.Fatal("the drive's menu entry went to the wrong song")
	}
	a.confirmCloudDelete([]music.Track{theirs, ours})
	if d := a.cloud.deletion; !d.open || len(d.tracks) != 1 || d.tracks[0].Ref() != ours.Ref() || d.size != 5<<20 {
		t.Fatalf("deletion %+v", d)
	}
	old := deleteCloud
	asked := make(chan []string, 1)
	deleteCloud = func(ids []string) ([]string, error) { asked <- ids; return ids, nil }
	t.Cleanup(func() { deleteCloud = old })
	a.cloudDeleteConfirmed()
	if ids := <-asked; !slices.Equal(ids, []string{"70"}) {
		t.Fatalf("deleted files %q", ids)
	}
	a.cloud.drive.Remove([]string{"70"})
	if d := a.cloud.drive; len(d.Tracks) != 0 || len(d.Files) != 0 || d.Used != 3<<20 {
		t.Fatalf("drive after %+v", d)
	}
}

// An album saved at NetEase does not show saved on another source's page
// of the same ID, a user of the same ID is not the listener, nor do their
// songs' comments stand for each other.
func TestSourceSavedAlbums(t *testing.T) {
	a := newTestApp()
	a.profile = &music.Account{ID: "1"}
	a.myAlbums = []music.Album{{ID: "9", Name: "九"}}
	if !a.albumSaved(neteaseRef(9)) || a.albumSaved(music.Ref{Source: "other", ID: "9"}) {
		t.Fatal("saved albums mixed sources")
	}
	a.profile = &music.Account{ID: "9"}
	if !a.ownPage(neteaseRef(9)) || a.ownPage(music.Ref{Source: "other", ID: "9"}) {
		t.Fatal("another source's user 9 is the listener's own page")
	}
	a.route = route{page: pageAlbum, ref: neteaseRef(9)}
	a.toggleSongComments(msong(7, "七"))
	if !a.songCommentsOut(neteaseKey(7)) || a.songCommentsOut(testmusic.TrackFrom("other", "7").Key()) {
		t.Fatal("song comments mixed sources")
	}
}

// A song's like count and tags, and a thread's comments, are asked of
// their own source: another source of the same IDs, without the groups,
// is told no, and the counts of two same-numbered songs stay apart.
func TestSourceSongInfoAndThreads(t *testing.T) {
	old := sources
	sources = &music.Sources{}
	defer func() { sources = old }()
	sources.Set(&testmusic.Source{ID: "other"})
	theirs := music.Ref{Source: "other", ID: "7"}
	if _, err := fetchRedCount(theirs); err != music.ErrUnsupported {
		t.Fatalf("red count: %v", err)
	}
	if _, _, err := songTags(theirs); err != music.ErrUnsupported {
		t.Fatalf("tags: %v", err)
	}
	if _, err := threadComments("other", "R_SO_4_7", 0, 20); err != music.ErrUnsupported {
		t.Fatalf("comments: %v", err)
	}
	if _, err := addComment("other", "R_SO_4_7", "好听"); err != music.ErrUnsupported {
		t.Fatalf("post: %v", err)
	}
	a := newTestApp()
	ours := a.askRedCount(neteaseRef(7))
	a.redCountAnswered(neteaseRef(7), ours, music.RedCount{Count: 70}, nil)
	if s := a.askRedCount(theirs); s == ours || s.known {
		t.Fatal("another source's song took NetEase's count")
	}
}

// The radio is the account's: a same-numbered song of another source is
// not given to it, and a wiki is shown only for a source that has one,
// its names of that source.
func TestSourceRadioAndWiki(t *testing.T) {
	theirs := testmusic.TrackFrom("other", "7")
	if accountTrackID(theirs) != "" || accountTrackID(fixtureSong(7)) != "7" {
		t.Fatal("the radio took another source's song")
	}
	old := sources
	sources = &music.Sources{}
	defer func() { sources = old }()
	sources.Set(&testmusic.Source{ID: "other"})
	if wikiShown(&theirs) {
		t.Fatal("a wiki for a source without one")
	}
	if _, err := personalFM(music.FMDefault); err == nil {
		t.Fatal("the FM played without the account's source")
	}
	a := newTestApp()
	a.more.wiki = wikiState{track: theirs.Ref()}
	if r := a.wikiRef("9"); r != (music.Ref{Source: "other", ID: "9"}) {
		t.Fatalf("wiki link %v", r)
	}
}

// showSource is a source with a podcast, without the Podcasts group.
type showSource struct {
	testmusic.Source
	offsets []int
}

func (s *showSource) Show(ctx context.Context, id string, offset int) (*music.ShowPage, error) {
	s.offsets = append(s.offsets, offset)
	ep := testmusic.Episode(id, strconv.Itoa(offset+1), "7")
	ep.Source = ""
	return &music.ShowPage{Show: music.Show{ID: id, Name: "他们的播客"}, Episodes: []music.Track{ep}, More: true}, nil
}

// A podcast loads from its own source, its later pages by show pages where
// the source has no Podcasts, and its episodes are that source's: one of a
// same-numbered NetEase podcast playing is not theirs.
func TestSourcePodcastPage(t *testing.T) {
	old := sources
	sources = &music.Sources{}
	defer func() { sources = old }()
	src := &showSource{Source: testmusic.Source{ID: "other"}}
	sources.Set(src)
	sources.Set(&accountStandIn{Source: testmusic.Source{ID: accountSource()}}) // ours keeps its heart
	theirs := music.Ref{Source: "other", ID: "5"}
	page, err := sourceShow(theirs)
	if err != nil || page.Show.Name != "他们的播客" || page.Episodes[0].Source != "other" {
		t.Fatalf("show %+v, %v", page, err)
	}
	more, _, err := sourceEpisodes(theirs, 1)
	if err != nil || len(more) != 1 || more[0].EpisodeID != "2" || more[0].Source != "other" || !slices.Equal(src.offsets, []int{0, 1}) {
		t.Fatalf("next page %+v, %v, offsets %v", more, err, src.offsets)
	}
	ours := fixtureEpisode(music.Track{EpisodeID: "1"}, new(fixtureShow(music.Show{ID: "5"})))
	if ours.EpisodeRef() == page.Episodes[0].EpisodeRef() {
		t.Fatal("same-numbered episodes of two sources are one")
	}
	if ours.ID != "" || ours.EpisodeID != "1" || !heartless(&page.Episodes[0]) || heartless(&ours) {
		t.Fatalf("an episode without audio %+v", ours)
	}
}

// The listening ledger keeps NetEase's songs and files only: another
// source's song of the same ID is neither kept nor taken for NetEase's,
// in the ledger, the plays filled in, the week's rows, or the song a login
// picked up.
func TestSourceLedgerIdentity(t *testing.T) {
	dir := t.TempDir()
	defer swapPath(&listenDir, dir)()
	t.Cleanup(ledgerWrites.pending.Wait)
	a := newTestApp()
	a.profile = &music.Account{ID: "42"}
	mine := fixtureTrack(7, music.Track{Name: "mine", Duration: 200000})
	other := mine
	other.Source = "other"
	now := time.Now()
	a.keepListened(other, time.Minute, true, false, now)
	if n := len(a.ledger().plays); n != 0 {
		t.Fatalf("kept %d plays of another source's song", n)
	}
	a.keepListened(mine, time.Minute, true, false, now)
	added := newPlays(a.ledger().plays, []music.Play{
		{Track: other, At: now.Add(time.Hour).UnixMilli(), Device: "android"},
		{Track: mine, At: now.Add(2 * time.Hour).UnixMilli(), Device: "android"},
	})
	if len(added) != 1 || added[0].Track.Ref() != mine.Ref() {
		t.Fatalf("filled in %+v", added)
	}
	if playKey(&mine) == playKey(&other) {
		t.Error("a week counts both sources' songs as one")
	}
	a.picked = pickedUp{song: mine.Ref()}
	a.pl.Cue([]music.Track{other})
	ui.NewTester(a.view, 1200, 800).Frame()
	if !a.picked.song.IsZero() {
		t.Error("another source's song of the same ID kept the picked-up note")
	}
}

// An unlike and its rollback leave another source's list and same-numbered song alone.
func TestLikeEditKeepsOtherSources(t *testing.T) {
	a := newTestApp()
	a.profile = &music.Account{}
	ours := music.Track{Source: accountSource(), ID: "7"}
	other := music.Track{Source: "other", ID: "7"}
	list := &music.Playlist{Fixed: true, Tracks: []music.Track{other, ours}, TrackIDs: []string{"7", "7"}, TrackCount: 2}
	foreign := &music.Playlist{Fixed: true, Tracks: []music.Track{other}, TrackIDs: []string{"7"}, TrackCount: 1}
	a.playlists[accountRef("1")] = list
	a.playlists[music.Ref{Source: "other", ID: "1"}] = foreign
	a.setLiked(ours.Ref(), true)
	edit := a.newLikeEdit(&ours)
	a.likeEdits = map[music.Ref]*likeEdit{ours.Ref(): edit}
	a.applyLike(edit, false)
	if len(list.Tracks) != 1 || list.Tracks[0].Ref() != other.Ref() || len(list.TrackIDs) != 1 || list.TrackCount != 1 || foreign.TrackCount != 1 || len(foreign.Tracks) != 1 {
		t.Fatalf("unlike: %+v, %+v", list, foreign)
	}
	a.likeAnswered(a.accountGen, ours.Ref(), false, os.ErrPermission)
	if len(list.Tracks) != 2 || list.Tracks[0].Ref() != other.Ref() || list.Tracks[1].Ref() != ours.Ref() || len(list.TrackIDs) != 2 || list.TrackCount != 2 {
		t.Fatalf("rollback: %+v", list)
	}
	a.applyLike(edit, false)
	a.applyLike(a.newLikeEdit(&ours), true)
	if list.Tracks[0].Ref() != ours.Ref() || foreign.TrackCount != 1 || len(foreign.Tracks) != 1 || foreign.Tracks[0].Ref() != other.Ref() || len(foreign.TrackIDs) != 1 {
		t.Fatalf("like: %+v, %+v", list, foreign)
	}
}

// A mixed queue cannot replace the last session with an empty track.
func TestSessionKeepsLastStorableQueue(t *testing.T) {
	path := isolateSessionPath(t)
	isolateResumePath(t)
	a := newTestApp()
	song := music.Track{Source: accountSource(), ID: "7"}
	other := music.Track{Source: "other", ID: "8"}
	a.pl.Cue([]music.Track{song})
	a.saveSession()
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	a.pl.Cue([]music.Track{song, other})
	a.saveSession()
	if after, err := os.ReadFile(path); err != nil || string(after) != string(before) || a.savedSession != string(before) {
		t.Fatalf("session changed: %s, %v", after, err)
	}
	if _, err := json.Marshal(legacy.Saved{Track: other}); err == nil {
		t.Fatal("saved an unsupported track")
	}
}

type splitPodcastSource struct {
	testmusic.Source
	pods splitPodcastPages
}

type splitPodcastPages struct {
	music.Podcasts
	details int
	pages   [][2]int
}

func (s *splitPodcastSource) Ext() *music.Ext { return &music.Ext{Podcasts: &s.pods} }

func (s *splitPodcastPages) Detail(context.Context, string) (*music.Show, error) {
	s.details++
	return nil, os.ErrNotExist
}

func (s *splitPodcastPages) Episodes(_ context.Context, _ string, limit, offset int) (*music.Page, error) {
	s.pages = append(s.pages, [2]int{limit, offset})
	return &music.Page{}, nil
}

// A failed detail request must not prevent the first 30 episodes or repeat on pagination.
func TestPodcastRequestsSeparatePages(t *testing.T) {
	a := newTestApp()
	old := sources
	sources = &music.Sources{}
	defer func() { sources = old }()
	src := &splitPodcastSource{Source: testmusic.Source{ID: "other"}}
	sources.Set(src)
	ref := music.Ref{Source: "other", ID: "5"}
	synctest.Test(t, func(t *testing.T) {
		a.loadPodcast(ref)
		synctest.Wait()
		if src.pods.details != 1 || !slices.Equal(src.pods.pages, [][2]int{{30, 0}}) {
			t.Fatalf("first load: %d detail requests, pages %v", src.pods.details, src.pods.pages)
		}
		// Without a window the posted callbacks are dropped. Supply the first page.
		d := a.podcasts[ref]
		d.page.loading, d.page.loaded = false, true
		d.episodes = make([]music.Track, 30)
		a.loadPrograms(ref)
		synctest.Wait()
		if src.pods.details != 1 || !slices.Equal(src.pods.pages, [][2]int{{30, 0}, {30, 30}}) {
			t.Fatalf("pagination: %d detail requests, pages %v", src.pods.details, src.pods.pages)
		}
	})
}

// A plugin can refresh grey songs without exposing its private rights format.
func TestPluginPlaybackHints(t *testing.T) {
	src := newDemoSource(accountSource())
	withSources(t, src)
	src.Tracks["7"] = music.Track{ID: "7", Name: "remote", Badges: []string{"new"}, Downloadable: new(true), Extra: json.RawMessage(`{"opaque":42}`)}
	src.Tracks["8"] = music.Track{ID: "8", AvailabilityUnknown: true}
	src.Tracks["9"] = music.Track{ID: "9", Unavailable: true, TakenDown: true}
	songs, err := sourceDetails(accountSource(), []string{"7", "8", "9"})
	if err != nil {
		t.Fatal(err)
	}
	by := playbackHints(songs)
	if _, ok := by[neteaseRef(8)]; ok {
		t.Fatal("partial answer cached")
	}
	old := music.Track{Source: accountSource(), ID: "7", Name: "kept", Unavailable: true, TakenDown: true}
	before := []music.Track{old}
	tr := withPrivileges(before, by)[0]
	if !before[0].Unavailable || tr.Unavailable || tr.TakenDown || tr.Name != "kept" || !slices.Equal(tr.Badges, []string{"new"}) || tr.Downloadable == nil || !*tr.Downloadable || string(tr.Extra) != `{"opaque":42}` {
		t.Fatalf("refresh: %+v", tr)
	}
	for _, song := range []music.Track{{Source: accountSource(), ID: "7", LocalPath: "file"}, {Source: accountSource(), ID: "7", EpisodeID: "10"}, {Source: "other", ID: "7"}} {
		song.Unavailable = true
		applyPrivilege(&song, by)
		if !song.Unavailable {
			t.Fatalf("refreshed %+v", song)
		}
	}
	a := newTestApp()
	a.privKnown = by
	a.playGrey([]music.Track{{Source: accountSource(), ID: "9", Unavailable: true}}, 0, func(music.Track) { t.Fatal("played unlicensed song") })
	if a.toast != "这首歌暂无版权" {
		t.Fatal(a.toast)
	}
}
