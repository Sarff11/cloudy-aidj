package app

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

// The glow round a line set large reaches past the line's padding: the
// lyrics pane clipped it at its left and top, a hard edge in the light
// (#596). With the room the pane keeps, it fades out smoothly across where
// the pane's lines begin, and the lines are where they were.
func TestLyricGlowNotCutByThePane(t *testing.T) {
	line := lyrics.Line{At: 0, End: 9 * time.Second, Text: "わたしは", Timed: true}
	for k, r := range []rune(line.Text) {
		s := time.Duration(k) * time.Second
		line.Words = append(line.Words, lyrics.Word{Text: string(r), Start: s, End: s + time.Second})
	}
	frame := func(room bool) (*image.RGBA, ui.Rect) {
		a := &app{settings: settings{GlowLevel: 1}, glowColor: white, sweepPosFixed: 2500 * time.Millisecond}
		st := linesStyle{size: 75, weight: 800, lineHeight: 1.25}
		var at ui.Rect
		tt := ui.NewTester(func(c *ui.Context) {
			c.Root().Background(ui.RGB(20, 24, 60))
			ui.Column(c).Absolute().Left(100).Top(60).Width(500).Height(250).Children(func() {
				scroll := ui.Scroll(c.Key("lyrics")).Grow(1)
				if room {
					keepGlowRoom(scroll, &st, 0)
				}
				scroll.Children(func() {
					row := ui.ButtonBase(c.Key("line")).Column().AlignItems(ui.Start).Padding(10, 12)
					at = row.LayoutBounds()
					row.Children(func() {
						ui.Box(c).Width(320).Height(94).Children(func() { a.lineGlow(c, line, st) })
					})
				})
			})
		}, 700, 360)
		tt.Frame()
		tt.Frame()
		return tt.Image(), at
	}
	img, at := frame(true)
	if _, was := frame(false); at.X != was.X || at.Y != was.Y {
		t.Fatalf("the room moved the line from %+v to %+v", was, at)
	}
	step := func(a, b image.Point) int {
		return absInt(int(img.RGBAAt(a.X, a.Y).R) - int(img.RGBAAt(b.X, b.Y).R))
	}
	// Across the line's left edge, where the pane began, and its top.
	x, y := int(at.X), int(at.Y+at.H/2)
	if s := step(image.Pt(x-1, y), image.Pt(x, y)); s > 2 {
		t.Errorf("the glow steps by %d across the pane's left edge", s)
	}
	x, y = int(at.X+60), int(at.Y)
	if s := step(image.Pt(x, y-1), image.Pt(x, y)); s > 2 {
		t.Errorf("the glow steps by %d across the pane's top", s)
	}
}
