package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// transportWidth returns how wide transport's row of controls of size is:
// the mode, previous, play and next buttons, and the spacer after next
// that keeps play in the middle.
func transportWidth(size float32) float32 {
	mode := size*0.62 + 16
	step := size*0.85 + 16
	play := size*1.25 + 16
	return 2*mode + 2*step + play + 4*size*0.5
}

// volumeReach is how far past the controls, in their size, the volume
// reaches on either side.
const volumeReach = 0.5

// volumeShown is how long the volume's percent stays after the slider was
// last moved or the wheel last turned it.
const volumeShown = 1200 * time.Millisecond

// npVolume is Now Playing's volume under its controls of size: the speaker,
// which mutes, and a slim slider. Like the controls it is centered on
// play, as wide as their row and a little more on either side: the
// speaker starts a little before the mode's button, and the slider ends
// as far past the spacer on the right. The wheel over them turns the
// volume, finely, and while it moves its percent shows over the middle of
// the slider, as the times do by the progress.
func (a *app) npVolume(size float32, color, track, digits s.Color) {
	const speaker, gap = 32, 4
	width := transportWidth(size) + 2*size*volumeReach
	moved := newFlash()
	ui.Row().Style(s.Width(width), s.Gap(gap), s.Align(s.Center), s.AlignSelf(s.Center)).
		OnScroll(func(ev ui.ScrollEvent) bool {
			moved.touch()
			return a.scrollVolume(ev)
		}).Children(func() {
		a.nMuteButton(here(), just(color))
		a.nVolumeBar(here(), just(max(60, width-speaker-gap)), just(color), just(track), just(digits), nil, moved)
	})
}

// volumeTouch is how far over and under the volume's slider it can be
// taken hold of.
const volumeTouch = 8

// drawVolume draws the volume's slider in r, at v, thick thick, its knob so
// far out.
func (a *app) drawVolume(p painter, r ui.Rect, v, thick, knob float32, color, track s.Color) {
	y := r.Y + (r.H-thick)/2
	p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, track, thick/2)
	filled := ui.Rect{X: r.X, Y: y, W: max(thick, r.W*v), H: thick}
	if a.settings.NpLight {
		drawBarGlow(p, filled, y+thick/2, a.glowColor, a.glowGain())
	}
	p.Fill(filled, color, thick/2)
	if knob > 0.01 {
		k := 12 * knob
		head, cy := r.X+r.W*v, r.Y+r.H/2
		p.Shadow(ui.Rect{X: head - k/2, Y: cy - k/2, W: k, H: k}, k/2, 0, 1, 3, 0, s.RGBA(0, 0, 0, 0.3))
		// Solid, as the progress's: a knob the bar shows through looks hollow.
		p.Fill(ui.Rect{X: head - k/2, Y: cy - k/2, W: k, H: k}, solid(color), k/2)
	}
}
