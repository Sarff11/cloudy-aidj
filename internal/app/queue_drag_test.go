package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Dragged, a song of the queue is faint where it was, as a copy of it moves
// with the pointer, and the row under that does not light up.
func TestQueueRowFaintWhileDragged(t *testing.T) {
	a, tt := queueApp(6)
	a.motion = motionOff
	a.redraw()
	tt.Frame()
	row, ok := tt.Find("第 3 首")
	if !ok {
		t.Fatal("no row of 第 3 首")
	}
	over, _ := tt.Find("第 5 首")
	// The lightest pixel of a row's name, and the color beside it.
	name := func(r ui.Rect) (light uint8) {
		img := tt.Image()
		for y := int(r.Y); y < int(r.Y+r.H); y++ {
			for x := int(r.X); x < int(r.X+min(r.W, 60)); x++ {
				light = max(light, img.RGBAAt(x, y).G)
			}
		}
		return light
	}
	tt.MoveTo(ui.Point{X: 410, Y: 630})
	tt.Frame()
	plain := name(row)
	beside := tt.Image().RGBAAt(260, int(over.Y+over.H/2))

	from := ui.Point{X: row.X + 120, Y: row.Y + row.H/2}
	tt.MoveTo(from)
	tt.PressButton(from, 0, 1)
	tt.MoveTo(ui.Point{X: from.X, Y: from.Y + 12})
	// Between two rows, for the copy to cover neither name.
	tt.MoveTo(ui.Point{X: 200, Y: over.Y + over.H/2})
	tt.Frame()
	tt.Frame()
	if got := name(row); int(got) > int(plain)*7/10 {
		t.Errorf("the name of the song dragged is as light as %d where it was, %d before", got, plain)
	}
	if got := tt.Image().RGBAAt(260, int(over.Y+over.H/2)); got != beside {
		t.Errorf("the row under the pointer is %v, %v before", got, beside)
	}
	to := ui.Point{X: 200, Y: over.Y + over.H - 1}
	tt.MoveTo(to)
	tt.ReleaseButton(to, 0)
	tt.Frame()
	tt.Frame()
	if order, _ := a.pl.PlayOrder(); a.pl.Queue()[order[2]].Name == "第 3 首" {
		t.Error("the song did not move")
	}
	if moved, ok := tt.Find("第 3 首"); !ok || int(name(moved)) < int(plain)*9/10 {
		t.Error("the song is faint still once let go")
	}
}
