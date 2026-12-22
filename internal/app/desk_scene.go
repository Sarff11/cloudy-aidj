package app

import (
	"runtime"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/legacy/ui"
	s "github.com/egoist/mygo/style"
	nui "github.com/egoist/mygo/ui"
)

// What the desktop lyrics' window shows: the lyrics laid out (layDesk), at
// most once a frame and only when what they show changes, and the elements
// that draw them (deskView). Laid out in one place, whether their window has
// drawn them or not, the characters flying to them know where they go.

// A deskText is the lyrics laid out: the line sung, and those by it.
type deskText struct {
	look deskLook
	w, h float32  // of it all
	at   ui.Rect  // the line sung, in the window: the room it slides past, if it does
	main deskMain // that line

	// Lying, it as laid out, how far it is sung, nil for lit whole, and the
	// lines over it and under it.
	ink  *nui.TextLayout
	sung *deskSung
	by   []deskUnder
	// Standing, its characters, the color of each and how many are sung, -1
	// for lit whole, and those of the lines beside it.
	stood, standBy []deskStood
	colors         []ui.Color
	lit            float32

	// off is how far it has slid, of run, too long for its room.
	off, run float32
}

// A deskUnder is a line by the one sung, lying.
type deskUnder struct {
	ink        *nui.TextLayout
	x, y, size float32
}

// slides reports whether the line sung is too long for its room.
func (t *deskText) slides() bool { return t.main.scroll }

// deskScene is what the lyrics' window shows.
type deskScene struct {
	now, was       deskText // the lyrics, and those before, going (deskSwap)
	body           ui.Rect  // the lyrics and the capsule around them
	pill           ui.Color
	shown, next    float32 // how much of the line shows, and of those by it (deskFlyShown)
	in, inY        float32 // how far those now are in, and how low (deskSwapPose)
	out, outY      float32 // and those before, 0 for gone
	opacity        float32
	vertical, over bool
}

// Between the lines of lying lyrics, between the columns of a line standing,
// and between the columns of two: a line's words lying on their side reach
// past their column a little, and touched its translation's (1.3.10).
const deskLineGap, deskColGap, deskStandGap = 3, 4, 14

// deskSides is the room beside the lyrics in their window.
const deskSideRoom = 24

// layDesk lays out what the lyrics' window shows at now, and returns how long
// until that changes: 0 for the next frame, below 0 for not by itself.
func (a *app) layDesk(now time.Time) time.Duration {
	again := time.Duration(-1)
	soon := func(d time.Duration) {
		if again < 0 || d < again {
			again = d
		}
	}
	a.followCover()
	st, pl, sc := &a.settings, a.pl, &a.desk.scene
	lines, _ := a.shownLyrics()
	// Followed smoothly, for the line sung to light smoothly (lyricClock).
	pos := a.lyricNowOn(&a.deskClock, now, pl)
	scale := float32(1)
	if st.DeskScale > 0 {
		scale = float32(st.DeskScale)
	}
	look := a.deskLookOf(st.DeskStyle)
	main, next := a.deskLines()
	slide := func(sung, run, room float32) float32 {
		off, moving := a.slideTo(&a.deskSlider, now, main.text, sung-room*deskScrollLead, run, room)
		if moving || !a.desk.gpuKnown {
			soon(0)
		}
		return off
	}
	*sc = deskScene{pill: look.pill, in: 1, opacity: a.deskOpacity(), vertical: st.DeskVertical}
	// While the line flies out of its button, or back, the flight shows
	// it; and the line under it comes in once it is down.
	sc.shown, sc.next = a.deskFlyShown(now)
	if sc.next < 1 {
		soon(0)
	}
	// The lyrics hang from a line under the room for their tools, rather
	// than in the middle: the tools stay just over them however many lines
	// or how large, and the line sung stays put as the one under it comes
	// and goes.
	// Under the tools, or with them beside or under (desk_edge.go).
	top := a.deskBodyTop()
	if st.DeskVertical {
		padX, padY := float32(0), float32(0)
		if look.pill.A > 0 {
			padX, padY = 10, 16
		}
		t := a.deskStand(main, next, pos, look, 19*scale, slide)
		sc.body = ui.Rect{X: (deskVW-t.w)/2 - padX, Y: top, W: t.w + 2*padX, H: t.h + 2*padY}
		t.move((deskVW-t.w)/2, top+padY)
		// Where each character of the line sung stands, for those flying to
		// it or from it.
		sc.now, a.deskStood = t, t.stood
	} else {
		padX, padY := float32(0), float32(0)
		if look.pill.A > 0 {
			padX, padY = 28, 10
		}
		// Lying, the lines line up as the listener chose: by a screen's edge,
		// a longer line grows away from it, not past it (#173).
		k := a.deskAlign()
		by := deskSideRoom + (deskW-2*deskSideRoom)*k + padX*(1-2*k)
		t := a.deskLie(main, next, pos, look, scale, k, slide)
		sc.body = ui.Rect{X: by - k*t.w - padX, Y: top, W: t.w + 2*padX, H: t.h + 2*padY}
		t.move(by, top+padY)
		sc.now = t
		// Where it lies, for the characters flying to it, or from it.
		a.deskLineAt = t.at
		if a.deskFly.win != nil {
			a.deskFly.at = t.at
		}
		// The line changing: the new one rising in as the one before goes
		// up and out, over it (#173).
		in, out, swapping := a.deskSwapping(now, main, next, a.deskFly.win != nil || sc.shown < 1)
		if swapping {
			soon(0)
		}
		sc.in, sc.inY, sc.out, sc.outY = a.deskSwapPose(in, out)
		if out < 1 {
			sw := &a.desk.swap
			// Lit whole, as it was by its end, and held as far as it had
			// slid when the next line came: it leaves from where it was
			// rather than jumping back to its start, cut short (#357).
			sc.was = a.deskLie(sw.old, sw.oldNext, sw.old.end+time.Minute, look, scale, k,
				func(_, run, _ float32) float32 { return min(max(sw.oldOff, 0), run) })
			sc.was.move(by, top+padY)
		} else {
			sc.out = 0
		}
	}
	if sc.now.slides() {
		a.deskSlider.room, a.deskSlider.run = sc.now.at, sc.now.run
	}
	a.desk.bodyAt = sc.body
	// Drawn again when what it shows changes, not on a clock: a window
	// over a game that draws all the time takes frames from it.
	if pl.Playing() && len(lines) > 0 {
		soon(a.deskNextChange(lines, pos))
	}
	return again
}

// deskLie lays the line m out lying, sung at pos, with how it reads over it
// and next under it, at the size the listener set (scale), from 0 down. The
// lines line up at 0 across, k of each to its left. slide returns how far a
// line too long for the room has slid, given how far along it the singing is.
func (a *app) deskLie(m deskMain, next string, pos time.Duration, look deskLook, scale, k float32, slide func(sung, run, room float32) float32) deskText {
	t := deskText{look: look, main: m, ink: a.deskShape(m)}
	row := func(w, h float32) ui.Rect {
		if t.h > 0 {
			t.h += deskLineGap
		}
		r := ui.Rect{X: -k * w, Y: t.h, W: w, H: h}
		t.w, t.h = max(t.w, w), t.h+h
		return r
	}
	under := func(text string, size float32) {
		if text == "" {
			return
		}
		size = a.deskNextSize(text, size)
		ink := a.deskShapeUnder(text, size)
		r := row(ink.Width, ink.Height)
		t.by = append(t.by, deskUnder{ink: ink, x: r.X, y: r.Y, size: size})
	}
	under(m.reading, deskReadingSize*scale)
	t.at = row(min(t.ink.Width, deskRoom), t.ink.Height)
	under(next, 19*scale)
	sung := deskSung{}
	switch {
	case len(m.words) > 0:
		sung = deskSungAt(m, t.ink, pos)
	case m.end > m.at:
		sung.at = t.ink.Width * clamp01(float32(pos-m.at)/float32(m.end-m.at))
	}
	if a.deskSweeps(m) {
		t.sung = &sung
	}
	if m.scroll {
		t.run = max(0, t.ink.Width-deskRoom)
		t.off = slide(sung.at, t.run, deskRoom)
	}
	return t
}

// deskStand lays the line m out standing, sung at pos: character under
// character, on the right, in columns from the right if it is long, with next
// or its translation, at nextSize, to its left, and how it reads to its right.
// Too tall for its column, it slides up it as it is sung, at its own size: as
// the line lying slides across, the word sung kept a little above the middle.
// Standing, a long line was made smaller and set in more columns (1.3.10
// test.2), where the listener wanted it to scroll.
func (a *app) deskStand(m deskMain, next string, pos time.Duration, look deskLook, nextSize float32, slide func(sung, run, room float32) float32) deskText {
	t := deskText{look: look, main: m, lit: -1}
	room := a.deskStandRoom()
	stand := func(chars []rune, size float32, weight int) (stood []deskStood, at ui.Rect) {
		cols, size := a.deskColumns(chars, size, weight, room)
		wide := size * deskStep
		if t.w > 0 {
			t.w += deskStandGap
		}
		at.X = t.w
		for i := len(cols) - 1; i >= 0; i-- {
			if i < len(cols)-1 {
				t.w += deskColGap
			}
			stood = append(stood, standDesk(cols[i], size, weight, t.w, 0)...)
			var h float32
			for _, p := range cols[i] {
				h += p.h
			}
			t.w, at.H = t.w+wide, max(at.H, h)
		}
		at.W, t.h = t.w-at.X, max(t.h, at.H)
		return stood, at
	}
	by := func(text string, size float32) {
		if text != "" {
			stood, _ := stand([]rune(text), size, 700)
			t.standBy = append(t.standBy, stood...)
		}
	}
	by(next, nextSize)
	var chars []rune
	chars, t.colors = a.deskChars(m, look, pos)
	if a.deskSweeps(m) {
		t.lit = deskSungRunes(m.words, pos)
	}
	if !m.scroll {
		t.stood, t.at = stand(chars, m.size, 800)
	} else {
		if t.w > 0 {
			t.w += deskStandGap
		}
		wide := m.size * deskStep
		t.at = ui.Rect{X: t.w, W: wide, H: room}
		t.w, t.h = t.w+wide, max(t.h, room)
		pieces := deskPieces(chars, m.size, 800, a.nDeskFamily())
		tall, sung := deskStandSung(pieces, m, pos)
		t.run = max(0, tall-room)
		t.off = slide(sung, t.run, room)
		// Slid by whole pixels: each character stands on its own, and slid by
		// a fraction, each came to the next pixel at a moment of its own, the
		// characters jittering against one another as the line slid slowly.
		t.stood = standDesk(pieces, m.size, 800, t.at.X, -deskSnap(t.off, a.deskPixel()))
	}
	by(m.reading, nextSize*deskReadingSize/19)
	return t
}

// move moves what is laid out by x, y.
func (t *deskText) move(x, y float32) {
	t.at.X, t.at.Y = t.at.X+x, t.at.Y+y
	for i := range t.by {
		t.by[i].x, t.by[i].y = t.by[i].x+x, t.by[i].y+y
	}
	for _, stood := range [][]deskStood{t.stood, t.standBy} {
		for i := range stood {
			stood[i].at.X, stood[i].at.Y = stood[i].at.X+x, stood[i].at.Y+y
		}
	}
}

// moved returns t moved by x, y, for a layer that draws it: one fading, or in
// an effect, is not where it is in the window as it draws.
func (t *deskText) moved(x, y float32) *deskText {
	if x == 0 && y == 0 {
		return t
	}
	m := *t
	m.by, m.stood, m.standBy = slices.Clone(t.by), slices.Clone(t.stood), slices.Clone(t.standBy)
	m.move(x, y)
	return &m
}

// paintDeskBy paints the lines by the one sung.
func (a *app) paintDeskBy(p nPainter, t *deskText) {
	for _, l := range t.by {
		paintDeskLine(p, l.ink, l.x, l.y, l.size, t.look, t.look.second, nil, nil)
	}
	a.paintDeskStood(p, t.standBy, t.look, func(int) ui.Color { return t.look.second }, -1, nil)
}

// paintDeskMain paints the line sung, slid as far as it is, within its room.
func (a *app) paintDeskMain(p nPainter, t *deskText) {
	color := func(at int) ui.Color {
		if at < len(t.colors) {
			return t.colors[at]
		}
		return t.look.sung
	}
	lying := t.ink != nil
	if !t.slides() {
		if lying {
			paintDeskLine(p, t.ink, t.at.X, t.at.Y, t.main.size, t.look, t.look.sung, t.sung, nil)
		} else {
			a.paintDeskStood(p, t.stood, t.look, color, t.lit, nil)
		}
		return
	}
	// On the GPU the line fades as one (nEdgeFade); else each character
	// fades on its own: a shader runs pixel by pixel on the CPU, far too
	// slow for every frame.
	asOne := deskEffectAlways || a.desk.gpu
	size := t.main.size
	if lying {
		var fade func(int) float32
		if !asOne {
			mid := deskRuneMiddles(t.ink)
			fade = func(r int) float32 {
				if r >= len(mid) {
					return 1
				}
				return deskScrollShows(mid[r]-t.off, t.at.W, t.off, t.run)
			}
		}
		p.Clip(ui.Rect{X: t.at.X, Y: t.at.Y - size, W: t.at.W, H: t.at.H + 2*size}, 0, func() {
			paintDeskLine(p, t.ink, t.at.X-t.off, t.at.Y, size, t.look, t.look.sung, t.sung, fade)
		})
		return
	}
	var fade func(int) float32
	if !asOne {
		shows := map[int]float32{}
		for _, st := range t.stood {
			shows[st.piece.at] = deskScrollShows(st.at.Y+st.at.H/2-t.at.Y, t.at.H, t.off, t.run)
		}
		fade = func(at int) float32 { return shows[at] }
	}
	p.Clip(ui.Rect{X: t.at.X - size, Y: t.at.Y, W: t.at.W + 2*size, H: t.at.H}, 0, func() {
		a.paintDeskStood(p, t.stood, t.look, color, t.lit, fade)
	})
}

// deskLayer is a layer of the lyrics' window, as large as it is.
var deskLayer = s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill))

// deskView is the line playing, and what follows it or says it in Chinese.
// Over the pointer it shows it can be moved, and its tools.
func (a *app) deskView() {
	l, laid := newLive(), newLive() // laid tells of layDesk
	a.desk.live = l
	a.nFloatTheme(l, true)
	c := nui.Current()
	stop := func() {}
	var loop *nui.FrameLoop
	loop = nui.OnFrame(func(f nui.Frame) bool {
		stop()
		stop = func() {}
		again := a.layDesk(f.Now)
		laid.changed()
		if again > 0 {
			stop = c.After(again, loop.Start)
		}
		return again == 0
	})
	nui.Watch(l.rev.Get, func(_, _ int) { loop.Start() })
	a.layDesk(c.Now())
	sc := &a.desk.scene

	hovered := nui.NewSignal(false)
	// Letting the pointer through, the window may hear of it leaving late.
	over := nui.NewMemo(from(l, func() bool { return hovered.Get() && !a.desk.through && !a.settings.DeskLock }))
	nui.Watch(over.Get, func(on, _ bool) { a.desk.over = on; a.updateDeskInput() })
	nui.Effect(func() { laid.rev.Get(); a.updateDeskInput() })
	root := nui.Box().OnHover(hovered.Set).Style(s.Width(s.Fill), s.Height(s.Fill))
	root.Children(func() {
		a.deskHandle(over.Get)
		body := nui.Box().PassThrough(true).Role(nui.RoleText).
			Label(from(laid, func() string { return sc.now.main.shaped() })).
			Style(deskLayer, nui.LiveOpacity(from(laid, func() float32 { return sc.opacity })))
		body.Children(func() {
			a.deskPill(laid)
			a.deskWords(laid, &sc.now, from(laid, func() float32 { return sc.in }), from(laid, func() float32 { return sc.inY }))
			nui.Show(from(laid, func() bool { return sc.out > 0 }), func() {
				a.deskWords(laid, &sc.was, from(laid, func() float32 { return sc.out }), from(laid, func() float32 { return sc.outY }))
			})
		})
		// The tools over unlocked lyrics. Over locked ones, the button that
		// unlocks them has a window of its own (showDeskUnlock).
		nui.Show(from(l, func() bool { return !a.settings.DeskLock }), func() { a.deskTools(l, laid, over.Get) })
	})
}

// deskWords draws t, one of the scene's, as opaque as alpha and y lower.
func (a *app) deskWords(laid *live, t *deskText, alpha, y func() float32) {
	sc := &a.desk.scene
	now := t == &sc.now // else those before, shown whole as they go
	painted := func(e nui.Element) nui.Element {
		nui.Effect(func() { laid.rev.Get(); e.Repaint() })
		return e
	}
	nui.Box().PassThrough(true).Style(deskLayer, nui.LiveOpacity(alpha),
		nui.LivePose(func() s.Transform { return s.Transform{Y: y()} }),
	).Children(func() {
		painted(nui.Box().PassThrough(true).Style(deskLayer, nui.LiveOpacity(from(laid, func() float32 {
			if now {
				return sc.next
			}
			return 1
		}))).Draw(func(p *nui.Painter, r nui.Rect) { a.paintDeskBy(nPainter{p}, t.moved(r.X, r.Y)) }))
		painted(nui.Box().PassThrough(true).Style(deskLayer).Draw(func(p *nui.Painter, r nui.Rect) {
			a.desk.gpu, a.desk.gpuKnown = p.Accelerated(), true
			if !t.slides() && (!now || sc.shown > 0) {
				a.paintDeskMain(nPainter{p}, t.moved(r.X, r.Y))
			}
		}))
		// Sliding, it fades toward the ends it has more past, as one.
		nui.Show(from(laid, t.slides), func() {
			at := func(of func(ui.Rect) float32) func() float32 { return from(laid, func() float32 { return of(t.at) }) }
			fade := deskEdgeFade()
			room := nui.Box().PassThrough(true).Style(s.Position(s.Absolute),
				s.Left(at(func(r ui.Rect) float32 { return r.X })), s.Top(at(func(r ui.Rect) float32 { return r.Y })),
				s.Width(at(func(r ui.Rect) float32 { return r.W })), s.Height(at(func(r ui.Rect) float32 { return r.H })))
			room.Children(func() {
				painted(nui.Box().PassThrough(true).Style(deskLayer).Draw(func(p *nui.Painter, r nui.Rect) {
					if !now || sc.shown > 0 {
						a.paintDeskMain(nPainter{p}, t.moved(r.X-t.at.X, r.Y-t.at.Y))
					}
				}))
			})
			room.Effect(fade)
			nui.Effect(func() {
				laid.rev.Get()
				standing := t.ink == nil
				fade.margin = nui.Point{Y: deskEdgeWidth(t.main.size) + 2}
				if standing {
					fade.margin = nui.Point{X: fade.margin.Y}
				}
				fade.set(t.off, t.run, standing)
				room.Repaint()
			})
		})
	})
}

// deskPill draws the capsule behind the lyrics, if their style has one, as
// wide and tall as they are. Lying, it goes from the line before's size to the
// new one's as the line changes, rather than jumping (#173): anchored to the
// side the lines line up by, grown downward.
func (a *app) deskPill(laid *live) {
	sc := &a.desk.scene
	w, h := nui.NewAnimated(sc.body.W, nui.Animation{}), nui.NewAnimated(sc.body.H, nui.Animation{})
	size := func() nui.Size { return nui.Size{Width: sc.body.W, Height: sc.body.H} }
	nui.Watch(from(laid, size), func(to, _ nui.Size) {
		var anim nui.Animation
		switch {
		case sc.vertical || a.settings.DeskStill || a.motion == motionOff:
			w.Jump(to.Width)
			h.Jump(to.Height)
			return
		case a.motion == motionFull:
			anim.Spring = nui.SpringOptions{Duration: deskSwapIn}
		default:
			anim.Duration = deskSwapLiteIn
		}
		w.Animate(to.Width, anim)
		h.Animate(to.Height, anim)
	})
	pill := nui.Box().PassThrough(true).Style(deskLayer).Draw(func(p *nui.Painter, layer nui.Rect) {
		if sc.pill.A == 0 {
			return
		}
		r, radius := sc.body, float32(20)
		if !sc.vertical {
			r.X += (r.W - w.Peek()) * a.deskAlign()
			r.W, r.H, radius = w.Peek(), h.Peek(), 26
		}
		r.X, r.Y = r.X+layer.X, r.Y+layer.Y
		nPainter{p}.Fill(r, sc.pill, min(radius, r.H/2))
	})
	nui.Effect(func() {
		laid.rev.Get()
		w.Get()
		h.Get()
		pill.Repaint()
	})
}

// deskHandle is what the lyrics are dragged by, all of their window under
// their tools. They move their window themselves, following the pointer on the
// screen, rather than handing it to the system to move as a title bar: the
// system keeps a window's top on the screen as it moves it, which kept lying
// lyrics deskToolsRoom off the screen's top, the room over them in their
// window (#109).
func (a *app) deskHandle(over func() bool) {
	e := nui.Box().Style(deskLayer, s.Cursor(func() s.CursorShape {
		if over() {
			return s.CursorGrab
		}
		return s.CursorDefault
	}))
	if runtime.GOOS == "linux" {
		// Let GTK start the compositor's move with the original button press.
		e.DragWindow()
		return
	}
	d := &a.desk.drag
	e.OnPointer(func(ev nui.PointerEvent) {
		switch ev.Kind {
		case nui.PointerPress:
			// The window there to move or not, as it is: none in tests.
			d.on = ev.Button == 0 && !a.settings.DeskLock && a.deskWin != nil && mygo.App.IsReady()
			if d.on {
				b := a.deskWin.Bounds()
				d.from, d.win = mygo.Screen.CursorScreenPoint(), mygo.Point{X: b.X, Y: b.Y}
			}
		case nui.PointerMove:
			if d.on && a.deskWin != nil {
				p := mygo.Screen.CursorScreenPoint()
				a.deskWin.SetPosition(d.win.X+p.X-d.from.X, d.win.Y+p.Y-d.from.Y)
			}
		case nui.PointerRelease, nui.PointerCancel:
			if d.on {
				d.on = false
				// Kept on the desktop, back under the others once let go.
				a.sinkDesk()
			}
		}
	})
}
