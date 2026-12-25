package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A new row can be constructed in overscan, outside the viewport.
// Start only after its committed geometry actually reaches the viewport.
type privateBubbleEntrance struct {
	at   time.Time
	done bool
}

var privateHistoryFollow = ui.Animation{Duration: 240 * time.Millisecond, Ease: motionEase}

const privateBubbleDuration = 380 * time.Millisecond

func (a *app) privateBubbleMotion(row ui.Element, in *privateBubbleEntrance, history *privateHistoryList) {
	if in.done || a.motion == motionOff {
		in.done = true
		return
	}
	shown := ui.NewSignal(float32(0))
	row.Style(ui.LiveOpacity(shown))
	if a.motion == motionFull {
		row.Style(s.Origin(1, 1), ui.LivePose(func() s.Transform { k := shown.Get(); return s.Transform{Y: 16 * (1 - k), Scale: .985 + .015*k} }))
	}
	c := ui.Current()
	running := false
	ui.AfterFrame(func() {
		if running || in.done || !privateVisible(row, history.viewport) {
			return
		}
		running = true
		if in.at.IsZero() {
			in.at = c.Now()
		}
		advance := func(t time.Time) bool {
			elapsed := t.Sub(in.at)
			shown.Set(privateRowProgress(elapsed, privateBubbleDuration))
			if elapsed >= privateBubbleDuration {
				in.done = true
				a.redraw()
				return false
			}
			return true
		}
		if advance(c.Now()) {
			ui.OnFrame(func(f ui.Frame) bool { return advance(f.Now) })
		}
	})
}
