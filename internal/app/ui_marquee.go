package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A title too long for its room slides, as players show one: it waits a
// moment at its start, slides left until its end shows, waits, and slides
// back. It does so a few times after it first shows, and again whenever the
// pointer comes over it, rather than for ever, which would keep the window
// drawing frames for nothing.

const (
	marqueeHold   = 2500 * time.Millisecond // at either end
	marqueeSpeed  = 32                      // DIPs a second
	marqueeRounds = 3                       // there and back, each time it starts
)

type marqueeState struct {
	text  string
	start time.Time
	slide time.Duration // how long it takes to cross, last it was laid out
}

// marqueeLine is text on one line in the room it is given, sliding when it
// does not fit. key is whose place it keeps as it is made anew. The box is
// what to place and size; the label is the text, for what flies from it.
func (a *app) marqueeLine(key string, text func() string, size func() float32, weight int, spacing float32) (box, label ui.Element) {
	text, size = now(text), now(size)
	if a.more.marquees == nil {
		a.more.marquees = map[string]*marqueeState{}
	}
	face := func() s.Attr { return s.Of(s.FontSize(size()), s.FontWeight(weight), s.LetterSpacing(spacing)) }
	c, off := ui.Current(), ui.NewSignal(float32(0))
	box = ui.Box().Style(s.Shrink(1), s.MinWidth(0), s.Overflow(s.Clip))
	stop := func() {}
	var loop *ui.FrameLoop
	loop = ui.OnFrame(func(f ui.Frame) bool {
		stop()
		stop = func() {}
		at, t := time.Now(), ui.Untrack(text)
		st := a.more.marquees[key]
		if st == nil || st.text != t {
			st = &marqueeState{text: t, start: at}
			a.more.marquees[key] = st
		}
		room := box.LayoutBounds().W
		if room <= 0 {
			stop = c.After(100*time.Millisecond, loop.Start) // not laid out yet
			return false
		}
		run := c.ShapeText(t, s.Of(s.Font(c.Theme().Font), ui.Untrack(face)), 0).Width - room
		x, wait, moving := a.marqueeAt(st, at, run)
		off.Set(x)
		if wait > 0 {
			stop = c.After(wait, loop.Start)
		}
		return moving
	})
	size0 := c.Size()
	ui.Watch(func() [3]any { return [3]any{text(), size(), size0.Get()} }, func(_, _ [3]any) { loop.Start() })
	box.OnHover(func(in bool) {
		if st := a.more.marquees[key]; in && st != nil && a.marqueeDone(st, time.Now()) {
			st.start = time.Now()
			loop.Start()
		}
	})
	box.Children(func() {
		label = ui.Text(text).Style(s.Dynamic(face), s.NoWrap(true),
			ui.LivePose(func() s.Transform { return s.Transform{X: -off.Get()} }))
	})
	return box, label
}

// marqueeAt is how far a title run too long for its room has slid at now,
// and either how long until it slides on or that it is sliding.
func (a *app) marqueeAt(s *marqueeState, now time.Time, run float32) (off float32, wait time.Duration, moving bool) {
	if run <= 1 {
		return 0, 0, false
	}
	slide := time.Duration(float64(run) / marqueeSpeed * float64(time.Second))
	s.slide = slide
	if a.marqueeDone(s, now) {
		return 0, 0, false
	}
	round := 2*marqueeHold + 2*slide
	t := now.Sub(s.start) % round
	switch {
	case t < marqueeHold:
		return 0, marqueeHold - t, false
	case t < marqueeHold+slide:
		return run * float32(easeInOut(float64(t-marqueeHold)/float64(slide))), 0, true
	case t < 2*marqueeHold+slide:
		return run, 2*marqueeHold + slide - t, false
	}
	return run * float32(1-easeInOut(float64(t-2*marqueeHold-slide)/float64(slide))), 0, true
}

// marqueeDone reports whether a title has slid its rounds.
func (a *app) marqueeDone(s *marqueeState, now time.Time) bool {
	return now.Sub(s.start) >= marqueeRounds*(2*marqueeHold+2*s.slide)
}

func easeInOut(t float64) float64 {
	t = max(0, min(1, t))
	return t * t * (3 - 2*t)
}
