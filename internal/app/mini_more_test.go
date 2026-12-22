package app

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	nui "github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// Locked, the mini window has no edges to resize it by, and its lock says
// so; a click on the lock lets it go (#196).
func TestMiniLock(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000})})
	tt := nui.NewTester(a.miniView, miniW, miniH)
	defer tt.Close()
	tt.Frame()
	if _, ok := tt.Find("调整迷你窗口大小"); !ok {
		t.Fatal("unlocked, no edge resizes it")
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		a.mini.changed()
		tt.Advance(time.Second)
	}
	click("锁定位置和大小")
	if !a.settings.MiniLocked {
		t.Fatal("the lock did not lock it")
	}
	if _, ok := tt.Find("调整迷你窗口大小"); ok {
		t.Error("locked, an edge still resizes it")
	}
	click("解除锁定")
	if a.settings.MiniLocked {
		t.Error("the lock did not let it go")
	}
}

// A press anywhere on the mini window but its buttons moves it, and a
// right click there still opens its panel; locked, it does not move.
// RightClicked on its handle made the handle a button: no press moved it.
func TestMiniDrags(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000})})
	opened := 0
	miniRightClick = func(*app) { opened++ }
	restore := restoreFromMini
	restoreFromMini = func(*app) {}
	t.Cleanup(func() { miniRightClick, restoreFromMini = (*app).toggleMiniMore, restore })
	for _, l := range []struct {
		name string
		w, h int
	}{{"strip", 360, 64}, {"standard", miniW, miniH}, {"card", 300, 200}, {"square", 320, 320}} {
		t.Run(l.name, func(t *testing.T) {
			a.settings.MiniLocked = false
			tt := nui.NewTester(a.miniView, float32(l.w), float32(l.h))
			defer tt.Close()
			tt.Advance(100 * time.Millisecond)
			at, ok := miniDragSpot(tt, l.w, l.h)
			if !ok {
				t.Fatal("no press anywhere on it moves it")
			}
			tt.Press(at, 0)
			tt.Release(at)
			if tt.WindowDrags() != 1 {
				t.Error("a press there does not move it")
			}
			before := opened
			tt.RightClickAt(at)
			if opened != before+1 {
				t.Error("a right click did not open the panel")
			}
			a.settings.MiniLocked = true
			a.mini.changed()
			tt.Advance(100 * time.Millisecond)
			if tt.DragRegionAt(at) {
				t.Error("locked, a press still moved it")
			}
		})
	}
}

// miniDragSpot is a place on the mini window where a press moves it.
func miniDragSpot(tt *nui.Tester, w, h int) (nui.Point, bool) {
	for y := float32(4); y < float32(h); y += 8 {
		for x := float32(4); x < float32(w); x += 8 {
			if p := (nui.Point{X: x, Y: y}); tt.DragRegionAt(p) {
				return p, true
			}
		}
	}
	return nui.Point{}, false
}

// The record turns unless kept still, or motion is less (#204).
func TestMiniSpins(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.motion = motionFull
	if !a.miniSpins() {
		t.Error("by default it does not turn")
	}
	a.settings.MiniStill = true
	if a.miniSpins() {
		t.Error("kept still, it turns")
	}
	a.settings.MiniStill = false
	a.motion = motionLite
	if a.miniSpins() {
		t.Error("with less motion, it turns")
	}
}

// The panel goes under the mini window, lined up with its right edge; at
// the foot of the screen, over it; and on the screen always.
func TestMiniMoreSpot(t *testing.T) {
	wa := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040}
	w, h := miniMoreW+2*deskMoreEdge, miniMoreH+2*deskMoreEdge
	mini := mygo.Rectangle{X: 1200, Y: 100, Width: miniW, Height: miniH}
	x, y := miniMoreSpot(mini, wa, w, h)
	if y < mini.Y+mini.Height-deskMoreEdge || x+w-deskMoreEdge != mini.X+mini.Width {
		t.Errorf("under a window high on the screen: at %d,%d", x, y)
	}
	mini.Y = 900
	x, y = miniMoreSpot(mini, wa, w, h)
	if y+h-deskMoreEdge > mini.Y {
		t.Errorf("at the foot of the screen, not over it: at %d,%d", x, y)
	}
	mini = mygo.Rectangle{X: 1900, Y: 1000, Width: miniW, Height: miniH}
	x, y = miniMoreSpot(mini, wa, w, h)
	if x < wa.X || y < wa.Y || x+w > wa.X+wa.Width || y+h > wa.Y+wa.Height {
		t.Errorf("off the screen: at %d,%d", x, y)
	}
}

// The panel turns 固定在桌面 and the record's turning on and off, and lists
// the queue: a click on a song plays it (#205), and what changes outside
// the panel shows there at the next redraw.
func TestMiniMorePanel(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000}), fixtureTrack(8, music.Track{Name: "别回头", Duration: 190000})})
	tt := nui.NewTester(a.miniMoreView, miniMoreW+2*deskMoreEdge, miniMoreH+2*deskMoreEdge)
	defer tt.Close()
	tt.Advance(time.Second)
	if err := tt.Click("固定在桌面"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.MiniDesk || !tt.Checked("固定在桌面") {
		t.Error("固定在桌面 did not keep it on the desktop")
	}
	if err := tt.Click("唱片转动"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.MiniStill || tt.Checked("唱片转动") {
		t.Error("唱片转动 off did not keep it still")
	}
	if !tt.HasText("待播清单 · 2 首") {
		t.Error("no queue")
	}
	if err := tt.Click("别回头"); err != nil {
		t.Fatal(err)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "8" {
		t.Errorf("a click on the next song plays %v", cur)
	}
	a.pl.Clear()
	a.more.miniMore.live.changed()
	tt.Frame()
	if !tt.HasText("待播清单是空的") {
		t.Error("the queue emptied still shows songs")
	}
	for name, got := range map[string][]string{"read once": tt.Untracked(), "never run again": tt.StaticEffects(), "memos gone": tt.DisposedMemos()} {
		if len(got) > 0 {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// With NM_FRAMES set, saves the mini window in its layouts, unlocked and
// locked, and its panel.
func TestMiniMoreFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	type tester interface {
		Advance(time.Duration)
		Frame()
		Image() *image.RGBA
	}
	save := func(name string, tt tester) {
		for range 20 {
			tt.Advance(50 * time.Millisecond)
			tt.Frame()
		}
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	a := newTestApp()
	a.settings = defaultSettings()
	var queue []music.Track
	for i, name := range []string{"不得不爱", "烟花落", "懒羊羊当大厨", "SPRING BREAK IN MEXICO", "2 days into college", "かたわれ時", "Old Town Road", "宝船"} {
		queue = append(queue, fixtureTrack(int64(10+i), music.Track{Name: name, Artists: []music.Artist{{Name: "歌手"}}, Duration: 200000}))
	}
	a.pl.Cue(queue)
	for _, l := range []struct {
		name string
		w, h int
	}{{"strip", 420, 80}, {"standard", miniW, miniH}, {"card", 480, 220}, {"square", 300, 300}} {
		for _, locked := range []bool{false, true} {
			a.settings.MiniLocked = locked
			tt := nui.NewTester(a.miniView, float32(l.w), float32(l.h))
			tt.MoveTo(nui.Point{X: float32(l.w) - 20, Y: 20})
			tt.Advance(time.Second)
			name := "mini-" + l.name
			if locked {
				name += "-locked"
			}
			save(name, tt)
		}
	}
	tt := nui.NewTester(a.miniMoreView, miniMoreW+2*deskMoreEdge, miniMoreH+2*deskMoreEdge)
	save("mini-panel", tt)
}
