package app

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// namingTest is the app with the sidebar asking for a new playlist's name.
func namingTest(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("新建歌单"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if !a.naming.inSide || !tt.Focused("歌单名称") {
		t.Fatalf("the sidebar does not ask for a name: %+v", a.naming)
	}
	return a, tt
}

// A press elsewhere puts the row away with nothing written, and leaves what
// is written; Escape puts it away either way. The plus, pressed again, goes
// on with it.
func TestNamingInTheSidebarGoes(t *testing.T) {
	a, tt := namingTest(t)
	click := func(what string) {
		t.Helper()
		if err := tt.Click(what); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	n := a.naming.n
	click("新建歌单")
	if !a.naming.inSide || a.naming.n != n || !tt.Focused("歌单名称") {
		t.Error("the plus pressed again does not go on with the row")
	}
	click("睡前")
	if a.naming.inSide {
		t.Error("empty, the row stays as a playlist is opened")
	}
	click("新建歌单")
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	tt.Type("周末")
	click("通勤")
	click("新建歌单")
	if !a.naming.inSide || a.naming.name != "周末" {
		t.Errorf("a name written is lost: %+v", a.naming)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.naming.inSide {
		t.Error("Escape does not put the row away")
	}
}

// The lists coming anew as a name is typed, as they do on their own, leave
// the field its caret.
func TestNamingOutlivesTheLists(t *testing.T) {
	a, tt := namingTest(t)
	tt.Type("周")
	a.mine = append([]music.Playlist{}, a.mine...)
	a.redraw()
	tt.Frame()
	tt.Type("末")
	if a.naming.name != "周末" {
		t.Errorf("typed 周末 as the lists came, the name is %q", a.naming.name)
	}
}

// A playlist the source refuses to make keeps its name in the row, to be
// tried again; made, it opens and the row is gone.
func TestNamingAgainAfterFailure(t *testing.T) {
	a, tt := namingTest(t)
	tt.Type("周末")
	a.playlistCreated(a.accountGen, a.naming.n, nil, errors.New("no network"), nil, nil)
	a.redraw()
	tt.Frame()
	if !a.naming.inSide || a.naming.name != "周末" || a.naming.err() == "" {
		t.Fatalf("after a failure, %+v", a.naming)
	}
	tt.Type("好")
	if a.naming.err() != "" {
		t.Error("the failure of 周末 shows for another name")
	}
	a.naming.from = a.route
	a.playlistCreated(a.accountGen, a.naming.n, new(fixtureList(music.Playlist{ID: "12", Name: "周末"})), nil, nil, nil)
	a.redraw()
	tt.Frame()
	if _, ok := tt.Find("歌单名称"); ok || a.route.ref != neteaseRef(12) {
		t.Errorf("made, the row shows: %v, and the page is %+v", ok, a.route)
	}
}

// The window closed while the source makes the playlist, it is made all the
// same, and the page the listener is on stays, as does what they name since.
func TestPlaylistMadeInTheBackground(t *testing.T) {
	a := editTestApp()
	a.newPlaylist(nil)
	n, at := a.naming.n, a.route
	a.naming.busy = true
	a.naming.shut()
	a.startRename(a.editable(neteaseRef(11)), false)
	a.playlistCreated(a.accountGen, n, new(fixtureList(music.Playlist{ID: "12", Name: "周末"})), nil, nil, nil)
	if a.editable(neteaseRef(12)) == nil || a.route != at || !a.naming.open || a.naming.name != "睡前" {
		t.Errorf("the page is %+v, naming %+v", a.route, a.naming)
	}
}

// The row open leaves the focus to what is pressed after it.
func TestNamingLetsGoOfTheFocus(t *testing.T) {
	a, tt := namingTest(t)
	tt.Type("周末")
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if tt.Type("晴天"); a.naming.name != "周末" || !a.naming.inSide {
		t.Errorf("typed in the search, the name is %q", a.naming.name)
	}
}

// Gone to another page while the source makes the playlist, the listener
// stays there.
func TestPlaylistMadeStaysAway(t *testing.T) {
	a, tt := namingTest(t)
	tt.Type("周末")
	a.naming.busy, a.naming.from = true, a.route
	a.open(route{page: pageCharts})
	a.playlistCreated(a.accountGen, a.naming.n, new(fixtureList(music.Playlist{ID: "12", Name: "周末"})), nil, nil, nil)
	if a.route.page != pageCharts || a.editable(neteaseRef(12)) == nil || a.naming.inSide {
		t.Errorf("the page is %+v, naming %+v", a.route, a.naming)
	}
}

// The playlist made is where the row that asked was, in each order of the
// sidebar.
func TestPlaylistMadeIsFirst(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	for _, recent := range []bool{false, true} {
		a := editTestApp()
		a.settings.SidebarRecent = recent
		a.settings.SidebarPlaylistOrder = map[int64][]int64{a.uid(): {11, 10}}
		a.playlistCreated(a.accountGen, 0, new(fixtureList(music.Playlist{ID: "12", Name: "周末"})), nil, nil, nil)
		if l := a.orderedMine(a.mine); len(l) != 4 || l[1].ID != "12" {
			t.Errorf("by last played %v: %+v", recent, l)
		}
	}
}

// A row renamed keeps what is written as the lists come, and folded away
// with them it asks no more.
func TestRenamingOutlivesTheLists(t *testing.T) {
	a := editTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	a.startRename(a.editable(neteaseRef(11)), true)
	a.redraw()
	tt.Frame()
	tt.Type("深夜")
	a.mine = append([]music.Playlist{}, a.mine...)
	a.redraw()
	tt.Frame()
	if tt.Type("电台"); a.naming.name != "深夜电台" {
		t.Errorf("typed 深夜电台 as the lists came, the name is %q", a.naming.name)
	}
	a.mineCollapsed = true
	a.redraw()
	tt.Advance(time.Second)
	tt.Frame()
	if a.naming.inSide {
		t.Error("folded away, the row still asks")
	}
}
