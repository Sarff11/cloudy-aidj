package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// madePlaylists are n playlists the listener made, the liked songs first.
func madePlaylists(n int) []music.Playlist {
	lists := make([]music.Playlist, n)
	for i := range lists {
		lists[i] = music.Playlist{ID: strconv.Itoa(100 + i), Name: fmt.Sprintf("歌单 %d", i+1), TrackCount: i}
	}
	lists[0].Name, lists[0].Fixed = "我喜欢的音乐", true
	return lists
}

func playlistIDs(lists []music.Playlist) []int64 {
	var out []int64
	for _, pl := range lists {
		out = append(out, neteaseNum(pl.ID))
	}
	return out
}

// mineApp is the listener signed in on their own page, with what NetEase
// would send of it already there.
func mineApp(t *testing.T, made int) *app {
	ars, pods := followedArtists, subscribedPodcasts
	t.Cleanup(func() { followedArtists, subscribedPodcasts = ars, pods })
	followedArtists = func() ([]music.Artist, error) {
		return []music.Artist{{ID: "7", Name: "Gamma"}}, nil
	}
	subscribedPodcasts = func() ([]music.Show, error) {
		return []music.Show{fixtureShow(music.Show{ID: "8", Name: "夜谈", Publisher: "主播"})}, nil
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1", Name: "nya_owo"}
	a.mine = madePlaylists(made)
	a.saved = []music.Playlist{fixtureList(music.Playlist{ID: "900", Name: "别人的歌单", TrackCount: 20})}
	a.saved[0].Owner = "云音乐"
	a.myAlbums = savedAlbums()
	a.users[neteaseRef(1)] = &userData{user: &music.User{ID: "1", Name: "nya_owo"}}
	a.users[neteaseRef(1)].artists, _ = followedArtists()
	a.users[neteaseRef(1)].podcasts, _ = subscribedPodcasts()
	a.users[neteaseRef(1)].artistsShown, a.users[neteaseRef(1)].podcastsShown = true, true
	return a
}

// Playlists are found by their name or their creator, in any case, and
// sorted with the liked songs kept first.
func TestFilterAndSortPlaylists(t *testing.T) {
	lists := []music.Playlist{
		fixtureList(music.Playlist{ID: "1", Name: "我喜欢的音乐", TrackCount: 3, Fixed: true}),
		fixtureList(music.Playlist{ID: "2", Name: "Night Drive", TrackCount: 40}),
		fixtureList(music.Playlist{ID: "3", Name: "afternoon", TrackCount: 9}),
		fixtureList(music.Playlist{ID: "4", Name: "杂", TrackCount: 12}),
	}
	lists[3].Owner = "Nightingale"
	if got := playlistIDs(filterPlaylists(lists, mineQuery("  NIGHT "))); !slices.Equal(got, []int64{2, 4}) {
		t.Errorf("searching night found %v", got)
	}
	if got := playlistIDs(filterPlaylists(lists, "")); len(got) != 4 {
		t.Errorf("no search kept %v", got)
	}
	if got := playlistIDs(sortPlaylists(lists, "name")); !slices.Equal(got, []int64{1, 3, 2, 4}) {
		t.Errorf("by name: %v", got)
	}
	if got := playlistIDs(sortPlaylists(lists, "songs")); !slices.Equal(got, []int64{1, 2, 4, 3}) {
		t.Errorf("by songs: %v", got)
	}
	if got := playlistIDs(sortPlaylists(lists, "")); !slices.Equal(got, []int64{1, 2, 3, 4}) {
		t.Errorf("NetEase's order: %v", got)
	}
}

// Searched, the albums of an artist found come first, then those found by
// their own name, each once.
func TestFilterAlbums(t *testing.T) {
	albums := []music.Album{
		fixtureAlbum(music.Album{ID: "1", Name: "Go Go", Thread: "R_AL_3_" + "1", Artists: []music.Artist{{Name: "Other"}}}),
		fixtureAlbum(music.Album{ID: "2", Name: "Blue", Thread: "R_AL_3_" + "2", Artists: []music.Artist{{Name: "MyGO!!!!!"}}}),
		fixtureAlbum(music.Album{ID: "3", Name: "Go", Thread: "R_AL_3_" + "3", Artists: []music.Artist{{Name: "Guest"}, {Name: "MyGO!!!!!"}}}),
		fixtureAlbum(music.Album{ID: "4", Name: "Red", Thread: "R_AL_3_" + "4", Artists: []music.Artist{{Name: "Ave Mujica"}}}),
	}
	var ids []string
	for _, al := range filterAlbums(albums, mineQuery("go")) {
		ids = append(ids, al.ID)
	}
	if !slices.Equal(ids, []string{"2", "3", "1"}) {
		t.Errorf("searching go found %v", ids)
	}
	if len(filterAlbums(albums, "")) != 4 {
		t.Error("no search left albums out")
	}
}

// Artists are found by a name they go by too, and podcasts by their host.
func TestFilterArtistsAndPodcasts(t *testing.T) {
	artists := []music.Artist{
		{ID: "1", Name: "長崎そよ", Alias: []string{"Soyo"}},
		{ID: "2", Name: "Other"},
	}
	if got := filterArtists(artists, mineQuery("soyo")); len(got) != 1 || got[0].ID != "1" {
		t.Errorf("searching soyo found %+v", got)
	}
	pods := []music.Show{{ID: "1", Name: "夜谈", Publisher: "主播"}, {ID: "2", Name: "早安"}}
	if got := filterPodcasts(pods, mineQuery("主播")); len(got) != 1 || got[0].ID != "1" {
		t.Errorf("searching the host found %+v", got)
	}
}

// The sidebar lists the first few of a group, with a row to the listener's
// page narrowed to that kind; set to, it lists them all.
func TestSidebarListsTheFirstFew(t *testing.T) {
	a := mineApp(t, 12)
	tt := ui.NewTester(a.view, 1280, 860)
	tt.Frame()
	if !tt.HasText(fmt.Sprintf("歌单 %d", sidebarShown)) || tt.HasText(fmt.Sprintf("歌单 %d", sidebarShown+1)) {
		t.Fatalf("the sidebar does not list just the first %d", sidebarShown)
	}
	if err := tt.Click("查看全部 12 个"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	// Sidebar 查看全部 jumps to the listener's page narrowed to that kind.
	if a.route != (route{page: pageUser, ref: neteaseRef(1)}) || !a.mineView.open[mineMade] || a.mineView.only != onlyPlaylists {
		t.Fatalf("查看全部 opened %+v, only %d, opened kinds %v", a.route, a.mineView.only, a.mineView.open)
	}
	if !tt.HasText("歌单 12") || tt.HasText("收藏的专辑") {
		t.Error("the page does not show only the playlists opened")
	}
	if err := tt.Click("全部"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("歌单 12") || !tt.HasText("收起") {
		t.Error("switching back to all does not keep the playlists opened")
	}

	b := mineApp(t, 12)
	b.settings.SidebarAll = true
	bt := ui.NewTester(b.view, 1280, 820)
	bt.Frame()
	if !bt.HasText("歌单 12") {
		t.Error("set to list them all, the sidebar still cuts the list short")
	}
}

// The saved-playlist shortcut scrolls past a long list of created playlists.
func TestSidebarLocatesSavedPlaylists(t *testing.T) {
	a := mineApp(t, 48)
	for i := range sidebarShown + 1 {
		a.saved = append(a.saved, music.Playlist{ID: strconv.Itoa(901 + i), Name: fmt.Sprintf("收藏歌单 %d", i+2)})
	}
	a.route = route{page: pageHome}
	tt := ui.NewTester(a.view, 1280, 1400)
	if err := tt.Click("查看全部 10 个"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if a.route != (route{page: pageUser, ref: neteaseRef(1)}) || a.mineView.only != onlyPlaylists || a.pageScroll.Y() <= 0 {
		t.Fatalf("saved playlists opened at %+v, filter %d, scroll %v", a.route, a.mineView.only, a.pageScroll.Y())
	}
	card, ok := tt.Find("收藏歌单 10") // beyond the eight sidebar entries
	if !ok || card.Y >= 1400 {
		t.Fatalf("the saved group is still below the viewport: %v (found %v)", card, ok)
	}
	if err := tt.Click("查看全部 48 个"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pageScroll.Y() != 0 {
		t.Fatalf("the created playlists did not return to the top: %v", a.pageScroll.Y())
	}
}

// Opening a kind from the sidebar narrows the listener's page to that kind
// (previously it left the filter on all) and clears any search.
func TestOpenMineNarrows(t *testing.T) {
	a := mineApp(t, 12)
	cases := []struct {
		kind string
		want int
	}{
		{mineMade, onlyPlaylists},
		{mineSaved, onlyPlaylists},
		{mineAlbums, onlyAlbums},
		{mineArtists, onlyArtists},
		{minePodcasts, onlyAll},
	}
	for _, tc := range cases {
		a.mineView.query = "stale"
		a.openMine(tc.kind)
		if a.route != (route{page: pageUser, ref: neteaseRef(1)}) {
			t.Fatalf("openMine(%q) opened %+v", tc.kind, a.route)
		}
		if a.mineView.only != tc.want || !a.mineView.open[tc.kind] || a.mineView.query != "" {
			t.Errorf("openMine(%q): only=%d (want %d), open=%v, query=%q",
				tc.kind, a.mineView.only, tc.want, a.mineView.open[tc.kind], a.mineView.query)
		}
	}
}

// On the listener's page, each kind shows a row until it is opened, and
// closes again.
func TestMinePageFolds(t *testing.T) {
	a := mineApp(t, 14)
	a.route = route{page: pageUser, ref: neteaseRef(1)}
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	// The sidebar lists the first 8; the page's first row is fewer.
	if !tt.HasText("展开全部 14") || tt.HasText("歌单 14") {
		t.Fatalf("closed, the page shows %v", tt.Texts())
	}
	if err := tt.Click("展开全部 14"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !a.mineView.open[mineMade] || !tt.HasText("歌单 14") {
		t.Fatal("opened, the page does not show the rest")
	}
	if err := tt.Click("收起"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if a.mineView.open[mineMade] || tt.HasText("歌单 14") {
		t.Error("closed again, the page still shows the rest")
	}
	if !tt.HasText("收藏的专辑") || !tt.HasText("关注的歌手") || !tt.HasText("订阅的播客") {
		t.Errorf("the page leaves out a kind: %v", tt.Texts())
	}
}

// A search on the page finds in every kind at once, leaving out those it
// finds nothing in, and opens what it finds.
func TestMinePageSearches(t *testing.T) {
	a := mineApp(t, 14)
	a.route = route{page: pageUser, ref: neteaseRef(1)}
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	a.mineView.query = "gam"
	a.redraw()
	tt.Frame()
	if tt.HasText("创建的歌单") || tt.HasText("订阅的播客") || !tt.HasText("收藏的专辑") || !tt.HasText("关注的歌手") {
		t.Errorf("searching gam shows %v", tt.Texts())
	}
	a.mineView.query = "歌单 1"
	a.redraw()
	tt.Frame()
	// 歌单 1 is the liked songs: 歌单 10 to 14 are found, past the first row.
	if !tt.HasText("歌单 14") || tt.HasText("展开全部 5") {
		t.Errorf("searching 歌单 1 shows %v", tt.Texts())
	}
	a.mineView.query = "nothing"
	a.redraw()
	tt.Frame()
	if !tt.HasText("没有找到包含「nothing」的歌单、专辑、歌手或播客") {
		t.Errorf("searching what is not there shows %v", tt.Texts())
	}
}

// manyAlbums are n saved albums, some with names of two lines, so that their
// lines on the page are not all as tall.
func manyAlbums(n int) []music.Album {
	albums := make([]music.Album, n)
	for i := range albums {
		name := fmt.Sprintf("专辑 %d", i)
		if i%37 < 3 {
			name += " 一张名字很长很长要占两行才放得下的专辑"
		}
		albums[i] = music.Album{ID: strconv.Itoa(5000 + i), Name: name, ImageURL: fmt.Sprintf("http://p1.test/%d.jpg", i), Artists: []music.Artist{{ID: "3", Name: "Gamma"}}}
	}
	return albums
}

// Of hundreds of albums, the page makes those near what shows alone, and asks
// for their covers alone. It made them all, and the window hung as the covers
// came (#816).
func TestMinePageMakesWhatIsNear(t *testing.T) {
	a := mineApp(t, 14)
	a.myAlbums = manyAlbums(900)
	a.route = route{page: pageUser, ref: neteaseRef(1)}
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	if err := tt.Click("专辑"); err != nil {
		t.Fatal(err)
	}
	settle := func() {
		for range 4 {
			tt.Advance(400 * time.Millisecond)
			tt.Frame()
		}
	}
	settle()
	made := func() (n int) {
		for i := range a.myAlbums {
			if tt.HasText(a.myAlbums[i].Name) {
				n++
			}
		}
		return n
	}
	if n := made(); n < 20 || n > 80 || len(a.art.busy)+len(a.art.art) > 120 {
		t.Fatalf("the page made %d of 900 albums and asked for %d covers", n, len(a.art.busy)+len(a.art.art))
	}
	a.pageScroll.ScrollTo(0, a.pageScroll.MaxY())
	settle()
	a.pageScroll.ScrollTo(0, a.pageScroll.MaxY())
	settle()
	last := a.myAlbums[899].Name
	if r, ok := tt.Find(last); !ok || r.Y > 820 || tt.HasText(a.myAlbums[100].Name) {
		t.Fatalf("at its end, the page shows the last album at %v (%v), of %d made", r, ok, made())
	}
}

// Gone back to from an album, the albums are where they were, though their
// lines are not all as tall and most are not made.
func TestMinePageComesBackWhereItWas(t *testing.T) {
	a := mineApp(t, 14)
	a.myAlbums = manyAlbums(900)
	a.mineView.only = onlyAlbums
	a.route = route{page: pageUser, ref: neteaseRef(1)}
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	// An album in the middle of the window, more of it than a line is tall.
	shown := func() (string, ui.Rect) {
		for _, al := range a.myAlbums {
			if r, ok := tt.Find(al.Name); ok && r.Y > 100 && r.Y < 600 {
				return al.Name, r
			}
		}
		t.Fatalf("no album shows, scrolled to %v", a.pageScroll.Y())
		return "", ui.Rect{}
	}
	for a.pageScroll.Y() < 9000 {
		a.pageScroll.ScrollTo(0, a.pageScroll.Y()+310)
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
		shown()
	}
	tt.Advance(time.Second)
	tt.Frame()
	name, was := shown()
	a.open(route{page: pageHome})
	tt.Advance(time.Second)
	tt.Frame()
	a.back()
	tt.Frame()
	if r, ok := tt.Find(name); !ok || r != was {
		t.Errorf("back in the first frame, %s is at %v (%v), was at %v", name, r, ok, was)
	}
	for range 3 {
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
	}
	if r, ok := tt.Find(name); !ok || r != was {
		t.Errorf("back, %s is at %v (%v), was at %v", name, r, ok, was)
	}
}

// With NM_FRAMES set, saves the listener's page, closed, opened and
// searched, in the light and the dark, for looking at it.
func TestMinePageFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	save := func(name string, tt *ui.Tester) {
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	for _, dark := range []bool{false, true} {
		appearance := "light"
		if dark {
			appearance = "dark"
		}
		a := mineApp(t, 14)
		a.route = route{page: pageUser, ref: neteaseRef(1)}
		tt := ui.NewTester(a.view, 1280, 820)
		tt.SetDark(dark)
		save("mine-"+appearance, tt)
		a.mineView.open = map[string]bool{mineMade: true}
		a.redraw()
		save("mine-open-"+appearance, tt)
		a.mineView.query = "a"
		a.redraw()
		save("mine-search-"+appearance, tt)
		a.mineView.only, a.mineView.query = onlyAlbums, "gam"
		a.redraw()
		save("mine-only-albums-"+appearance, tt)
	}
}

// Narrowed to a kind, the page shows only it, all of it; narrowed to the
// albums, an artist's name finds theirs.
func TestMinePageNarrows(t *testing.T) {
	a := mineApp(t, 14)
	a.route = route{page: pageUser, ref: neteaseRef(1)}
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	if err := tt.Click("歌单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.mineView.only != onlyPlaylists || !tt.HasText("歌单 14") || tt.HasText("展开全部 14") || tt.HasText("收藏的专辑") {
		t.Fatalf("narrowed to playlists, the page shows %v", tt.Texts())
	}
	a.mineView.only, a.mineView.query = onlyAlbums, "gam"
	a.redraw()
	tt.Frame()
	if !tt.HasText("收藏的专辑") || tt.HasText("关注的歌手") || len(filterAlbums(a.sortedAlbums(), mineQuery(a.mineView.query))) != 1 {
		t.Errorf("narrowed to albums, gam shows %v", tt.Texts())
	}
	a.mineView.only, a.mineView.query = onlyArtists, "zebra"
	a.redraw()
	tt.Frame()
	if !tt.HasText("没有找到包含「zebra」的歌手") {
		t.Errorf("narrowed to artists, zebra shows %v", tt.Texts())
	}
}

// Playlists that did not load are not said to be none, and are asked for
// again as the user's page next opens.
func TestUserListsAskedAgain(t *testing.T) {
	lists, detail := userPlaylists, userDetail
	defer func() { userPlaylists, userDetail = lists, detail }()
	asked := make(chan string, 2)
	userPlaylists = func(music.Ref) ([]music.Playlist, []music.Playlist, error) { asked <- "lists"; return nil, nil, nil }
	userDetail = func(music.Ref) (*music.User, error) { asked <- "user"; return nil, nil }
	a := newTestApp()
	a.settings = defaultSettings()
	ref := neteaseRef(5)
	a.users[ref] = &userData{user: &music.User{ID: "5", Name: "别人"}, noLists: true}
	a.route = route{page: pageUser, ref: ref}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if tt.HasText("暂无公开歌单") {
		t.Error("said to have no playlists")
	}
	a.users[ref].loading = 0
	a.loadUser(ref)
	if got := wait(t, asked, "the playlists"); got != "lists" {
		t.Fatalf("asked for %s", got)
	}
}
