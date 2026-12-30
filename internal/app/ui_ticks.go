package app

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Every slider that sets a value, in the settings, the effects, the volume
// and the desktop lyrics' panel, is a scale of fine ticks, as a mixer's:
// those up to its value lit, rising round it, the more so under a hand. Two
// are not: the progress, which runs on by itself, and the equalizer's bands,
// which stand on their curve.

const (
	tickGap   = 4 // from one tick to the next, in DIPs: whole pixels at most scales
	tickInset = 3 // from a scale's end to its first tick, for the slider's padding
)

// tickRoom is how wide a scale is that fits in w with its ticks tickGap
// apart.
func tickRoom(w float32) float32 {
	return 2*tickInset + tickGap*float32(math.Floor(float64((w-2*tickInset)/tickGap)))
}

// ticks are a scale to draw.
type ticks struct {
	at, from  float32 // its value, from 0 to 1, and where the lit ones start
	mark      float32 // a taller tick, at its default; none at 0
	lift      float32 // how far it is raised, 0 at rest to 1 under a hand
	size      float32 // how tall its ticks are, 1 in a settings' row
	lit, rest s.Color
	upright   bool // from its foot up
}

func (t ticks) draw(p painter, r ui.Rect) {
	long := r.W - 2*tickInset
	if t.upright {
		long = r.H - 2*tickInset
	}
	n := max(10, int(math.Round(float64(long/tickGap))))
	if t.mark > 0 {
		// In tens, so that a default of so many tenths has its tick.
		n = max(10, int(math.Round(float64(n)/10))*10)
	}
	head := 15 + 8*t.lift
	tick := func(f, wide, tall float32, c s.Color) {
		if t.upright {
			p.Fill(ui.Rect{X: r.X + (r.W-tall)/2, Y: r.Y + r.H - tickInset - long*f - wide/2, W: tall, H: wide}, c, wide/2)
			return
		}
		p.Fill(ui.Rect{X: r.X + tickInset + long*f - wide/2, Y: r.Y + (r.H-tall)/2, W: wide, H: tall}, c, wide/2)
	}
	lo, hi := min(t.from, t.at), max(t.from, t.at)
	for i := range n + 1 {
		f := float32(i) / float32(n)
		off := float64((f - t.at) * long / tickGap)
		// The value's own tick, which stands where it is, takes the place of
		// the ones it covers.
		room := clamp01((float32(math.Abs(off))*tickGap - 1.6) / 1.4)
		if room == 0 {
			continue
		}
		tall, marked := float32(8), t.mark > 0 && math.Abs(float64(f-t.mark)) < 0.5/float64(n)
		if marked {
			tall = 12
		}
		// Never as tall as the value's, or there would be two of it.
		tall = min(tall+float32(math.Exp(-off*off/7))*(5+8*t.lift), head-2)
		c := t.rest
		if f >= lo && f <= hi {
			c = t.lit.Alpha(0.7)
		} else if marked {
			c = c.Mix(t.lit, 0.3)
		}
		tick(f, 2, tall*t.size, c.Alpha(room))
	}
	tick(t.at, 3, head*t.size, t.lit)
}

// tickHands is how far the ticks of el, a slider, are raised, and how far
// they have taken the accent's color, by the hand on it.
func tickHands(over, down func() bool) (lift, warm *ui.Animated) {
	lift = ui.AnimateTo(func() float32 {
		switch {
		case down():
			return 1
		case over():
			return 0.35
		}
		return 0
	}, ui.Snappy)
	return lift, ui.AnimateTo(func() float32 { return b2f(down()) }, motionHover)
}

// A tickSlider is a slider of v, from lo to 1 in hundredths. Dragged near its
// default it catches there, a double click takes it back there, and with
// Shift it moves a fifth as far as the pointer.
type tickSlider struct {
	label   string
	v       *float64
	lo, def float64
	size    float32
	off     bool
	unlit   func() bool // whether what it sets is off as a whole
	changed func()      // as it moves
	held    func(bool)  // as it is taken hold of and let go
}

func (a *app) tickSlider(o tickSlider) ui.Element {
	const catch, fine = 0.02, 0.2
	value := sliderValue(o.v)
	sl := ui.SliderBase(value, o.lo, 1, ui.SliderOptions{Step: 0.01}).FocusRing(false).Label(o.label).Disabled(o.off).
		Style(s.Height(32), s.PaddingX(tickInset))
	if !o.off {
		sl.Style(s.Cursor(s.CursorPointer))
	}
	span := 1 - o.lo
	put := func(v float64) {
		v = math.Round(max(o.lo, min(v, 1))*100) / 100
		value.Set(v)
		if v != *o.v {
			*o.v = v
			o.changed()
		}
	}
	// The base sets the value under the pointer, before or after this hears
	// of it: a drag's own is put in its place both times.
	dragging, twice, want := false, false, 0.
	// Where the pointer was last, and the value it has come to there: a press
	// goes to it, and from there it moves as far as the pointer, or finely.
	// That is neither rounded nor held in the range, so that a pointer gone
	// past an end finds its value again as it comes back.
	x0, v0 := float32(0), 0.
	sl.OnChange(func() {
		if dragging {
			put(want)
			return
		}
		put(value.Peek())
	})
	sl.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			dragging, twice, x0, v0 = true, ev.Clicks == 2, ev.X, *o.v
			if ev.Mods&ui.Shift == 0 {
				x0, v0 = tickInset, o.lo
			}
		case ui.PointerMove:
			if !dragging {
				return
			}
		default:
			dragging = false
			return
		}
		long := float64(max(sl.LayoutBounds().W-2*tickInset, 1))
		by, near := float64(ev.X-x0)/long*span, catch*span
		if ev.Mods&ui.Shift != 0 {
			by, near = by*fine, 0
		}
		x0, v0 = ev.X, v0+by
		want = v0
		if twice || math.Abs(want-o.def) <= near {
			want = o.def
		}
		put(want)
	})
	over, down := hovering(sl), pressing(sl)
	if o.held != nil {
		ui.Watch(down.Get, func(is, _ bool) { o.held(is) })
		ui.OnCleanup(func() {
			// Taken away under the hand, it is never let go.
			if down.Peek() {
				o.held(false)
			}
		})
	}
	lift, warm := tickHands(func() bool { return !o.off && (over.Get() || sl.FocusVisible()) }, down.Get)
	at := now(func() float32 { return float32((*o.v - o.lo) / span) })
	unlit := now(func() bool { return o.unlit != nil && o.unlit() })
	sl.Draw(drawn(func(p painter, r ui.Rect) {
		ink := popoverColors(a.pal.dark).ink
		t := ticks{at: at(), from: float32(max(0, -o.lo) / span), mark: float32((o.def - o.lo) / span), lift: lift.Get(), size: o.size,
			lit: ink.Mix(a.pal.accent, warm.Get()), rest: ink.Alpha(0.24)}
		if unlit() {
			t.lit = ink.Alpha(0.5)
		}
		t.draw(p, r)
	}))
	redrawn(sl, func() { at(); unlit(); lift.Get(); warm.Get() })
	return sl
}
