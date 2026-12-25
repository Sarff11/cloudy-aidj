package app

import (
	"math"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Mica over a desktop of one black, or with transparency effects off, is one
// flat color, and what the page lays over it is known to the pixel. So the
// page then paints it itself and leaves nothing for Windows to blend: on an
// HDR display Windows blends a window in sRGB while it animates it open or
// away and in linear light once it rests, and the page, darker by a third of
// its light until then, jumped (the user's recording, 2026-12-22).

// flatMaterial is the window's material where it is one flat color. known is
// false where it is not, or not known to be; linear tells that Windows blends
// what lies over it in linear light, on an HDR display.
type flatMaterial struct{ known, linear bool }

// micaDark and micaLight are Mica as Windows paints it over black, and in
// place of itself with transparency effects off.
var (
	micaDark  = s.RGB(32, 32, 32)
	micaLight = s.RGB(243, 243, 243)
)

func micaFlat(dark bool) s.Color {
	if dark {
		return micaDark
	}
	return micaLight
}

// readMaterial finds out what the window's material is, off the main thread:
// asking Windows for its displays takes a millisecond or so, and the shader
// is compiled once the start is over (warmShaders).
func (a *app) readMaterial() {
	if a.win == nil || !a.flatSoon {
		return
	}
	h := a.win.NativeHandle()
	a.flatDisplay = displayOf(h)
	a.flatRead++
	read := a.flatRead
	go func() {
		m := flatMaterialOf(h)
		if m.known {
			// Compiled before the page draws with it, which would wait.
			pageFlatShader()
		}
		a.post(func() {
			// A later reading says what is so now, whichever ends last.
			if a.flatRead == read && a.flat != m {
				a.flat = m
				a.redraw()
			}
		})
	}()
}

// materialMoved reads the material again once the window is dragged to
// another display, which may not show HDR as the one it left does.
func (a *app) materialMoved() {
	if a.win != nil && a.flatSoon && displayOf(a.win.NativeHandle()) != a.flatDisplay {
		a.readMaterial()
	}
}

// flatPage is the material the page paints itself, over which it leaves
// nothing to see through. Not with glass over one of the page and the sidebar
// alone, whose veils blend over it too.
func (a *app) flatPage() flatMaterial {
	if a.windowMaterial != mygo.VibrancySidebar || a.settings.sidebarGlass() != a.settings.mainGlass() {
		return flatMaterial{}
	}
	return a.flat
}

// over is c as it shows over the material, opaque.
func (m flatMaterial) over(c s.Color, dark bool) s.Color {
	base, al := micaFlat(dark), float64(c.A)/255
	if m.linear {
		al = hdrAlpha(al, 0.25*toLinear(float64(c.R)/255)+0.5*toLinear(float64(c.G)/255)+0.25*toLinear(float64(c.B)/255))
	}
	mix := func(c, b uint8) uint8 {
		x, y := float64(c)/255, float64(b)/255
		if m.linear {
			return uint8(math.Round(255 * toSRGB(al*toLinear(x)+(1-al)*toLinear(y))))
		}
		return uint8(math.Round(255 * (al*x + (1-al)*y)))
	}
	return s.RGB(mix(c.R, base.R), mix(c.G, base.G), mix(c.B, base.B))
}

// hdrAlpha is the alpha Windows blends a color of alpha a with in linear
// light, f its lightness there, a quarter red, half green and a quarter blue:
// more for a dark color and less for a light one, for it to come out near what
// it does in sRGB. It has the form of DirectWrite's correction of text for
// gamma, its four numbers fitted to what Windows 11 shows of 26 colors at 19
// alphas (0.3 of 255 off on average, 2 at most).
func hdrAlpha(a, f float64) float64 {
	return a + a*(1-a)*((0.0394*f-0.1433)*a-1.8029*f+0.9642)
}

func toLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func toSRGB(v float64) float64 {
	if v <= 0.0031308 {
		return v * 12.92
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}

// pageCover is what glassPageBackdrop lays over the material: a tint, the
// cover fading out and the one coming in, k of the way, and a white veil.
type pageCover struct {
	tint          s.Color
	before, shown *ui.Bitmap
	k, veil       float32
}

// The page's layers: how much of the tint lies at the top and the foot, and
// how much of the cover.
const (
	pageTintTop  = 0.28
	pageTintFoot = 0.04
	pageCoverAt  = 0.32
)

// draw lays the cover over the window's own material.
func (v pageCover) draw(p *ui.Painter, r ui.Rect) {
	p.FillGradient(r, ui.LinearGradient{Angle: 180, From: v.tint.Alpha(pageTintTop), To: v.tint.Alpha(pageTintFoot)}, 0)
	if v.before != nil {
		p.ImageRegion(v.before, ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(pageCoverAt * (1 - v.k))})
	}
	if v.shown != nil {
		p.ImageRegion(v.shown, ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(pageCoverAt * v.k)})
	}
	if v.veil > 0.005 {
		p.Fill(r, white.Alpha(v.veil), 0)
	}
}

// drawFlat paints the cover and the flat material m under it in one, opaque.
func (v pageCover) drawFlat(p *ui.Painter, r ui.Rect, m flatMaterial, dark bool) {
	before, shown := float32(0), float32(0)
	if v.before != nil {
		before = pageCoverAt * (1 - v.k)
	}
	if v.shown != nil {
		shown = pageCoverAt * v.k
	}
	pageFlatShader().Draw(p, r, shader.Options{
		Uniforms: map[string]any{
			"Tint": v.tint.Alpha(1), "Base": micaFlat(dark), "Top": float32(pageTintTop), "Foot": float32(pageTintFoot),
			"Before": before, "Shown": shown, "Veil": v.veil, "Linear": b2f(m.linear),
		},
		Images: [4]*ui.Bitmap{v.before, v.shown},
	})
}

// pageFlatShader lays what pageCover.draw does over Base: the layers over one
// another in sRGB, as the window's frames are drawn, then all of them over
// Base as Windows does, in linear light where Linear is 1 (hdrAlpha).
var pageFlatShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(pageFlatSource) })

const pageFlatSource = `package main

var Tint vec4
var Base vec4
var Top float
var Foot float
var Before float
var Shown float
var Veil float
var Linear float

func lay(under vec4, c vec3, a float) vec4 {
	return vec4(c*a+under.rgb*(1.0-a), a+under.a*(1.0-a))
}

func toLinear(c vec3) vec3 {
	return mix(c/12.92, pow((c+0.055)/1.055, vec3(2.4)), step(vec3(0.04045), c))
}

func toSRGB(c vec3) vec3 {
	return mix(c*12.92, 1.055*pow(max(c, vec3(0.000001)), vec3(1.0/2.4))-0.055, step(vec3(0.0031308), c))
}

func Fragment(dst vec4, pos vec2) vec4 {
	at := pos / rectSize()
	c := vec4(Tint.rgb, 1.0) * mix(Top, Foot, clamp(at.y, 0.0, 1.0))
	c = lay(c, image0Sample(at*image0Size()).rgb, Before)
	c = lay(c, image1Sample(at*image1Size()).rgb, Shown)
	c = lay(c, vec3(1.0), Veil)
	flat := c.rgb + Base.rgb*(1.0-c.a)
	straight := clamp(c.rgb/max(c.a, 0.0001), 0.0, 1.0)
	lin := toLinear(straight)
	f := dot(lin, vec3(0.25, 0.5, 0.25))
	a := c.a + c.a*(1.0-c.a)*((0.0394*f-0.1433)*c.a-1.8029*f+0.9642)
	lit := toSRGB(mix(toLinear(Base.rgb), lin, a))
	return vec4(mix(flat, lit, Linear), 1.0)
}
`
