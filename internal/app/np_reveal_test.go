package app

import (
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The reveal rounds the composed view without stretching its contents at fractional display scaling.
func TestNowPlayingRevealKeepsCornersAndContentPosition(t *testing.T) {
	r := ui.Rect{X: 19.5, Y: 17.5, W: 82, H: 66}
	tt := ui.NewTester(func() {
		c := ui.Current()
		c.Root().Style(s.Background(s.RGB(255, 255, 255)))
		ui.Box().Style(s.Position(s.Absolute), s.Left(r.X), s.Top(r.Y), s.Width(r.W), s.Height(r.H), s.Overflow(s.Clip)).Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(-r.X), s.Top(-r.Y), s.Width(160), s.Height(100)).
				// Not begun, it shows just the shape it grows from, round as a
				// pill (there was a shape of its own radius before).
				Effect(&nowPlayingReveal{a: &app{}, from: func() ui.Rect { return r }}).Children(func() {
				ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Width(74), s.Background(s.RGB(0, 0, 255)))
				ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(74), s.Right(0), s.Background(s.RGB(0, 255, 0)))
			})
		})
	}, 160, 100)
	const scale = 1.5
	tt.SetScale(scale)
	img := tt.Image()
	for _, check := range []struct {
		x, y float32
		want color.RGBA
	}{
		{20, 18, color.RGBA{255, 255, 255, 255}},
		{38, 23, color.RGBA{0, 0, 255, 255}},
		{72, 42, color.RGBA{0, 0, 255, 255}},
		{77, 42, color.RGBA{0, 255, 0, 255}},
		{104, 42, color.RGBA{255, 255, 255, 255}},
	} {
		if got := img.RGBAAt(int(check.x*scale), int(check.y*scale)); got != check.want {
			t.Errorf("pixel at (%g, %g) = %v, want %v", check.x, check.y, got, check.want)
		}
	}
}
