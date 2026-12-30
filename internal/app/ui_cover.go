package app

import (
	"slices"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"github.com/nya-owo/cloudy/internal/music"
)

// The cover of Now Playing is a thing to touch. It tilts toward the
// pointer in depth, a glare following the pointer over it as light over a
// card held up. Dragged or swiped across, it swings as it goes, and flung
// far enough it flies off: to the left for the next song, to the right
// for the one before, and the new cover comes in from the other side. A
// fling too weak springs back. Another song played by the buttons, the
// keys or the queue slides in the same way, the cover before sliding off.
// Asked for less motion, it neither tilts nor swings, and a song coming
// fades in over the one going.

// coverState is the cover as the pointer and the trackpad move it.
type coverState struct {
	slots *ui.Signal[[]*coverSlot] // the covers there are: that of what plays last, those going before it
	off   *ui.Signal[ui.Point]     // where the cover rests as it is dragged, from its place
	flung int                      // 1 flying off for the next song, -1 for the one before
	// A trackpad's swipe: how far it has gone, whether it was decided, the
	// momentum after it swallowed, and what lets it go once it rests.
	swipe   float32
	decided bool
	rest    func()
	// The song the cover shows, and where it is in the play order.
	track music.TrackKey
	at    int
}

// A coverSlot is the cover of a song as it comes, stays and goes.
type coverSlot struct {
	first bool    // it was there as the view opened
	from  float32 // where it comes in from, in its size
	flung bool    // it comes in after one flung off, from as far
	// going has it go off, to to in its size.
	going *ui.Signal[bool]
	to    float32
}

// glareSource paints the glare as the shadow of a point, grown by Core
// and blurred by Sigma, would be: the blur of a square Core from Center
// each way. It rounds the cover's corners itself, where a clip would be
// rasterized anew each frame the cover tilts in depth.
const glareSource = `package main

var Center vec2
var Core float
var Sigma float
var Alpha float

// erf approximates the error function, within 0.0002.
func erf(x float) float {
	x2 := x * x
	return sign(x) * sqrt(1.0-exp(-x2*(1.2732395+0.147*x2)/(1.0+0.147*x2)))
}

// spread is how much of a line of length 2*Core around 0, blurred, is at d.
func spread(d float) float {
	k := 0.70710678 / Sigma
	return 0.5 * (erf((d+Core)*k) - erf((d-Core)*k))
}

func Fragment(dst vec4, pos vec2) vec4 {
	d := pos - Center
	a := Alpha * spread(d.x) * spread(d.y)
	return vec4(a, a, a, a)
}
`

var glareShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(glareSource) })

// coverSwing is how the cover goes to rest, or off.
var coverSwing = ui.Animation{Spring: ui.SpringOptions{Duration: 480 * time.Millisecond, Bounce: 0.18}}

// coverSlide is how a cover slides in, or off, as the song changes.
var coverSlide = ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: 0.12}}

// swipeRest is how long a swipe is still before it is let go, for a
// trackpad that sends no momentum after it.
const swipeRest = 140 * time.Millisecond

// coversGoing is how many covers go off at once, at most, as songs are skipped.
const coversGoing = 4

// coverFar is how far a cover flies off, in its size.
const coverFar = 1.5

// npCover shows the cover of what plays, size across, which the pointer
// tilts, drags and flings.
func (a *app) npCover(v *npView, size func() float32) {
	cs, pl, c := &a.npCoverState, a.pl, ui.Current()
	*cs = coverState{slots: ui.NewSignalFunc([]*coverSlot(nil), nil), off: ui.NewSignal(ui.Point{}), rest: func() {}}
	// come puts the cover of what plays in, the one before going off, if it
	// did not fly off already.
	come := func(from float32, flung bool) {
		slots := cs.slots.Peek()
		last := len(slots) - 1
		slot := &coverSlot{first: last < 0, from: from, flung: flung, going: ui.NewSignal(false)}
		if flung {
			slots = slots[:last]
		} else if last >= 0 {
			slots[last].to = -from
			slots[last].going.Set(true)
		}
		// A window that draws nothing, minimized or hidden, moves nothing: the
		// covers going would all stay until it shows again.
		if n := len(slots) - coversGoing; n > 0 {
			slots = slots[n:]
		}
		cs.slots.Set(append(slices.Clone(slots), slot))
		cs.off.Set(ui.Point{})
		cs.flung, cs.track = 0, v.tr().Key()
		_, cs.at = pl.PlayOrder()
	}
	box := ui.Box().Style(square(size), s.Shrink(0), s.AlignSelf(s.Start))
	a.npSpot.cover = a.flown(box)
	box.Children(func() {
		ui.For(cs.slots, func(slot *coverSlot) *coverSlot { return slot }, func(slot *coverSlot) { a.npCoverSlot(slot, staying(v.tr), size, come) })
	})
	follow(func() music.TrackKey { return v.tr().Key() }, func(k, _ music.TrackKey) {
		switch {
		case len(cs.slots.Peek()) == 0:
			come(0, false)
		case k != cs.track:
			// Another song, not flung to, comes in from the side it is on in the
			// play order, and the cover before goes off the other way.
			order, at := pl.PlayOrder()
			from := float32(stepDir(cs.at, at, len(order))) * 0.5
			if ui.Untrack(c.Preferences).ReduceMotion {
				from = 0 // it only fades
			}
			come(from, false)
		}
	})
}

// npCoverSlot is one of the covers in the box of npCover: the last is the one
// the pointer moves.
func (a *app) npCoverSlot(slot *coverSlot, tr func() *music.Track, size func() float32, come func(from float32, flung bool)) {
	cs, pl, c := &a.npCoverState, a.pl, ui.Current()
	mine := func() bool { slots := cs.slots.Get(); return slots[len(slots)-1] == slot }
	shown, dragging := ui.NewSignal(ui.Point{}), ui.NewSignal(false)
	how := coverSlide
	if slot.flung {
		how = coverSwing
	}
	coming := ui.NewAnimated(b2f(slot.first), how)
	coming.Set(1)
	out := ui.AnimateTo(func() float32 { return b2f(slot.going.Get()) }, coverSlide)
	fling := func(dir int) ui.Point {
		cs.flung = dir
		return ui.Point{X: -float32(dir) * coverFar * ui.Untrack(size)}
	}
	wrap := ui.Box().Style(fills).Label(func() string {
		if mine() {
			return "专辑封面"
		}
		return ""
	}).IgnoreInput(func() bool { return !mine() })
	a.coverContext(wrap, tr)
	wrap.Draggable(cs.off, ui.DraggableOptions{
		Axis: s.Horizontal,
		Snap: func(p ui.Point) ui.Point {
			switch size := ui.Untrack(size); {
			case p.X < -size*0.4:
				return fling(1)
			case p.X > size*0.4:
				return fling(-1)
			}
			return ui.Point{}
		},
		Animation: coverSwing,
		Dragging:  dragging,
		Shown:     shown,
	})
	// Two fingers swiping across the trackpad move it as a drag does.
	letGo := func() {
		size := ui.Untrack(size)
		switch {
		case cs.swipe < -size*0.3:
			cs.off.Set(fling(1))
		case cs.swipe > size*0.3:
			cs.off.Set(fling(-1))
		default:
			cs.off.Set(ui.Point{})
		}
		cs.swipe, cs.decided = 0, true
	}
	wrap.OnScroll(func(ev ui.ScrollEvent) bool {
		if !ev.Precise || cs.flung != 0 {
			return false
		}
		cs.rest()
		if ev.Momentum {
			if cs.swipe != 0 {
				letGo()
			}
			return cs.decided
		}
		if cs.swipe == 0 && abs32(ev.DX) <= abs32(ev.DY) {
			return false
		}
		cs.decided = false
		cs.swipe -= ev.DX
		cs.off.Set(ui.Point{X: rubber(cs.swipe, ui.Untrack(size))})
		cs.rest = c.After(swipeRest, letGo)
		return true
	})
	// A tap, which a drag never is, closes the view, as the chevron does.
	wrap.OnClick(func() {
		if cs.flung == 0 && cs.swipe == 0 {
			a.nowPlaying = false
		}
	})
	ui.Watch(func() bool { return mine() && abs32(shown.Get().X) >= coverFar*size()*0.97 }, func(gone, _ bool) {
		if !gone || cs.flung == 0 {
			return
		}
		// Gone: the next cover comes in from the other side.
		dir := cs.flung
		if dir > 0 {
			pl.Next()
		} else {
			pl.Prev()
		}
		come(float32(dir)*coverFar, true)
	})
	ui.Watch(func() bool { return out.Get() == 1 }, func(gone, _ bool) {
		if gone {
			cs.slots.Set(slices.DeleteFunc(slices.Clone(cs.slots.Peek()), func(o *coverSlot) bool { return o == slot }))
		}
	})

	// It tilts toward the pointer, and swings as it is dragged.
	at := ui.NewSignal(ui.Point{})
	hovered := ui.NewSignal(false)
	wrap.OnHover(func(in bool) {
		if in {
			// It may come in under a pointer that rests.
			r := wrap.LayoutBounds()
			at.Set(subPoint(a.pointer, ui.Point{X: r.X, Y: r.Y}))
		}
		hovered.Set(in)
	})
	wrap.OnPointerMove(func(x, y float32) {
		at.Set(ui.Point{X: x, Y: y})
		// The window's own handler does not hear the moves this one does.
		r := wrap.LayoutBounds()
		a.pointer = ui.Point{X: r.X + x, Y: r.Y + y}
	})
	over := func() bool { return hovered.Get() && !a.npFlying() }
	still := func() bool { return c.Preferences().ReduceMotion }
	tilt := ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond, Bounce: 0.2}}
	toward := func(p float32) float32 {
		if !over() || dragging.Get() || still() {
			return 0
		}
		return clamp1(p/size()*2 - 1)
	}
	ry := ui.AnimateTo(func() float32 {
		swing := clamp1(shown.Get().X/size()) * 16
		if still() {
			swing = 0
		}
		return toward(at.Get().X)*7 + swing
	}, tilt)
	rx := ui.AnimateTo(func() float32 { return -toward(at.Get().Y) * 7 }, tilt)
	shine := easedOn(over, ui.Animation{Duration: 300 * time.Millisecond})
	gx := ui.AnimateTo(func() float32 { return at.Get().X }, tilt)
	gy := ui.AnimateTo(func() float32 { return at.Get().Y }, tilt)
	// The cover breathes: smaller while paused, a little nearer under
	// the pointer. On its way back to the bar it stays as it was.
	last := float32(1)
	scale := eased(func() float32 {
		if a.npFlying() && !a.npShown() {
			return last
		}
		last = 1
		if !pl.Playing() {
			last = 0.88
		}
		if over() {
			last *= 1.02
		}
		return last
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}})
	pose := func() discPose {
		return discPose{tilt: ui.Point{X: rx.Get(), Y: ry.Get()}, glare: ui.Point{X: gx.Get(), Y: gy.Get()}, shine: shine.Get(), scale: scale.Get()}
	}
	a.npSpot.pose, a.npSpot.radius = pose, 14

	wrap.Style(s.Cursor(s.CursorGrab), ui.LiveOpacity(func() float32 {
		// Flying off, it fades.
		flown := min(abs32(shown.Get().X)/(coverFar*size()), 1)
		in := float32(1)
		if !slot.flung {
			in = clamp01(coming.Get())
		}
		return (1 - 0.85*flown) * in * (1 - clamp01(out.Get()))
	}), ui.LivePose(func() s.Transform {
		in, gone := coming.Get(), out.Get()
		t := s.Transform{X: size() * (slot.from*(1-in) + slot.to*gone), Scale: 1 - 0.08*gone}
		if !slot.flung {
			t.Scale *= lerp(0.92, 1, in)
		}
		return t
	}))
	big := a.picture(coverOf{url: func() string { return tr().Album.ImageURL }, px: just(600)})
	in := nArtIn(func() bool { return big.Get() != nil })
	// The bar's holds its place, for the flight to land on, until the
	// larger one comes in over it.
	small := now(func() *ui.Bitmap { return bitmap(a.art.peek(sizedImage(tr().Album.ImageURL, 120))) })
	wrap.Children(func() {
		ui.Box().Style(fills, s.Radius(14), s.Background(func() s.Color {
			if in.Get() < 1 && small() == nil {
				return white.Alpha(0.08)
			}
			return white.Alpha(0)
		}), s.Shadow(func() []s.BoxShadow {
			// During a flight one independent shadow follows both images.
			if a.npFlying() {
				return nil
			}
			return []s.BoxShadow{coverShadow}
		}), ui.LivePose(func() s.Transform {
			t := s.Transform{Scale: scale.Get()}
			if x, y := rx.Get(), ry.Get(); abs32(x)+abs32(y) > 0.05 {
				// In depth only while tilted: flat, it draws as an image does.
				t.RotateX, t.RotateY, t.Perspective = x, y, 900
			}
			return t
		})).Children(func() {
			ui.Show(func() bool { return in.Get() < 1 }, func() { artImage(small, 14, nil) })
			artImage(big.Get, 14, in)
			coverGlare(func() (ui.Point, float32, float32) { return ui.Point{X: gx.Get(), Y: gy.Get()}, 14, shine.Get() })
		})
	})
}

// coverGlare lights its parent, a cover, by glare: where its middle is, how
// round the cover's corners are and how bright it shows, 0 not at all.
func coverGlare(glare func() (at ui.Point, radius, shine float32)) {
	box := ui.Box().PassThrough(true).Style(fills)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		at, radius, shine := glare()
		if shine < 0.01 {
			return
		}
		glareShader().Draw(p, r, shader.Options{Radius: radius, Uniforms: map[string]any{
			"Center": [2]float32{at.X, at.Y}, "Core": r.W * 0.16, "Sigma": r.W * 0.225, "Alpha": 0.26 * shine,
		}})
	})
	ui.Effect(func() { glare(); box.Repaint() })
}

// stepDir tells which way the play order went from from to to, of n
// songs: 1 on, -1 back, around its end as Next and Prev go.
func stepDir(from, to, n int) int {
	switch {
	case n > 2 && from == n-1 && to == 0:
		return 1
	case n > 2 && from == 0 && to == n-1:
		return -1
	case to < from:
		return -1
	}
	return 1
}

// rubber holds a swipe's travel back past where it would fling, as a
// drag past an edge.
func rubber(d, size float32) float32 {
	return ui.Rubberband(d, -size*0.5, size*0.5, size)
}

func clamp1(v float32) float32 { return max(-1, min(v, 1)) }
