package app

import (
	"image"
	"math"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The still backdrop may be the cover itself (#893, settings.CoverBack), let
// run into one soft picture with all of its colors rather than its main one
// alone: four copies of it, large to small, each turned its own way, the
// whole twisted about two points and as dark as white reads over. It is
// painted once a song; or it flows, slowly, as Apple Music's does, a little
// faster with the bass, and stops where it is on pause.

// How the still backdrop is painted: in the cover's main color ("").
const (
	coverMelt = "melt" // the cover run together, still
	coverFlow = "flow" // and flowing
)

// coverScene is what the shader of the cover's backdrop is made ready as,
// among the scenes' (sceneWarm).
const coverScene = "cover"

// coverStill is the moment of the flow it is still at, and starts from.
const coverStill = 7

const coverSource = `package main

var Time float
var Gain float
var Turn float // of the whole, the cover's own
var Ground vec4
var Vivid vec4

func turn(p vec2, a float) vec2 {
	s := sin(a)
	c := cos(a)
	return vec2(c*p.x-s*p.y, s*p.x+c*p.y)
}

// twist turns the plane about c by a there, less and less out to r.
func twist(p vec2, c vec2, r float, a float) vec2 {
	d := p - c
	k := max(1.0-length(d)/r, 0.0)
	return c + turn(d, a*k*k*(3.0-2.0*k))
}

// cover is the cover at q of it, from 0 to 1, through a cubic B-spline: its
// few pixels, each many of the window's, show no edges between them.
func cover(q vec2) vec3 {
	n := image0Size()
	at := clamp(q, vec2(0), vec2(1))*(n-1.0)
	i := floor(at)
	f := at - i
	g := 1.0 - f
	w0 := g * g * g / 6.0
	w1 := (4.0 - 6.0*f*f + 3.0*f*f*f) / 6.0
	w3 := f * f * f / 6.0
	a := w0 + w1
	b := 1.0 - a
	lo := clamp(i-0.5+w1/a, vec2(0.5), n-0.5)
	hi := clamp(i+1.5+w3/b, vec2(0.5), n-0.5)
	top := image0Sample(lo).rgb*a.x + image0Sample(vec2(hi.x, lo.y)).rgb*b.x
	foot := image0Sample(vec2(lo.x, hi.y)).rgb*a.x + image0Sample(hi).rgb*b.x
	return top*a.y + foot*b.y
}

// lay lays a copy of the cover, w across, turned by a about o, over c.
func lay(c vec3, p vec2, o vec2, w float, a float) vec3 {
	q := turn(p-o, a)/w + 0.5
	e := min(min(q.x, 1.0-q.x), min(q.y, 1.0-q.y))
	if e <= 0.0 {
		return c
	}
	return mix(c, cover(q), smoothstep(0.0, 0.42, e))
}

func hash(p vec2) float {
	return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453)
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	p := (pos - 0.5*size) / max(size.x, size.y)
	t := Time
	p = twist(turn(p, Turn), vec2(0.12, -0.06), 0.9, 0.85)
	p = twist(p, vec2(-0.28, 0.12), 0.7, -0.75)
	c := cover(turn(p, t*0.1+0.4)/1.5 + 0.5)
	c = lay(c, p, vec2(-0.22, 0.05), 0.95, 0.2-t*0.14)
	c = lay(c, p, vec2(0.27, 0.0)+0.1*vec2(cos(t*0.2), sin(t*0.2)), 0.66, t*0.18)
	c = lay(c, p, vec2(-0.05, -0.05)+0.2*vec2(cos(2.0-t*0.24), sin(2.0-t*0.24)), 0.42, 1.0-t*0.22)
	c *= Gain
	l := dot(c, vec3(0.2126, 0.7152, 0.0722))
	// What of the cover is white or gray takes a little of its liveliest
	// color, or it would be cement: none, for one that has no other.
	const toward = 0.14
	v := Vivid.rgb * l / max(dot(Vivid.rgb, vec3(0.2126, 0.7152, 0.0722)), 0.02)
	pale := max(max(c.r, c.g), c.b)
	pale = 1.0 - smoothstep(0.04, 0.35, (pale-min(min(c.r, c.g), c.b))/max(pale, 0.001))
	c = mix(c, v, toward*pale)
	// Blurred, a cover's colors run to gray: the paler, the more they are
	// brought back, and those strong already hardly.
	hi := max(max(c.r, c.g), c.b)
	sat := (hi - min(min(c.r, c.g), c.b)) / max(hi, 0.001)
	c = max(vec3(l)+(c-l)*mix(2.3, 1.1, smoothstep(0.0, 0.6, sat)), vec3(0))
	// No lighter than white reads over, whatever the cover, its lights kept
	// apart rather than cut off, and its shades deepened.
	const most = 0.4
	to := most * (1.0 - exp(-l/most))
	c *= to * mix(0.7, 1.08, smoothstep(0.08, 0.3, to)) / max(l, 0.001)
	c = mix(c, Ground.rgb, 0.08)
	c *= 1.0 - 0.3*smoothstep(0.15, 1.0, pos.y/size.y)
	c += (hash(pos) - 0.5) * 0.008
	return vec4(clamp(c, 0.0, 1.0), 1)
}
`

var coverShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(coverSource) })

// coverPicture is a cover as its backdrop takes it: blurred, how light it is,
// and the most vivid of its colors.
type coverPicture struct {
	pic   *ui.Bitmap
	light float32
	vivid style.Color
}

// coverPictureOf is art's, none if it has none.
func coverPictureOf(art *artwork) coverPicture {
	if art == nil || art.failed || art.backdrop == nil {
		return coverPicture{}
	}
	return coverPicture{art.backdrop, art.light, vividOf(art.palette)}
}

// vividOf is the most vivid of a cover's colors.
func vividOf(palette []style.Color) (vivid style.Color) {
	vivid = style.RGB(128, 128, 128)
	most := 0.0
	for _, c := range palette {
		if _, s, v := hsv(float64(c.R)/255, float64(c.G)/255, float64(c.B)/255); s*v > most {
			vivid, most = c, s*v
		}
	}
	return vivid
}

// madeCover stands for a cover of tint where no song has one: patches of the
// colors such a cover has.
type madeCover struct {
	coverPicture
	tint style.Color
}

func makeCover(tint style.Color) madeCover {
	_, _, cs := coverColors(tint, nil, 4)
	const n = 48
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			c := cs[(x/16+2*(y/16))%4]
			if (x/16+y/16)%3 == 2 {
				c = c.Mix(style.RGB(0, 0, 0), 0.55)
			}
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = c.R, c.G, c.B, 255
		}
	}
	return madeCover{coverPicture{ui.NewBitmap(blurImage(img)), meanLight(img), tint}, tint}
}

// pictureShown is the picture the settings show the cover's backdrop with:
// Now Playing's cover, or one made up in tint's colors.
func (a *app) pictureShown(tint style.Color) coverPicture {
	if c := coverPictureOf(a.npArt); c.pic != nil {
		return c
	}
	made := &a.settingsView.madeCover
	if made.pic == nil || made.tint != tint {
		*made = makeCover(tint)
	}
	return made.coverPicture
}

// coverTurn is how far the backdrop of a cover of tint is turned: each its own
// way, or every song's would show the same curls in the same place.
func coverTurn(tint style.Color) float32 {
	h := uint32(tint.R)*7919 + uint32(tint.G)*104729 + uint32(tint.B)*1299709
	return float32(h%360) * math.Pi / 180
}

// drawCover paints cover's backdrop in r, at seconds t of its flow.
func drawCover(p *ui.Painter, r ui.Rect, cover coverPicture, tint style.Color, t float32) {
	_, ground := backdropColors(tint)
	o := shader.Options{Uniforms: map[string]any{
		"Time": t, "Ground": ground, "Vivid": cover.vivid, "Turn": coverTurn(tint),
		// A dark cover is lit a little, a light one dimmed.
		"Gain": float32(math.Min(math.Max(0.38/(float64(cover.light)+0.05), 0.85), 2.2)),
	}}
	o.Images[0] = cover.pic
	coverShader().Draw(p, r, o)
}

// coverBack is how the still backdrop is painted, "" while a scene is in its
// place.
func (s *settings) coverBack() string {
	if s.Fog || s.CoverBack != coverMelt && s.CoverBack != coverFlow {
		return ""
	}
	return s.CoverBack
}

// coverFlows reports whether the backdrop is set to the cover flowing.
func (s *settings) coverFlows() bool { return s.coverBack() == coverFlow }

// coverBackReady is coverBack once its shader is, until when the backdrop is
// painted in the cover's main color.
func (a *app) coverBackReady() string {
	if back := a.settings.coverBack(); back != "" && a.sceneReadyFirst(coverScene) {
		return back
	}
	return ""
}
