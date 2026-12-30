package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The taskbar lyrics show the song, over the pointer its buttons, and
// follow the songs changing.
func TestTaskbarLyricsView(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{
		fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000}), fixtureTrack(8, music.Track{Name: "别回头", Duration: 200000}),
	})
	tt := ui.NewTester(a.tbView, tbMaxW, 48)
	defer tt.Close()
	tt.Advance(time.Second)
	if !tt.HasText("宝船") {
		t.Fatalf("does not show the song: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "下一首"); ok {
		t.Error("the buttons show with the pointer elsewhere")
	}
	if err := tt.Hover("打开 Cloudy"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("下一首"); err != nil {
		t.Fatal(err)
	}
	a.tb.live.changed()
	a.redraw()
	tt.Advance(time.Second)
	if !tt.HasText("别回头") || tt.HasText("宝船") {
		t.Errorf("after the next song it shows %q", tt.Texts())
	}
	// A right click opens the app's menu, on a button too.
	opened := 0
	tbRightClick = func(*app) { opened++ }
	t.Cleanup(func() { tbRightClick = (*app).tbMenu })
	for i, on := range []string{"别回头", "下一首"} {
		at, ok := tt.Find(on)
		if !ok {
			t.Fatalf("no %s", on)
		}
		tt.RightClickAt(at.Center())
		if opened != i+1 {
			t.Errorf("a right click on %s did not open the menu", on)
		}
	}
}

// They stay in the taskbar while nothing plays: with the song as it is paused,
// with Cloudy's name as there is none, and their buttons do no harm.
func TestTaskbarLyricsNothingPlays(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.tbView, tbMaxW, 48)
	defer tt.Close()
	tt.Advance(time.Second)
	if name := mygo.App.Name(); !tt.HasText(name) {
		t.Errorf("with no song it shows %q, want %q", tt.Texts(), name)
	}
	if err := tt.Hover("打开 Cloudy"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	for _, on := range []string{"上一首", "下一首"} {
		if err := tt.Click(on); err != nil {
			t.Error(err)
		}
	}
	a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000})})
	a.tb.live.changed()
	a.redraw()
	tt.Advance(time.Second)
	if a.pl.Playing() || !tt.HasText("宝船") {
		t.Errorf("paused it shows %q", tt.Texts())
	}
}

// Dragged by the cover, the taskbar lyrics stay where they are let go, and the
// drag clicks nothing; a press that hardly moves opens Cloudy as before.
func TestTaskbarLyricsDrag(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings() // the lyrics off: no window is made
	a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000})})
	a.tb.layout = tbLayout{ok: true, dpi: 96, bar: tbRect{0, 1032, 1920, 1080}, gaps: []tbRect{{8, 1032, 700, 1080}, {1200, 1032, 1600, 1080}}}
	a.tb.layout.left, a.tb.layout.right = a.tb.layout.gaps[0], a.tb.layout.gaps[1]
	opened, pointer, real := 0, int32(20), tbPointer
	tbOpen, tbPointer = func(*app) { opened++ }, func() int32 { return pointer }
	t.Cleanup(func() { tbOpen, tbPointer = (*app).showMain, real })
	tt := ui.NewTester(a.tbView, 1920, 48) // the window is over all of the taskbar
	defer tt.Close()
	tt.Advance(time.Second)
	cover := func() ui.Point {
		n, ok := tt.AccessByRole(ui.RoleButton, "打开 Cloudy")
		if !ok {
			t.Fatal("no cover")
		}
		return n.Bounds.Center()
	}
	press := func() ui.Point {
		at := cover()
		pointer = int32(at.X)
		tt.Press(at, 0)
		return at
	}
	move := func(at ui.Point, by int32) ui.Point {
		pointer += by
		at.X += float32(by)
		tt.MoveTo(at)
		return at
	}
	drag := func(by int32) {
		tt.Release(move(press(), by))
		tt.Advance(time.Second)
	}
	drag(3)
	if opened != 1 || a.settings.TaskbarLyricsSide != "" {
		t.Errorf("a press moving 3 opened %d times, side %q", opened, a.settings.TaskbarLyricsSide)
	}
	was := cover().X
	drag(200)
	if opened != 1 {
		t.Error("letting go of a drag clicked the cover")
	}
	if room, left := a.tbRoom(); a.settings.TaskbarLyricsSide != "custom" || !left || room.L != 208 || cover().X != was+200 {
		t.Errorf("dragged 200 right of 8: side %q, room %v (left %v), the cover from %v to %v", a.settings.TaskbarLyricsSide, room, left, was, cover().X)
	}
	// Along the gap and against its end, the cover goes one way and in small
	// steps, also as it sticks to the end and comes off it.
	at := press()
	for i := 0; i < 100; i++ {
		was := cover().X
		at = move(at, 6)
		tt.Advance(16 * time.Millisecond)
		if by := cover().X - was; by < 0 || by > 18 {
			t.Fatalf("with the pointer at %d, 6 further, the cover went %v", pointer, by)
		}
		if at.X > 700 {
			break
		}
	}
	tt.Release(at)
	drag(-300)
	// Another button pressed meanwhile lets nothing go, and a taskbar with
	// no room left puts them back where they were.
	spot := a.settings.TaskbarLyricsSpot
	at = move(press(), 90)
	a.tbDragged(ui.PointerEvent{Kind: ui.PointerPress, Button: 2}, tbDragView{})
	if !a.tb.drag.on {
		t.Error("a right press ended the drag")
	}
	a.settings.TaskbarLyrics = true
	a.tb.layout.gaps, a.tb.layout.left, a.tb.layout.right = nil, tbRect{}, tbRect{}
	a.placeTaskbarLyrics()
	a.settings.TaskbarLyrics = false
	tt.Release(move(at, 100))
	if got := a.settings.TaskbarLyricsSpot; a.tb.drag.on || got != spot {
		t.Errorf("their room gone while dragged: drag %v, spot from %+v to %+v", a.tb.drag.on, spot, got)
	}
}
