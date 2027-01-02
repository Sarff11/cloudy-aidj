package app

import (
	"encoding/json"
	"slices"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// A glassLook is one of the liquid glasses to choose from (settings.GlassLook).
type glassLook struct {
	id, label string
	// The rest is of LiquidDroid's materials, as its library/glass/src/
	// material.rs has them: how much the backdrop blurs, in DIPs, how clear
	// it is, from 0 to 1, and for one that fills its own, how much, light
	// and dark.
	blur, clear float32
	fill, dark  float32
	original    bool
}

// glassLooks are they, the first being Cloudy's own (barGlassSource).
var glassLooks = []glassLook{
	{id: "classic", label: "经典"},
	{id: "clear", label: "透明", original: true, blur: 0.78, clear: 1},
	{id: "thin", label: "薄玻璃", original: true, blur: 3.5, clear: 0.38},
	{id: "regular", label: "普通", original: true, blur: 12.25},
	{id: "panel", label: "面板", original: true, blur: 12, fill: 0.72, dark: 0.79},
}

// glassLookAt returns the place in glassLooks of the look chosen, the first
// for one unknown.
func glassLookAt(id string) int {
	return max(0, slices.IndexFunc(glassLooks, func(l glassLook) bool { return l.id == id }))
}

// glassTune is how the listener has set one of the original looks out
// (settings.GlassTunes). Each is from 0 to 1, the look as it is there at the
// middle.
type glassTune struct {
	Blur  float64 `json:"blur"`
	Bend  float64 `json:"bend"`
	Tint  float64 `json:"tint"`
	Color float64 `json:"color"`
	Shine float64 `json:"shine"`
	Ends  float64 `json:"ends"`
}

func defaultGlassTune() glassTune { return glassTune{0.5, 0.5, 0.5, 0.5, 0.5, 0.5} }

// UnmarshalJSON reads a tune over the default, as latentTune's does.
func (t *glassTune) UnmarshalJSON(b []byte) error {
	type plain glassTune
	p := plain(defaultGlassTune())
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*t = glassTune(p)
	return nil
}

// glassTuneOf is the tune of the look id, to be changed.
func (s *settings) glassTuneOf(id string) *glassTune {
	if s.GlassTunes == nil {
		s.GlassTunes = map[string]*glassTune{}
	}
	if s.GlassTunes[id] == nil {
		t := defaultGlassTune()
		s.GlassTunes[id] = &t
	}
	return s.GlassTunes[id]
}

// A glassStyle is a look, its place in glassLooks, as it is set out.
type glassStyle struct {
	look int
	tune glassTune
}

func (s settings) glassStyle() glassStyle {
	g := glassStyle{glassLookAt(s.GlassLook), defaultGlassTune()}
	if t := s.GlassTunes[glassLooks[g.look].id]; t != nil {
		g.tune = *t
	}
	return g
}

// barEndsSource is how much a bar width wide keeps to itself at x, 1 to 0:
// under what plays, and less so under the buttons at the end, words over
// words can't be read, however clear the glass (barGlassSource).
const barEndsSource = `
func barEnds(x, width float) float {
	side := max(width*0.5-220.0, 130.0)
	return max(1.0-smoothstep(side*0.72, side*1.02, x), 0.7*smoothstep(width-side*0.6, width-side*0.35, x))
}
`

// originalGlassSource draws a pane in any of LiquidDroid's materials as they
// are there, but for its press light, the shadow it casts itself and its
// tint. It is translated to Go's syntax from its library/glass/src/lens.wgsl,
// Apache-2.0, https://github.com/NiladriHazra/LiquidDroid at 3896a6a;
// continuous is Rune's sd_continuous, MIT, Copyright (c) 2026 Anomaly.
//
// Bend, Thick, Colorful, Shine and Ends set it out: at 1, and Ends at 0, it is as
// it is there. Two things never are. Cloudy's window is translucent where the page
// has painted little, and there what it has is taken as it looks over Base,
// the window's material, which can't be read: the original would fall back to
// a film with the page's words sharp under it. And corners are cut by the
// framework, the continuous outline only bending what shows.
const originalGlassSource = `package main

var Corner float
var Side float
var Dark float
var Clear float
var Fill float
var Bend float
var Thick float
var Colorful float
var Shine float
var Ends float
var Ink vec4
var Base vec4

func continuous(p, h vec2, r float) float {
	e := 1.52866483 * r
	q := h - abs(p)
	v := vec2(e) - q
	if v.x <= 0.0 || v.y <= 0.0 {
		return max(-q.x, -q.y)
	}
	u := atan2(v.y, v.x)*(4.0/3.14159265) - 1.0
	w := u * u
	return length(v) - e*(1.14602295+w*(-0.37573161+w*(0.30796609-0.07724354*w)))
}

func rolloff(d, height float) float {
	v := 1.0 - clamp(d/max(0.0001, height), 0.0, 1.0)
	return v * v / (1.0 + sqrt(max(0.0, 1.0-v*v)))
}

func gloss(depth, vertical, pixel float) float {
	if depth >= 8.0 {
		return 0.0
	}
	fall := clamp(0.5+(1.0-depth)/pixel, 0.0, 1.0)
	direct := 0.0
	if depth < 1.0 {
		direct = fall * (1.0 - 0.75*max(0.0, depth))
	}
	key := direct * clamp((vertical-0.173648)/0.826352, 0.0, 1.0)
	diffuse := clamp((vertical-0.615661)/0.384339, 0.0, 1.0) * clamp(1.0-depth*0.125, 0.0, 1.0)
	return min(1.0, key+diffuse/(1.0+11.333333*(1.0-diffuse)))
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	h := size * 0.5
	local := pos - h
	r := clamp(Corner, 0.0, min(h.x, h.y))
	q := abs(local) - h + vec2(r)
	out := max(q, vec2(0))
	l := length(out)
	inside := r - l - min(max(q.x, q.y), 0.0)
	n := vec2(0)
	if l > 0.0001 {
		n = sign(local) * out / l
	} else if q.x >= q.y {
		n.x = sign(local.x)
	} else {
		n.y = sign(local.y)
	}
	if r > 0.5 && r*1.52866483 < min(h.x, h.y) {
		at := continuous(local, h, r)
		inside = -at
		if inside < 40.0 {
			g := vec2(continuous(local+vec2(0.25, 0.0), h, r)-at, continuous(local+vec2(0.0, 0.25), h, r)-at)
			n = g / sqrt(max(dot(g, g), 0.000001))
		}
	}
	inside = max(inside, 0.0)
	pixel := max(abs(n.x)+abs(n.y), 0.0001) / pixelScale()

	short := Side
	small := 1.0 - smoothstep(24.0, 65.0, short)
	bevel := min(0.5*short, 20.0)
	peak := min(60.0, short)
	if Clear == 1.0 {
		bevel = 18.0
		peak = 32.5
	}
	// Bent more, the curve reaches further in too, or it would fold.
	bevel *= max(Bend, 1.0)
	peak *= Bend
	t := 1.0 - clamp(inside/bevel, 0.0, 1.0)
	t2 := t * t
	b := backdropSample(clamp(pos-n*(peak*rolloff(inside, bevel)), vec2(0.5), size-vec2(0.5)))
	rgb := b.rgb + Base.rgb*(1.0-b.a)
	y := dot(rgb, vec3(0.2126, 0.7152, 0.0722))
	chroma := rgb - vec3(y)
	milk := mix(vec3(1), vec3(0.092, 0.096, 0.115), Dark)
	lift := Fill
	c := vec3(0)
	if Fill > 0.65 {
		polish := t2 * (3.0 - 2.0*t)
		loss := Dark * y * (0.54 - 0.20*small)
		scatter := (1.0 - Dark) * (0.285 - 0.13*small) * (1.0 - y)
		lift += (1.0 - Fill) * mix(loss+scatter, 0.025*(1.0-y), Clear) * (1.0 - 0.38*polish)
		c = mix(vec3(y)+chroma*mix(1.20+0.1*Dark, 1.06, Clear), milk, lift)
	} else {
		reduction := y * 0.65
		if short <= 64.0 {
			reduction = y * 0.40
		}
		gain := 1.0 - reduction
		slope := mix(mix(0.504, gain, Dark), 0.955, Clear)
		black := 0.125 + 0.395*(1.0-Dark)*(1.0-Clear)
		saturation := mix(mix(0.96, gain*(1.3+0.39*reduction), Dark), 1.06, Clear)
		c = vec3(black+y*slope) + saturation*chroma
		lift = mix(mix(0.52, 0.46, Dark), 0.125, Clear)
		milk = mix(milk, vec3(1), Clear)
	}
	// Thinner than it is there it comes nearer to what is behind it, and
	// thicker nearer to its own color.
	c = mix(rgb, c, min(Thick, 1.0))
	c = vec3(dot(c, vec3(0.2126, 0.7152, 0.0722))) * (1.0 - Colorful) + c*Colorful
	lift *= min(Thick, 1.0)
	own := max(0.9*(Thick-1.0), 0.0)
	if Ends > 0.0 {
		own = 1.0 - (1.0-own)*(1.0-Ends*barEnds(pos.x, size.x))
	}
	c = mix(c, Ink.rgb, own)
	milk = mix(milk, Ink.rgb, own)
	lift = mix(lift, 1.0, own)
	reflection := gloss(inside, abs(n.y), pixel) * Shine
	exposed := c*mix(0.912, 1.267, Clear) + vec3(mix(0.147, 0.20, Clear))
	c = mix(c, exposed, reflection)
	there := smoothstep(0.0, 0.25, b.a)
	c = clamp(mix(mix(milk, vec3(1), min(reflection, 1.0)), c, there), vec3(0), vec3(1))
	alpha := mix(max(lift, min(reflection, 1.0)), 1.0, there)
	return vec4(c*alpha, alpha)
}
` + barEndsSource

var originalGlassShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(originalGlassSource) })

// paintOriginal paints the pane over box in one of LiquidDroid's looks.
func (g barGlass) paintOriginal(p *ui.Painter, box ui.Rect, radius float32) {
	blur, uniforms := g.originalUniforms(box.W, box.H, radius)
	originalGlassShader().Draw(p, box, shader.Options{Radius: radius, BackdropBlur: blur, Uniforms: uniforms})
}

// originalUniforms are what originalGlassSource takes for a pane w × h of
// corners radius, and how much what shows through it blurs.
func (g barGlass) originalUniforms(w, h, radius float32) (float32, map[string]any) {
	look, tune := glassLooks[g.style.look], g.style.tune
	side, dark, fill, ink := min(w, h), 0, look.fill, s.RGB(248, 248, 250)
	if g.basis > 0 {
		side = g.basis
	}
	if g.dark {
		dark, fill, ink = 1, look.dark, s.RGB(14, 14, 17)
	}
	ends := 0.
	if !g.surface {
		ends = tuneAt(tune.Ends, 0, 0.78, 0.97)
	}
	return float32(tuneAt(tune.Blur, 0, float64(look.blur), 28)), map[string]any{
		"Corner": radius, "Side": side / 2, "Dark": dark, "Clear": look.clear, "Fill": fill, "Ink": ink, "Base": micaFlat(g.dark),
		"Bend": tuneAt(tune.Bend, 0, 1, 2.2), "Thick": tuneAt(tune.Tint, 0, 1, 2),
		"Colorful": tuneAt(tune.Color, 0, 1, 2), "Shine": tuneAt(tune.Shine, 0, 1, 2.5), "Ends": ends,
	}
}
