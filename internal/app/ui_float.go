package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

// Windows of their own, over the others: the lyrics on the desktop, and the
// player in small, for when the main window is out of the way.

const (
	deskW, deskH   = 920, 150
	deskVW, deskVH = 280, 720 // standing up
	deskToolsRoom  = 40       // over the lyrics, for their tools
	miniW, miniH   = 420, 116
	miniDisc       = 72 // the cover in the mini window
)

// spot returns where the lyrics go: where they were left, if that is on a
// screen still (brought within it, taskbar and all), or at the foot of the
// screen, centered.
func spot(x, y, w, h, foot int) (int, int) {
	if !mygo.App.IsReady() {
		return x, y // no screens to ask about (tests)
	}
	if x != 0 || y != 0 {
		if fx, fy, ok := fitIn(screenAreas(), x, y, w, h); ok {
			return fx, fy
		}
	}
	wa := mygo.Screen.PrimaryDisplay().WorkArea
	return wa.X + (wa.Width-w)/2, wa.Y + wa.Height - h - foot
}

// miniSpot returns where the mini window goes: where it was left, on the
// screen the main window is on, or else in that screen's corner, clear of
// the lyrics.
func (a *app) miniSpot(x, y int) (int, int) {
	if !mygo.App.IsReady() {
		return x, y // no screens to ask about (tests)
	}
	w, h := a.miniSize()
	wa := a.mainWorkArea()
	areas := []mygo.Rectangle{wa}
	if a.win == nil || !a.win.IsVisible() {
		areas = workAreas() // no main window to follow
	}
	if x != 0 || y != 0 {
		if fx, fy, ok := fitIn(areas, x, y, w, h); ok {
			return fx, fy
		}
	}
	return wa.X + wa.Width - w - 24, wa.Y + wa.Height - h - 24
}

// floatWindow opens a window of the app's that floats over the others, on
// nothing, its corners its content's. On the tray's icon if it has one, as a
// flyout: on Windows only those show what is behind what native UI leaves
// clear, and they never take the keyboard from the app in use. Closing it
// goes as off says; destruction waits until its current frame has ended.
func (a *app) floatWindow(title string, x, y, w, h int, view mygo.Content, off func()) *mygo.Window {
	var win *mygo.Window
	if a.tray != nil {
		win = mygo.NewFlyout(mygo.FlyoutOptions{Tray: a.tray, Hidden: true, Width: w, Height: h, Content: view})
	} else {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title: mygo.App.Name() + title, Panel: true, Hidden: true, Frameless: true, Transparent: true,
			DisableShadow: true, DisableResize: true, X: x, Y: y, Width: w, Height: h, Content: view,
		})
	}
	win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			off()
			a.redraw()
		}
	})
	return win
}

// applyDeskLyrics shows the lyrics on the desktop or hides them, as the
// settings say. Locked, the pointer goes through them to what is under them.
func (a *app) applyDeskLyrics() {
	s := &a.settings
	if a.win == nil {
		return
	}
	if !s.DeskLyrics || s.DeskLock {
		a.closeDeskMore()
	}
	if s.DeskLyrics && a.deskWin == nil {
		x, y := a.deskSpot(s.DeskX, s.DeskY)
		w, h := a.deskSize()
		a.desk.input = deskInput{}
		a.desk.toolsAt = ui.Rect{}
		a.desk.vertical = s.DeskVertical
		// What the window lays out, the characters fly to: none yet.
		a.deskStood, a.deskLineAt, a.desk.bodyAt = nil, ui.Rect{}, ui.Rect{}
		a.deskWin = a.floatWindow(" 桌面歌词", x, y, w, h, ui.View(a.deskView), func() {
			s.DeskLyrics = false
			a.applyDeskLyrics()
		})
		// It fades in as the lyrics land, not as the system shows it.
		showAtOnce(a.deskWin.NativeHandle())
		a.deskWin.OnMove(func() {
			if a.deskWin != nil && a.deskWin.IsVisible() {
				b := a.deskWin.Bounds()
				// Where the app put them is not where they were left: a
				// screen that came back smaller for a while doesn't move
				// them for good.
				if d := &a.desk; d.placedSet && d.placed == (mygo.Point{X: b.X, Y: b.Y}) {
					return
				}
				a.desk.placedSet = false
				// Where they are left is where the window is with the
				// tools over them (desk_edge.go).
				s.DeskX, s.DeskY = b.X, b.Y-a.deskShiftNow()
				// The tools go over to the other side of the lyrics as they are
				// dragged across the screen's middle, and slide along past its
				// edge, while the lyrics are still held (desk_edge.go).
				if p, ok := a.deskPlaceAt(screenAreas(), b); ok {
					a.setDeskPlace(p)
				}
				a.placeDeskMore()
				a.deskSettleSoon()
			}
		})
		a.watchDesk()
	}
	if a.deskWin == nil {
		return
	}
	a.desk.through = false
	if s.DeskLyrics {
		a.deskWin.SetIgnoreMouseEvents(s.DeskLock)
	}
	if !s.DeskLyrics || !s.DeskLock {
		a.showDeskUnlock(false) // unlocked, at once rather than on the clock
	}
	if s.DeskLyrics && (a.desk.covered || a.desk.idle) && a.deskFly.win == nil {
		// A game or a video is full screen in front, or nothing plays and
		// they are to hide then: out of the way until that ends.
		a.deskWin.Hide()
		return
	}
	if s.DeskLyrics {
		if a.deskFly.coming || (a.deskFly.win != nil && a.deskFly.opening) {
			// Out of the button: the window comes in as the lyrics land.
			a.deskWin.SetOpacity(0)
		}
		shown := a.deskWin.IsVisible()
		a.deskWin.Show()
		if !shown {
			// A flyout shows by its anchor: from there, where it was left.
			// Showing already, it stays where it is: locked or unlocked, it
			// was put back on the screen whole, which moved lyrics left by
			// its edge, their window's clear part past it (1.3.9).
			a.placeDesk(a.deskSpot(s.DeskX, s.DeskY))
		}
		// Above all, which it isn't by itself once another app comes up;
		// or kept on the desktop, under all (#233).
		a.deskWin.SetAlwaysOnTop(!s.DeskDown)
		a.sinkDesk()
	} else {
		a.stopDeskWatch()
		a.dropFloat(&a.deskWin)
	}
}

// deskSize is how large the lyrics' window is, lying or standing.
func (a *app) deskSize() (int, int) {
	if a.settings.DeskVertical {
		return deskVW, deskVH
	}
	return deskW, a.deskLieH()
}

// deskScaleMin and deskScaleMax are the smallest and largest sizes of the
// lyrics (DeskScale): 50% for a corner of a screen at work, 150% (#292).
const deskScaleMin, deskScaleMax = 0.5, 1.5

// deskExtraH is how much taller than deskH the lying lyrics' window is: room
// for the reading over the line (音译) at the largest size, whether it shows
// or not. The window never changes size for it: a flyout made another size
// goes back by its anchor, and the more panel with it (mygo places them
// all again), which jumped as 音译 was turned on or off.
func (a *app) deskExtraH() int {
	return int(math.Ceil((deskReadingSize*1.4 + 3) * deskScaleMax))
}

// fitDeskSize makes the lyrics' window as large as the settings now have it.
func (a *app) fitDeskSize() {
	if a.deskWin == nil || a.desk.vertical {
		return
	}
	w, h := a.deskSize()
	if b := a.deskWin.Bounds(); b.Width != w || b.Height != h {
		// A flyout made another size goes back by its anchor, the tray's
		// icon: put where it was, kept on its screen.
		a.deskWin.SetSize(w, h)
		x, y, p := a.deskFitSpot(b.X, b.Y-a.deskShiftNow(), false)
		a.setDeskPlace(p)
		a.placeDesk(x, y+deskShift(false))
		a.placeDeskMore()
	}
}

// deskSpot returns where the lyrics' window goes, left at x, y (DeskX,
// DeskY, desk_edge.go), and puts their tools on the side of them toward the
// screen's middle.
func (a *app) deskSpot(x, y int) (int, int) {
	v := a.settings.DeskVertical
	w, h := a.deskSize()
	if v && x == 0 && y == 0 && mygo.App.IsReady() {
		// Standing, they start at the right of the screen, in the middle.
		wa := mygo.Screen.PrimaryDisplay().WorkArea
		x, y = wa.X+wa.Width-w-40, wa.Y+(wa.Height-h)/2-deskShift(true)
	}
	nx, ny, p := a.deskFitSpot(x, y, v)
	a.setDeskPlace(p)
	return nx, ny + deskShift(v)
}

// deskFitSpot returns where the lyrics, lying or standing, left at x, y
// (DeskX, DeskY), go: there, if what of them shows is on a screen, or brought
// just as far as that needs; and where their tools go for it (desk_edge.go).
// The window is far larger than they are, and clear around them; brought on
// the screen whole, lyrics left by its edge moved away from it as they were
// locked (1.3.9).
func (a *app) deskFitSpot(x, y int, vertical bool) (int, int, deskPlace) {
	w, h := deskW, a.deskLieH()
	first := deskPlace{side: deskToolsOver}
	if vertical {
		w, h = deskVW, deskVH
		first.side = deskToolsLeft
	}
	if !mygo.App.IsReady() || (x == 0 && y == 0) {
		x, y := spot(x, y, w, h, 40)
		return x, y, first
	}
	tw, th := a.deskToolsSize(vertical)
	if nx, ny, p, ok := deskFit(screenAreas(), x, y, a.deskBodyRect(vertical, w), tw, th, vertical, a.desk.place.side); ok {
		return nx, ny, p
	}
	x, y = spot(0, 0, w, h, 40)
	return x, y, first
}

// setDeskVertical stands the lyrics up or lays them down: their window is
// made again, at its new size.
func (a *app) setDeskVertical(v bool) {
	s := &a.settings
	if a.deskWin == nil || a.desk.vertical == v || a.deskFly.win != nil {
		s.DeskVertical = v
		if a.deskWin != nil && a.desk.vertical != v {
			a.stopDeskWatch()
			a.dropFloat(&a.deskWin)
			a.applyDeskLyrics()
		}
		a.changed()
		return
	}
	// Each character of the line goes on its own way from where it lies
	// to where it stands, or back. The window turns where it is: the
	// other one is made around the middle of this one.
	var src []deskSprite
	if a.deskWin.IsVisible() && !s.DeskLock {
		src = a.deskNowSprites()
	}
	old := a.deskWin.Bounds()
	w, h := deskVW, deskVH
	if !v {
		w, h = deskW, a.deskLieH()
	}
	to := mygo.Rectangle{Width: w, Height: h}
	// Around the middle of the window it was: standing, the window is lower
	// than where the lyrics are left (DeskY, desk_edge.go); deskSpot puts
	// their tools toward the screen's middle as it is made.
	to.X, to.Y, _ = a.deskFitSpot(old.X+old.Width/2-w/2, old.Y+old.Height/2-h/2-deskShift(v), v)
	a.desk.turnShift = deskShift(v)
	to.Y += a.desk.turnShift
	// The characters take over from the window before it goes: they show
	// where it showed them until their own window is up, and only then is
	// the window made again (finishDeskTurn), with no frame of nothing.
	if a.startDeskTurn(src, old, to, v) {
		return
	}
	a.turnDesk(v, to)
}

// turnDesk stands the lyrics up or lays them down, their window made
// again at to.
func (a *app) turnDesk(v bool, to mygo.Rectangle) {
	s := &a.settings
	s.DeskVertical = v
	s.DeskX, s.DeskY = to.X, to.Y-a.desk.turnShift
	a.desk.turnShift = 0
	// A long line slides afresh the other way: slid as far as it was
	// across, it glided there down its column as it landed.
	a.deskSlider = deskSlideState{}
	a.stopDeskWatch()
	a.dropFloat(&a.deskWin)
	a.applyDeskLyrics()
	a.changed()
}

// deskSettleSoon brings the lyrics back on the screen, their tools whole,
// once the listener has let go of them: dragged partly off its edge, they
// stay where they were left as long as what of them shows is enough to
// use. Moves of a drag come one after another: the last one settles.
func (a *app) deskSettleSoon() {
	a.desk.moves++
	seq := a.desk.moves
	var settle func()
	settle = func() {
		if a.deskWin == nil || a.desk.moves != seq || a.deskFly.win != nil {
			return
		}
		if mouseHeld() {
			time.AfterFunc(300*time.Millisecond, func() { mygo.RunOnMain(settle) })
			return
		}
		b := a.deskWin.Bounds()
		x, y, p := a.deskFitSpot(b.X, b.Y-a.deskShiftNow(), a.desk.vertical)
		if wy := y + deskShift(a.desk.vertical); x != b.X || wy != b.Y || p != a.desk.place {
			a.setDeskPlace(p)
			a.placeDesk(x, wy)
			s := &a.settings
			s.DeskX, s.DeskY = x, y
			a.placeDeskMore()
			a.changed()
		}
	}
	time.AfterFunc(400*time.Millisecond, func() { mygo.RunOnMain(settle) })
}

// placeDesk moves the lyrics to x, y, for the app: where they were left is
// still where the listener left them.
func (a *app) placeDesk(x, y int) {
	if a.deskWin == nil {
		return
	}
	a.desk.placed, a.desk.placedSet = mygo.Point{X: x, Y: y}, true
	a.deskWin.SetPosition(x, y)
}

// dropFloat releases a closed player's renderer after any frame building
// its close button. A later opening gets a fresh window at the saved spot.
func (a *app) dropFloat(slot **mygo.Window) {
	win := *slot
	if win == nil {
		return
	}
	*slot = nil
	win.Hide()
	a.post(win.Destroy)
	a.releaseSoon()
}

// toggleDeskLyrics turns them on or off, from wherever that is offered.
func (a *app) toggleDeskLyrics() {
	s := &a.settings
	s.DeskLyrics = !s.DeskLyrics
	switch {
	case s.DeskLyrics:
		// Out of the button, to where the window goes: the flight after
		// the window, to be over it.
		x, y := a.deskSpot(s.DeskX, s.DeskY)
		w, h := a.deskSize()
		a.deskFly.coming = true
		a.applyDeskLyrics()
		a.deskFly.coming = false
		if a.deskWin != nil && !a.startDeskFly(true, mygo.Rectangle{X: x, Y: y, Width: w, Height: h}) {
			a.deskWin.SetOpacity(1)
		}
		if s.DeskHideStopped && !a.pl.Playing() {
			a.toast = "桌面歌词会在开始播放后显示"
		}
	case a.deskWin != nil && a.startDeskFly(false, a.deskWin.Bounds()):
		// It goes back into the button first, and its window after.
		a.deskWin.SetIgnoreMouseEvents(true)
	default:
		a.applyDeskLyrics()
	}
	a.changed()
}

// toggleDeskLock locks them where they are, or lets them be moved again.
func (a *app) toggleDeskLock() {
	a.settings.DeskLock = !a.settings.DeskLock
	a.applyDeskLyrics()
	a.changed()
}

// How lyrics can look on the desktop. Whatever is behind them, they have to
// read: the first two on a surface of their own, and the two outlined by an
// edge as sharp as their letters, for a soft shadow is a smear on white.
var deskStyles = []struct{ id, label string }{
	{"glass", "深色胶囊"},
	{"light", "浅色胶囊"},
	{"outline", "白字描边"},
	{"color", "彩色描边"},
	{"plain", "无背景"},
}

// A deskLook is the colors of a style: what they lie on, if anything, the
// words sung and to come, the line under them, and their edge, if any.
type deskLook struct {
	pill, sung, unsung, second, edge s.Color
}

// deskLookOf returns the colors of a style, in the color of what plays.
func (a *app) deskLookOf(id string) deskLook {
	lamp := a.pal.accent
	if c, ok := deskColorOf(a.settings.DeskColor); ok {
		lamp = c
	} else if accent, ok := a.coverAccent(); ok && a.settings.DeskColor == "" {
		lamp = accent
	}
	// The color is the app's, which may be one the listener picked, white
	// or black: brought as dark as words on white need, on the light
	// capsule and inside a white edge, or as light as on the dark ones.
	// Else the translation, a shade of it, went into its edge or capsule.
	switch id {
	case "light", "color":
		lamp = lumWithin(lamp, 0, 0.45)
	default:
		lamp = lumWithin(lamp, 0.3, 1)
	}
	switch id {
	case "light":
		return deskLook{pill: s.RGBA(250, 250, 252, 0.94), sung: lamp.Mix(s.RGB(0, 0, 0), 0.25),
			unsung: s.RGBA(20, 20, 24, 0.48), second: s.RGBA(20, 20, 24, 0.6)}
	case "outline":
		return deskLook{sung: lamp.Mix(white, 0.45), unsung: white, second: white, edge: s.RGBA(0, 0, 0, 0.82)}
	case "color":
		return deskLook{sung: lamp.Mix(s.RGB(0, 0, 0), 0.1), unsung: lamp.Mix(white, 0.55), second: lamp.Mix(s.RGB(0, 0, 0), 0.2), edge: white}
	case "plain":
		// The line under it in the color of the words, as the listener
		// sets it: white, it went into white pages behind it (a viewer,
		// 1.4.0).
		return deskLook{sung: lamp.Mix(white, 0.45), unsung: white.Alpha(0.62), second: lamp.Mix(white, 0.45).Alpha(0.9)}
	}
	return deskLook{pill: s.RGBA(16, 16, 20, 0.8), sung: lamp.Mix(white, 0.55), unsung: white.Alpha(0.5), second: white.Alpha(0.62)}
}

// lumWithin brings c toward black or white until its luminance is within
// lo and hi, opaque.
func lumWithin(c s.Color, lo, hi float64) s.Color {
	c.A = 255
	switch l := luminance(c); {
	case l > hi:
		return c.Mix(s.RGB(0, 0, 0), float32(1-hi/l))
	case l < lo:
		return c.Mix(white, float32((lo-l)/(1-l)))
	}
	return c
}

// deskNextChange returns how long until the desktop lyrics show something
// else: the next line, the next word to light, or a frame while one lights.
func (a *app) deskNextChange(lines []lyrics.Line, pos time.Duration) time.Duration {
	const frame = 40 * time.Millisecond
	// While a word lights, more often: the line lights across it, as far as
	// it is sung (deskSwept), and moved 40 ms at a time it was seen to step.
	const lighting = 25 * time.Millisecond
	wait := time.Second
	cur := lyrics.Index(lines, pos)
	if cur+1 < len(lines) {
		wait = min(wait, lines[cur+1].At-pos)
	}
	if cur >= 0 && a.settings.DeskWords {
		for _, wd := range lines[cur].Words {
			if pos < wd.Start {
				wait = min(wait, wd.Start-pos)
				break
			}
			if pos < wd.End {
				return lighting
			}
		}
	}
	if sp := a.pl.Speed(); sp > 0 {
		wait = time.Duration(float64(wait) / sp)
	}
	// Just after the change, not just before it.
	return max(wait+10*time.Millisecond, frame)
}

// miniSurface is what the mini window is made of: dark, in the cover's color.
func (a *app) miniSurface() s.Color {
	tint := s.RGB(70, 70, 78)
	if art := a.npArt; art != nil && !art.failed {
		tint = art.tint
	}
	return s.Hex("#141418").Mix(tint, 0.3)
}

// How the player goes between the bar of the main window and the mini window.
const morphTime = 460 * time.Millisecond

// A floatMorph is the player on its way: the bar's capsule and its cover, going
// over the screen, which is what shows the small window is the bar of the large
// one. It is drawn on a clear window as large as its way.
type floatMorph struct {
	win       *mygo.Window
	toMini    bool
	box, disc [2]ui.Rect // from and to, in that window
	corner    [2]float32 // the capsule's, from and to
	round     [2]float32 // the cover's corners, from and to
	square    bool       // the mini window is the square, the cover filling it
	artPx     int        // the size of the cover asked, the mini window's
	placed    bool       // the mini window is there, not yet shown
	at        time.Time
	handed    bool // the mini window has come in, or gone
	ending    int  // frames since it arrived, to leave the mini window showing
}

// barOnScreen returns where the bar of the main window and its cover are, on
// the screen.
func (a *app) barOnScreen() (bar, cover ui.Rect) {
	cb := a.win.ContentBounds()
	at := func(r ui.Rect) ui.Rect {
		return ui.Rect{X: float32(cb.X) + r.X, Y: float32(cb.Y) + r.Y, W: r.W, H: r.H}
	}
	if !a.barBox.Valid() || !a.barSpot.cover.Valid() {
		return ui.Rect{}, ui.Rect{} // never built: no way to go from it
	}
	return at(a.barBox.Bounds()), at(a.barSpot.cover.Bounds())
}

// startMorph sends the player between the bar and the mini window at x and y,
// and reports whether it could: otherwise it is there at once.
func (a *app) startMorph(x, y int, toMini bool) bool {
	bar, cover := a.barOnScreen()
	if a.motion != motionFull || a.tray == nil || a.morph.win != nil || bar.W == 0 || automationQuiet() {
		return false
	}
	mw, mh := a.miniSize()
	mini := ui.Rect{X: float32(x), Y: float32(y), W: float32(mw), H: float32(mh)}
	disc := ui.Rect{X: mini.X + 14, Y: mini.Y + 12, W: miniDisc, H: miniDisc}
	if at := a.more.miniCoverAt; at.W > 0 && at.X+at.W <= mini.W && at.Y+at.H <= mini.H {
		disc = ui.Rect{X: mini.X + at.X, Y: mini.Y + at.Y, W: at.W, H: at.H}
	}
	left := int(min(bar.X, mini.X)) - 8
	top := int(min(bar.Y, mini.Y)) - 8
	w := int(max(bar.X+bar.W, mini.X+mini.W)) + 8 - left
	h := int(max(bar.Y+bar.H, mini.Y+mini.H)) + 8 - top
	in := func(r ui.Rect) ui.Rect {
		return ui.Rect{X: r.X - float32(left), Y: r.Y - float32(top), W: r.W, H: r.H}
	}
	m := &a.morph
	*m = floatMorph{toMini: toMini}
	// The cover keeps its corners at either end: round on a turning disc,
	// square on a card, as large as the window's on the square.
	barRound := min(a.barSpot.radius, cover.W/2)
	miniRound := disc.W / 2
	if r := a.more.miniCoverRound; r > 0 && a.more.miniCoverAt.W > 0 {
		miniRound = min(r, disc.W/2)
	}
	m.box, m.disc, m.corner = [2]ui.Rect{in(bar), in(mini)}, [2]ui.Rect{in(cover), in(disc)}, [2]float32{bar.H / 2, 26}
	m.round = [2]float32{barRound, miniRound}
	m.square = miniRound >= 26 && disc.W >= mini.W-0.5
	m.artPx = miniArtPx(disc.W, disc.H)
	if tr := a.pl.Current(); tr != nil {
		a.art.get(sizedImage(tr.Album.ImageURL, m.artPx), false) // asked now, there when it lands
	}
	if !toMini {
		m.box[0], m.box[1] = m.box[1], m.box[0]
		m.disc[0], m.disc[1] = m.disc[1], m.disc[0]
		m.corner[0], m.corner[1] = m.corner[1], m.corner[0]
		m.round[0], m.round[1] = m.round[1], m.round[0]
	}
	m.win = mygo.NewFlyout(mygo.FlyoutOptions{Tray: a.tray, Hidden: true, Width: w, Height: h, Content: ui.View(a.morphView)})
	// Placed before it shows: shown first, it shows a frame where a new
	// window goes before it moves.
	m.win.SetPosition(left, top)
	m.win.SetAlwaysOnTop(true)
	m.win.SetIgnoreMouseEvents(true)
	m.win.Show()
	return true
}

// morphView draws the player on its way, and fades the main window as it
// goes from it or comes back to it.
func (a *app) morphView() {
	a.nFloatTheme(newLive(), true)
	m := &a.morph
	t := float32(0)
	box := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(drawn(func(p painter, _ ui.Rect) { a.drawMorph(p, m, t) }))
	ui.OnFrame(func(f ui.Frame) bool {
		if m.win == nil {
			return false
		}
		if m.at.IsZero() {
			m.at = f.Now
		}
		t = clamp01(float32(f.Now.Sub(m.at)) / float32(morphTime))
		a.morphWindows(m, t)
		box.Repaint()
		if t < 1 {
			return true
		}
		if m.ending++; m.ending < 3 {
			return true
		}
		win, toMini := m.win, m.toMini
		m.win = nil
		// Not from within its own frame.
		a.post(func() {
			win.Hide()
			win.Destroy()
			if toMini {
				a.hideMain()
			} else {
				a.dropFloat(&a.miniWin)
			}
			a.win.SetOpacity(1)
		})
		return false
	})
}

// morphWindows fades the windows the player goes between, t of its way.
func (a *app) morphWindows(m *floatMorph, t float32) {
	// The window comes in over the capsule as that arrives, or goes off it
	// before that leaves: what is on it doesn't pop in, or out.
	const handOver = 0.62
	if m.toMini {
		a.win.SetOpacity(float64(1 - easeRange(t, 0, 0.75)))
		// The window is made at the start, but shown only as the capsule
		// arrives, as before: made as it should show, its making is a
		// stall the capsule waits on; shown unseen, it draws nothing until
		// it is seen, and pops in whole at the end of its fade.
		if !m.placed {
			m.placed = true
			a.makeMini()
		}
		if t >= handOver {
			if !m.handed {
				m.handed = true
				a.placeMini()
			}
			a.miniWin.SetOpacity(float64(easeRange(t, handOver, 1)))
		}
		return
	}
	// The window is all there before the capsule lands, for the bar's
	// glass to be there to melt into.
	a.win.SetOpacity(float64(easeRange(t, 0.2, 0.72)))
	if !m.handed {
		a.miniWin.SetOpacity(float64(1 - easeRange(t, 0, 0.2)))
		if t >= 0.2 {
			m.handed = true
			a.miniWin.Hide()
			a.miniWin.SetOpacity(1)
		}
	}
}

// drawMorph draws the player t of its way.
func (a *app) drawMorph(p painter, m *floatMorph, t float32) {
	move := t
	if !m.toMini {
		move = clamp01((t - 0.14) / 0.86)
	}
	k := 1 - (1-move)*(1-move)*(1-move)
	box, disc := lerpRect(m.box[0], m.box[1], k), lerpRect(m.disc[0], m.disc[1], k)
	if m.square {
		// The cover is to fill the capsule, clipped to it: going out it
		// grows a little ahead of it, and coming back stays filling it a
		// little longer, so the two meet gently rather than at the last
		// frame.
		kc := 1 - (1-move)*(1-move)*(1-move)*(1-move)*(1-move)
		if !m.toMini {
			kc = k * k
		}
		disc = lerpRect(m.disc[0], m.disc[1], kc)
	}
	// Back on the bar, the solid capsule clears into the bar's glass under
	// it: its fill thins first, its edge and shadow after, and its cover
	// last, onto the bar's own.
	fill, edge, cover := float32(1), float32(1), float32(1)
	if !m.toMini {
		fill = 1 - easeRange(move, 0.5, 0.92)
		edge = 1 - easeRange(move, 0.7, 1)
		cover = 1 - easeRange(move, 0.8, 1)
	}
	corner := lerp(m.corner[0], m.corner[1], k)
	p.Shadow(box, corner, 0, 12, 30, -10, s.RGBA(0, 0, 0, 0.45*fill))
	p.Fill(box, a.miniSurface().Alpha(fill), corner)
	p.Stroke(box, white.Alpha((0.14+0.12*(1-fill))*edge), corner, 1)
	tr := a.pl.Current()
	if tr == nil || cover <= 0 {
		return
	}
	if discs := m.round[0] >= m.disc[0].W/2-0.5 && m.round[1] >= m.disc[1].W/2-0.5; discs && a.spins() {
		if a.drawDisc(p, disc, bitmap(a.art.get(sizedImage(tr.Album.ImageURL, 120), false)), cover) {
			p.After(discSmooth)
		}
		return
	}
	// Its corners go from the one end's to the other's, rather than a
	// disc that turns square as the mini window takes over; inside the
	// capsule, which clips it to its own.
	r, art := lerp(m.round[0], m.round[1], k), a.art.get(sizedImage(tr.Album.ImageURL, m.artPx), false)
	if bitmap(art) == nil {
		art = a.art.get(sizedImage(tr.Album.ImageURL, 120), false) // the bar's, until that has loaded
	}
	draw := func() {
		if m.square {
			p.Clip(disc, r, func() { drawArt(p, art, disc, cover) })
			// The square's shade, coming as the cover grows into it.
			near := easeRange(k, 0.45, 1)
			if !m.toMini {
				near = 1 - easeRange(k, 0, 0.55)
			}
			drawSquareShade(p, disc, 0, near)
			return
		}
		p.Shadow(disc, r, 0, 6, 18, -6, s.RGBA(0, 0, 0, 0.4*cover))
		p.Clip(disc, r, func() { drawArt(p, art, disc, cover) })
	}
	if m.square {
		p.Clip(box, corner, draw)
		return
	}
	draw()
}

// placeMini shows the mini window where it goes.
func (a *app) placeMini() {
	s := &a.settings
	a.makeMini()
	x, y := a.miniSpot(s.MiniX, s.MiniY)
	w, h := a.miniSize()
	a.miniWin.SetOpacity(0)
	a.miniWin.SetBounds(mygo.Rectangle{X: x, Y: y, Width: w, Height: h})
	if automationQuiet() {
		// The AI's switch: behind what the listener works in.
		a.miniWin.ShowInactive()
	} else {
		a.miniWin.Show()
	}
	a.applyMiniLayer()
	if a.morph.win == nil {
		a.miniWin.SetOpacity(1)
	}
}

// makeMini makes the mini window, hidden, if it isn't made.
func (a *app) makeMini() {
	s := &a.settings
	if a.miniWin == nil {
		x, y := a.miniSpot(s.MiniX, s.MiniY)
		w, h := a.miniSize()
		a.miniWin = a.floatWindow(" 迷你窗口", x, y, w, h, ui.View(a.miniView), a.closeMini)
		// Kept on the desktop, it goes back under the others once used.
		a.miniWin.OnFocus(func() { a.post(a.sinkMini) })
		a.miniWin.OnBlur(func() { a.post(a.sinkMini) })
		a.miniWin.OnMove(func() {
			if a.miniWin != nil && a.miniWin.IsVisible() {
				b := a.miniWin.Bounds()
				s.MiniX, s.MiniY = b.X, b.Y
			}
		})
	}
}

// onShowMini, when set, stands in for showMini, for the tests.
var onShowMini func(*app)

// onCloseMini, when set, stands in for closeMini, for the tests.
var onCloseMini func(*app)

// onMiniOpen, when set, stands in for the mini window's visibility, for the tests.
var onMiniOpen func(*app) bool

// showMini puts the player in its small window, in place of the main one: the
// bar goes there, and the window around it fades.
func (a *app) showMini() {
	if onShowMini != nil {
		onShowMini(a)
		return
	}
	if a.win == nil || a.morph.win != nil {
		return
	}
	s := &a.settings
	x, y := a.miniSpot(s.MiniX, s.MiniY)
	if !a.startMorph(x, y, true) {
		a.placeMini()
		a.hideMain()
	}
}

// closeMini goes back to the main window: the small one goes back into its bar.
func (a *app) closeMini() {
	if onCloseMini != nil {
		onCloseMini(a)
		return
	}
	if a.morph.win != nil {
		return
	}
	a.closeMiniMore()
	var x, y int
	if a.miniWin != nil {
		b := a.miniWin.Bounds()
		x, y = b.X, b.Y
	}
	if a.miniWin != nil && a.startMorph(x, y, false) {
		a.win.SetOpacity(0)
	} else if a.miniWin != nil {
		a.dropFloat(&a.miniWin)
	}
	if automationQuiet() && a.win != nil {
		// The main window takes the Mini window's place again, behind
		// what the listener works in: the AI's close takes no keyboard.
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.ShowInactive()
		return
	}
	a.showMain()
}
