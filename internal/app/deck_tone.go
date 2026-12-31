package app

import (
	"image"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The home page's calendar takes its ground from the page around it, not
// from its covers: a deep shade of the color the page shows behind it,
// turned a little toward its own cover, so that it sits in the page
// whatever is playing and whatever the day's songs are. The cover keeps the
// glow behind its record, where it is the one bright color on the card.
// Its pages under the front one are as much the page's color as their own,
// edges of paper rather than more cards, and the calendar shows its depth,
// the pages fanning down, the board under them and the bookmarks at its
// side, only as the pointer comes (deckSpread).

// pageTone is the color the page shows behind the calendar, as near as the
// app can tell it: the window's color, with the listener's picture, or the
// cover playing, as they are painted over it near the top of the page. Under
// the clear glass the desktop shows through, which the app does not see.
func (a *app) pageTone() s.Color {
	base := a.pal.bg
	switch {
	case a.pageImageOn():
		g := &a.pageImg
		if a.settings.PageImage == "" {
			g = &a.pageImgOut
		}
		// As much of it as shows this frame, its clear parts the window's.
		return g.tone.Over(base).Mix(base, 1-g.show)
	case a.settings.mainGlass():
		// As glassPageBackdrop paints it, a little below the top.
		g := &a.pageGlass
		tint := base
		if g.shown != nil {
			tint = g.shown.tint
		} else if a.chosenAccent() != "" {
			tint = a.pal.accent
		}
		if !a.pal.dark {
			tint = liftTint(tint)
		}
		tone := base.Mix(tint, 0.24)
		if g.shown != nil && len(g.shown.palette) > 0 {
			tone = tone.Mix(g.shown.palette[0], 0.32)
		}
		if !a.pal.dark {
			tone = tone.Mix(white, coverVeil(g.shown))
		}
		return tone
	}
	return base
}

// deckColors returns a calendar page's colors for its cover art on a page
// of tone: a deep and a rich shade, which white reads over, and the cover's
// own color to glow. The shades take the page's hue, turned an eighth of the
// way to the cover's, and its chroma, held low: lighter than a dark page,
// darker than a light one. A page with no hue of its own (white, black,
// gray) lends none: the shades take the cover's, faintly.
func deckColors(art *artwork, tone s.Color) (deep, rich, glow s.Color) {
	cc, ch := 0.0, 0.0
	if art != nil && !art.failed {
		_, cc, ch = oklchOf(art.tint)
	}
	bl, bc, bh := oklchOf(tone)
	// Darker than all but the darkest pages, a step at a time as the page
	// lightens, never a leap.
	l := min(0.2+0.3*bl, 0.38)
	var c, h float64
	if bc < deckGray {
		h, c = ch, 0.012
		if cc > deckGray*3 {
			c = 0.045
		}
	} else {
		turn := 0.0
		if cc > deckGray*3 {
			turn = 0.12
		}
		h, c = mixHue(bh, ch, turn), min(max(bc*0.6+0.035, 0.035), 0.1)
	}
	deep = s.Oklch(float32(l), float32(c), float32(h))
	rich = s.Oklch(float32(l+0.1), float32(c*1.15), float32(math.Mod(h+8, 360)))
	glow = s.Oklch(0.78, float32(min(cc*1.1, 0.16)), float32(ch))
	return deep, rich, glow
}

// deckGray is the chroma under which a color counts as gray.
const deckGray = 0.012

// mixHue returns the hue t of the way from a to b, both in degrees, the
// short way round.
func mixHue(a, b, t float64) float64 {
	d := math.Mod(b-a+540, 360) - 180
	return math.Mod(a+d*t+360, 360)
}

// meanColor is img's color on the whole, as clear as it is on the whole:
// the mean of a grid of its pixels, which are premultiplied.
func meanColor(img image.Image) s.Color {
	b := img.Bounds()
	if b.Empty() {
		return s.Transparent
	}
	var r, g, bl, al, n uint64
	for y := range 32 {
		for x := range 32 {
			cr, cg, cb, ca := img.At(b.Min.X+(2*x+1)*b.Dx()/64, b.Min.Y+(2*y+1)*b.Dy()/64).RGBA()
			r, g, bl, al, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), al+uint64(ca), n+1
		}
	}
	if al == 0 {
		return s.Transparent
	}
	un := func(v uint64) uint8 { return uint8(min(255, v*255/al)) }
	return s.RGBA(un(r), un(g), un(bl), float32(al)/float32(0xffff*n))
}

// The calendar at rest and spread (deckSpread 0 to 1): how far each page
// under the front one shows at its foot, and how much of the page's color
// lies over it, the nearer page and the farther; and how dark the holes are.
const (
	deckPeekRest     = 5
	deckPaperRest    = 0.68
	deckPaperFar     = 0.82
	deckPaperOpen    = 0.2
	deckPaperOpenFar = 0.4
	deckHoleRest     = 0.26
	deckHoleOpen     = 0.5
)

// deckSpread is how far the calendar has spread, 0 at rest to 1, as the
// pointer is over it or its pages move, and fan, how far its pages have
// fanned down for it: as far in full motion, springing open as a pane a
// hover opens does; in lite motion they stay fanned, as far as the strip's
// words need, and only the colors fade; at once with motion off.
func (a *app) deckSpread(deck ui.Element) (spread, fan func() float32) {
	d := &a.deck
	over := hovering(deck)
	v := ui.NewAnimated(0, growQuick)
	d.open = now(func() bool {
		return over.Get() || d.pulling || d.flipping || d.targeting || d.nudging || d.hint || d.stripHover || d.keyed != [deckPageCount]bool{}
	})
	follow(d.open, func(open, _ bool) {
		switch a.motionLevel() {
		case motionOff:
			v.Jump(b2f(open))
		case motionLite:
			v.Animate(b2f(open), motionFade)
		default:
			anim := growQuick
			if !open {
				anim = growClose
			}
			v.Animate(b2f(open), anim)
		}
	})
	spread = now(func() float32 { return clamp01(v.Get()) })
	fan = now(func() float32 {
		if a.motionLevel() == motionLite {
			return 1
		}
		return max(v.Get(), 0)
	})
	return spread, fan
}

// deckPaperAt is how much of the page's color lies over a page depth pages
// under the front one, depth 0 to 2 and between as pages rise, at rest or
// spread.
func deckPaperAt(depth, spread float32) float32 {
	near, far := lerp(deckPaperRest, deckPaperOpen, spread), lerp(deckPaperFar, deckPaperOpenFar, spread)
	if depth <= 1 {
		return near * max(depth, 0)
	}
	return lerp(near, far, min(depth-1, 1))
}

// deckCardShadow gives the card of the page pg its shadow, lifted as far
// as lift by the pointer over it: faint at rest, full as the calendar
// spreads, and none while the page turns.
func (a *app) deckCardShadow(card ui.Element, pg deckPage, lift func() float32) {
	card.Style(s.Shadow(now(func() []s.BoxShadow {
		if !a.deckFlat(pg) {
			return nil
		}
		l, k := lift(), float32(0)
		if a.deck.spread != nil {
			k = a.deck.spread()
		}
		k = max(k, l)
		return []s.BoxShadow{{Y: lerp(3, 14+8*l, k), Blur: lerp(10, 34+12*l, k), Spread: lerp(-4, -14, k), Color: pal.cardShade.Alpha(lerp(0.45, 1, k))}}
	})))
}

// deckPaper lays the page's color over a page under the front one, alpha
// of it, so that it shows as an edge of paper in the page's own color.
func deckPaper(tone func() s.Color, alpha func() float32) {
	ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(dailyRadius),
		s.Background(func() s.Color {
			if v := alpha(); v > 0.003 {
				return tone().Alpha(min(v, 0.95))
			}
			return s.Transparent
		})).PassThrough(true)
}
