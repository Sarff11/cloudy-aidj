package app

import (
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A slider catches at its default, goes back there at a double click, moves
// finely with Shift, and by its keys steps past the default without catching.
func TestTickSlider(t *testing.T) {
	a := newTestApp()
	v, changes, held := 0.8, 0, false
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Padding(20)).Children(func() {
			a.tickSlider(tickSlider{label: "玻璃折射", v: &v, def: 0.3, size: 1, changed: func() { changes++ }, held: func(is bool) { held = is }}).Style(s.Width(206))
		})
	}, 260, 80)
	defer tt.Close()
	tt.Advance(time.Second)
	bar, ok := tt.AccessByRole(ui.RoleSlider, "玻璃折射")
	if !ok {
		t.Fatal("no slider")
	}
	at := func(k float32) ui.Point {
		return ui.Point{X: bar.Bounds.X + tickInset + 200*k, Y: bar.Bounds.Y + bar.Bounds.H/2}
	}
	is := func(what string, want float64) {
		t.Helper()
		if math.Abs(v-want) > 0.0051 {
			t.Errorf("%s: %v, want %v", what, v, want)
		}
	}
	tt.ClickAt(at(0.6))
	is("clicked at 60%", 0.6)
	tt.Drag(at(0.6), at(0.315))
	is("dragged near the default", 0.3)
	if held {
		t.Error("still held after a drag")
	}
	tt.Drag(at(0.3), at(0.35))
	is("dragged past it", 0.35)
	tt.ClickCount(at(0.9), 1)
	tt.ClickCount(at(0.9), 2)
	is("double clicked", 0.3)

	tt.ClickAt(at(0.31))
	is("clicked near the default", 0.3)
	tt.Key(0, ui.KeyRight)
	is("a step up", 0.31)
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyLeft)
	is("two steps down", 0.29)

	// With Shift a fifth as far, and no jump as it is let go first.
	tt.Press(at(0.8), 0)
	tt.HoldModifiers(ui.Shift)
	tt.MoveTo(at(0.6))
	is("finely", 0.76)
	tt.HoldModifiers(0)
	tt.MoveTo(at(0.59))
	is("Shift let go", 0.75)
	tt.Release(at(0.59))
	tt.ClickAt(at(0.29))

	n := changes
	tt.Key(0, ui.KeyRight)
	tt.ClickAt(at(0.29))
	tt.Advance(time.Second)
	is("back on it", 0.3)
	if changes == n {
		t.Error("a change went untold")
	}
}
