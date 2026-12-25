package app

import (
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// wallFrostBlur and wallFootBlur are how much the covers blur at the top of
// the frost and at the foot of the wall, in DIPs, less and less toward the
// covers between.
const (
	wallFrostBlur = 16
	wallFootBlur  = 14
)

// wallSoften draws the covers of the wall softened: up into the frost they
// blur more and more and fade out, and down under the controls they blur
// and fade most of the way, for the controls to read over them. An element
// inside another takes a pass each, the inner across, the outer down, with
// the fade.
//
// It draws from the covers alone, with nothing of the backdrop: blurred
// with them, or painted over them, the backdrop lay twice in two bands
// where it is thin over the desktop, under the glass all over.
type wallSoften struct {
	fx          ui.ElementEffect
	frost, foot float32
	down        bool
}

func newWallSoften(frost, foot float32, down bool) *wallSoften {
	return &wallSoften{frost: frost, foot: foot, down: down, fx: wallSoftenShader().Effect(shader.Options{
		Uniforms: map[string]any{"Frost": frost, "Foot": foot, "FrostBlur": wallFrostBlur, "FootBlur": wallFootBlur, "Down": b2f(down)},
	})}
}

func (e *wallSoften) EffectMargin() ui.Point { return e.fx.EffectMargin() }

func (e *wallSoften) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	if p.Accelerated() {
		e.fx.PaintEffect(p, box, content, inset)
		return
	}
	// The CPU, drawing for want of a GPU, only fades them.
	scale := p.Scale()
	part := func(y, h, alpha float32) {
		src := ui.Rect{X: inset.X, Y: inset.Y + y*scale, W: box.W * scale, H: h * scale}
		p.ImageRegion(content, src, ui.Rect{X: box.X, Y: box.Y + y, W: box.W, H: h}, ui.ImageOptions{Tint: white.Alpha(alpha)})
	}
	if !e.down || box.H < e.frost+e.foot {
		part(0, box.H, 1)
		return
	}
	const strip = 2
	for y := float32(0); y < e.frost; y += strip {
		part(y, strip, smoothstep(0.1, 0.85, (y+strip/2)/e.frost))
	}
	part(e.frost, box.H-e.frost-e.foot, 1)
	for y := float32(0); y < e.foot; y += strip {
		part(box.H-e.foot+y, strip, 1-0.7*smoothstep(0, 0.9, (y+strip/2)/e.foot))
	}
}

var wallSoftenShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(wallSoftenSource) })

const wallSoftenSource = `package main

var Frost float
var Foot float
var FrostBlur float
var FootBlur float
var Down float

func LayerEffect(pos vec2) vec4 {
	size := rectSize()
	up := clamp(1.0-pos.y/Frost, 0.0, 1.0)
	low := clamp(1.0-(size.y-pos.y)/Foot, 0.0, 1.0)
	sigma := max(up*FrostBlur, low*FootBlur)
	c := layerSample(pos)
	px := 1.0 / pixelScale()
	if sigma > 0.3*px {
		// A Gaussian, out to 2.4 of its deviations. Covers going out of the
		// window go on past its edges.
		dir := vec2(1.0-Down, Down)
		sum := c
		all := 1.0
		for i := 1; i <= 14; i++ {
			x := float(i) * (2.4 / 14.0)
			w := exp(-0.5 * x * x)
			d := dir * x * sigma
			sum += w * (layerSample(clamp(pos-d, vec2(0.5*px), size-0.5*px)) + layerSample(clamp(pos+d, vec2(0.5*px), size-0.5*px)))
			all += 2.0 * w
		}
		c = sum / all
	}
	fade := smoothstep(0.1, 0.85, 1.0-up) * (1.0 - 0.7*smoothstep(0.0, 0.9, low))
	return c * mix(1.0, fade, Down)
}
`
