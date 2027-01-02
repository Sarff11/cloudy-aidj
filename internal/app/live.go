package app

import (
	"time"
	"unsafe"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The app's state is plain fields, on the main thread, and a view runs once.
// A live joins them: what is read through it, by from or now, is read again
// at each redraw and after each event the window handled, and only what came
// out different is laid out or painted. So a view reads the state in the
// functions it gives its elements, never in its own body:
//
//	ui.Text(now(func() string { return a.title }))
//	when(func() bool { return a.open }, a.panel)
//	by(func() route { return a.route }, a.page)

// live is one window's follower of the app's state. Main thread only.
type live struct {
	rev *ui.Signal[int]
	// before runs ahead of what is read again: what the views share, as the
	// colors, worked out once.
	before func()
}

func newLive() *live { return &live{rev: ui.NewSignal(0).OwnedWrite()} }

// changed has everything read through l read again. A nil live, of a window
// whose view has not run, reads it all as it runs.
func (l *live) changed() {
	if l == nil {
		return
	}
	if l.before != nil {
		l.before()
	}
	l.rev.Set(l.rev.Peek() + 1)
}

// lives are the followers of the windows there are.
var lives = map[*ui.Context]*live{}

// livesIn has the window whose view runs follow the app through l, and look
// again after each event it handled.
func livesIn(l *live) {
	c := ui.Current()
	lives[c] = l
	c.OnHandled(l.changed)
	ui.OnCleanup(func() { delete(lives, c) })
}

// here is the follower of the window whose view runs. One that has none yet,
// as in a test of a part of the app, gets its own.
func here() *live {
	c := ui.Current()
	if lives[c] == nil {
		livesIn(newLive())
	}
	return lives[c]
}

// from is fn, followed: a value of the app's state for an attribute, a text
// or a memo.
func from[T any](l *live, fn func() T) func() T {
	return func() T {
		l.rev.Get()
		return fn()
	}
}

// now is fn followed in the window whose view runs: what an element made
// there takes for something the app's state says.
func now[T any](fn func() T) func() T { return from(here(), fn) }

// when shows then while cond holds of the app's state, and otherwise, if
// given, while it does not.
func when(cond func() bool, then func(), otherwise ...func()) {
	ui.Show(now(cond), then, otherwise...)
}

// by makes what fn makes for key anew as key changes, and only then: what fn
// reads of the state in its body is as it was when key came.
func by[K comparable](key func() K, fn func(K)) { ui.DynamicOn(now(key), fn) }

// follow runs fn with a value of the app's state as it changes, and as it is
// now: what the interface does outside itself.
func follow[T comparable](value func() T, fn func(v, was T)) { ui.Watch(now(value), fn) }

// A listID tells a slice from another put in its place: a list that is made
// anew when its slice is replaced or grows is by a listID. What changes
// inside its items is read by their rows.
type listID struct {
	at unsafe.Pointer
	n  int
}

func sliceID[T any](items []T) listID {
	return listID{unsafe.Pointer(unsafe.SliceData(items)), len(items)}
}

// each makes a row for each of items, all anew as the slice is replaced. The
// rows of a long list are ui.List's instead.
func each[T any](items func() []T, row func(i int, item *T)) {
	by(func() listID { return sliceID(items()) }, func(listID) {
		list := items()
		for i := range list {
			row(i, &list[i])
		}
	})
}

// said is v, a value or what gives one, as a function.
func said[T comparable](v any) func() T {
	switch v := v.(type) {
	case T:
		return func() T { return v }
	case func() T:
		return v
	case *ui.Signal[T]:
		return v.Get
	case *ui.Memo[T]:
		return v.Get
	}
	panic("app: said of another type")
}

// inkOf is v, a color or what gives one, as a function.
func inkOf[V s.ColorValue](v V) func() s.Color { return said[s.Color](v) }

// hovering is whether the pointer is over el.
func hovering(el ui.Element) *ui.Signal[bool] {
	in := ui.NewSignal(false)
	el.OnHover(in.Set)
	return in
}

// pressing is whether el is pressed.
func pressing(el ui.Element) *ui.Signal[bool] {
	down := ui.NewSignal(false)
	el.OnPress(down.Set)
	return down
}

// eased is a number of the app's state, on its way to each new value as anim
// says.
func eased(to func() float32, anim ui.Animation) *ui.Animated { return ui.AnimateTo(now(to), anim) }

// easedOn is a 0 or a 1, whether on holds, on its way.
func easedOn(on func() bool, anim ui.Animation) *ui.Animated {
	return eased(func() float32 { return b2f(on()) }, anim)
}

// inkTo is a color on its way to each new one.
func inkTo(to func() s.Color, anim ui.Animation) *ui.AnimatedColor {
	return ui.AnimateColorTo(now(to), anim)
}

// ticking counts up every d while on holds, for what reads the clock. A wait
// begun goes on as the state is read again, unless d says another by then:
// begun anew each time, one of 30 s never ended while a song played, whose
// time has the state read again each second.
func ticking(d func() time.Duration, on func() bool) func() int {
	type wait struct {
		n  int
		on bool
		d  time.Duration
	}
	l, c, n := here(), ui.Current(), ui.NewSignal(0)
	var begun wait
	stop := func() {}
	ui.Effect(func() {
		l.rev.Get()
		w := wait{n: n.Get(), on: on()}
		if w.on {
			w.d = d()
		}
		if w == begun {
			return
		}
		begun = w
		stop()
		stop = func() {}
		if w.on {
			stop = c.After(w.d, func() { n.Set(n.Peek() + 1) })
		}
	})
	return n.Get
}

// saidText is said, of words.
func saidText(v any) func() string { return said[string](v) }

// redrawn has el, which draws itself, drawn again as what reads reads changes:
// a drawing follows no signal by itself.
func redrawn(el ui.Element, reads func()) {
	l := here()
	ui.Effect(func() {
		l.rev.Get()
		reads()
		el.Repaint()
	})
}

// redrawnAs is redrawn for a drawing that what reads gives says in full: it
// is drawn again only as that comes out different, not at each event the
// window handled. What draws into a bitmap (Element.Cache) takes this one, or
// the pointer moving anywhere has the bitmap made anew.
func redrawnAs[K comparable](el ui.Element, reads func() K) {
	is := ui.NewMemo(now(reads))
	ui.Effect(func() {
		is.Get()
		el.Repaint()
	})
}

// panicStub marks a function not written yet for this engine.
func panicStub() {}

// typed is the string at gives, a field's text, as a signal: typed in, the
// app has it at once; set by the app, the field shows it.
func (a *app) typed(at func() *string) *ui.Signal[string] {
	v := ui.NewSignal(*at())
	follow(func() string { return *at() }, func(is, _ string) { v.Set(is) })
	ui.Watch(v.Get, func(is, was string) {
		if p := at(); *p != is {
			*p = is
			a.redraw()
		}
	})
	return v
}
