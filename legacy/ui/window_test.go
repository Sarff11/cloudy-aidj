package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/transfer"
)

// testSurface is a surface that counts the frames it is asked for and
// those drawn in memory.
type testSurface struct {
	w, h, scale       float64
	occluded          bool
	requested, pixels int
	pix               []byte
}

func (s *testSurface) Native() platform.SurfaceNative       { return platform.SurfaceNative{HWND: 1} }
func (s *testSurface) Size() (float64, float64, float64)    { return s.w, s.h, s.scale }
func (s *testSurface) RequestFrame()                        { s.requested++ }
func (s *testSurface) RefreshRate() float64                 { return 60 }
func (s *testSurface) Occluded() bool                       { return s.occluded }
func (s *testSurface) SetCursor(platform.Cursor)            {}
func (s *testSurface) SetTextInput(platform.TextInputState) {}
func (s *testSurface) PresentPixels(pix []byte, stride, w, h int) {
	s.pixels++
	s.pix = append(s.pix[:0], pix...)
}
func (s *testSurface) UpdateAccessibility(*platform.AccessTree) {}
func (s *testSurface) StartDataDrag(r platform.DragRequest)     {}
func (s *testSurface) CancelDataDrag()                          {}
func (s *testSurface) SetDropFormats([]transfer.Format)         {}
func (s *testSurface) NewWebView(*platform.WindowOptions, platform.WindowHandler) (platform.WebView, error) {
	return nil, nil
}
func (s *testSurface) PlaceWebViews([]platform.WebViewPlacement) {}

// testWindow is a window showing count, with the number of times its view
// ran and of times it was ready to show.
type testWindow struct {
	*windowHost
	s                    *testSurface
	count, builds, ready int
}

func newTestWindow(t *testing.T, view func(c *context)) *testWindow {
	t.Setenv("MYGO_GPU", "0")
	w := &testWindow{s: &testSurface{w: 200, h: 100, scale: 1}}
	w.connect(t, func(c *context) {
		w.builds++
		coreTextf(c, "%d", w.count)
		if view != nil {
			view(c)
		}
	})
	return w
}

func (w *testWindow) connect(t *testing.T, view func(c *context)) {
	conn := &surface.Conn{
		Surface:    w.s,
		Window:     w,
		Ready:      func() { w.ready++ },
		Post:       func(f func()) { f() },
		Invalidate: func() { w.conn.Changed() },
	}
	coreView(view).AttachContent(conn)
	w.windowHost = hosts[w]
	t.Cleanup(func() {
		if !w.detached {
			conn.Detach()
		}
	})
}

// frame draws the frame the surface asks for.
func (w *testWindow) frame() { w.conn.Event(platform.SurfaceEvent{Kind: platform.SurfaceFrame}) }

func (w *testWindow) shows() string {
	if len(w.rt.labels) == 0 {
		return ""
	}
	return w.rt.labels[0].text
}

// TestWindowFrames checks that the window draws what the view shows, a
// frame when it changed and none when it did not, and after input.
func TestWindowFrames(t *testing.T) {
	clicks := 0
	color := RGB(200, 30, 40)
	w := newTestWindow(t, func(c *context) {
		if coreBox(c).Fill().Background(color).Clicked() {
			clicks++
			color = RGB(10, 200, 60)
		}
	})
	w.frame()
	if w.ready != 1 || w.s.pixels != 1 || w.shows() != "0" {
		t.Fatalf("the first frame: ready %d, %d drawn, showing %q", w.ready, w.s.pixels, w.shows())
	}
	at := func() [3]byte { i := (50*200 + 100) * 4; return [3]byte(w.s.pix[i : i+3]) }
	first := at()
	for range 3 {
		w.frame()
	}
	if w.builds != 1 || w.s.pixels != 1 {
		t.Fatalf("nothing changed: the view ran %d times, %d frames drawn", w.builds, w.s.pixels)
	}
	w.count, w.s.requested = 1, 0
	w.conn.Changed()
	if w.s.requested == 0 {
		t.Fatal("changed, it asked for no frame")
	}
	w.frame()
	if w.shows() != "1" || w.s.pixels != 2 {
		t.Fatalf("changed, it shows %q, %d frames drawn", w.shows(), w.s.pixels)
	}
	for _, k := range []platform.SurfaceEventKind{platform.PointerMove, platform.PointerDown, platform.PointerUp} {
		w.conn.Event(platform.SurfaceEvent{Kind: k, X: 100, Y: 50, Clicks: 1})
		w.frame()
	}
	w.frame()
	if clicks != 1 || at() == first {
		t.Fatalf("clicked %d times, painted %v, before %v", clicks, at(), first)
	}
}

// TestWindowResize checks that a window of another size shows the view
// laid out at it, told of it or not.
func TestWindowResize(t *testing.T) {
	w := newTestWindow(t, nil)
	w.frame()
	for i, tell := range []bool{true, false} {
		w.s.w, w.s.scale = float64(300+100*i), float64(1+i)
		if tell {
			w.conn.Event(platform.SurfaceEvent{Kind: platform.SurfaceResize})
		}
		w.frame()
		if want := int(w.s.w*w.s.scale) * int(100*w.s.scale) * 4; len(w.s.pix) != want || w.rt.scene.Width != int(w.s.w*w.s.scale) {
			t.Fatalf("resized to %v: %d bytes drawn, want %d; the scene %d wide", w.s.w, len(w.s.pix), want, w.rt.scene.Width)
		}
	}
}

// TestWindowAnimates checks that a drawing that moves is painted in every
// frame without building the view, and that the frames then stop.
func TestWindowAnimates(t *testing.T) {
	drawn, moving := 0, true
	w := newTestWindow(t, func(c *context) {
		coreBox(c).Fill().Draw(func(p *Painter, r Rect) {
			drawn++
			p.Fill(Rect{X: float32(drawn), W: 20, H: 20}, RGB(1, 2, 3), 0)
			if moving {
				p.AnimationFrame()
			}
		})
	})
	for i := range 5 {
		w.s.requested = 0
		w.frame()
		if drawn != i+1 || w.builds != 1 || w.s.requested == 0 {
			t.Fatalf("frame %d: drawn %d times, the view ran %d times, asked for %d", i, drawn, w.builds, w.s.requested)
		}
	}
	moving = false
	w.frame()
	w.s.requested = 0
	w.frame()
	if w.s.requested != 0 || drawn != 6 {
		t.Fatalf("still: asked for %d frames, drawn %d times", w.s.requested, drawn)
	}
}

// TestWindowAfter checks that After has the window draw a frame later.
func TestWindowAfter(t *testing.T) {
	asked := make(chan struct{}, 8)
	w := &testWindow{s: &testSurface{w: 200, h: 100, scale: 1}}
	t.Setenv("MYGO_GPU", "0")
	first := true
	w.connect(t, func(c *context) {
		if first {
			first = false
			c.After(time.Millisecond)
		}
	})
	w.conn.Invalidate = func() { asked <- struct{}{} }
	w.frame()
	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		t.Fatal("no frame asked for")
	}
}

// TestCaptureBuildsHeldFrame checks that capturing a window out of sight
// shows what changed since its last frame, which waited for it to show;
// the window then waits again, and draws once it shows.
func TestCaptureBuildsHeldFrame(t *testing.T) {
	w := newTestWindow(t, nil)
	w.frame()
	w.s.occluded = true
	w.count = 1
	w.conn.Changed()
	w.frame()
	if w.builds != 1 {
		t.Fatalf("a change out of sight: %d builds", w.builds)
	}
	if pw, ph, pix := w.conn.Capture(); pw != 200 || ph != 100 || len(pix) == 0 || w.builds != 2 || w.shows() != "1" {
		t.Fatalf("captured %dx%d after %d builds, showing %q: the change not built", pw, ph, w.builds, w.shows())
	}
	drawn := w.s.pixels
	w.frame()
	if w.builds != 2 || w.s.pixels != drawn {
		t.Fatalf("after the capture, out of sight: %d builds, %d frames drawn", w.builds, w.s.pixels-drawn)
	}
	w.s.occluded, w.s.requested = false, 0
	w.conn.Event(platform.SurfaceEvent{Kind: platform.SurfaceShown})
	if w.s.requested == 0 {
		t.Fatal("shown again, it asked for no frame")
	}
	w.frame()
	if w.s.pixels == drawn {
		t.Fatal("shown again, it drew nothing")
	}
}

// TestHiddenWindowShowsAfterCapture checks that a window made hidden,
// which is out of sight until shown, still draws its first frame to its
// surface, and so becomes ready to show, though a capture built a frame
// first: OnReadyToShow(w.Show) shows such windows.
func TestHiddenWindowShowsAfterCapture(t *testing.T) {
	w := newTestWindow(t, nil)
	w.s.occluded = true
	w.conn.Capture()
	w.frame()
	if w.ready != 1 {
		t.Fatalf("ready to show %d times after its first frame on the surface (%d builds)", w.ready, w.builds)
	}
}

// TestOccludedWindowTakesInput checks that a window out of sight holds its
// frames, but for the one after input and as assistive technology turns
// on, which reads what the window shows now.
func TestOccludedWindowTakesInput(t *testing.T) {
	for _, ev := range []platform.SurfaceEvent{
		{Kind: platform.KeyPressed, Key: platform.Key(KeyA)},
		{Kind: platform.AccessibilityOn},
	} {
		w := newTestWindow(t, nil)
		w.frame()
		w.s.occluded = true
		w.count = 1
		w.conn.Changed()
		w.frame()
		if w.builds != 1 {
			t.Fatalf("a change out of sight: %d builds", w.builds)
		}
		w.s.requested = 0
		w.conn.Event(ev)
		if w.s.requested == 0 {
			t.Fatalf("event %v while a frame waits: no frame asked for", ev.Kind)
		}
		w.frame()
		if w.shows() != "1" {
			t.Errorf("after event %v it shows %q, not what changed", ev.Kind, w.shows())
		}
	}
}

// TestAutomatedMinimized checks that a window minimized is driven and
// captured at the size it had.
func TestAutomatedMinimized(t *testing.T) {
	w := newTestWindow(t, nil)
	w.frame()
	a, ok := AutomatedContent(w)
	if !ok {
		t.Fatal("no content")
	}
	a.Size()
	w.s.w, w.s.h, w.s.occluded = 0, 0, true
	w.count = 1
	a.Frame()
	if ww, hh := a.Size(); ww != 200 || hh != 100 || w.shows() != "1" {
		t.Fatalf("minimized, it is %v×%v showing %q", ww, hh, w.shows())
	}
	if pw, ph, pix := w.conn.Capture(); pw != 200 || ph != 100 || len(pix) != 200*100*4 {
		t.Fatalf("captured %d×%d, %d bytes", pw, ph, len(pix))
	}
}

// TestWindowCloses checks that a view closing its window ends with it.
func TestWindowCloses(t *testing.T) {
	var w *testWindow
	w = newTestWindow(t, func(c *context) {
		if w != nil && w.count == 1 {
			w.conn.Detach()
		}
	})
	w.frame()
	w.count = 1
	w.conn.Changed()
	w.frame()
	w.frame()
	if !w.rt.closed || w.builds != 2 {
		t.Fatalf("closed %v after %d builds", w.rt.closed, w.builds)
	}
}
