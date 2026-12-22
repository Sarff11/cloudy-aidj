package app

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

// Through a long break in the singing, its intro or an interlude, the Now
// Playing lyrics hold three dots where the next line will come, lighting
// one after another and full as it begins, when they close up and give it
// their place (#428). The stage has its own (interlude): the breaks are the
// same.

const (
	interludeLeast  = 4 * time.Second // the shortest break the dots show in
	interludeAfter  = time.Second     // after the line before ends, they come
	interludeGap    = 6               // the gap between the lines (timedLines)
	interludeBreath = 1300 * time.Millisecond
)

// interludeAfterLine returns the break after line cur, -1 for before the
// first, as the line it comes before and when the dots show through it,
// or next -1 for no break long enough.
func interludeAfterLine(lines []lyrics.Line, cur int) (next int, from, to time.Duration) {
	if len(lines) == 0 {
		return -1, 0, 0
	}
	if cur < 0 {
		if lines[0].At >= interludeLeast {
			return 0, 0, lines[0].At
		}
		return -1, 0, 0
	}
	if cur+1 >= len(lines) {
		return -1, 0, 0
	}
	end := max(lines[cur].End, lines[cur].At)
	if to := lines[cur+1].At; to-end > interludeLeast {
		return cur + 1, end + interludeAfter, to
	}
	return -1, 0, 0
}

// interludeDot is how wide each dot is, by the lines' type.
func interludeDot(st linesStyle) float32 {
	return min(18, max(10, st.size*0.48))
}

// interludeHeight is the height the dots take among the lines, open.
func interludeHeight(st linesStyle) float32 {
	return interludeDot(st) + 28
}

// interludeLit is how far dot i is lit, 0 to 1, progress through the break.
func interludeLit(progress float32, i int) float32 {
	return clamp01(progress*3 - float32(i))
}

// interludeDots are the dots through a break from from to to, open while on
// and closing up after: st is how the lines around them are set, and place
// where they show, as a line is placed.
func (a *app) interludeDots(on func() bool, from, to time.Duration, pos func() time.Duration, st func() linesStyle, place func() (s.Transform, float32)) {
	opening := ui.Animation{Duration: 420 * time.Millisecond, Ease: motionEase}
	switch a.motion {
	case motionLite:
		opening.Duration = 220 * time.Millisecond
	case motionOff:
		opening.Duration = time.Millisecond
	}
	open := ui.AnimateTo(func() float32 { return b2f(on()) }, opening)
	ui.Show(func() bool { return on() || open.Get() > 0.01 }, func() {
		// Their room grows from nothing, the gap after them with it: none
		// left as they go, the line after them does not jump.
		space := func() float32 { return open.Get() * (interludeHeight(st()) + interludeGap) }
		row := ui.Row().PassThrough(true).Style(s.Shrink(0), s.Height(func() float32 { return max(0, space()-interludeGap) }), s.MarginTop(func() float32 { return min(0, space()-interludeGap) }),
			ui.LivePose(func() s.Transform {
				at, _ := place()
				at.Scale *= 0.6 + 0.4*open.Get()
				return at
			}),
			ui.LiveOpacity(func() float32 {
				_, light := place()
				if st().quiet {
					// Under a hot comment, with the lines.
					light *= quietFaded
				}
				return light * open.Get()
			}))
		// They breathe, all together, while the song plays.
		breathing := easedOn(func() bool { return a.motion == motionFull && on() && a.pl.Playing() }, ui.Animation{Duration: interludeBreath, Ease: ui.EaseInOut})
		redrawn(row, func() { st(); on(); breathing.Get() })
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			st, on := ui.Untrack(st), ui.Untrack(on)
			progress := float32(1)
			if on {
				progress = clamp01(float32((pos() - from).Seconds() / (to - from).Seconds()))
			}
			if on && a.pl.Playing() {
				p.AnimationFrameRate(a.sweepRate())
			}
			phase := float64(p.Now().UnixMilli()%(2*interludeBreath.Milliseconds())) / float64(interludeBreath.Milliseconds())
			breath := 1 + breathing.Peek()*(0.03+0.09*float32(math.Cos(phase*math.Pi)))
			dot := interludeDot(st)
			step := dot * 1.9
			x := r.X + 12 + dot/2
			if st.center {
				x = r.X + r.W/2 - step
			}
			for i := range 3 {
				lit := interludeLit(progress, i)
				if a.motion == motionOff {
					// Still: each lights as its third begins.
					lit = b2f(progress*3 >= float32(i))
				}
				d := dot * breath
				p.Fill(ui.Rect{X: x + float32(i)*step - d/2, Y: r.Y + (r.H-d)/2, W: d, H: d}, white.Alpha(0.28+0.72*lit), d/2)
			}
		})
	})
}
