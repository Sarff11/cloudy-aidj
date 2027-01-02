package app

import (
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Now Playing grows calm while it is left alone: the pointer still for
// npCalmStill, or out of the window for npCalmAway. The controls fade away,
// but the play button, and those of them that take room in the cover's
// column fold up, so the cover grows into it; the pointer moving, or a
// touch, brings them back. Nothing calms while something is held or open.

const (
	npCalmStill = 3 * time.Second
	npCalmAway  = 1200 * time.Millisecond
	// npCalmLook is how often it looks where the pointer is while awake:
	// what lies over the view, as the lyrics, hears the moves in its place,
	// and one found only once the wait is over would have it wait anew.
	npCalmLook = 500 * time.Millisecond
)

// npCalmState follows the pointer over Now Playing.
type npCalmState struct {
	at    mygo.Point // the pointer on the screen
	calm  bool       // calm, or growing so
	moved time.Time  // the pointer last moved, came in or went out
	wake  func()     // has it awake for a while again
	// heights is how tall what is in the cover's column came out, last laid
	// out awake.
	heights npHeights
	headH   float32 // how tall the head over the lyrics did, tall
	// cardA and cardC are whether the cover went beside the title last,
	// awake and calm.
	cardA, cardC bool
}

// npCalmness is how calm Now Playing is, 0 to 1, animated, for root, the
// view.
func (a *app) npCalmness(root ui.Element) func() float32 {
	c, l, st := ui.Current(), here(), &a.more.npCalm
	k, stop := ui.NewAnimated(0, ui.Animation{}), func() {}
	st.calm, st.moved, st.at = false, c.Now(), npCursor()
	look := func() {
		stop()
		stop = func() {}
		wait, p := npCalmAway, npCursor()
		if a.npPointer {
			wait = npCalmStill
			if p != st.at {
				// Moved since it last looked, also over what hears the
				// pointer's moves in the view's place, as the cover.
				st.moved = c.Now()
			}
		}
		st.at = p
		calm := a.settings.NpCalm && !a.npBusy() && a.pl.Current() != nil && a.npPane != paneWall
		if left := wait - c.Now().Sub(st.moved); calm && left > 0 {
			calm = false
			if a.npPointer {
				left = min(left, npCalmLook)
			}
			stop = c.After(left, func() {}) // and look again
		}
		if calm == st.calm {
			return
		}
		st.calm = calm
		// Calming is slow and even, nothing in a hurry; waking is quicker, for
		// the controls to be there as soon as they are wanted, but not abrupt.
		anim := ui.Animation{Duration: 1100 * time.Millisecond, Ease: npCalmEase}
		if !calm {
			anim = ui.Animation{Duration: 800 * time.Millisecond, Ease: npWakeEase}
		}
		if a.motion == motionOff {
			k.Jump(b2f(calm))
		} else {
			k.Animate(b2f(calm), anim)
		}
		l.changed()
	}
	st.wake = func() {
		st.moved = c.Now()
		look()
	}
	ui.Watch(l.rev.Get, func(_, _ int) { look() })
	// Resizing the window is being busy with it too: the pointer is on its
	// edge, out of the view, and the column calming as it is dragged made
	// the dragging stutter.
	ui.Watch(c.Size().Get, func(_, _ ui.Size) { st.wake() })
	// Out of the window the pointer moves over other apps, which is no
	// sign of anyone wanting the controls: only going in or out counts.
	root.OnHover(func(in bool) {
		a.npPointer = in
		st.wake()
	})
	root.OnPointerMove(func(_, _ float32) {
		// The view moving under a pointer that stays is no move of it: it
		// looks where that is. Awake, it only takes down the time, which
		// the look on its way reads.
		if st.calm {
			look()
		} else if p := npCursor(); p != st.at {
			st.at, st.moved = p, c.Now()
		}
	})
	return k.Get
}

// npCalmEase starts and ends gently; npWakeEase starts sooner, for the
// controls to answer the pointer, but not with the jump of motionEase,
// whose first frames did most of the way (the layout, which follows only
// part of the curve, went in a tenth of a second).
var (
	npCalmEase = ui.CubicBezier(0.45, 0, 0.2, 1)
	npWakeEase = ui.CubicBezier(0.3, 0, 0.15, 1)
)

// npCalmFade is how far the controls have faded at calmness k: they are
// gone by its middle, before anything moves much.
// The calmness is eased already: these take their part of it as it is,
// for a second ease on top would hurry its middle.
func npCalmFade(k float32) float32 { return clamp01(k / 0.5) }

// npCalmLay is how far the layout has gone to its calm one at calmness k:
// it starts once the controls are mostly faded, so nothing moves while it
// can still be read.
func npCalmLay(k float32) float32 { return clamp01((k - 0.2) / 0.8) }

// npCalmCover lies over a calm Now Playing, under its top strip (which
// drags the window), with no pointer: the pointer over a button or a line
// of lyrics took theirs, a hand, and stayed. The first press or wheel
// on it wakes the view, and does nothing else: what was under it is
// faded and may not be where it looks.
func (a *app) npCalmCover(v *npView) {
	st := &a.more.npCalm
	when(func() bool { return st.calm && a.npPointer }, func() {
		ui.Box().Style(fills, s.Top(topBar()), s.Cursor(s.CursorNone)).
			OnPress(func(bool) { st.wake() }).
			OnScroll(func(ui.ScrollEvent) bool {
				st.wake()
				return true
			})
	})
}

// npBusy reports whether something in Now Playing is in use: a menu, a
// dialog or a popover open, or the progress held.
func (a *app) npBusy() bool {
	return a.menu.open || a.npScrub.held || a.npScrub.active || a.more.queue.open || a.npCommentsOut()
}

// npLetsThrough reports whether the pointer goes through what fades as Now
// Playing calms, calm how far it has: once mostly gone, for a first touch
// to wake the view rather than press what was there. Waking, it presses
// from the start: the pointer that woke it came for it.
func (a *app) npLetsThrough(calm float32) bool {
	return a.more.npCalm.calm && npCalmFade(calm) > 0.5
}

// npFade fades e as Now Playing calms, calm how far it has, and lets the
// pointer through it once mostly gone (npLetsThrough).
func (a *app) npFade(e ui.Element, calm func() float32) ui.Element {
	return e.Style(ui.LiveOpacity(func() float32 { return 1 - npCalmFade(calm()) })).
		IgnoreInput(func() bool { return a.npLetsThrough(calm()) })
}

// npFold is a piece of the cover's column that folds up as Now Playing
// calms, fading as it goes: as tall as body is, open, and none at all once
// calm. It returns what it folds, as tall as it is open.
func (a *app) npFold(calm func() float32, body func()) ui.Element {
	var open ui.Element
	a.npFade(ui.Box(), calm).Style(s.Shrink(0), s.Overflow(func() s.OverflowMode {
		if calm() > 0 {
			// Clipped only as it folds: awake, what stands out of it shows
			// whole, as the volume's percent over its slider and the
			// quality's badge, taller than its row.
			return s.ClipY
		}
		return s.Visible
	}), s.Height(func() s.Length {
		if calm() == 0 {
			return s.Auto
		}
		return s.Px(open.Size().Get().Height * (1 - npCalmLay(calm())))
	})).Children(func() { open = ui.Column().Style(s.Shrink(0)).Children(body) })
	return open
}

// npCursor is where the pointer is on the screen; tests, with no app
// running to ask, replace it.
var npCursor = func() mygo.Point { return mygo.Screen.CursorScreenPoint() }

// npFadeBar fades the scroll bar of scroll as Now Playing calms, calm how
// far it has, and keeps it away while calm.
func npFadeBar(scroll ui.Element, calm func() float32) {
	npFadeBarWhen(scroll, calm, nil)
}

// npFadeBarWhen fades the scroll bar of scroll as Now Playing calms and
// shows it only while allow reports true (so automatic lyric scrolling does
// not flash the bar unless the pointer is hovering or scrolling with the
// wheel).
func npFadeBarWhen(scroll ui.Element, calm func() float32, allow func() bool) {
	c := ui.Current()
	type barState struct {
		gone float32
		show bool
	}
	read := func() barState {
		gone := float32(0)
		if calm != nil {
			gone = npCalmFade(calm())
		}
		show := true
		if allow != nil {
			show = allow()
		}
		return barState{gone: gone, show: show}
	}
	apply := func(cur barState) {
		var st ui.ScrollbarStyle
		if cur.gone > 0 || !cur.show {
			full := st.Resolve(c.Theme())
			st.Active = full.Active.Alpha(1 - cur.gone)
			if cur.show {
				st.Track, st.Thumb, st.Hover = full.Track.Alpha(1-cur.gone), full.Thumb.Alpha(1-cur.gone), full.Hover.Alpha(1-cur.gone)
			} else {
				// Keep scroll bars enabled while awake so dragging the thumb
				// past the container's edges never aborts the drag; hide the
				// idle and hovered bar so automatic lyric scrolling does not
				// flash it.
				st.Track, st.Thumb, st.Hover = s.Transparent, s.Transparent, s.Transparent
			}
		}
		scroll.ScrollbarStyle(st).Scrollbars(cur.gone < 1)
	}
	apply(ui.Untrack(read))
	ui.Watch(read, func(cur, _ barState) { apply(cur) })
}
