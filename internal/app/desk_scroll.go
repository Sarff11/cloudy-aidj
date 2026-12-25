package app

import (
	"math"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A line too long for the desktop lyrics' room, even smaller, slides along
// as it is sung: the word being sung kept a little left of the middle, the
// line's start at rest until the singing gets there and its end at rest
// once it has. Its characters fade out toward either edge of the room it
// slides past, where there is more of it.

const (
	deskScrollFade = 40   // DIPs over which characters fade at an edge
	deskScrollLead = 0.42 // where in the room the word sung stays
)

// deskRuneMiddles returns where the middle of each character of ink is
// across it, by its runes.
func deskRuneMiddles(ink *ui.TextLayout) []float32 {
	out := make([]float32, len(ink.Runes))
	for at := 0; at < len(out); {
		next := ink.NextBoundary(at)
		if next <= at {
			break
		}
		x0, _, _ := ink.Caret(at)
		x1, _, _ := ink.Caret(next)
		for r := at; r < min(next, len(out)); r++ {
			out[r] = (x0 + x1) / 2
		}
		at = next
	}
	return out
}

// deskEffectAlways fades a line sliding as one on the CPU too, for the
// tests that draw it.
var deskEffectAlways bool

// deskEdgeFaded is the color of one of the eight copies of a character's
// edge, the character shown k of the way: they lie over one another, and
// faded as the character is they showed much darker than it, the
// characters fading going grey (#357); faded so, together they show about
// k of the way.
func deskEdgeFaded(c style.Color, k float32) style.Color {
	if k >= 1 {
		return c
	}
	return deskFaded(c, 1-float32(math.Pow(float64(1-clamp01(k)), 1.0/8)))
}

// deskFaded is c shown k of the way, k from 0 to 1: never wholly clear,
// for text in rich text whose color is clear takes the text's own color,
// opaque (mygo's over), and characters fading out at the room's edges were
// drawn solid white there, cut by its edge (#357). Its own alpha is kept:
// it was multiplied in twice, and the line sliding was dimmer than the
// same line still.
func deskFaded(c style.Color, k float32) style.Color {
	if c.A == 0 || k >= 1 {
		return c
	}
	f := c.Alpha(k)
	if f.A == 0 {
		f.A = 1
	}
	return f
}

// deskScrollShows is how far a character v along a room of length long
// shows, the line slid off of run: faded toward an end the line has more
// of past it, over deskScrollFade.
func deskScrollShows(v, long, off, run float32) float32 {
	// The fade at an end narrows to how much of the line is left past it,
	// and with none, is gone: turned off at once as the line came to rest,
	// the characters there went from faded to whole in a frame (#357).
	k := float32(1)
	if head := min(deskScrollFade, off); head > 0.01 {
		k = min(k, clamp01(v/head))
	}
	if tail := min(deskScrollFade, run-off); tail > 0.01 {
		k = min(k, clamp01((long-v)/tail))
	}
	return k
}

// deskScrollSource is the shader that fades a line sliding, slid Off of Run,
// toward the ends of its room as deskScrollShows has it, pixel by pixel, down
// the room if standing, else across (nEdgeFade). The line fades as one: faded
// character by character, the eight copies of a character's edge lay over one
// another, much darker than it, and the characters fading went grey (#357).
const deskScrollSource = `package main

var Off float
var Run float
var Fade float
var Standing float

func LayerEffect(pos vec2) vec4 {
	size := rectSize()
	v := mix(pos.x, pos.y, Standing)
	long := mix(size.x, size.y, Standing)
	k := 1.0
	head := min(Fade, Off)
	if head > 0.01 {
		k = min(k, clamp(v/head, 0.0, 1.0))
	}
	tail := min(Fade, Run-Off)
	if tail > 0.01 {
		k = min(k, clamp((long-v)/tail, 0.0, 1.0))
	}
	return layerSample(pos) * k
}
`

// deskStandRoom is how tall a column of standing lyrics may be.
func (a *app) deskStandRoom() float32 {
	room := float32(deskVH - deskToolsRoom - 8)
	if a.deskLookOf(a.settings.DeskStyle).pill.A > 0 {
		room -= 2 * 16
	}
	return room
}

// deskStandSung returns how tall the line m stands in one column, cut into
// pieces, and how far down it the singing is at pos.
func deskStandSung(pieces []deskPiece, m deskMain, pos time.Duration) (tall, sung float32) {
	// Where each piece stands, down the column.
	tops := make([]float32, len(pieces))
	for i, p := range pieces {
		tops[i] = tall
		tall += p.h
	}
	// y returns how far down the column rune r is, f of the way through it.
	y := func(r int, f float32) float32 {
		for i, p := range pieces {
			n := max(utf8.RuneCountInString(p.text), 1)
			if r < p.at+n {
				return tops[i] + p.h*clamp01((float32(r-p.at)+f)/float32(n))
			}
		}
		return tall
	}
	if len(m.words) > 0 {
		r := 0
		for _, wd := range m.words {
			n := utf8.RuneCountInString(wd.Text)
			switch {
			case pos >= wd.End:
				sung = y(r+n-1, 1)
			case pos >= wd.Start && n > 0:
				lit := wordLit(wd, pos) * float32(n)
				k := min(int(lit), n-1)
				sung = y(r+k, lit-float32(k))
			}
			r += n
		}
	} else if m.end > m.at {
		sung = tall * clamp01(float32(pos-m.at)/float32(m.end-m.at))
	}
	return tall, sung
}

// deskSlideState is how far the line sliding has slid, as last drawn.
type deskSlideState struct {
	line string
	off  float32
	at   time.Time
	// room is what of the line shows, in the window, as laid out last,
	// and run how far it slides at most: for its characters flying, those
	// showing where they show (deskNowSprites).
	room ui.Rect
	run  float32
}

// shows returns how far a character v along the room, of length long,
// shows: as the lyrics' window fades it toward the ends.
func (s *deskSlideState) shows(v, long float32) float32 {
	if v < 0 || v > long {
		return 0
	}
	return deskScrollShows(v, long, s.off, s.run)
}

// deskSlideEase is how long the line takes to catch up with the singing:
// it glides rather than jumping from word to word.
const deskSlideEase = 280 * time.Millisecond

// slideTo returns how far a line of text, slid as s says, should be slid, to
// want of run at most, room being what shows of it, and whether it is still
// moving: the desktop lyrics' and the taskbar's. It starts and stops gently,
// at either end: slid straight to where the singing is, it set off at speed
// and hit its end at full speed, stopping dead (1.3.10 test.4). Near the ends
// the way eases in and out over a stretch of the room, and the slide follows
// it over deskSlideEase.
func (a *app) slideTo(s *deskSlideState, now time.Time, text string, want, run, room float32) (float32, bool) {
	target := softClamp(want, run, min(room*0.25, run/2))
	if s.line != text || s.at.IsZero() || now.Sub(s.at) > time.Second {
		*s = deskSlideState{line: text, off: target, at: now}
		return target, false
	}
	dt := float32(now.Sub(s.at)) / float32(deskSlideEase)
	s.at = now
	s.off += (target - s.off) * (1 - float32(math.Exp(-float64(dt))))
	gap := target - s.off
	moving := gap > 0.3 || gap < -0.3 || a.pl.Playing() && target > 0 && target < run
	if !moving {
		s.off = target
	}
	return s.off, moving
}

// softClamp keeps x within 0 and hi, easing into either end over d: it
// follows x in between, and its rate falls to nothing at the ends, where
// min and max stopped it dead.
func softClamp(x, hi, d float32) float32 {
	if hi <= 0 {
		return 0
	}
	if d <= 0 {
		return min(max(x, 0), hi)
	}
	switch {
	case x <= -d:
		return 0
	case x < d:
		return (x + d) * (x + d) / (4 * d)
	case x <= hi-d:
		return x
	case x < hi+d:
		return hi - (hi+d-x)*(hi+d-x)/(4*d)
	}
	return hi
}

// deskPixel is how many of the screen's pixels a DIP of the lyrics' window
// takes, 1 where it is not known.
func (a *app) deskPixel() float32 {
	if a.deskWin == nil || !mygo.App.IsReady() {
		return 1
	}
	b := a.deskWin.Bounds()
	f := mygo.Screen.DisplayNearestPoint(mygo.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}).ScaleFactor
	if f <= 0 {
		f = 1
	}
	return float32(f)
}

// deskSnap is v on the nearest whole pixel, of scale pixels a DIP.
func deskSnap(v, scale float32) float32 {
	if scale <= 0 {
		return v
	}
	return float32(math.Round(float64(v*scale))) / scale
}
