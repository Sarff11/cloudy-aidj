package app

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/testmusic"
)

// otherMain has a source of caps, not NetEase's, be the main one, with
// NetEase's beside it, and the listener signed in there.
func otherMain(t *testing.T, caps ...string) (*app, *demoSource) {
	t.Helper()
	freshMain(t)
	src := newDemoSource("other", caps...)
	withSources(t, src, &accountStandIn{Source: testmusic.Source{ID: music.NetEase}})
	id := "other"
	mainSource.Store(&id)
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "u1", Name: "小红"}
	a.mine = []music.Playlist{{ID: "p1", Name: "小红的歌单"}}
	return a, src
}

// menuHas reports whether a row of the menu groups is labelled label.
func menuHas(groups [][]menuAction, label string) bool {
	return slices.ContainsFunc(groups, func(g []menuAction) bool {
		return slices.ContainsFunc(g, func(m menuAction) bool { return m.label == label })
	})
}

// A song of the main source has the whole menu, whichever source that is,
// by what it can do; NetEase's songs then can't go into its playlists.
func TestSongMenuOfAnotherMainSource(t *testing.T) {
	a, src := otherMain(t, "addToPlaylist", "createPlaylist")
	exts := testmusic.Ext()
	src.ext.Threads, src.ext.Download = exts.Threads, exts.Download
	song := testmusic.TrackFrom("other", "s1")
	song.Thread = "t1"
	menu := a.songActions(&song, music.Ref{})
	for _, label := range []string{"查看评论", "添加到歌单", "下载到本机", "下载歌词"} {
		if !menuHas(menu, label) {
			t.Errorf("the main source's song has no %s", label)
		}
	}
	if menuHas(menu, "复制链接") {
		t.Error("a song with no link offers it")
	}
	theirs := testmusic.Track("1")
	if menuHas(a.songActions(&theirs, music.Ref{}), "添加到歌单") {
		t.Error("a NetEase song may go into another source's playlist")
	}
	src.caps, src.ext.Threads, src.ext.Download = nil, nil, nil
	menu = a.songActions(&song, music.Ref{})
	for _, label := range []string{"查看评论", "添加到歌单", "下载到本机"} {
		if menuHas(menu, label) {
			t.Errorf("a source that can't still offers %s", label)
		}
	}
}

// The listener's own page opens at a main source without Social: it asks
// for who they are, by an ID that is no number, and is not called missing.
func TestOwnPageOfAnotherMainSource(t *testing.T) {
	a, _ := otherMain(t, "playlists")
	fakeSubscriptions(t)
	asked := make(chan music.Ref, 1)
	detail, lists := userDetail, userPlaylists
	defer func() { userDetail, userPlaylists = detail, lists }()
	userDetail = func(ref music.Ref) (*music.User, error) { asked <- ref; return nil, music.ErrUnsupported }
	userPlaylists = func(music.Ref) ([]music.Playlist, []music.Playlist, error) { return nil, nil, nil }
	a.plugins.installed = nil
	r := route{page: pageUser, ref: a.ownRef()}
	a.load(r)
	if ref := wait(t, asked, "user"); ref != (music.Ref{Source: "other", ID: "u1"}) {
		t.Fatalf("asked for %+v", ref)
	}
	a.users[r.ref] = &userData{user: &music.User{ID: "u1", Name: "小红"}}
	a.route = r
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if !tt.HasText("小红的歌单") || tt.HasText("0 关注 · 0 粉丝") {
		t.Fatalf("own page: %q", tt.Texts())
	}
}

// Songs chosen together can be liked, listed and downloaded as the main
// source can; one of another source among them takes away the first two.
func TestBatchOfAnotherMainSource(t *testing.T) {
	a, src := otherMain(t, "addToPlaylist")
	src.ext.Download = testmusic.Ext().Download
	ours, theirs := testmusic.TrackFrom("other", "s1"), testmusic.Track("1")
	tracks := []music.Track{ours, theirs}
	a.batch.selected = map[music.TrackKey]bool{ours.Key(): true}
	if n, foreign, undownloadable := a.batchStats(tracks); n != 1 || foreign || undownloadable {
		t.Errorf("the main source's song: %d, foreign %v, undownloadable %v", n, foreign, undownloadable)
	}
	a.batch.selected[theirs.Key()] = true
	if n, foreign, undownloadable := a.batchStats(tracks); n != 2 || !foreign || undownloadable {
		t.Errorf("with NetEase's: %d, foreign %v, undownloadable %v", n, foreign, undownloadable)
	}
	src.ext.Download = nil
	if _, _, undownloadable := a.batchStats(tracks); !undownloadable {
		t.Error("a source without downloads offers them")
	}
}

// A page's comments are those of the thread its source names, and none
// where it names none or has no comments; NetEase's go by the page's ID.
func TestPageThreadOfAnotherSource(t *testing.T) {
	a, src := otherMain(t)
	src.ext.Threads = testmusic.Ext().Threads
	ref := music.Ref{Source: "other", ID: "x"}
	a.albums[ref] = &albumData{album: &music.AlbumPage{Album: music.Album{ID: "x", Thread: "album-x"}}}
	a.playlists[ref] = &music.Playlist{ID: "x", Thread: "list-x"}
	a.podcasts[ref] = &podcastData{show: &music.Show{ID: "x"}}
	for kind, want := range map[pageKind]string{pageAlbum: "album-x", pagePlaylist: "list-x", pagePodcast: ""} {
		a.route = route{page: kind, ref: ref}
		if got := a.pageThread(); got != want {
			t.Errorf("page %v has thread %q, want %q", kind, got, want)
		}
	}
	a.route = route{page: pageAlbum, ref: neteaseRef(42)}
	if got := a.pageThread(); got != "R_AL_3_42" {
		t.Errorf("NetEase's album has thread %q", got)
	}
	src.ext.Threads = nil
	a.route = route{page: pageAlbum, ref: ref}
	if got := a.pageThread(); got != "" {
		t.Errorf("a source without comments has thread %q", got)
	}
}

// An album of the main source can be saved, discussed and shared, as far
// as it says; NetEase's album can't be saved to another source.
func TestAlbumButtonsOfAnotherMainSource(t *testing.T) {
	a, src := otherMain(t, "album", "saveAlbum")
	src.ext.Threads = testmusic.Ext().Threads
	texts := func(ref music.Ref, al music.Album) *ui.Tester {
		a.albums[ref] = &albumData{album: &music.AlbumPage{Album: al, Tracks: []music.Track{testmusic.TrackFrom(ref.Source, "s1")}}}
		a.route = route{page: pageAlbum, ref: ref}
		tt := ui.NewTester(a.view, 1200, 800)
		tt.Frame()
		return tt
	}
	// The words of these buttons are drawn a character at a time.
	has := func(tt *ui.Tester, label string) bool { return strings.Contains(strings.Join(tt.Texts(), ""), label) }
	tt := texts(music.Ref{Source: "other", ID: "x"}, music.Album{ID: "x", Name: "专辑", Thread: "t", URL: "https://example.com/x"})
	for _, label := range []string{"收藏", "评论", "分享"} {
		if !has(tt, label) {
			t.Errorf("no %s among %q", label, tt.Texts())
		}
	}
	if tt = texts(music.Ref{Source: "other", ID: "y"}, music.Album{ID: "y", Name: "专辑"}); has(tt, "评论") || has(tt, "分享") {
		t.Errorf("an album with no thread or link offers them: %q", tt.Texts())
	}
	if tt = texts(neteaseRef(42), music.Album{ID: "42", Name: "专辑"}); has(tt, "收藏") {
		t.Error("NetEase's album may be saved to another source")
	}
}

// Another main source is told of its own songs only once the listener asked
// for it there: having asked for NetEase's does not carry over.
func TestScrobbleOfAnotherMainSource(t *testing.T) {
	a, src := otherMain(t)
	src.ext.Scrobble = testmusic.Ext().Scrobble
	a.settings.Scrobble = true
	ours, theirs := testmusic.TrackFrom("other", "s1"), testmusic.Track("1")
	if a.scrobbling(&ours) {
		t.Fatal("NetEase's yes counted for another source")
	}
	a.setScrobble(true)
	if !a.scrobbling(&ours) || a.scrobbling(&theirs) {
		t.Fatalf("told of its own %v, of NetEase's %v", a.scrobbling(&ours), a.scrobbling(&theirs))
	}
	a.setScrobble(false)
	if a.scrobbling(&ours) || !a.settings.Scrobble {
		t.Fatal("turning it off there kept it on, or turned NetEase's off")
	}
}

// A press on a grey song of the main source asks that source of it again.
func TestGreySongOfAnotherMainSource(t *testing.T) {
	a, _ := otherMain(t)
	type ask struct {
		source string
		ids    []string
	}
	asked := make(chan ask, 1)
	old := privilegeDetails
	defer func() { privilegeDetails = old }()
	privilegeDetails = func(source string, ids []string) ([]music.Track, error) {
		asked <- ask{source, ids}
		return nil, nil
	}
	song := testmusic.TrackFrom("other", "s1")
	song.Unavailable = true
	a.playGrey([]music.Track{song}, 0, func(music.Track) {})
	if got := wait(t, asked, "song"); got.source != "other" || !slices.Equal(got.ids, []string{"s1"}) {
		t.Fatalf("asked %+v", got)
	}
}

// partLibrary is a Library that knows songs, and leaves the rest out.
type partLibrary struct{ demoLibrary }

func (partLibrary) UserPlaylists(context.Context, string) (made, saved []music.Playlist, err error) {
	return nil, nil, music.ErrUnsupported
}

// A main source whose library leaves out the listener's playlists still
// has those it lists itself.
func TestPlaylistsOfAnotherMainSourceWithPartLibrary(t *testing.T) {
	_, src := otherMain(t, "playlists")
	src.own = []music.Playlist{{ID: "p1", Name: "小红的歌单"}}
	src.ext.Library = partLibrary{demoLibrary{s: src}}
	made, saved, err := accountPlaylists(1)
	if err != nil || len(made) != 1 || made[0].ID != "p1" || len(saved) != 0 {
		t.Fatalf("made %+v, saved %+v, %v", made, saved, err)
	}
}

// The switch of 计入听歌记录 turns on the main source's, and stays on.
func TestScrobbleSwitchOfAnotherMainSource(t *testing.T) {
	a, src := otherMain(t)
	src.ext.Scrobble = testmusic.Ext().Scrobble
	a.settingsView.open, a.settingsView.tab = true, settingsAccount
	tt := ui.NewTester(a.view, 1200, 800)
	settle(tt)
	// Its words stand at the left of the row, the switch at the right.
	words, ok := tt.Find("计入other听歌记录")
	if !ok {
		t.Fatal("no switch")
	}
	for x := words.X + words.W; x < 1200 && !a.scrobbleOn(); x += 20 {
		tt.ClickAt(ui.Point{X: x, Y: words.Y + words.H})
		tt.Frame()
	}
	settle(tt)
	if !a.settings.ScrobbleTo["other"] || a.settings.Scrobble {
		t.Fatalf("after the switch: other's %v, NetEase's %v", a.settings.ScrobbleTo, a.settings.Scrobble)
	}
}
