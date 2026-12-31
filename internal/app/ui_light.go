package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

// Now Playing's glow (settings.NpLight), kept as faint as iOS keeps its
// light: what is lit reads by the dark around it, and little more is added.
// The line sung has a soft aura as far as it has been sung, a word held for
// a second or more lights as its letters move (lyric_held.go), and a bar has a
// haze around what fills it.

// How strongly a line sung and a bar glow, in the alpha of their light.
const (
	lineAura = 0.62 // a line
	barHaze  = 0.16 // what fills a bar
	barHead  = 0.22 // a bar's head
	heldNear = 0.48 // a letter held, close about it
	heldWide = 1.0  // and further out
)

// wordLit returns how much of word wd has been sung at pos, from 0 to 1.
func wordLit(wd lyrics.Word, pos time.Duration) float32 {
	return clamp01(float32((pos - wd.Start).Seconds() / max(0.05, (wd.End-wd.Start).Seconds())))
}

// lineGlow is the line sung again in light, blurred around it, as far as it
// has been sung where it has words, lit as the line is (paintLineSung) and
// none of it past the singing, for nothing to glow ahead of the singer; the
// letters of a word held light more.
// lineGlowWide is the widest blur of a line's glow, in sizes of its type:
// that of a line with no word times, wider than either light of one with.
const lineGlowWide = 0.22

func (a *app) lineGlow(l lyrics.Line, next time.Duration, st linesStyle) {
	gain := a.glowGain()
	aura := lineAura * gain
	if len(l.Words) == 0 {
		line := ui.Text(l.Text).PassThrough(true).Blur(st.size*lineGlowWide).
			Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.TextColor(now(func() s.Color { return a.glowColor.Alpha(max(min(aura, 1), 0.02)) })),
				s.FontSize(st.size), s.FontWeight(st.weight), s.LineHeight(st.lineHeight), s.LetterSpacing(npLyricSpacing))
		if st.center {
			// Over the line, wrapped and centered as it is.
			line.Style(s.TextAlign(s.Center))
		}
		return
	}
	// Two lights: a near one, close about the glyphs and brightest where
	// they are sung, fading behind; and a softer one about the singing
	// only, gone a word or so behind it. Both fade once the line is sung.
	// A wide light lingering behind lit the words sung as a slab, a
	// rectangle of light cut off where the singing was (test.42).
	a.glowLayer(l, next, st, glowLayer{blur: 0.08, alpha: aura * 0.85, trail: 1.6, rest: 0.22, held: heldNear * gain})
	a.glowLayer(l, next, st, glowLayer{blur: 0.18, alpha: aura * 0.35, trail: 0.9, rest: 0, held: heldWide * gain})
}

// A glowLayer is one light of a line's glow: blurred blur sizes, alpha at
// the singing, fading behind it to rest of that over about trail sizes,
// and the letters of a word held as much as held more.
type glowLayer struct {
	blur, alpha, trail, rest, held float32
}

// lineAfter is how long a line's glow takes to fade once it is sung.
const lineAfter = 900 * time.Millisecond

func (a *app) glowLayer(l lyrics.Line, next time.Duration, st linesStyle, g glowLayer) {
	ui.Box().Style(fills).Blur(st.size * g.blur).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
		lay, row, x, pos, i := a.sweepLaidIn(p, r, l, st)
		if i < 0 {
			return
		}
		feather := sweepEdge(st.size, lay.edgeRoom(i, row, x))
		// Blurred, the light spreads as far ahead of where it is lit as
		// behind: lit up to the singing, it showed on the glyphs not sung
		// yet, ahead of the line. Lit a blur short of it, it is half as
		// bright at the singing as behind, and fades out ahead.
		x = glowBack(x, st.size*g.blur, lay.rowStart(row))
		alpha := g.alpha
		if l.Timed {
			if past := pos - max(l.End, l.Words[len(l.Words)-1].End); past > 0 {
				alpha *= 1 - smoothstep(0, 1, float32(past)/float32(lineAfter))
			}
		}
		glow := a.glowColor
		sp := sweepPaint{dim: glow.Alpha(0), bright: glow.Alpha(min(alpha, 1)), feather: feather, trail: g.trail * st.size, rest: g.rest,
			held: lay.heldPoses(l, next, pos, st.size, a.heldMotion(p))}
		at := ui.Point{X: r.X, Y: r.Y}
		if st.center {
			at.X -= 0.25
		}
		paintSweep(p, lay, at, row, x, sp)
		for k := range sp.held {
			if hp := &sp.held[k]; hp.light > 0.004 {
				paintSweep(p, lay, at, row, x, sweepPaint{dim: glow.Alpha(0), bright: glow.Alpha(min(g.held*hp.light, 1)), feather: feather, only: hp})
			}
		}
	})
}

// drawBarGlow paints the haze of a bar around fill, to a head at cy. A shadow spreads
// what it has over its blur: from something as thin as a bar it needs a
// spread near its blur to show at all, which is what makes these faint
// rather than the alphas alone.
func drawBarGlow(p painter, fill ui.Rect, cy float32, color s.Color, gain float32) {
	if gain <= 0.01 {
		return
	}
	p.Shadow(fill, fill.H/2, 0, 0, 12, 3, color.Alpha(min(barHaze*gain, 1)))
	p.Shadow(ui.Rect{X: fill.X + fill.W, Y: cy}, 0, 0, 0, 12, 5, color.Alpha(min(barHead*gain, 1)))
}

// glowGain is how far the listener has turned the glow up, 1 as it was tuned.
func (a *app) glowGain() float32 { return float32(a.settings.GlowLevel) * 2 }

// glowBack returns x moved back by blur, as far as start: where a light
// blurred by blur is lit to, that it is no further ahead of the singing,
// at x, than the line lit is.
func glowBack(x, blur, start float32) float32 {
	return max(x-blur, min(x, start))
}
