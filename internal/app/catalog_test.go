package app

import (
	"context"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/testmusic"
)

// searchRequest is a search asked of NetEase.
type searchRequest struct {
	query  string
	kind   music.SearchKind
	offset int
}

// fakeSearch replaces searching NetEase with one that reports what it was
// asked, and finds nothing, which lands nowhere without a window.
func fakeSearch(t *testing.T) chan searchRequest {
	asked := make(chan searchRequest, 8)
	previous := searchResults
	searchResults = func(r route, _, offset int) (music.SearchResult, error) {
		asked <- searchRequest{r.query, r.kind, offset}
		return music.SearchResult{}, errors.New("offline")
	}
	t.Cleanup(func() { searchResults = previous })
	return asked
}

func wait[T any](t *testing.T, ch chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(time.Second):
		t.Fatalf("%s wasn't asked for", what)
		panic("unreachable")
	}
}

// Enter searches songs for the query typed; a tab searches it for another
// kind, which the next search keeps, and back leaves the search.
func TestSearchKinds(t *testing.T) {
	asked := fakeSearch(t)
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("春日影")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := wait(t, asked, "the search"); got != (searchRequest{"春日影", music.SearchTracks, 0}) {
		t.Fatalf("searched %+v", got)
	}

	if err := tt.Click("歌手"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := wait(t, asked, "the artists"); got != (searchRequest{"春日影", music.SearchArtists, 0}) {
		t.Fatalf("searched %+v", got)
	}
	a.search("迷星叫")
	if got := wait(t, asked, "the next search"); got.kind != music.SearchArtists {
		t.Errorf("the next search looked for kind %s", got.kind)
	}
	if !slices.Equal(a.settings.SearchHistory, []string{"迷星叫", "春日影"}) {
		t.Errorf("history %q", a.settings.SearchHistory)
	}

	a.redraw()
	tt.Key(0, ui.KeyBack)
	tt.Key(0, ui.KeyBack)
	if a.route.page != pageHome {
		t.Errorf("back went to %+v", a.route)
	}
}

// The tabs over a search's songs switch it to another kind: it crashed,
// the list's state reset as the list built the tabs in its header.
func TestSearchKindFromSongs(t *testing.T) {
	asked := fakeSearch(t)
	a := catalogApp()
	a.open(route{page: pageSearch, query: "MyGO", kind: music.SearchTracks})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("歌手"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.kind != music.SearchArtists {
		t.Fatalf("on %+v", a.route)
	}
	if len(asked) > 0 {
		t.Error("the artists found were searched for again")
	}
}

// The 歌单 tab searches playlists, and a playlist it found opens its page.
func TestSearchPlaylists(t *testing.T) {
	asked := fakeSearch(t)
	a := catalogApp()
	a.open(route{page: pageSearch, query: "MyGO", kind: music.SearchTracks})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("歌单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := wait(t, asked, "the playlists"); got != (searchRequest{"MyGO", music.SearchPlaylists, 0}) {
		t.Fatalf("searched %+v", got)
	}

	a.searches[a.route] = &searchData{
		res:  music.SearchResult{Playlists: []music.Playlist{fixtureList(music.Playlist{ID: "42", Name: "迷途人偶", TrackCount: 52})}, Total: 1},
		page: paged{loaded: true},
	}
	a.playlists[neteaseRef(42)] = new(fixtureList(music.Playlist{ID: "42", Name: "迷途人偶"})) // so its page loads nothing
	a.redraw()
	tt.Frame()
	if err := tt.Click("迷途人偶"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != (route{page: pagePlaylist, ref: neteaseRef(42)}) {
		t.Errorf("clicked through to %+v", a.route)
	}
}

// A search's next page loads once its foot comes into view, from where the
// last ended, and a search done again loads from its start.
func TestSearchLoadsMore(t *testing.T) {
	asked := fakeSearch(t)
	a := newTestApp()
	a.settings = defaultSettings()
	r := route{page: pageSearch, query: "春日影", kind: music.SearchUsers}
	a.searches[r] = &searchData{
		res:  music.SearchResult{Users: []music.User{{ID: "1", Name: "甲", System: true}, {ID: "2", Name: "乙", System: true}}, Total: 5},
		page: paged{loaded: true, more: true},
	}
	a.open(r)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Frame()
	if got := wait(t, asked, "the next page"); got != (searchRequest{"春日影", music.SearchUsers, 2}) {
		t.Fatalf("asked for %+v", got)
	}

	a.search("春日影")
	if got := wait(t, asked, "the search again"); got.offset != 0 {
		t.Errorf("searched again from %d", got.offset)
	}
}

// A search before, from the empty field's popup, searches again, clicked
// or chosen with the arrows; it was lost when its option was keyed anew.
func TestSearchHistoryChoice(t *testing.T) {
	for _, keys := range []bool{false, true} {
		asked := fakeSearch(t)
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.SearchHistory = []string{"春日影", "迷星叫"}
		tt := ui.NewTester(a.view, 1200, 800)
		tt.Frame()
		if err := tt.Click("搜索"); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if keys {
			tt.Key(0, ui.KeyDown)
			tt.Key(0, ui.KeyDown)
			tt.Key(0, ui.KeyEnter)
		} else if err := tt.Click("迷星叫"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if got := wait(t, asked, "the search"); got.query != "迷星叫" || a.query != "迷星叫" {
			t.Fatalf("keys %v: searched %+v, field %q", keys, got, a.query)
		}
		if !slices.Equal(a.settings.SearchHistory, []string{"迷星叫", "春日影"}) {
			t.Errorf("keys %v: history %q", keys, a.settings.SearchHistory)
		}
	}
}

// Enter on a highlighted song used to close the popup and lose the choice.
func TestSearchSongSuggestionChoice(t *testing.T) {
	const query, song = "春日", "春日影"
	for _, method := range []string{"arrows", "hover", "click", "raw", "closed", "submit-button"} {
		t.Run(method, func(t *testing.T) {
			asked := fakeSearch(t)
			a := newTestApp()
			a.settings = defaultSettings()
			tt := ui.NewTester(a.view, 1200, 800)
			tt.Frame()
			if err := tt.Click("搜索"); err != nil {
				t.Fatal(err)
			}
			tt.Type(query)
			tt.Frame()
			// Finish the debounce without the network; show one suggestion.
			a.dismissSuggestions()
			a.suggestions = suggestState{query: query, items: suggestionList(music.Suggestions{
				Tracks: []music.Track{{Source: music.NetEase, ID: "8", Name: song}},
			})}
			a.redraw()
			settle(tt)
			want := song
			switch method {
			case "arrows":
				tt.Key(0, ui.KeyDown)
				tt.Key(0, ui.KeyEnter)
			case "hover":
				r, ok := tt.Find("单曲：" + song)
				if !ok {
					t.Fatal("song suggestion was not shown")
				}
				tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
				tt.Key(0, ui.KeyEnter)
			case "click":
				if err := tt.Click("单曲：" + song); err != nil {
					t.Fatal(err)
				}
			case "raw":
				want = query
				tt.Key(0, ui.KeyEnter)
			case "closed":
				want = query
				tt.Key(0, ui.KeyEscape)
				tt.Key(0, ui.KeyEnter)
			case "submit-button":
				want = query
				if err := tt.Click("提交搜索"); err != nil {
					t.Fatal(err)
				}
			}
			tt.Frame()
			if a.route != (route{page: pageSearch, query: want, kind: music.SearchTracks}) || a.query != want {
				t.Fatalf("went to %+v with %q in the field, want song search for %q", a.route, a.query, want)
			}
			if got := wait(t, asked, "the search"); got != (searchRequest{want, music.SearchTracks, 0}) {
				t.Errorf("searched %+v", got)
			}
			if len(asked) != 0 || !slices.Equal(a.settings.SearchHistory, []string{want}) {
				t.Errorf("duplicate search or wrong history: %q", a.settings.SearchHistory)
			}
			if _, ok := tt.Find("搜索建议"); ok {
				t.Error("suggestions stayed open after the search")
			}
		})
	}
}

// Clicking the magnifier or pressing Enter with blank input does not search.
func TestSearchIgnoresBlank(t *testing.T) {
	asked := fakeSearch(t)
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("  ")
	if err := tt.Click("提交搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.route.page == pageSearch || len(asked) != 0 || len(a.settings.SearchHistory) != 0 {
		t.Fatalf("blank input navigated to %+v or changed the search history", a.route)
	}
}

// A fallback artist can be opened by clicking it or by choosing it with the keyboard.
func TestSearchArtistSuggestionChoice(t *testing.T) {
	const query, name, id = "迷星叫", "MyGO!!!!!", 54743836
	for _, method := range []string{"click", "arrows"} {
		t.Run(method, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.artists[neteaseRef(id)] = &artistData{page: &music.ArtistPage{Artist: music.Artist{ID: fixtureID(id), Name: name}}}
			tt := ui.NewTester(a.view, 1200, 800)
			tt.Frame()
			if err := tt.Click("搜索"); err != nil {
				t.Fatal(err)
			}
			tt.Type(query)
			tt.Frame()
			a.suggestions.timer.Stop()
			a.suggestions.receive(a.suggestions.gen, music.Suggestions{
				Artists: []music.Artist{{ID: fmt.Sprint(id), Name: name}},
				Tracks:  []music.Track{{Source: music.NetEase, ID: "8", Name: query}},
				Order:   []string{"artists", "tracks"},
			}, nil)
			a.redraw()
			settle(tt)
			if method == "arrows" {
				tt.Key(0, ui.KeyDown)
				tt.Key(0, ui.KeyEnter)
			} else if err := tt.Click("歌手：" + name); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.route != (route{page: pageArtist, ref: neteaseRef(id)}) || !slices.Equal(a.settings.SearchHistory, []string{query}) {
				t.Fatalf("opened %+v, history %q", a.route, a.settings.SearchHistory)
			}
		})
	}
}

// A response for a dismissed search used to be accepted if the same text was typed again.
func TestSearchSuggestionStaleResponse(t *testing.T) {
	const query = "迷星叫"
	a := newTestApp()
	a.suggest(query)
	first := a.suggestions.gen
	a.dismissSuggestions()
	a.suggestions.receive(first, music.Suggestions{Artists: []music.Artist{{ID: "1"}}}, nil)
	if len(a.suggestions.items) != 0 {
		t.Fatal("a dismissed search accepted its response")
	}
	a.suggest(query)
	a.suggestions.timer.Stop()
	current := a.suggestions.gen
	a.suggestions.receive(current, music.Suggestions{Artists: []music.Artist{{ID: "2"}}}, nil)
	a.suggestions.receive(first, music.Suggestions{Artists: []music.Artist{{ID: "1"}}}, nil)
	if got := a.suggestions.items; len(got) != 1 || got[0].route.neteaseID() != 2 {
		t.Fatalf("the old response replaced the current artist: %+v", got)
	}
}

// Tab goes to the search field, not to the magnifier in it first.
func TestSearchTabOrder(t *testing.T) {
	fakeSearch(t)
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Type("春")
	tt.Frame()
	a.dismissSuggestions() // its timer, before it asks in the next test
	if a.query != "春" {
		t.Fatalf("typed after Tab, the field holds %q", a.query)
	}
}

// Typing asks for suggestions once it pauses, and a suggested album opens
// its page, remembering the query.
func TestSuggestionOpensPage(t *testing.T) {
	asked := make(chan string, 4)
	searchSuggest = func(q string) (music.Suggestions, error) { asked <- q; return music.Suggestions{}, nil }
	defer func() { searchSuggest = sourceSuggestions }()
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Click("搜索")
	tt.Type("迷跡")
	tt.Frame()
	if q := wait(t, asked, "suggestions"); q != "迷跡" {
		t.Fatalf("suggestions for %q", q)
	}
	// As they land, which post drops without a window.
	a.suggestions.loading = false
	a.suggestions.items = suggestionList(music.Suggestions{
		Albums: []music.Album{{ID: "8", Name: "迷跡波", Artists: []music.Artist{{Name: "MyGO!!!!!"}}}},
		Order:  []string{"albums"},
	})
	a.redraw()
	settle(tt)
	if err := tt.Click("专辑：迷跡波"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route != (route{page: pageAlbum, ref: neteaseRef(8)}) || !slices.Equal(a.settings.SearchHistory, []string{"迷跡"}) {
		t.Fatalf("opened %+v, history %q", a.route, a.settings.SearchHistory)
	}
}

// An artist's 专辑 and 动态 load their first page as they are chosen, the
// events from the artist's own account; an album opens its page.
func TestArtistAlbumsAndEvents(t *testing.T) {
	type eventsAsk struct {
		user   music.Ref
		before int64
	}
	albums, events := make(chan int, 4), make(chan eventsAsk, 4)
	albumsBy = func(_ music.Ref, _, offset int) (*music.AlbumList, error) {
		albums <- offset
		return nil, errors.New("offline")
	}
	accountEvents = func(user music.Ref, _ int, before int64) (*music.EventPage, error) {
		events <- eventsAsk{user, before}
		return nil, errors.New("offline")
	}
	albumDetail = func(music.Ref) (*music.AlbumPage, error) { return nil, errors.New("offline") }
	defer func() {
		albumsBy, accountEvents, albumDetail = sourceArtistAlbums, sourceEvents, sourceAlbum
	}()
	a := newTestApp()
	a.settings = defaultSettings()
	d := &artistData{page: &music.ArtistPage{Artist: music.Artist{ID: "12", Name: "乙", UserID: "99"}}}
	a.artists[neteaseRef(12)] = d
	a.open(route{page: pageArtist, ref: neteaseRef(12)})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()

	if err := tt.Click("专辑"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if offset := wait(t, albums, "the albums"); offset != 0 {
		t.Fatalf("albums from %d", offset)
	}
	d.albums = []music.Album{{ID: "8", Name: "迷跡波"}}
	d.albumsPage = paged{loaded: true}
	a.redraw()
	tt.Frame()
	if err := tt.Click("迷跡波"); err != nil {
		t.Fatal(err)
	}
	if a.route != (route{page: pageAlbum, ref: neteaseRef(8)}) {
		t.Fatalf("the album opened %+v", a.route)
	}

	tt.Key(0, ui.KeyBack)
	tt.Frame()
	if err := tt.Click("动态"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := wait(t, events, "the events"); got != (eventsAsk{neteaseRef(99), 0}) {
		t.Fatalf("events of %+v before %d", got.user, got.before)
	}
	if len(albums) > 0 {
		t.Error("the albums were asked for again")
	}
}

// 关注 follows an artist at once, and asks NetEase to; a second click
// waits for the first.
func TestFollowArtist(t *testing.T) {
	asked := make(chan bool, 4)
	followArtist = func(_ music.Ref, follow bool) error { asked <- follow; return nil }
	defer func() { followArtist = sourceFollowArtist }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1"}
	a.artists[neteaseRef(12)] = &artistData{page: &music.ArtistPage{Artist: music.Artist{ID: "12", Name: "乙"}}}
	a.open(route{page: pageArtist, ref: neteaseRef(12)})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("关注"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.artists[neteaseRef(12)].page.Artist.Following || !wait(t, asked, "the follow") {
		t.Fatal("not followed")
	}
	tt.Click("已关注")
	if len(asked) > 0 || !a.artists[neteaseRef(12)].page.Artist.Following {
		t.Error("unfollowed before the follow landed")
	}
}

// A click on an episode plays the podcast's episodes from it, those with
// audio, and Now Playing shows what it is about in place of lyrics.
func TestPlayEpisode(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	pod := new(fixtureShow(music.Show{ID: "5", Name: "夜航", Publisher: "主播", PublisherID: "6"}))
	ep := func(id, audio int64, name string) music.Track {
		p := music.Track{Name: name, Duration: 600000, Description: name + "的简介", EpisodeID: fixtureID(id)}
		p.ID = fixtureID(audio)
		return p
	}
	a.podcasts[neteaseRef(5)] = testPodcast(*pod, []music.Track{ep(1, 11, "第三期"), ep(2, 0, "第二期"), ep(3, 13, "第一期")})
	a.open(route{page: pagePodcast, ref: neteaseRef(5)})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("第一期"); err != nil {
		t.Fatal(err)
	}
	cur := a.pl.Current()
	if cur == nil || cur.ID != "13" || cur.EpisodeID != "3" || cur.ShowID != "5" || len(a.pl.Queue()) != 2 {
		t.Fatalf("playing %+v of %d", cur, len(a.pl.Queue()))
	}
	a.pl.SetLyrics(nil)
	a.redraw()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("打开正在播放"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !a.nowPlaying || a.npPane != paneProgram || !tt.HasText("第一期的简介") {
		t.Fatalf("Now Playing open %v on pane %d", a.nowPlaying, a.npPane)
	}
}

// An episode's host in Now Playing opens its podcast's page, closing Now
// Playing, though that is the page it covers: it did nothing, as the page
// was open.
func TestEpisodeOpensPodcast(t *testing.T) {
	a := catalogApp()
	a.open(route{page: pagePodcast, ref: neteaseRef(5)})
	d := a.podcasts[neteaseRef(5)]
	a.playProgram(d, 0)
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneProgram
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	// The host, as Now Playing credits them, not the podcast's.
	// The podcast's page, kept under Now Playing, names them too: the click
	// goes to the one it reaches.
	if err := tt.Click(d.show.Publisher); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.nowPlaying || a.route != (route{page: pagePodcast, ref: neteaseRef(5)}) {
		t.Fatalf("Now Playing open %v over %+v", a.nowPlaying, a.route)
	}
}

// The sidebar's 播客 opens the podcasts tab, which asks for the first page
// of the most popular podcasts.
func TestPodcastsTabLoads(t *testing.T) {
	asked := make(chan int, 4)
	oldHot, oldPicks := hotPodcasts, recommendedPodcasts
	hotPodcasts = func(_, offset int) ([]music.Show, bool, error) {
		asked <- offset
		return nil, false, errors.New("offline")
	}
	recommendedPodcasts = func() ([]music.Show, error) { return nil, errors.New("offline") }
	defer func() { hotPodcasts, recommendedPodcasts = oldHot, oldPicks }()
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("播客"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.route.page != pagePodcasts {
		t.Fatalf("opened %+v", a.route)
	}
	if got := wait(t, asked, "the popular podcasts"); got != 0 {
		t.Fatalf("asked from %d", got)
	}
}

// A podcast's card in the tab opens its page; the button on its cover plays
// its newest episode instead, and leaves the tab open.
func TestPodcastCard(t *testing.T) {
	a := catalogApp()
	a.open(route{page: pagePodcasts})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	r, ok := tt.Find("夜航电台")
	if !ok {
		t.Fatal("no card")
	}
	// The button shows under the pointer, in the corner of the square
	// cover.
	x, y := r.X+r.W-29, r.Y+r.W-29
	tt.MoveTo(ui.Point{X: x, Y: y})
	tt.Advance(time.Second)
	tt.Frame()
	tt.ClickAt(ui.Point{X: x, Y: y})
	tt.Frame()
	if cur := a.pl.Current(); cur == nil || cur.EpisodeID != "40" || a.route.page != pagePodcasts {
		t.Fatalf("playing %+v on %+v", cur, a.route)
	}
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.W/2})
	tt.Frame()
	if a.route != (route{page: pagePodcast, ref: neteaseRef(5)}) {
		t.Fatalf("opened %+v", a.route)
	}
}

// A page of popular podcasts lists only those not listed yet, and the next
// starts past all of it. NetEase's pages overlap: the tab listed podcasts
// twice, two cards under one key sharing their state.
func TestHotPodcastsOverlap(t *testing.T) {
	pods := func(ids ...string) []music.Show {
		var out []music.Show
		for _, id := range ids {
			out = append(out, music.Show{ID: id})
		}
		return out
	}
	var tab podcastTab
	tab.addHot(pods("1", "2", "3"))
	tab.addHot(pods("4", "2", "5"))
	var ids []string
	for _, p := range tab.hot {
		ids = append(ids, p.ID)
	}
	if !slices.Equal(ids, []string{"1", "2", "3", "4", "5"}) || tab.hotAt != 6 {
		t.Fatalf("listed %v, next from %d", ids, tab.hotAt)
	}
}

// A song row's album opens its page, not playing the song as the row's
// click would.
func TestAlbumLinkInRow(t *testing.T) {
	albumDetail = func(music.Ref) (*music.AlbumPage, error) { return nil, errors.New("offline") }
	defer func() { albumDetail = sourceAlbum }()
	a := newTestApp()
	a.settings = defaultSettings()
	song := fixtureTrack(2, music.Track{Name: "起风了", Artists: []music.Artist{{ID: "13", Name: "丙"}}, Album: music.Album{ID: "8", Name: "迷跡波", Thread: "R_AL_3_" + "8"}, Duration: 200000})
	a.artists[neteaseRef(13)] = &artistData{page: new(music.ArtistPage{Artist: music.Artist{ID: "13", Name: "丙"}, Tracks: []music.Track{song}})}
	a.open(route{page: pageArtist, ref: neteaseRef(13)})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	// Its name, at the start of the column it fills.
	r, ok := tt.Find("迷跡波")
	if !ok {
		t.Fatal("no album")
	}
	tt.ClickAt(ui.Point{X: r.X + 8, Y: r.Y + r.H/2})
	tt.Frame()
	if a.route != (route{page: pageAlbum, ref: neteaseRef(8)}) || a.pl.Current() != nil {
		t.Fatalf("opened %+v, playing %+v", a.route, a.pl.Current())
	}
}

// catalogApp is an app with an artist, album, user and podcast loaded, and
// searches for each kind, to look at.
func catalogApp() *app {
	a := newTestApp()
	a.settings = defaultSettings()
	day := time.Date(2026, 10, 1, 20, 0, 0, 0, time.Local).UnixMilli()
	band := music.Artist{ID: "7", Name: "MyGO!!!!!"}
	al := music.Album{ID: "8", Name: "迷跡波", Thread: "R_AL_3_" + "8"}
	var songs []music.Track
	for i, name := range []string{"春日影", "迷星叫", "壱雫空", "碧天伴走", "音一会", "栞"} {
		songs = append(songs, fixtureTrack(int64(i+1), music.Track{Name: name, Artists: []music.Artist{band}, Album: al, Duration: int64(210000 + 16000*i)}))
	}
	var albums []music.Album
	for i, name := range []string{"迷跡波", "跡暖空", "壱雫空", "音一会", "迷星叫", "焚音打"} {
		albums = append(albums, fixtureAlbum(music.Album{ID: fixtureID(int64(20 + i)), Name: name, Thread: "R_AL_3_" + fixtureID(int64(20+i)), Artists: []music.Artist{band}, ReleasedAt: day}))
	}
	a.artists[neteaseRef(7)] = &artistData{
		page:   new(music.ArtistPage{Artist: music.Artist{ID: band.ID, Name: band.Name, Alias: []string{"マイゴ"}, TrackCount: 38, AlbumCount: 9, Brief: "迷いながらでも、前へ。", UserID: "70"}, Tracks: songs}),
		albums: albums, albumsPage: paged{loaded: true},
		events: []music.Event{
			music.Event{ID: "1", Time: day, User: music.User{Name: "MyGO!!!!!", System: true}, Text: "新专辑《迷跡波》上线了！", Album: &albums[0]},
			music.Event{ID: "2", Time: day - 86400000, User: music.User{Name: "MyGO!!!!!", System: true}, Text: "谢谢大家来看演出", Forwarded: "听歌的人：现场太好了"},
		},
		eventsPage: paged{loaded: true},
	}
	a.albums[neteaseRef(8)] = &albumData{album: fixtureAlbumPage(fixtureAlbum(music.Album{ID: al.ID, Name: al.Name, Thread: al.Thread, Artists: []music.Artist{band}, Description: "MyGO!!!!! 的第一张专辑。", ReleasedAt: day, Tracks: songs}))}
	user := music.User{ID: "9", Signature: "在音乐里，寻找同路的人。", Follows: 12, Name: "听歌的人", Followers: 24, System: true}
	a.users[neteaseRef(9)] = &userData{user: new(user), playlists: []music.Playlist{fixtureList(music.Playlist{ID: "30", Name: "通勤路上", TrackCount: 40}), fixtureList(music.Playlist{ID: "31", Name: "睡前", TrackCount: 12})}}
	pod := new(fixtureShow(music.Show{ID: "5", Name: "夜航电台", Category: "情感", Description: "每晚陪你说说话。", Publisher: user.Name, PublisherID: user.ID, EpisodeCount: 120, Subscribers: 34000}))
	var programs []music.Track
	for i := range 4 {
		p := music.Track{Name: fmt.Sprintf("第 %d 期：晚安", 120-i), Duration: 1800000, EpisodeID: fixtureID(int64(40 + i)), PublishedAt: day - int64(i)*7*86400000}
		p.ID = fixtureID(int64(50 + i))
		programs = append(programs, p)
	}
	a.podcasts[neteaseRef(5)] = testPodcast(*pod, programs)
	var hot []music.Show
	for i, name := range []string{"深夜书店", "城市漫游", "慢慢说", "周末早餐", "通勤十分钟", "老唱片"} {
		hot = append(hot, fixtureShow(music.Show{ID: fixtureID(int64(60 + i)), Name: name, PlayCount: float64(1e6 * (i + 1)), Publisher: "主播", Note: "陪你度过每个夜晚"}))
	}
	subbed := *pod
	subbed.LastEpisode = programs[0].Name
	a.podcastTab = &podcastTab{subs: []music.Show{subbed}, picks: hot[:3], hot: hot, hotPage: paged{loaded: true}}
	for _, res := range []struct {
		kind music.SearchKind
		res  music.SearchResult
	}{
		{music.SearchTracks, music.SearchResult{Tracks: songs, Total: 38}},
		{music.SearchArtists, music.SearchResult{Artists: append([]music.Artist{a.artists[neteaseRef(7)].page.Artist}, []music.Artist{{ID: "10", Name: "Ave Mujica"}}...), Total: 2}},
		{music.SearchAlbums, music.SearchResult{Albums: albums, Total: 6}},
		{music.SearchUsers, music.SearchResult{Users: []music.User{user, {ID: "10", Name: "夏日来信", System: true}}, Total: 2}},
		{music.SearchShows, music.SearchResult{Shows: []music.Show{*pod}, Total: 1}},
	} {
		a.searches[route{page: pageSearch, query: "MyGO", kind: res.kind}] = &searchData{res: res.res, page: paged{loaded: true}}
	}
	return a
}

// catalogScenes are the pages of catalogApp.
var catalogScenes = []struct {
	name string
	r    route
	tab  int
}{
	{"search-songs", route{page: pageSearch, query: "MyGO", kind: music.SearchTracks}, 0},
	{"search-artists", route{page: pageSearch, query: "MyGO", kind: music.SearchArtists}, 0},
	{"search-albums", route{page: pageSearch, query: "MyGO", kind: music.SearchAlbums}, 0},
	{"search-users", route{page: pageSearch, query: "MyGO", kind: music.SearchUsers}, 0},
	{"search-podcasts", route{page: pageSearch, query: "MyGO", kind: music.SearchShows}, 0},
	{"artist", route{page: pageArtist, ref: neteaseRef(7)}, artistHot},
	{"artist-albums", route{page: pageArtist, ref: neteaseRef(7)}, artistAlbums},
	{"artist-events", route{page: pageArtist, ref: neteaseRef(7)}, artistEvents},
	{"album", route{page: pageAlbum, ref: neteaseRef(8)}, 0},
	{"user", route{page: pageUser, ref: neteaseRef(9)}, 0},
	{"podcast", route{page: pagePodcast, ref: neteaseRef(5)}, 0},
	{"podcasts", route{page: pagePodcasts}, 0},
}

// With NM_FRAMES set, saves the pages of searches, artists, albums, users
// and podcasts in the light and the dark.
func TestCatalogFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, s := range catalogScenes {
		for _, dark := range []bool{false, true} {
			a := catalogApp()
			a.artistTab = s.tab
			a.open(s.r)
			tt := ui.NewTester(a.view, 1200, 800)
			tt.SetDark(dark)
			tt.Advance(time.Second)
			tt.Frame()
			name := s.name
			if dark {
				name += "-dark"
			}
			f, _ := os.Create(filepath.Join(dir, "catalog-"+name+".png"))
			png.Encode(f, tt.Image())
			f.Close()
		}
	}
}

// The pages of searches, artists, albums, users and podcasts ask for no
// frames once shown.
func TestCatalogFrameBudget(t *testing.T) {
	for _, s := range catalogScenes {
		a := catalogApp()
		a.artistTab = s.tab
		a.open(s.r)
		tt := ui.NewTester(a.view, 1200, 800)
		tt.Advance(time.Second)
		tt.Frame()
		tt.Advance(time.Second)
		if tt.FrameRequested() {
			t.Errorf("%s asks for frames while idle", s.name)
		}
	}
}

// A song search puts first the song most of its covers are of, marked
type searchLibrary struct{ music.Library }

func (searchLibrary) Details(_ context.Context, ids []string) ([]music.Track, error) {
	return []music.Track{testmusic.Track(ids[0])}, nil
}

type searchSourceStub struct{ testmusic.Source }

func (s *searchSourceStub) Ext() *music.Ext { return &music.Ext{Library: searchLibrary{}} }
func (s *searchSourceStub) Search(_ context.Context, q string, kind music.SearchKind, limit, offset int) (*music.SearchResult, error) {
	return &music.SearchResult{Tracks: []music.Track{testmusic.Track("42")}, Total: 1}, nil
}

// Searching a second source stamps its own ID on the returned song.
func TestSourceSearch(t *testing.T) {
	src := &searchSourceStub{}
	src.ID = "other"
	sources.Set(src)
	defer sources.Remove(src.ID)
	r := route{page: pageSearch, ref: music.Ref{Source: src.ID}, query: "song", kind: music.SearchTracks}
	res, err := sourceSearch(r, 60, 0)
	if err != nil || len(res.Tracks) != 1 || res.Tracks[0].Ref() != (music.Ref{Source: "other", ID: "42"}) {
		t.Fatalf("%+v %v", res, err)
	}
}

// Search moves an original up or adds it before its covers.
func TestSearchPutsOriginalFirst(t *testing.T) {
	old := sources
	sources = &music.Sources{}
	defer func() { sources = old }()
	sources.Set(&searchSourceStub{})
	cover := func(id, of int64) music.Track {
		ref := neteaseRef(of)
		return music.Track{Source: music.NetEase, ID: fmt.Sprint(id), Name: fmt.Sprint("翻唱 ", id), CoverOf: &ref}
	}
	ids := func(songs []music.Track) (out []int64) {
		for _, tr := range songs {
			out = append(out, trackNum(tr))
		}
		return out
	}

	// Found, moved up; the covers of another song are fewer.
	songs, original := originalFirst([]music.Track{cover(1, 9), cover(2, 8), testmusic.Track("8"), cover(3, 8)})
	if original != neteaseRef(8) || !slices.Equal(ids(songs), []int64{8, 1, 2, 3}) {
		t.Errorf("found original %v, songs %v", original, ids(songs))
	}
	// Not found, added.
	songs, original = originalFirst([]music.Track{cover(1, 186016), testmusic.Track("2"), cover(3, 186016)})
	if original != neteaseRef(186016) || !slices.Equal(ids(songs), []int64{186016, 1, 2, 3}) {
		t.Errorf("added original %v, songs %v", original, ids(songs))
	}
	// No cover says what it is of: as found.
	songs, original = originalFirst([]music.Track{testmusic.Track("1"), testmusic.Track("2")})
	if original != neteaseRef(0) || !slices.Equal(ids(songs), []int64{1, 2}) {
		t.Errorf("no original, yet %v, songs %v", original, ids(songs))
	}

	fakeSearch(t)
	a := newTestApp()
	a.settings = defaultSettings()
	r := route{page: pageSearch, query: "晴天", kind: music.SearchTracks}
	a.searches[r] = &searchData{res: music.SearchResult{Tracks: []music.Track{{Source: music.NetEase, ID: "186016", Name: "晴天"}, cover(1, 186016)}, Total: 2}, page: paged{loaded: true}, original: neteaseRef(186016)}
	a.open(r)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	at, ok := tt.Find("原唱")
	if !ok {
		t.Fatal("the original isn't marked")
	}
	if cv, _ := tt.Find("翻唱 1"); cv.Y < at.Y {
		t.Error("the mark isn't on the first song")
	}
}

// What the listener subscribes to, not loaded with the rest of the tab, is
// asked for again as it opens, and only that.
func TestPodcastSubscriptionsAskedAgain(t *testing.T) {
	subs, made, hot, picks := subscribedPodcasts, createdPodcasts, hotPodcasts, recommendedPodcasts
	defer func() { subscribedPodcasts, createdPodcasts, hotPodcasts, recommendedPodcasts = subs, made, hot, picks }()
	fails, askedMade := 1, 0
	subscribedPodcasts = func() ([]music.Show, error) {
		if fails--; fails >= 0 {
			return nil, errors.New("timeout")
		}
		return []music.Show{{ID: "8", Name: "夜谈"}}, nil
	}
	createdPodcasts = func(int64) ([]music.Show, error) { askedMade++; return nil, music.ErrUnsupported }
	hotPodcasts = func(int, int) ([]music.Show, bool, error) {
		t.Error("the popular ones asked for again")
		return nil, false, nil
	}

	var own ownPodcasts
	own.ask(1)
	tab := &podcastTab{hot: []music.Show{{ID: "9"}}, hotPage: paged{loaded: true}}
	tab.own(own)
	if !tab.missing || len(tab.subs) != 0 {
		t.Fatalf("not known to be missing: %+v", tab)
	}
	own.ask(1)
	tab.own(own)
	if tab.missing || len(tab.subs) != 1 || len(tab.hot) != 1 || askedMade != 1 {
		t.Fatalf("asked again: %+v, made asked for %d times", tab, askedMade)
	}

	asked := make(chan bool, 1)
	subscribedPodcasts = func() ([]music.Show, error) { asked <- true; return nil, nil }
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1"}
	a.podcastTab = &podcastTab{hotPage: paged{loaded: true}, missing: true}
	a.loadPodcastTab()
	wait(t, asked, "the subscriptions")
}
