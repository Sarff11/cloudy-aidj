package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"rsc.io/qr"

	"github.com/nya-owo/cloudy/internal/music"
)

func encodeQ(t *testing.T, text string) *qr.Code {
	t.Helper()
	code, err := qr.Encode(text, qr.Q)
	if err != nil {
		t.Fatal(err)
	}
	return code
}

const neteaseQR = "https://music.163.com/login?codekey=5d2f0e8c-6a1b-4c3d-9e7f-0123456789ab"

// A particle leaves the cloud from where the cloud draws it, and ends as the
// square drawQR draws for its module.
func TestQRParticlesSettleOnModules(t *testing.T) {
	lay := layoutQR(encodeQ(t, neteaseQR))
	g := gridIn(ui.Rect{W: 212, H: 212}, lay.code.Size, qrPad)
	color := s.RGB(229, 72, 77)
	spin := 1.3
	for _, m := range lay.mods {
		d, done := settleAt(m, g, spin, 0, lay.far, color)
		from := cloudDotAt(m.dot, spin, g, color)
		if done || d.r != from.r {
			t.Fatalf("module %d,%d leaves from %+v, not the cloud's %+v", m.x, m.y, d.r, from.r)
		}
		d, done = settleAt(m, g, spin, settleEnd, lay.far, color)
		if !done || d.r != g.module(m.x, m.y) || d.radius != 0 || d.color != qrInk {
			t.Fatalf("module %d,%d ends as %+v", m.x, m.y, d)
		}
	}
}

// Waiting, the code is drawQR's wherever the wave isn't, its middle left to
// the source's mark.
func TestQRWaitingIsTheCode(t *testing.T) {
	code := encodeQ(t, neteaseQR)
	lay := layoutQR(code)
	if lay.hole == 0 {
		t.Fatal("NetEase's code has no room for the mark")
	}
	g := gridIn(ui.Rect{X: 3, Y: 5, W: 212, H: 212}, code.Size, qrPad)
	n := code.Size
	lo, hi := (n-lay.hole)/2, (n+lay.hole)/2
	var want []ui.Rect
	cell := (212 - 2*float32(qrPad)) / float32(n)
	for y := range n {
		for x := range n {
			if code.Black(x, y) && !(x >= lo && x < hi && y >= lo && y < hi) {
				// As drawQR draws it.
				want = append(want, ui.Rect{X: 3 + qrPad + float32(x)*cell, Y: 5 + qrPad + float32(y)*cell, W: cell + 0.3, H: cell + 0.3})
			}
		}
	}
	var got []ui.Rect
	for _, m := range lay.mods {
		d := rippledAt(m, g, 0, neutralColor)
		if d.radius != 0 || d.color != qrInk {
			t.Fatalf("a module out of the wave draws as %+v", d)
		}
		got = append(got, d.r)
	}
	if len(got) != len(want) {
		t.Fatalf("%d modules, drawQR has %d", len(got), len(want))
	}
	for i := range got {
		if abs32(got[i].X-want[i].X) > 1e-3 || abs32(got[i].Y-want[i].Y) > 1e-3 || abs32(got[i].W-want[i].W) > 1e-3 {
			t.Fatalf("module %d at %+v, drawQR's at %+v", i, got[i], want[i])
		}
	}
	// The wave stays within what keeps the code readable.
	for _, ms := range []int{0, 300, 1100, 2600, 5000} {
		for _, m := range lay.mods {
			w := rippleAt(m.d, time.Duration(ms)*time.Millisecond)
			if w < 0 || w > 1 {
				t.Fatalf("the wave is %v", w)
			}
			d := rippledAt(m, g, w, neteaseColor)
			if d.r.W > g.cell*(1+rippleGrow)+0.5 || int(d.color.R)+int(d.color.G)+int(d.color.B) > 3*128 {
				t.Fatalf("a module the wave passes draws as %+v", d)
			}
		}
	}
}

// The mark covers no more than 6% of the code, nor a part it is found by.
func TestQRMarkLeavesTheCodeReadable(t *testing.T) {
	cases := map[int][]int{2: {6, 18}, 7: {6, 22, 38}, 14: {6, 26, 46, 66}, 32: {6, 34, 60, 86, 112, 138}}
	for v, want := range cases {
		if got := qrAlignment(v); !slices.Equal(got, want) {
			t.Errorf("version %d aligns at %v, not %v", v, got, want)
		}
	}
	marked := 0
	for _, size := range []int{10, 40, 70, 100, 140, 200, 300, 500} {
		code := encodeQ(t, neteaseQR[:min(len(neteaseQR), size)]+strings.Repeat("x", max(0, size-len(neteaseQR))))
		n, h := code.Size, qrHole(code)
		if h == 0 {
			continue
		}
		marked++
		if h%2 == 0 || float32(h*h) > 0.06*float32(n*n) {
			t.Errorf("%d across: the mark covers %d across", n, h)
		}
		lo, hi := (n-h)/2, (n+h)/2-1
		if lo <= 8 || hi >= n-9 {
			t.Errorf("%d across: the mark reaches a finder", n)
		}
		for _, a := range qrAlignment((n - 17) / 4) {
			for _, b := range qrAlignment((n - 17) / 4) {
				if a+2 >= lo && a-2 <= hi && b+2 >= lo && b-2 <= hi {
					t.Errorf("%d across: the mark covers the alignment pattern at %d,%d", n, a, b)
				}
			}
		}
	}
	if marked == 0 {
		t.Error("no code has the mark")
	}
}

// Scanned, the modules gather and are gone; stale, they fall and are gone.
func TestQRGathersAndFalls(t *testing.T) {
	lay := layoutQR(encodeQ(t, neteaseQR))
	g := gridIn(ui.Rect{W: 212, H: 212}, lay.code.Size, qrPad)
	for _, m := range lay.mods {
		if _, ok := gatherAt(m, g, gatherEnd); ok {
			t.Fatal("a module stays, scanned")
		}
		if _, ok := dustAt(m, g, dustEnd, false); ok {
			t.Fatal("a module stays, stale")
		}
		if _, ok := dustAt(m, g, blowEnd, true); ok {
			t.Fatal("a module stays, blown away")
		}
	}
}

// With 精简 motion or none, a code waiting asks for no frames.
func TestQRStillWithLessMotion(t *testing.T) {
	code := encodeQ(t, neteaseQR)
	for _, motion := range []int{motionLite, motionOff, motionFull} {
		a := newTestApp()
		a.settings = defaultSettings()
		tt := ui.NewTester(func() {
			a.liveHere()
			c := ui.Current()
			a.pal = paletteFor(c.Theme())
			a.motion = motion
			ui.Box().Style(s.Width(212), s.Height(212), s.Background(white)).Children(func() {
				a.qrTile(music.NetEase, "网易云音乐", code, false, false)
			})
		}, 300, 300)
		tt.Frame()
		tt.Advance(3 * time.Second)
		tt.Frame()
		asked := false
		for range 5 {
			tt.Advance(100 * time.Millisecond)
			// A frame asked for at qrFrame a second waits on a timer.
			next, due := tt.NextTimer()
			asked = asked || tt.FrameRequested() || due && next <= 2*time.Second/qrFrame
			tt.Frame()
		}
		if asked != (motion == motionFull) {
			t.Errorf("motion %v: asked for frames %v", motion, asked)
		}
	}
}

// A code comes by the window's clock, which may be ahead of the frame that
// draws it first: there is no code before it to blow away then (#739).
func TestQRCodeAheadOfItsFrame(t *testing.T) {
	code := encodeQ(t, neteaseQR)
	for _, fromCloud := range []bool{true, false} {
		a := newTestApp()
		a.settings = defaultSettings()
		var at time.Time
		tt := ui.NewTester(func() {
			a.liveHere()
			c := ui.Current()
			a.pal = paletteFor(c.Theme())
			a.motion = motionFull
			if at.IsZero() {
				at = c.Now().Add(time.Second)
				a.lm.qr = qrTileState{lay: layoutQR(code), state: "code", stateAt: c.Now(), at: at, fromCloud: fromCloud}
			}
			ui.Box().Style(s.Width(212), s.Height(212), s.Background(white)).Children(func() {
				a.qrTile(music.NetEase, "网易云音乐", code, false, false)
			})
		}, 300, 300)
		tt.Frame()
		if !tt.FrameRequested() {
			t.Errorf("from the cloud %v: no frame asked for, the code would not settle", fromCloud)
		}
		tt.Advance(3 * time.Second)
		tt.Frame()
	}
}
