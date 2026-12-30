package app

import (
	"image"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/cloudmark"
)

// The row at the top of the sidebar (2026-12-27): the icon's C over the
// pages' icons, and the search field after it, from their names to the
// sidebar's end. The C takes two colors of the cover playing, from one to
// the other as the icon's own gradient goes. A cover of no color makes it
// gray; with none playing it has the icon's colors.

// searchHeight is the height of the search field, and of its row.
const searchHeight = 34

// logoRadius is the radius of the C, of the pages' icons' size.
const logoRadius = 0.69

// sideTop is the logo and the search field.
func (a *app) sideTop() {
	// The pad and the gap of a page's row (navItem).
	ui.Row().Style(s.Width(s.Fill), s.Shrink(0), s.Align(s.Start), s.Gap(10), s.Padding(0, 0, 0, 10)).Children(func() {
		a.sideLogo()
		a.searchField()
	})
}

// sideLogo draws the logo. It takes no press: the window moves by it, as by
// the rest of the sidebar's top.
func (a *app) sideLogo() {
	size := now(func() float32 { return a.side().icon })
	// Its colors for the light and for the dark each go their own way to
	// the next cover's, so that they change with the theme at once.
	dye := func(dark bool, i int) *ui.AnimatedColor {
		return inkTo(func() s.Color { return logoDye(a.npArt, dark, a.coverUnderSide())[i] }, ui.Animation{Duration: 600 * time.Millisecond, Oklab: true})
	}
	light := [2]*ui.AnimatedColor{dye(false, 0), dye(false, 1)}
	dark := [2]*ui.AnimatedColor{dye(true, 0), dye(true, 1)}
	logo := ui.Box().PassThrough(true).Label("Cloudy").Style(s.Width(size), s.Height(searchHeight), s.Shrink(0))
	logo.Draw(func(p *ui.Painter, r ui.Rect) {
		cs := light
		if a.pal.dark {
			cs = dark
		}
		mark := markPath(cloudmark.Mark(), r.X+r.W/2, r.Y+r.H/2, logoRadius*r.W)
		p.FillPathGradient(mark, ui.LinearGradient{Angle: 151, From: cs[0].Get(), To: cs[1].Get()})
	})
	redrawn(logo, func() {
		size()
		for i := range 2 {
			light[i].Get()
			dark[i].Get()
		}
	})
}

// coverUnderSide reports whether the cover playing is what the sidebar lies
// on (sideTint).
func (a *app) coverUnderSide() bool {
	return !a.pageImageOn() && a.settings.sidebarGlass()
}

// logoDye is the logo's two colors for the cover art, none or failed for
// nothing to take them from; over tells that the logo lies on that cover.
func logoDye(art *artwork, dark, over bool) [2]s.Color {
	if art == nil || art.failed {
		look := cloudmark.Gradient
		if dark {
			look = cloudmark.GradientDark
		}
		return [2]s.Color{s.Hex(look.Mark[0]), s.Hex(look.Mark[1])}
	}
	// A light cover under the dark sidebar, or a dark one under the light,
	// takes the ground toward the logo: it moves as far away again.
	away := 0.0
	if over && dark {
		away = float64(clamp01((art.corner - 0.15) / 0.3))
	} else if over {
		away = float64(clamp01((coverLiftFrom - art.corner) / coverLiftFrom))
	}
	if len(art.hues) < 2 {
		if dark {
			return [2]s.Color{s.Oklch(float32(0.7+0.18*away), 0.004, 280), s.Oklch(float32(0.88+0.07*away), 0.004, 280)}
		}
		return towardInk(s.Oklch(float32(0.38-0.08*away), 0.004, 280), s.Oklch(float32(0.65-0.12*away), 0.004, 280))
	}
	// The warmer of the two at the light end, below, as on the icon.
	a, b := art.hues[0], art.hues[1]
	warm := func(h coverHue) float64 { return math.Cos((h.h - 85) * math.Pi / 180) }
	if warm(a) > warm(b) {
		a, b = b, a
	}
	at := func(h coverHue, l, least, most float64) s.Color {
		return s.Oklch(float32(l), float32(min(max(h.c, least), most)), float32(h.h))
	}
	if !dark {
		return towardInk(at(a, 0.45-0.08*away, 0.09, 0.17), at(b, 0.65-0.12*away, 0.1, 0.17))
	}
	// A red as light as the others is salmon.
	red := max(0, 1-hueApart(a.h, 27)/28)
	// There is less room for color the lighter it is.
	return [2]s.Color{
		at(a, (0.73-0.08*red)*(1-away)+0.89*away, 0.1-0.03*away, (0.16+0.04*red)*(1-away)+0.08*away),
		at(b, 0.83+0.09*away, 0.07, 0.15-0.07*away),
	}
}

// towardInk is a cover's two colors for the light theme, taken toward the text's
// ink: beside the pages' icons, near black, the plain colors look disabled.
func towardInk(a, b s.Color) [2]s.Color {
	ink := paletteFor(&ui.Theme{}).text
	return [2]s.Color{a.MixOklab(ink, 0.35), b.MixOklab(ink, 0.3)}
}

// cornerLight is how light img is where a backdrop of it lies under the top
// of the sidebar, 0 to 1.
func cornerLight(img image.Image) float32 {
	const n = 20
	small := shrink(img, n)
	sum := 0.0
	for y := 1; y < n/3; y++ {
		for x := range n / 4 {
			c := small.RGBAAt(x, y)
			sum += luminance(s.RGB(c.R, c.G, c.B))
		}
	}
	return float32(sum / float64((n/3-1)*(n/4)))
}

// coverHue is a color of a cover without its lightness: its hue in degrees
// and its chroma, in Oklch.
type coverHue struct{ h, c float64 }

// hueApart is how far apart two hues are, 0 to 180 degrees.
func hueApart(a, b float64) float64 {
	return math.Abs(math.Mod(a-b+540, 360) - 180)
}

// coverHues returns the hue a cover has most color of, and the next most 35
// to 120 degrees from it: between two further apart, as teal and orange, the
// logo's gradient would go through gray. Without one, the other is a little on
// from the first. A cover of no color has none.
func coverHues(img image.Image) []coverHue {
	const n = 36 // of 10 degrees each
	type bin struct{ w, x, y, c float64 }
	var bins [n]bin
	small := shrink(img, 48)
	total := 0.0
	for i := 0; i < len(small.Pix); i += 4 {
		l, c, h := oklchOf(s.RGB(small.Pix[i], small.Pix[i+1], small.Pix[i+2]))
		if c < 0.035 || l < 0.16 {
			continue
		}
		w := c * c * l
		b := &bins[int(h/10)%n]
		sin, cos := math.Sincos(h * math.Pi / 180)
		b.w, b.x, b.y, b.c = b.w+w, b.x+cos*w, b.y+sin*w, b.c+c*w
		total += w
	}
	if total < float64(len(small.Pix)/4)*0.00025 {
		return nil
	}
	// Each hue with its neighbours, which a color spreads over.
	weight := func(i int) float64 { return bins[i].w + 0.6*(bins[(i+1)%n].w+bins[(i+n-1)%n].w) }
	at := func(i int) coverHue {
		var t bin
		for _, b := range []bin{bins[(i+n-1)%n], bins[i], bins[(i+1)%n]} {
			t.w, t.x, t.y, t.c = t.w+b.w, t.x+b.x, t.y+b.y, t.c+b.c
		}
		return coverHue{h: turnHue(math.Atan2(t.y, t.x)*180/math.Pi, 0), c: t.c / t.w}
	}
	best := 0
	for i := range n {
		if weight(i) > weight(best) {
			best = i
		}
	}
	first := at(best)
	next, most := coverHue{}, 0.0
	for i := range n {
		if w := weight(i); w > most {
			if h := at(i); hueApart(h.h, first.h) >= 35 && hueApart(h.h, first.h) <= 120 {
				next, most = h, w
			}
		}
	}
	if most < weight(best)*0.06 {
		// On from an orange or a yellow is olive: those go back a little,
		// toward red.
		turn := 32.0
		if first.h > 40 && first.h < 110 {
			turn = -14
		}
		next = coverHue{h: turnHue(first.h, turn), c: first.c * 0.9}
	}
	return []coverHue{first, next}
}
