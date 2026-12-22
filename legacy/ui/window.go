package ui

import (
	"slices"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/raster"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	nui "github.com/egoist/mygo/ui"
)

// Content is a user interface for a window, the value of
// mygo.WindowOptions.Content. Create it with View.
type Content struct {
	view func(*context)
}

// View returns the content of a window whose user interface view builds,
// for mygo.WindowOptions.Content:
//
//	mygo.NewWindow(mygo.WindowOptions{Title: "Counter", Content: ui.View(app.View)})
//
// view runs on the main thread whenever the window needs a frame: after
// input, after Context.Invalidate or Window.Invalidate, and while
// something animates. A Content can serve several windows, each with its
// own state.
func coreView(view func(c *context)) *Content { return &Content{view: view} }

// RegisterFont adds a TrueType or OpenType font, or collection, that text
// can use with Font(family). An empty family keeps the font's own name.
func RegisterFont(data []byte, family string) error {
	return text.Shared().RegisterFont(data, family)
}

// ScriptFonts are the family lists a family DefineFontFamily defines
// draws each script with: Latin letters and digits, Han characters and
// Japanese kana. A paragraph with kana is taken to be Japanese, its Han
// characters taking Kana as well. A script left "" takes Base, as does
// what is of no script at the start of a paragraph; spaces and
// punctuation elsewhere take the script before them.
type ScriptFonts struct {
	Base, Latin, Han, Kana string
}

// DefineFontFamily makes name a family that Font, Theme and rich text
// spans can take, the whole of it, whose scripts each read in their own
// font, as an app with a font for Chinese and another for English. A zero
// ScriptFonts removes it. Text is laid out anew.
func DefineFontFamily(name string, fonts ScriptFonts) {
	text.Shared().DefineFamily(name, text.ScriptFamilies(fonts))
}

// A FontFamily is a font family text can use, as FontFamilies lists it.
type FontFamily struct {
	// Name is the family as Font and Theme take it.
	Name string
	// Monospaced is whether its regular font gives every character the
	// same advance, as a terminal's or a code editor's font setting
	// offers.
	Monospaced bool
	// Registered is whether the app registered it with RegisterFont, under
	// Name: the name it gave, or the font's own when it gave none.
	Registered bool
}

// FontFamilies lists the font families text can use, as a font setting
// offers them: the app's registered ones first, then the system's, each
// once, sorted without regard to case. A font registered under a name the
// app gave is listed under that name alone. Browsers do not tell what
// fonts they have: there the list holds the registered families alone,
// and a family is Monospaced once its font has loaded.
//
// The first call asks the system for its families, which takes a while
// with many fonts installed (tens of milliseconds on a Mac with hundreds),
// without holding up the windows' text; later calls reuse that list, until
// RegisterFont, so fonts installed while the app runs show after a
// restart. It is safe from any goroutine.
func FontFamilies() []FontFamily {
	families := text.Shared().FontFamilies()
	out := make([]FontFamily, len(families))
	for i, f := range families {
		out[i] = FontFamily(f)
	}
	return out
}

// AttachContent connects the content to a window; package mygo calls it.
// The window is one of the framework's own ui, which draws and paces its
// frames, and holds them while it is out of sight. This engine is an
// element of it, as large as the window, which paints the frame the engine
// built (nui.Painter.Scene): elements of the framework's ui can be made
// over it. The window's input, its focus and what assistive technology
// does come to the engine as they are.
func (v *Content) AttachContent(conn *surface.Conn) {
	h := &windowHost{conn: conn}
	rt := newRuntime(v.view, h)
	h.rt = rt
	if conn.Window != nil {
		hosts[conn.Window] = h
	}
	ready := conn.Ready
	conn.Ready = func() {
		h.shown = true
		if ready != nil {
			ready()
		}
	}
	nui.View(h.build).AttachContent(conn)
	h.window = *conn
	conn.Event = h.event
	conn.ThemeChanged = func() {
		// The interface font is part of the appearance.
		h.window.ThemeChanged()
		rt.themeChanged()
	}
	conn.TitleBarChanged = rt.requestFrame
	conn.Changed = func() {
		h.window.Changed()
		rt.changed()
	}
	conn.LocaleChanged = func() {
		h.window.LocaleChanged()
		h.textLanguage()
		rt.changed()
	}
	conn.Capture = h.capture
	conn.Detach = h.detach
	rt.insp.enabled = conn.DevTools
	conn.ToggleDevTools = func() {
		if rt.insp.enabled {
			rt.toggleInspector()
		}
	}
	h.textLanguage()
}

// windowHost is the engine's place in a window of the framework's ui.
type windowHost struct {
	conn *surface.Conn
	// window is conn as the framework's ui connected it, whose functions
	// the engine's own call for what the window does.
	window surface.Conn
	rt     *engine
	// el is the element that paints the engine's frames, and loop runs the
	// engine's frame in the window's, once it was asked for one (asked).
	el             nui.Element
	loop           *nui.FrameLoop
	asked, looping bool
	// fresh tells that the engine painted its scene for the window's frame
	// being painted, and loose that the scene draws masks that last for
	// that frame alone.
	fresh, loose bool
	// gpu tells that the window's last frame drew on a GPU.
	gpu bool
	// afterT and repaintT are the timers of After and Painter.After.
	afterT, repaintT *time.Timer
	detached         bool
	// shown tells that the window's first frame reached its surface.
	shown bool
	// placed is where the surface shows the window's web views, views
	// the web views.
	placed []platform.WebViewPlacement
	views  []NativeWebView
	// width and height are the last size the surface had, which the content
	// keeps while minimized with keepSize (Automated.Size).
	width, height float64
	keepSize      bool
}

// build makes the window's view: the element of the engine.
func (h *windowHost) build() {
	c := nui.Current()
	c.Root().Style(style.Background(style.Transparent))
	h.el = nui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(h.paint)
	h.asked = true
	h.loop = nui.OnFrame(h.frame)
}

// frame runs the engine's frame before the window's paints, and again in
// the next one if the engine asked for one meanwhile.
func (h *windowHost) frame(f nui.Frame) bool {
	h.asked, h.looping = false, true
	h.rt.frameAt = f.Now
	h.rt.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	h.looping = false
	return h.asked && !h.detached
}

func (h *windowHost) present(s *scene.Scene) {
	h.fresh = true
	h.loose = h.rt.text.TransientUses() != h.rt.uses
	h.el.Repaint()
}

// paint paints the engine's last frame into the window's.
func (h *windowHost) paint(p *nui.Painter, _ nui.Rect) {
	if gpu := p.Accelerated(); gpu != h.gpu {
		// What its drawings were told changed (Painter.Accelerated).
		h.gpu = gpu
		h.rt.changed()
	}
	if s := &h.rt.scene; !h.fresh && s.MaskAtlas != nil && (h.loose || atlasGenerations(s) != h.rt.atlases) {
		// Painted for an earlier frame, it draws glyphs or masks that
		// another window drew over or moved since.
		h.rt.paintAgain()
	}
	h.fresh = false
	p.Scene(&h.rt.scene)
}

func (h *windowHost) requestFrame() {
	h.asked = true
	if h.loop != nil && !h.looping && !h.detached {
		h.loop.Start()
	}
}

func (h *windowHost) rightToLeft() bool { return h.conn.RightToLeft != nil && h.conn.RightToLeft() }

// accelerated reports whether the frame draws on a GPU (Painter.Accelerated).
func (h *windowHost) accelerated() bool { return h.gpu }

// event handles an event of the surface: the window's own are the
// framework's ui's, the rest the engine's.
func (h *windowHost) event(ev platform.SurfaceEvent) bool {
	if h.detached {
		return false
	}
	switch ev.Kind {
	case platform.SurfaceFrame:
		if w, ht, scale := h.rt.size(); h.rt.painted != [3]float32{w, ht, scale} {
			h.rt.requestFrame()
		}
		return h.window.Event(ev)
	case platform.SurfaceResize, platform.SurfaceShown:
		h.rt.event(ev)
		return h.window.Event(ev)
	case platform.SurfaceHidden, platform.SurfaceRenew, platform.SurfaceLowMemory:
		return h.window.Event(ev)
	case platform.WebViewTabOut:
		if i := slices.IndexFunc(h.placed, func(p platform.WebViewPlacement) bool { return p.WebView == ev.WebView }); i >= 0 {
			h.rt.webViewTabOut(h.views[i], ev.Mods&platform.ModShift != 0)
		}
		return false
	}
	took := h.rt.event(ev)
	if h.asked && !h.detached && h.occluded() {
		// The window draws the frame after input out of sight too, once
		// it is told of some.
		h.window.Event(platform.SurfaceEvent{Kind: platform.ModifiersChanged, Mods: ev.Mods})
	}
	return took
}

func (h *windowHost) refreshRate() float32 { return float32(h.conn.Surface.RefreshRate()) }

// occluded reports whether nothing of the window shows: never before its
// first frame reached the surface, which a window made hidden waits for
// to become ready to show (OnReadyToShow), though it shows nothing yet.
func (h *windowHost) occluded() bool {
	if !h.shown {
		return false
	}
	s, ok := h.conn.Surface.(platform.OccludableSurface)
	return ok && s.Occluded()
}

func (h *windowHost) size() (float32, float32, float32) {
	w, ht, s := h.conn.Surface.Size()
	if s <= 0 {
		s = 1
	}
	if w <= 0 || ht <= 0 {
		if h.keepSize {
			w, ht = h.width, h.height
		}
	} else {
		h.width, h.height = w, ht
	}
	return float32(w), float32(ht), float32(s)
}

// capture renders the window as it shows now: a frame that waits, as for
// the window to show, is built first. A window minimized, which leaves it
// no size, renders at the one it keeps (keepSize).
func (h *windowHost) capture() (int, int, []byte) {
	if h.rt.c.root == nil || h.asked || h.rt.held {
		h.frameNow()
	}
	if w, ht, _ := h.conn.Surface.Size(); w > 0 && ht > 0 {
		return h.window.Capture()
	}
	s := &h.rt.scene
	if s.Width <= 0 || s.Height <= 0 {
		return 0, 0, nil
	}
	h.rt.paintAgain()
	var img raster.Image
	img.Resize(s.Width, s.Height)
	raster.Render(&img, s)
	return img.W, img.H, img.RGBA()
}

// frameNow builds the engine's frame at once, as one of a window out of
// sight, which the window's next frame shows.
func (h *windowHost) frameNow() {
	// As the window's frames run it, once its view is made.
	h.window.Handle(func() {
		h.asked = false
		h.rt.runFrame()
	})
}

func (h *windowHost) detach() {
	h.detached = true
	if hosts[h.conn.Window] == h {
		delete(hosts, h.conn.Window)
	}
	h.window.Detach()
	h.rt.close()
}

func (h *windowHost) framesAtOnce() bool {
	_, ok := h.conn.Surface.(platform.ImmediateFrameSurface)
	return ok
}

func (h *windowHost) setFrameRate(fps float32) {
	if s, ok := h.conn.Surface.(platform.FrameRateSurface); ok {
		s.SetFrameRate(float64(fps))
	}
}

func (h *windowHost) afterTimer(at time.Time) {
	switch {
	case at.IsZero():
		if h.afterT != nil {
			h.afterT.Stop()
		}
	case h.afterT != nil:
		h.afterT.Reset(max(time.Until(at), time.Millisecond))
	default:
		h.afterT = time.AfterFunc(max(time.Until(at), time.Millisecond), h.invalidate)
	}
}

func (h *windowHost) repaintTimer(at time.Time) {
	if at.IsZero() {
		if h.repaintT != nil {
			h.repaintT.Stop()
		}
		return
	}
	d := max(time.Until(at), time.Millisecond)
	if h.repaintT == nil {
		h.repaintT = time.AfterFunc(d, func() { h.post(h.rt.repaintNow) })
	} else {
		h.repaintT.Reset(d)
	}
}

func (h *windowHost) startDataDrag(data transfer.Data, local any, options transfer.DragOptions, x, y float32) error {
	return h.conn.StartDataDrag(data, local, options, float64(x), float64(y))
}
func (h *windowHost) cancelDataDrag()                    { h.conn.CancelDataDrag() }
func (h *windowHost) setDropFormats(f []transfer.Format) { h.conn.Surface.SetDropFormats(f) }

func (h *windowHost) post(fn func()) {
	if h.conn.Post != nil {
		h.conn.Post(fn)
	} else {
		h.conn.Invalidate()
	}
}

func (h *windowHost) setCursor(c Cursor) { h.conn.Surface.SetCursor(platform.Cursor(c)) }

func (h *windowHost) setTextInput(t platform.TextInputState) { h.conn.Surface.SetTextInput(t) }

func (h *windowHost) updateAccessibility(tree *platform.AccessTree) {
	h.conn.Surface.UpdateAccessibility(tree)
}

func (h *windowHost) readClipboard() string {
	if h.conn.Clipboard == nil {
		return ""
	}
	return h.conn.Clipboard.ReadText()
}

func (h *windowHost) clipboardFormats() []transfer.Format {
	if h.conn.Clipboard == nil {
		return nil
	}
	return h.conn.Clipboard.Formats()
}

func (h *windowHost) writeClipboard(s string) {
	if h.conn.Clipboard != nil {
		h.conn.Clipboard.WriteText(s)
	}
}

func (h *windowHost) readClipboardData(formats []transfer.Format) transfer.Data {
	if h.conn.Clipboard == nil {
		return transfer.Data{}
	}
	d, err := h.conn.Clipboard.ReadData(formats)
	if err != nil && len(d.Items()) == 0 {
		return transfer.Data{}
	}
	return d
}

func (h *windowHost) writeClipboardData(d transfer.Data) {
	if h.conn.Clipboard != nil {
		h.conn.Clipboard.WriteData(d, false, nil)
	}
}

func (h *windowHost) startDrag() {
	if h.conn.StartDrag != nil {
		h.conn.StartDrag()
	}
}

func (h *windowHost) titleBarDoubleClicked() {
	if h.conn.TitleBarDoubleClicked != nil {
		h.conn.TitleBarDoubleClicked()
	}
}

func (h *windowHost) setMaximizeButton(r Rect) {
	if placeMaximizeButton != nil {
		placeMaximizeButton(h, r)
	}
}

// placeMaximizeButton is sendMaximizeButton once a view marked a maximize
// button (MaximizeButton): apps that mark none don't link the backends'
// side of it.
var placeMaximizeButton func(h *windowHost, r Rect)

func sendMaximizeButton(h *windowHost, r Rect) {
	if s, ok := h.conn.Surface.(platform.MaximizeButtonSurface); ok {
		s.SetMaximizeButton(rectF(r))
	}
}

func (h *windowHost) escape() {
	if h.conn.Escape != nil {
		h.conn.Escape()
	}
}

func (h *windowHost) isDark() bool { return h.conn.IsDark != nil && h.conn.IsDark() }

func (h *windowHost) preferences() platform.Preferences {
	if h.conn.Preferences == nil {
		return platform.Preferences{}
	}
	return h.conn.Preferences()
}

func (h *windowHost) locale() string {
	if h.conn.Locale == nil {
		return ""
	}
	return h.conn.Locale()
}

func (h *windowHost) region() i18n.Region {
	if h.conn.Region == nil {
		return i18n.Region{}
	}
	return h.conn.Region()
}

// textLanguage makes the language the app shows that of the text the
// text engine lays out without one, as Painter.Shape does.
func (h *windowHost) textLanguage() {
	text.Shared().SetLanguage(h.locale())
}

func (h *windowHost) titleBar() TitleBar {
	if h.conn.TitleBar == nil {
		return TitleBar{}
	}
	t := h.conn.TitleBar()
	return TitleBar{Height: float32(t.Height), Left: float32(t.Left), Right: float32(t.Right)}
}

func (h *windowHost) vibrancy() bool {
	s, ok := h.conn.Surface.(platform.MaterialSurface)
	return ok && s.ShowsMaterial()
}

func (h *windowHost) invalidate() { h.conn.Invalidate() }

func (h *windowHost) openURL(u string, done func(error)) {
	if h.conn.OpenURL != nil {
		h.conn.OpenURL(u, done)
	}
}

// placeWebViews gives the surface where the frame shows the window's web
// views, unless it is where the last frame showed them.
func (h *windowHost) placeWebViews(views []placedWebView) {
	list := make([]platform.WebViewPlacement, 0, len(views))
	natives := make([]NativeWebView, 0, len(views))
	for _, v := range views {
		if n := v.v.SurfaceWebView(h.conn); n != nil {
			list = append(list, platform.WebViewPlacement{WebView: n, Frame: v.frame, Clip: v.clip, Covers: v.covers})
			natives = append(natives, v.v)
		}
	}
	if slices.EqualFunc(list, h.placed, func(a, b platform.WebViewPlacement) bool {
		return a.WebView == b.WebView && a.Frame == b.Frame && a.Clip == b.Clip && slices.Equal(a.Covers, b.Covers)
	}) {
		return
	}
	h.placed, h.views = list, natives
	if h.conn.PlaceWebViews != nil {
		h.conn.PlaceWebViews(list)
	} else {
		h.conn.Surface.PlaceWebViews(list)
	}
}

func (h *windowHost) platformWebView(v NativeWebView) platform.WebView {
	return v.SurfaceWebView(h.conn)
}

func (h *windowHost) tabIntoWebView(v NativeWebView, back bool) {
	if n := v.SurfaceWebView(h.conn); n != nil {
		n.TabInto(back)
	}
}

func (h *windowHost) popupMenu(m *platform.Menu, x, y float32, chosen func(int)) {
	if h.conn.PopupMenu != nil {
		h.conn.PopupMenu(m, float64(x), float64(y), chosen)
	}
}
