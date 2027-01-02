package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// How things move, the rest of the set begun at the top of ui_expand.go:
// what a hover turns, what a press does, what leaves, and what grows out of
// what opened it. A hover's colors and a press take these, never a number of
// their own (TestHoversTakeTheSet).
var (
	motionHover   = ui.Animation{Duration: 150 * time.Millisecond, Ease: motionEase} // a hover's colors
	motionPress   = ui.Snappy                                                        // a press, and its release
	motionLeave   = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseIn}  // what goes, quickly, as what replaces it comes
	motionPush    = ui.Animation{Spring: ui.SpringOptions{Duration: 450 * time.Millisecond}}
	motionLand    = ui.Animation{Spring: ui.SpringOptions{Duration: 300 * time.Millisecond}} // content arriving where its skeleton was
	motionFade    = ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond}} // what only fades, as motion is lite
	motionSwap    = ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond}} // what takes another's place, as a settings category
	settingsLeave = ui.Animation{Duration: 60 * time.Millisecond, Ease: ui.EaseIn}
	// A pane grows out of what opened it with a little give, as a sheet,
	// and goes back into it without.
	growOpen  = ui.Animation{Spring: ui.SpringOptions{Duration: 360 * time.Millisecond, Bounce: 0.12}}
	growQuick = ui.Animation{Spring: ui.SpringOptions{Duration: 300 * time.Millisecond, Bounce: 0.1}} // a pane a hover opens
	growClose = ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond}}
)

const (
	growGone  = 0.002 // a pane grown less than this is gone
	growFresh = time.Second
)

// motionKit is what the motion of the app keeps.
type motionKit struct {
	skeleton route      // the page whose skeleton showed last
	gear     ui.Element // the settings' gear, for the motion scene
	cards    int        // the cards made so far at once, which come in one after another
	cardsAt  time.Time  // when the last of them was
	comments time.Time  // when the comments last showed a skeleton, which what comes fades in over
	segAt    ui.Rect    // the segment chosen last, for what grows out of it (themeReveal)
	pressed  growKeep   // the control clicked last that may open a dialog: a menu's row, a chip, a settings button
	grows    map[string]*growKeep
}

// growKeep is what a pane growing out of what opened it keeps: what that
// was, as it opened it, and how tall the pane's content was.
type growKeep struct {
	from   ui.Rect
	radius float32
	at     time.Time // when from was noted
	use    bool      // whether the pane open, or going, flies from from
	h      float32
	shut   time.Time // when a press outside put it away
	opens  int       // how many times it opened
}

func (a *app) growKeep(key string) *growKeep {
	if a.mk.grows == nil {
		a.mk.grows = map[string]*growKeep{}
	}
	g := a.mk.grows[key]
	if g == nil {
		g = &growKeep{}
		a.mk.grows[key] = g
	}
	return g
}

// growFrom notes that el, rounded by radius, opens the pane key: the pane
// opening next grows out of it, and goes back into it.
func (a *app) growFrom(key string, el ui.Element, radius float32) {
	a.growFromRect(key, el.Bounds(), radius)
}

// pressFresh is how soon after a control is clicked a dialog opening takes
// it for what opened it (pressedFrom).
const pressFresh = 250 * time.Millisecond

// pressedFrom notes el, rounded by radius, as clicked, for a dialog it
// opens to fly out of it: the rows of menus, the chips of the lyrics, the
// buttons of the settings, which open dialogs through their actions.
func (a *app) pressedFrom(el ui.Element, radius float32) {
	a.mk.pressed = growKeep{from: el.Bounds(), radius: radius, at: time.Now()}
}

func (a *app) growFromRect(key string, r ui.Rect, radius float32) {
	g := a.growKeep(key)
	g.from, g.radius, g.at = r, radius, time.Now()
}

// growSource looks for what the pane key, opening, grows from: what opened
// it, if it was noted as it did; nothing, as for a shortcut, otherwise.
func (a *app) growSource(key string) *growKeep {
	g := a.growKeep(key)
	g.opens++
	g.use = g.from.W > 0 && g.from.H > 0 && time.Since(g.at) < growFresh
	if p := a.mk.pressed; !g.use && p.from.W > 0 && time.Since(p.at) < pressFresh {
		// Not noted as it opened: out of the control clicked just before,
		// which opened it, as a menu's row does.
		g.from, g.radius, g.at, g.use = p.from, p.radius, p.at, true
	}
	return g
}

// afterPaint runs fn once what the view is making has been on screen for a
// frame: motion that starts with a view slow to build would show most of
// itself gone by its first frame.
func afterPaint(fn func()) {
	n := 0
	ui.OnFrame(func(ui.Frame) bool {
		if n++; n < 2 {
			return true
		}
		fn()
		return false
	})
}

// A grown is a pane on its way out of what opened it, or back into it.
type grown struct {
	*growKeep
	key  string
	k    *ui.Animated // how far it has grown: 0 put away, 1 open, a little over on the way
	open func() bool  // whether it is open, or on its way back
	lite bool         // it only fades
}

// growing shows what fn makes, a pane, while open holds of the app's state
// and until it has gone back into what opened it.
func (a *app) growing(key string, open func() bool, opening ui.Animation, fn func(g *grown)) {
	open = now(open)
	shows, k := ui.NewSignal(false), ui.NewAnimated(0, opening)
	g := &grown{growKeep: a.growKeep(key), key: key, k: k, open: open}
	ui.Watch(open, func(is, was bool) {
		closing := growClose
		switch a.motion {
		case motionOff:
			if is && !was {
				a.growSource(key)
			}
			k.Jump(b2f(is))
			shows.Set(is)
			return
		case motionLite:
			opening, closing = motionFade, motionFade
		}
		if !is {
			k.Animate(0, closing)
			return
		}
		g.lite = a.motion == motionLite
		a.growSource(key)
		if !shows.Peek() {
			k.Jump(0)
			shows.Set(true)
			return // it sets out once it is on screen
		}
		k.Animate(1, opening)
	})
	ui.Watch(func() bool { return shows.Get() && !open() && k.Get() <= growGone }, func(gone, _ bool) {
		if gone {
			shows.Set(false)
		}
	})
	ui.Show(shows.Get, func() {
		if k.Peek() < 1 {
			afterPaint(func() {
				if open() {
					k.Animate(1, opening)
				}
			})
		}
		fn(g)
	})
}

// growSpec is where a pane grown out of what opened it goes.
type growSpec struct {
	// full is where it is, open, in window DIPs; with no height, as tall as
	// what it holds.
	full   func() ui.Rect
	guess  float32 // how tall it is before what it holds has been laid out
	radius float32
	onDark bool
	// solid has the pane be of the window's color, not glass, for one over
	// another pane, whose rows would read through a light glass.
	solid bool
	fill  func() s.Color // a solid pane's color, if not the window's
	back  func()         // what a press on it does while it goes, if anything
	// easeH eases the pane's height as its content's changes, for a pane
	// with no height of its own.
	easeH bool
	// up has the pane stand on the bottom of full, whose height it then
	// does not take: its height eases by its top edge, its content still.
	up bool
}

// growEase is how a pane takes to its new height.
var growEase = ui.Animation{Duration: 320 * time.Millisecond, Ease: nOutCubic}

// growPane builds the pane of g where it is, in an overlay: its glass going
// from what opened it to where it is open, k of the way, and holding its
// body, laid out where it is open, which fill fills; the glass uncovers it
// as it grows, and it clears from a blur. Put away, the body fades first and
// the glass goes back into what opened it, taking no presses on the way.
// It returns the glass, for presses outside it.
func (a *app) growPane(g *grown, sp growSpec, fill func(body ui.Element)) ui.Element {
	var body ui.Element
	tall := ui.NewSignal(g.h)
	height := tall.Get
	if sp.easeH && a.motion == motionFull {
		h := ui.NewAnimated(g.h, growEase)
		ui.Watch(tall.Get, func(v, was float32) {
			if was <= 0 || g.k.Peek() < 0.99 {
				h.Jump(v)
			} else {
				h.Set(v)
			}
		})
		height = h.Get
	}
	full := func() ui.Rect {
		r := sp.full()
		if r.H <= 0 || sp.up {
			bottom := r.Y + r.H
			if r.H = height(); r.H <= 0 {
				r.H = max(sp.guess, 40)
			}
			if sp.up {
				r.Y = bottom - r.H
			}
		}
		return r
	}
	rect := func() ui.Rect {
		full, from, k := full(), g.from, g.k.Get()
		if g.lite {
			return full
		}
		if !g.use || from.W <= 0 || from.H <= 0 {
			// From its own middle, a little smaller, as the panes did.
			from = ui.Rect{X: full.X + full.W*0.07, Y: full.Y + full.H*0.07, W: full.W * 0.86, H: full.H * 0.86}
		}
		return lerpRect(from, full, k)
	}
	shown := func() float32 {
		if g.lite {
			return 1
		}
		return accountShown(g.k.Get(), g.open())
	}
	shape := ui.Box().Style(s.Position(s.Absolute), s.Overflow(s.Clip), s.Radius(func() float32 { return lerp(g.radius, sp.radius, clamp01(g.k.Get())) }),
		s.Left(func() float32 { return rect().X }), s.Top(func() float32 { return rect().Y }),
		s.Width(func() float32 { return max(rect().W, 0) }), s.Height(func() float32 { return max(rect().H, 0) }),
		ui.LiveOpacity(func() float32 {
			if g.lite {
				return clamp01(g.k.Get())
			}
			// Out of the hover of what opened it, rather than at once.
			return smoothstep(0, 0.18, g.k.Get())
		})).
		// Still over what opened it, it leaves it the pointer: a click on
		// the button closes it, or mutes, rather than land on glass.
		PassThrough(func() bool { return g.k.Get() < 0.5 })
	if sp.solid {
		fill := sp.fill
		if fill == nil {
			fill = now(func() s.Color { return a.pal.bg })
		}
		covers(shape).Style(paneShade, s.Background(fill))
	} else {
		a.paneGrowing(shape, sp.onDark, func() float32 { r := full(); return min(r.W, r.H) })
	}
	shape.Children(func() {
		body = ui.Column().Style(s.Position(s.Absolute), s.Left(func() float32 { return full().X - rect().X }),
			s.Width(func() float32 { return full().W }), s.Height(func() s.Length {
				if h := sp.full().H; h > 0 && !sp.up {
					return s.Px(h)
				}
				return s.Auto
			}), ui.LiveOpacity(shown)).
			IgnoreInput(func() bool { return !g.open() })
		if sp.up {
			body.Style(s.Bottom(func() float32 { r, f := rect(), full(); return r.Y + r.H - f.Y - f.H }))
		} else {
			body.Style(s.Top(func() float32 { return full().Y - rect().Y }))
		}
		if !g.lite {
			body.Blur(func() float64 { return float64(max(1-shown(), 0) * 6) })
		}
		body.Children(func() { fill(body) })
		size := body.Size()
		ui.Watch(func() float32 { return size.Get().Height }, func(h, _ float32) {
			if h > 0 {
				g.h = h
				tall.Set(h)
			}
		})
		ui.Show(func() bool { return !g.open() }, func() {
			// Going, it takes the presses that would reach its rows, and
			// only those: what opened it, under it, takes its own.
			ui.Box().Style(fills).OnClick(func() {
				if sp.back != nil {
					sp.back()
				}
			})
		})
	})
	return shape
}

// growShut notes that a press outside put the pane key away: the click
// that follows, on what opened it, must not open it again.
func (a *app) growShut(key string) { a.growKeep(key).shut = time.Now() }

// growJustShut reports whether a press outside just put the pane key away.
func (a *app) growJustShut(key string) bool {
	return time.Since(a.growKeep(key).shut) < 300*time.Millisecond
}

// A popSpec is a pane beside what opens it: a popover, or a select's list.
type popSpec struct {
	key           string
	open          func() bool
	shut          func()      // a press outside, or Escape
	anchor        ui.Element  // what it is beside, and grows out of
	anchorR       float32     // its corners
	above         bool        // over the anchor, as from the player bar; else under it
	align         s.Alignment // along the anchor: s.Start, s.Center or s.End
	gap           float32
	width, radius float32
	height        func() float32 // nil, as tall as what it holds
	minDrop       float32        // scrollable select: stay below while at least this much fits
	guess         float32
	onDark, easeH bool
	opening       ui.Animation // growOpen, if left zero
}

// pop shows a pane beside what opens it, while open holds, inside the window
// and on the side with room for it.
func (a *app) pop(sp popSpec, fill func(body ui.Element, g *grown)) {
	if sp.opening.Duration == 0 && sp.opening.Spring == (ui.SpringOptions{}) {
		sp.opening = growOpen
	}
	l, c := here(), ui.Current()
	a.growing(sp.key, sp.open, sp.opening, func(g *grown) {
		if at := sp.anchor.Bounds(); at.W > 0 {
			g.from, g.radius, g.use = at, sp.anchorR, true
		}
		ui.Overlay(func() {
			const edge = 8
			above, chosen := sp.above, false
			full := func() ui.Rect {
				l.rev.Get()
				win, at := c.Size().Get(), sp.anchor.LayoutBounds()
				if at.W <= 0 {
					at = g.from
				}
				r := ui.Rect{W: sp.width, H: max(g.h, sp.guess)}
				if sp.height != nil {
					r.H = sp.height()
				}
				under, over := at.Y+at.H+sp.gap, at.Y-sp.gap-r.H
				roomBelow, roomAbove := max(win.Height-edge-under, 0), max(at.Y-sp.gap-edge, 0)
				if !chosen {
					// The side is chosen once, as it opens.
					if above {
						above = over >= edge || under+r.H > win.Height-edge
					} else if sp.minDrop > 0 {
						// Scrollable selects decide direction purely from viewport room,
						// never option count, so adjacent selects stay consistent.
						above = roomBelow < sp.minDrop && roomAbove > roomBelow
					} else {
						above = under+r.H > win.Height-edge && over > win.Height-under-r.H
					}
					chosen = r.H > 0
				}
				if sp.minDrop > 0 {
					if above {
						r.H = min(r.H, roomAbove)
					} else {
						r.H = min(r.H, roomBelow)
					}
					over = at.Y - sp.gap - r.H
				}
				if r.Y = under; above {
					r.Y = over
				}
				switch sp.align {
				case s.End:
					r.X = at.X + at.W - r.W
				case s.Center:
					r.X = at.X + (at.W-r.W)/2
				default:
					r.X = at.X
				}
				r.X = max(min(r.X, win.Width-r.W-edge), edge)
				r.Y = max(min(r.Y, win.Height-r.H-edge), edge)
				if sp.height == nil && !above {
					r.H = 0 // as tall as what it holds
				}
				return r
			}
			ui.Untrack(full) // choose the side before it is asked how it stands
			shape := a.growPane(g, growSpec{full: full, guess: sp.guess, radius: sp.radius, onDark: sp.onDark, easeH: sp.easeH, up: above && sp.height == nil},
				func(body ui.Element) { fill(body, g) })
			shut := func() {
				// A press on a menu over the pane is not one outside it: the
				// menu closes first, and the pane stays for what it chose.
				if g.open() && !a.menu.open {
					a.growShut(sp.key)
					sp.shut()
				}
			}
			shape.OnPressOutside(shut)
			escapes(shape, g.open, shut)
		})
	})
}

// escapes has Escape shut pane, over the page, while it is open: going, it
// leaves the key to what is under it.
func escapes(pane ui.Element, open func() bool, shut func()) {
	pane.Children(func() {
		ui.Show(open, func() { ui.Box().Style(s.Position(s.Absolute)).OverlayShortcut(0, ui.KeyEscape, shut) })
	})
}

// A came is where something comes in from: faded, and by a pose.
type came struct {
	x, y, scale float32
	fade        bool
}

// enters brings el in from from, as anim says, once it is on screen. It
// moves only by its pose, which paints without laying out.
func (a *app) enters(el ui.Element, from came, anim ui.Animation) {
	switch a.motion {
	case motionOff:
		return
	case motionLite:
		from = came{fade: from.fade}
		d := anim.Delay
		anim = motionFade
		anim.Delay = d
	}
	k := ui.NewAnimated(0, anim)
	afterPaint(func() { k.Set(1) })
	if from.fade {
		el.Style(ui.LiveOpacity(func() float32 { return clamp01(k.Get()) }))
	}
	if from.x != 0 || from.y != 0 || from.scale != 0 {
		el.Style(ui.LivePose(func() s.Transform {
			k := k.Get()
			t := s.Transform{X: from.x * (1 - k), Y: from.y * (1 - k)}
			if from.scale != 0 {
				t.Scale = lerp(from.scale, 1, k)
			}
			return t
		}))
	}
}

// sawSkeleton notes that the page showed its skeleton: its content fades
// in over where it was (loadedIn).
func (a *app) sawSkeleton() { a.mk.skeleton = a.route }

// loadedIn fades el, a part of a page's content, in over the skeleton it
// replaces, order of the parts after the first, a beat each: the title,
// then what is under it, then its buttons. A page whose content was there
// as it opened, as kept from before, shows it at once.
func (a *app) loadedIn(el ui.Element, order int) ui.Element {
	if a.mk.skeleton == a.route {
		anim := motionLand
		anim.Delay = time.Duration(order) * 40 * time.Millisecond
		a.enters(el, came{y: 4, fade: true}, anim)
	}
	return el
}

// pressTo sinks a row or a card to scale as it is pressed, and lets it
// spring back as it is let go: what the pointer holds answers it.
func (a *app) pressTo(scale float32) s.Attr {
	if a.motion != motionFull {
		return s.Attr{}
	}
	return s.Of(s.Pressed(s.Scale(scale)), ui.Animate(&ui.Transition{Pose: true, Colors: true, Animation: motionPress}))
}

// indexOrPlay is a song's number in its list, or, under the pointer, the
// play button in its place: the one shrinking and fading as the other
// grows in, as the play button turns to pause.
func (a *app) indexOrPlay(n func() string, hovered func() bool, ink, faint s.Color) {
	anim := motionPress
	switch a.motion {
	case motionLite:
		anim = motionHover
	case motionOff:
		anim = ui.Animation{Duration: time.Nanosecond}
	}
	h := ui.AnimateTo(func() float32 { return b2f(hovered()) }, anim)
	ui.Box().Style(s.Width(26), s.Height(18)).Children(func() {
		ui.Row().Style(fills, centered, ui.LiveOpacity(func() float32 { return 1 - clamp01(h.Get()) }),
			ui.LivePose(func() s.Transform { return s.Transform{Scale: 1 - 0.3*clamp01(h.Get())} })).Children(func() {
			ui.Text(n).Style(s.FontSize(13), s.FontFeatures("tnum"), s.TextColor(faint))
		})
		ui.Show(func() bool { return h.Get() > 0 }, func() {
			ui.Row().Style(fills, centered, ui.LiveOpacity(func() float32 { return clamp01(h.Get()) }),
				ui.LivePose(func() s.Transform { return s.Transform{Scale: 0.6 + 0.4*clamp01(h.Get())} })).Children(func() {
				ui.Icon(iconPlay).Style(square(13), s.TextColor(ink))
			})
		})
	})
}

// cardIn fades el, a card of a page's grid, in over the skeleton it
// replaces, a little after the card before it, as loadedIn does the parts
// of a page's head: the first dozen one after another, the rest with the
// twelfth.
func (a *app) cardIn(el ui.Element) ui.Element {
	if a.mk.skeleton == a.route {
		anim := motionLand
		anim.Delay = time.Duration(min(a.nextCard(), 12)) * 18 * time.Millisecond
		a.enters(el, came{y: 6, fade: true}, anim)
	}
	return el
}

// nextCard counts the cards made at once, from 0.
func (a *app) nextCard() int {
	if time.Since(a.mk.cardsAt) > 100*time.Millisecond {
		a.mk.cards = 0
	}
	a.mk.cardsAt = time.Now()
	a.mk.cards++
	return a.mk.cards - 1
}

// commentIn fades a comment in, a little after the one above it, as it
// comes in place of the comments' skeleton, or under the skeleton of more:
// only then, not as the comments show again with nothing loading.
func (a *app) commentIn(el ui.Element) {
	if time.Since(a.mk.comments) > 2*time.Second {
		return
	}
	anim := motionLand
	anim.Delay = time.Duration(min(a.nextCard(), 8)) * 30 * time.Millisecond
	a.enters(el, came{y: 6, fade: true}, anim)
}

// How a highlight that slides from one choice to the next, a segmented
// control's capsule or a select's row, rises into a lens of liquid glass on
// its way and lands as one with where it goes: Apple's lens, floating over
// what it crosses.
var (
	lensLiftUp   = ui.Animation{Spring: ui.SpringOptions{Duration: 160 * time.Millisecond}}
	lensLiftDown = ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond}}
	lensSlide    = ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.06}}
)

// lensLift is how far the highlight at pos, on its way to to, has risen into
// a lens: up as it is held or sets off, and down as it nears to, by how near
// it is, so that it is down as it gets there rather than float a moment
// after.
func lensLift(pos *ui.Animated, to func() float32, held func() bool) func() float32 {
	dist := func() float32 { return abs32(pos.Get() - to()) }
	lift := ui.NewAnimated(0, lensLiftUp)
	ui.Watch(func() bool { return held() || dist() > 0.02 }, func(up, _ bool) {
		if up {
			lift.Animate(1, lensLiftUp)
		} else {
			lift.Animate(0, lensLiftDown)
		}
	})
	return func() float32 {
		v := clamp01(lift.Get())
		if !held() {
			// Down before the spring's long last stretch, which would leave
			// it hanging there, half a lens, as it crept the last of the way.
			v = min(v, smoothstep(0.06, 0.5, dist()))
		}
		return v
	}
}

// liquidLens builds the lens over at, in its parent, lift of the way risen:
// grown by growW and growH of its width and height, centered on it, the
// app's liquid glass, the player bar's, clear in its middle, what is under
// it read through it, and bending it only at its rim, its shadow under it.
// It takes no presses. It is of Cloudy's first glass whichever look
// is chosen (settings.GlassLook): what it lies over is read through it.
func (a *app) liquidLens(at func() ui.Rect, lift func() float32, growW, growH float32) {
	ui.Show(func() bool { return lift() > 0.01 }, func() {
		r := func() ui.Rect {
			r, l := at(), lift()
			w, h := r.W*(1+growW*l), r.H*(1+growH*l)
			return ui.Rect{X: r.X - (w-r.W)/2, Y: r.Y - (h-r.H)/2, W: w, H: h}
		}
		ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(func() float32 { return r().X }), s.Top(func() float32 { return r().Y }),
			s.Width(func() float32 { return r().W }), s.Height(func() float32 { return r().H }), s.Radius(func() float32 { return r().H / 2 }),
			s.Shadow(func() []s.BoxShadow {
				l := lift()
				return []s.BoxShadow{{Y: 5 * l, Blur: 16 * l, Spread: -2, Color: s.RGBA(0, 0, 0, 0.16*l)}}
			}), ui.LiveOpacity(func() float32 { return smoothstep(0.05, 0.45, lift()) })).
			Material(barGlass{dark: a.pal.dark, clear: 1, bend: 0.18, surface: true, basis: ui.Untrack(at).H})
	})
}

// liquidOK reports whether highlights may rise into lenses: with full
// motion, and glass, as not saving power.
func (a *app) liquidOK() bool {
	return a.motion == motionFull && !a.settings.PowerSaver && !a.settings.opaque
}
