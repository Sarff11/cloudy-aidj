package app

import (
	"math"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/legacy/ui"
)

// deskInput follows layout, not playback frames or screen coordinates.
type deskInput struct {
	body, tools ui.Rect
	radius      int
}

// updateDeskInput tells Linux, which lets the pointer by with the window's
// input shape, where the lyrics are and their tools.
func (a *app) updateDeskInput() {
	if runtime.GOOS != "linux" || a.deskWin == nil {
		return
	}
	d := &a.desk
	in := deskInput{body: d.bodyAt}
	if d.over {
		// The tools take the pointer only while they show: kept, their
		// size places them the next time (deskToolsSize).
		in.tools = d.toolsAt
	}
	if d.scene.pill.A > 0 {
		in.radius = 26
		if d.vertical {
			in.radius = 20
		}
	}
	if in.body.W > 0 && in != d.input {
		d.input = in
		a.deskWin.SetInputRegion(in.rects())
	}
}

func (in deskInput) rects() []mygo.Rectangle {
	var out []mygo.Rectangle
	// Slice the rounded ends into rows, leaving the middle in one piece.
	add := func(b ui.Rect, r int) {
		x, y := int(math.Floor(float64(b.X))), int(math.Floor(float64(b.Y)))
		w, h := int(math.Ceil(float64(b.X+b.W)))-x, int(math.Ceil(float64(b.Y+b.H)))-y
		r = min(r, w/2, h/2)
		if h > 2*r {
			out = append(out, mygo.Rectangle{X: x, Y: y + r, Width: w, Height: h - 2*r})
		}
		for i := 0; i < r; i++ {
			dy := float64(r-i) - 0.5
			dx := r - int(math.Round(math.Sqrt(float64(r*r)-dy*dy)))
			out = append(out, mygo.Rectangle{X: x + dx, Y: y + i, Width: w - 2*dx, Height: 1}, mygo.Rectangle{X: x + dx, Y: y + h - i - 1, Width: w - 2*dx, Height: 1})
		}
	}
	b, t := in.body, in.tools
	add(b, in.radius)
	if t.W > 0 && t.H > 0 {
		add(t, int(min(t.W, t.H)/2))
		// Keep the pointer as it crosses the gap, only along the shared edge.
		x, y := max(b.X, t.X), max(b.Y, t.Y)
		right, bottom := min(b.X+b.W, t.X+t.W), min(b.Y+b.H, t.Y+t.H)
		if right > x && y > bottom {
			add(ui.Rect{X: x, Y: bottom, W: right - x, H: y - bottom}, 0)
		}
		if bottom > y && x > right {
			add(ui.Rect{X: right, Y: y, W: x - right, H: bottom - y}, 0)
		}
	}
	return out
}
