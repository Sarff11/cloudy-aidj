package app

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The page of newsprint and the marks of paper are made once, whatever is
// sung and however the window is dragged, and scraps of paper once for the
// size they show at: those out of sight go before they take up much.
func TestScenePaperMadeOnce(t *testing.T) {
	var sp sceneSprites
	news := sp.newsprint(1200, 800)
	made := 0
	for i := range 30 {
		if now := sp.newsprint(1200+float64(3*i), 800); now != news {
			news = now
			made++
		}
	}
	if made > 1 {
		t.Errorf("30 steps of dragging made the page %d times", made)
	}
	if sp.fibres() != sp.fibres() || sp.specks() != sp.specks() {
		t.Error("the marks are made anew")
	}

	at, seeds, w := 0.0, 1, 300.0
	var box ui.Element
	tt := ui.NewTester(func() {
		box = ui.Box()
		box.Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			g := &sceneG{p: p, W: float64(r.W), H: float64(r.H), a: 1, t: at, sp: &sp}
			for i := range seeds {
				g.torn(w, 200, at*100+float64(i), white)
			}
		})
	}, 800, 600)
	tt.Frame()
	one := sp.torn[sceneTornKey{0, 512, 256}]
	if len(sp.torn) != 1 || one == nil {
		t.Fatalf("scraps %v", sp.torn)
	}
	w = 310 // as it falls in
	box.Repaint()
	tt.Frame()
	if len(sp.torn) != 1 || sp.torn[sceneTornKey{0, 512, 256}] != one {
		t.Error("a scrap a little bigger is torn anew")
	}
	seeds, w = 5, 500
	for i := range 40 {
		at = float64(2 * i)
		box.Repaint()
		tt.Frame()
	}
	size := 0
	for k := range sp.torn {
		size += k.w * k.h
	}
	if size != sp.tornSize || size > tornRoom+5*512*256 {
		t.Errorf("%d pixels of scraps are kept, counted as %d", size, sp.tornSize)
	}
}

// A scrap all but faded out is not there, rather than white for a frame.
func TestScenePaperFadedOutIsNotWhite(t *testing.T) {
	var sp sceneSprites
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(black)).Draw(func(p *ui.Painter, r ui.Rect) {
			g := &sceneG{p: p, W: float64(r.W), H: float64(r.H), a: 0.005, sp: &sp}
			g.in(simT(200, 150), func() { g.torn(300, 200, 0, black.Alpha(0.21)) })
		})
	}, 400, 300)
	tt.Frame()
	if c := tt.Image().RGBAAt(200, 150); c.R > 8 {
		t.Errorf("drawn as %v on black", c)
	}
}
