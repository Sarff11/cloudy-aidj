package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

func TestSplit(t *testing.T) {
	size := float32(120)
	tt := coreNewTester(func(c *context) {
		coreSplit(c, &size, func() { coreText(c, "left") }, func() { coreText(c, "right") }).Fill()
	}, 400, 200)
	if r, _ := tt.Find("right"); r.X < 120+1-0.5 || r.X > 120+1+0.5 {
		t.Fatalf("the second pane starts at %v", r.X)
	}
	// The divider moves with the pointer, within the window.
	x, y := float32(123), float32(100)
	tt.Press(x, y)
	tt.Move(x+50, y)
	tt.Release(x+50, y)
	if size != 170 {
		t.Errorf("dragged 50 DIPs right, the first pane is %v wide", size)
	}
	tt.Press(x+50, y)
	tt.Move(0, y)
	tt.Release(0, y)
	if size != 40 {
		t.Errorf("dragged to the edge, the first pane is %v wide", size)
	}
	// The arrows move it once it has the focus.
	tt.ClickAt(43, y)
	tt.Key(0, KeyRight)
	if size != 50 {
		t.Errorf("Right on the divider: %v", size)
	}
	if r, _ := tt.Find("right"); r.X != 51 {
		t.Errorf("the second pane follows to %v", r.X)
	}
	// The handle reaches over the first pane as over the second.
	tt.Press(48, y)
	tt.Move(68, y)
	tt.Release(68, y)
	if size != 70 {
		t.Errorf("dragged 20 DIPs right from over the first pane, it is %v wide", size)
	}
}

func TestSplitVertical(t *testing.T) {
	size := float32(60)
	tt := coreNewTester(func(c *context) {
		coreSplitVertical(c, &size, func() { coreText(c, "top") }, func() { coreText(c, "bottom") }).Fill()
	}, 300, 200)
	// The second pane starts below the divider and fits in the window.
	if r, _ := tt.Find("bottom"); r.Y < 60+1-0.5 || r.Y > 60+1+0.5 {
		t.Fatalf("the second pane starts at %v", r.Y)
	}
	n := 0
	for e := tt.rt.c.root.first; e != nil; e = e.next {
		n++
	}
	if n != 1 {
		t.Errorf("the split built %d elements in the root", n)
	}
	tt.Press(100, 61)
	tt.Move(100, 101)
	tt.Release(100, 101)
	if size != 100 {
		t.Errorf("dragged 40 DIPs down, the first pane is %v high", size)
	}
}

// TestSplitShrinks keeps both panes in a window made smaller than the
// first pane: the first gives way, and takes its size back when there is
// room again; the divider moves from where it shows.
func TestSplitShrinks(t *testing.T) {
	size := float32(450)
	tt := coreNewTester(func(c *context) {
		coreSplitVertical(c, &size, func() { coreText(c, "top") }, func() { coreText(c, "bottom") }).Fill()
	}, 300, 600)
	tt.SetSize(300, 300)
	if r := at(t, tt, "bottom"); r.Y != 300-40 {
		t.Fatalf("in a window 300 high, the second pane starts at %v, want %v", r.Y, 300-40)
	}
	if size != 450 {
		t.Errorf("shrinking the window changed the size to %v", size)
	}
	// Assistive technology hears the size that shows.
	tt.rt.accessibilityOn()
	tt.Frame()
	dividers := 0
	for _, n := range tt.h.access.Nodes {
		if n.Role == platform.RoleSplitter {
			dividers++
			if n.Now != 259 || n.Max != 259 {
				t.Errorf("the divider says %v of at most %v, want 259 of 259", n.Now, n.Max)
			}
		}
	}
	if dividers != 1 {
		t.Errorf("assistive technology sees %d dividers", dividers)
	}
	tt.SetSize(300, 600)
	if r := at(t, tt, "bottom"); r.Y != 451 {
		t.Errorf("made high again, the second pane starts at %v, want 451", r.Y)
	}
	tt.SetSize(300, 300)
	// The divider shows at 259.
	drag(tt, 100, 259, 100, 219)
	if size != 219 {
		t.Errorf("dragged 40 DIPs up from where it shows, the first pane is %v high, want 219", size)
	}
	size = 450
	tt.Frame()
	tt.Key(0, KeyUp)
	if size != 249 {
		t.Errorf("Up from where it shows: %v, want 249", size)
	}
}

// TestSplitShrinksSideways is TestSplitShrinks for a split side by side,
// left to right and right to left.
func TestSplitShrinksSideways(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		size := float32(350)
		view := func(c *context) {
			coreSplit(c, &size, func() { coreText(c, "first") }, func() { coreText(c, "second") }).Fill()
		}
		tt := coreNewTester(view, 400, 200)
		if rtl {
			tt = rtlTester(view, 400, 200)
		}
		tt.SetSize(200, 200)
		r := at(t, tt, "second")
		if want := float32(200 - 40); !rtl && r.X != want || rtl && r.X >= 40 {
			t.Errorf("rtl %v: in a window 200 wide, the second pane's text is at %v", rtl, r.X)
		}
		// The divider shows 159 from the start.
		x := float32(159)
		if rtl {
			x = 200 - 160
		}
		// Toward the second pane, which narrows the first.
		to := x - 20
		if rtl {
			to = x + 20
		}
		drag(tt, x, 100, to, 100)
		if size != 139 {
			t.Errorf("rtl %v: dragged 20 DIPs from where the divider shows, the first pane is %v, want 139", rtl, size)
		}
	}
}

func TestToast(t *testing.T) {
	tt := coreNewTester(func(c *context) {
		if coreButton(c, "Save").Clicked() {
			c.Toast("Saved")
		}
	}, 400, 300)
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Saved") {
		t.Fatalf("no toast after the click: %q", tt.Texts())
	}
	tt.Click("Save")
	if len(tt.rt.toasts) != 1 {
		t.Errorf("the same message shows %d times", len(tt.rt.toasts))
	}
	tt.Advance(toastTime)
	if tt.HasText("Saved") {
		t.Error("the toast stays once its time is over")
	}
}

func TestProgressReverse(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		img := coreRender(func(c *context) {
			coreColumn(c).Padding(10).Children(func() {
				bar := coreProgress(c, 0.25).Height(10)
				if reverse {
					bar.Reverse()
				}
			})
		}, 220, 30, 1)
		accent := LightTheme().Accent
		filled := func(x int) bool {
			c := img.RGBAAt(x, 15)
			return c.R == accent.R && c.G == accent.G && c.B == accent.B
		}
		// The fill takes a quarter of the 200 DIPs of the bar, from the
		// left, or from the right when reversed.
		if filled(20) == reverse || filled(200) != reverse || filled(110) {
			t.Errorf("reverse %v: filled at 20 %v, at 110 %v, at 200 %v", reverse, filled(20), filled(110), filled(200))
		}
	}
}

func TestTooltipHidesOnPress(t *testing.T) {
	tt := coreNewTester(func(c *context) {
		coreRow(c).Gap(40).Padding(40).Children(func() {
			coreButton(c, "Save").Tooltip("Save the file")
			coreMenuButton(c, "More", func(m *Menu) { m.Item("Duplicate") }).Tooltip("More actions")
		})
	}, 400, 200)
	rest := func(x, y float32) {
		tt.Move(x, y)
		tt.rt.tips.hoverSince = tt.now.Add(-time.Second)
		tt.Frame()
	}
	r, _ := tt.Find("Save")
	x, y := center(r)
	rest(x, y)
	if !tt.HasText("Save the file") {
		t.Fatal("no tooltip over the button")
	}
	// A click hides it, and it stays hidden while the pointer rests on
	// the button.
	tt.ClickAt(x, y)
	rest(x+2, y)
	if tt.HasText("Save the file") {
		t.Error("the tooltip shows again after a click")
	}
	// It shows again as the pointer comes back.
	rest(5, 5)
	rest(x, y)
	if !tt.HasText("Save the file") {
		t.Error("no tooltip as the pointer comes back")
	}
	// A click by the keys closes it too.
	tt.Key(0, KeyEnter)
	if tt.HasText("Save the file") {
		t.Error("the tooltip shows after Enter clicked the button")
	}
	// A press before it shows keeps it from showing.
	rest(5, 5)
	tt.Move(x, y)
	tt.ClickAt(x, y)
	rest(x, y)
	if tt.HasText("Save the file") {
		t.Error("the tooltip shows after a click before the delay")
	}
	// The press opening a menu button's menu closes it.
	r, _ = tt.Find("More")
	x, y = center(r)
	rest(x, y)
	if !tt.HasText("More actions") {
		t.Fatal("no tooltip over the menu button")
	}
	tt.Press(x, y)
	if tt.Menu() == nil || tt.HasText("More actions") {
		t.Errorf("menu %q; the tooltip shows with the menu", tt.Menu())
	}
	tt.Release(x, y)
	tt.CloseMenu()
	rest(x, y)
	if tt.HasText("More actions") {
		t.Error("the tooltip shows again after the menu")
	}
}
