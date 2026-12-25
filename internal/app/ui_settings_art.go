package app

import (
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/cloudmark"
)

// The settings' pictures. Each page has one, of what it sets, on the card
// it opens with; its rows stay as calm as ever (docs/ui.md). A picture that
// stands still is an SVG drawn in its own colors, one of each theme; what
// moves or is chosen in it is painted, or is an element, over that.

// mainRadius is the corner of the card a page opens with, rounder than
// those of its rows.
const mainRadius = 20

// A themedArt is a picture in each theme.
type themedArt struct{ dark, light *ui.SVG }

// themed parses a picture of w by h the first time it is drawn, from what
// src gives for each theme.
func themed(w, h int, src func(dark bool) string) func(dark bool) *ui.SVG {
	both := sync.OnceValue(func() themedArt {
		parse := func(dark bool) *ui.SVG { return artSVG(w, h, src(dark)) }
		return themedArt{parse(true), parse(false)}
	})
	return func(dark bool) *ui.SVG {
		if dark {
			return both().dark
		}
		return both().light
	}
}

// artSVG is a picture of w by h of the elements in body.
func artSVG(w, h int, body string) *ui.SVG {
	return ui.MustParseSVG([]byte(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d">%s</svg>`, w, h, body)))
}

// markD is the app's C as an SVG path, on its grid of 100.
var markD = sync.OnceValue(func() string {
	o := cloudmark.Mark()
	var b strings.Builder
	fmt.Fprintf(&b, "M%.3f %.3f", o.Start.X, o.Start.Y)
	for _, s := range o.Segs {
		if s.Line {
			fmt.Fprintf(&b, "L%.3f %.3f", s.P[2].X, s.P[2].Y)
			continue
		}
		fmt.Fprintf(&b, "C%.3f %.3f %.3f %.3f %.3f %.3f", s.P[0].X, s.P[0].Y, s.P[1].X, s.P[1].Y, s.P[2].X, s.P[2].Y)
	}
	return b.String() + "Z"
})

// pick2 is the value of the theme: d in the dark, l in the light.
func pick2[T any](dark bool, d, l T) T {
	if dark {
		return d
	}
	return l
}

// stops is a gradient at angle of the colors in hexes, each with its place.
func stops(angle float32, at ...any) ui.LinearGradient {
	g := ui.LinearGradient{Angle: angle}
	for i := 0; i+1 < len(at); i += 2 {
		g.Stops = append(g.Stops, ui.GradientStop{Color: style.Hex(at[i].(string)), At: float32(at[i+1].(float64))})
	}
	return g
}

// clipTop has fn paint in r, the top of a card with corners of radius:
// rounded above, straight below.
func clipTop(p *ui.Painter, r ui.Rect, radius float32, fn func()) {
	p.Clip(r, 0, func() {
		p.Clip(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H + radius}, radius, fn)
	})
}

// Where a bar stands on its card, for its corners.
type barAt int

const (
	barMiddle barAt = iota
	barFirst        // on a card of rows, over them
	barLast         // at the foot of the card a page opens with
)

// barFill is the ground of a bar on a card, a tone apart from the card's:
// what is chosen in a picture is set there.
func (a *app) barFill(p *ui.Painter, r ui.Rect, ink paneInk, at barAt) {
	c := ink.text.Alpha(pick2(a.pal.dark, float32(0.05), 0.07))
	switch at {
	case barFirst:
		clipTop(p, r, 14, func() { p.Fill(r, c, 0) })
	case barLast:
		p.Clip(r, 0, func() {
			p.Fill(ui.Rect{X: r.X, Y: r.Y - mainRadius, W: r.W, H: r.H + mainRadius}, c, mainRadius)
		})
	default:
		p.Fill(r, c, 0)
	}
}

// rightArt draws a picture made w wide at the right edge of r, as tall as
// r: in a narrower pane it loses its left, where the words are.
func rightArt(p *ui.Painter, s *ui.SVG, r ui.Rect, w float32) {
	p.Image(s, ui.Rect{X: r.X + r.W - w, Y: r.Y, W: w, H: r.H}, ui.Contain)
}

// lead is the card a page opens with: its picture and the rows that go
// with it, under title if it has one.
func (k *settingsKit) lead(title string, rows func()) {
	was := k.radius
	k.radius = mainRadius
	k.group(title, rows)
	k.radius = was
}

// bare is a part of a page that is not one card, as two side by side: a
// title over what fn builds, found by the title or words.
func (k *settingsKit) bare(title, words string, fn func()) {
	if !k.match(title, words) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	if title != "" {
		k.title(title)
	}
	fn()
}

// title is the quiet title over a card.
func (k *settingsKit) title(s string) {
	ui.Text(s).Style(style.FontSize(12.5)).Style(style.FontWeight(600)).Style(style.TextColor(k.ink.muted)).Style(style.Margin(24, 0, 8, 16))
}

// heroButton is a capsule on a picture: fill and its words' color are the
// picture's own.
func heroButton(label string, fill, fg style.Color) ui.Element {
	b := ui.ButtonBase().Style(style.Height(36)).Style(style.PaddingX(18)).Style(style.Radius(999)).Style(centered).Style(style.Shrink(0)).FocusRing(false).Label(label)
	b.Style(style.Background(fill), style.TextColor(fg), style.Hover(style.Background(fill.Mix(fg, .1))), turnColors, style.Pressed(style.Scale(.96)), turnCard).Children(func() {
		ui.Text(label).Style(style.FontSize(14)).Style(style.FontWeight(600)).Style(style.SingleLine(true))
	})
	return b
}

// wave is how far along, from 0 to 1, something that repeats every period
// seconds is at the painter's now.
func wave(p *ui.Painter, period float64) float32 {
	return float32(math.Mod(p.Now().Sub(supportEpoch).Seconds(), period) / period)
}
