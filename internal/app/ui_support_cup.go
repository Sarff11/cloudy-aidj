package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/cloudmark"
)

// The support page's picture: a latte seen from above, the app's C poured
// in its milk. It is drawn in layers, with the shadows between them
// painted: an SVG here has no blur.

// The picture's size, and the middle of the cup in it.
const (
	cupArtW, cupArtH = 660, 330
	cupX, cupY       = 548, 188
)

// cupSaucer is what lies under the cup: a light behind it, the saucer and
// the well in it.
var cupSaucer = themed(cupArtW, cupArtH, func(dark bool) string {
	rim, well, lip := pick2(dark, "#7d4a63", "#ffffff"), pick2(dark, "#51304a", "#f1d9d1"), pick2(dark, "#8d5870", "#ffffff")
	return fmt.Sprintf(`<defs><linearGradient id="s" x1=".15" y1=".05" x2=".85" y2=".95"><stop offset="0" stop-color="%s"/><stop offset="1" stop-color="%s"/></linearGradient>`, rim, well) +
		fmt.Sprintf(`<linearGradient id="w" x1=".15" y1=".05" x2=".85" y2=".95"><stop offset="0" stop-color="%s"/><stop offset="1" stop-color="%s"/></linearGradient></defs>`, well, lip) +
		fmt.Sprintf(`<circle cx="%d" cy="%d" r="156" fill="url(#s)"/><circle cx="%d" cy="%d" r="155.25" fill="none" stroke="#fff" stroke-opacity="%s" stroke-width="1.5"/><circle cx="%d" cy="%d" r="121" fill="url(#w)"/>`,
			cupX, cupY, cupX, cupY, pick2(dark, ".22", ".9"), cupX, cupY)
})

// cupFull is the cup and what is in it.
var cupFull = themed(cupArtW, cupArtH, func(dark bool) string {
	const scale = 2.05
	mark := func(attrs string) string {
		return fmt.Sprintf(`<g transform="translate(%.2f %.2f) scale(%.2f)"><path d="%s" %s/></g>`,
			cupX-cloudmark.CX*scale, cupY-cloudmark.CY*scale, scale, markD(), attrs)
	}
	at := fmt.Sprintf(`cx="%d" cy="%d"`, cupX, cupY)
	return `<defs><linearGradient id="p" x1=".15" y1=".05" x2=".85" y2=".95"><stop offset="0" stop-color="#fff"/><stop offset="1" stop-color="#e4d2cc"/></linearGradient>` +
		`<linearGradient id="i" x1=".15" y1=".05" x2=".85" y2=".95"><stop offset="0" stop-color="#c7aca4"/><stop offset=".55" stop-color="#efe1dc"/><stop offset="1" stop-color="#fff"/></linearGradient>` +
		`<radialGradient id="c"><stop offset="0" stop-color="#9a5f38"/><stop offset=".72" stop-color="#8a5230"/><stop offset=".93" stop-color="#6e3d22"/><stop offset="1" stop-color="#b97f50"/></radialGradient>` +
		// The shade the rim throws on the coffee, from the upper left.
		`<radialGradient id="d" cx=".57" cy=".59" r=".6"><stop offset="0" stop-color="#3a1c0d" stop-opacity="0"/><stop offset=".74" stop-color="#3a1c0d" stop-opacity="0"/><stop offset="1" stop-color="#3a1c0d" stop-opacity=".5"/></radialGradient>` +
		`<linearGradient id="f" x1=".2" y1="0" x2=".8" y2="1"><stop offset="0" stop-color="#fffaf2"/><stop offset="1" stop-color="#f3dcc0"/></linearGradient>` +
		fmt.Sprintf(`<clipPath id="k"><path transform="translate(%.2f %.2f) scale(%.2f)" d="%s"/></clipPath></defs>`, cupX-cloudmark.CX*scale, cupY-cloudmark.CY*scale, scale, markD()) +
		fmt.Sprintf(`<g transform="rotate(-42 %d %d)"><rect x="%d" y="%d" width="54" height="22" rx="11" fill="url(#p)"/><rect x="%d" y="%d" width="42" height="5" rx="2.5" fill="#fff" fill-opacity=".9"/></g>`, cupX, cupY, cupX+88, cupY-11, cupX+94, cupY-7) +
		`<circle ` + at + ` r="102" fill="url(#p)"/><circle ` + at + ` r="96" fill="url(#i)"/><circle ` + at + ` r="90" fill="url(#c)"/>` +
		// The milk, its edge soft where it meets the coffee, and the rings
		// it was poured in.
		mark(`fill="none" stroke="#c98f5f" stroke-opacity=".35" stroke-width="5" stroke-linejoin="round"`) +
		mark(`fill="#d9a878" stroke="#c98f5f" stroke-width="3" stroke-linejoin="round"`) +
		mark(`fill="url(#f)"`) +
		`<g clip-path="url(#k)" fill="none" stroke="#cf9a6c"><circle ` + at + ` r="52.9" stroke-width="1.8" stroke-opacity=".5"/><circle ` + at + ` r="44.3" stroke-width="1.4" stroke-opacity=".34"/></g>` +
		`<circle ` + at + ` r="90" fill="url(#d)"/>` +
		fmt.Sprintf(`<path d="M%d %dA86 86 0 0 1 %d %d" fill="none" stroke="#fff" stroke-opacity=".34" stroke-width="3" stroke-linecap="round"/>`, cupX-70, cupY-49, cupX-22, cupY-83)
})

// paintCup paints the picture in r, the top of a card, at its right.
func paintCup(p *ui.Painter, r ui.Rect, dark bool) {
	clipTop(p, r, mainRadius, func() {
		if dark {
			p.FillGradient(r, stops(160, "#3a2140", 0.0, "#7a3f57", 0.55, "#c67a63", 1.0), 0)
		} else {
			p.FillGradient(r, stops(160, "#fdeee6", 0.0, "#fbdcd6", 0.55, "#f8c9b4", 1.0), 0)
		}
		x, y := r.X+r.W-cupArtW+cupX, r.Y+cupY
		round := func(radius, dx, dy, blur float32, c s.Color) {
			p.Shadow(ui.Rect{X: x - radius, Y: y - radius, W: 2 * radius, H: 2 * radius}, radius, dx, dy, blur, 0, c)
		}
		shade := s.Hex(pick2(dark, "#2a1626", "#a8604e"))
		round(110, 0, 0, 130, white.Alpha(pick2(dark, float32(0.12), 0.6)))
		round(154, 6, 16, 30, shade.Alpha(pick2(dark, float32(0.5), 0.3)))
		rightArt(p, cupSaucer(dark), r, cupArtW)
		round(101, 7, 15, 18, shade.Alpha(pick2(dark, float32(0.62), 0.34)))
		rightArt(p, cupFull(dark), r, cupArtW)
	})
}
