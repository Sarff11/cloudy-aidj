package app

import (
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// themeReveal is light turning dark, or dark light, as a round of the new
// theme growing out of the control that chose it until it covers the
// window: the window as it was is kept in a canvas the frame before the
// theme changes, and the window as it is now, the dialogs and menus over
// it too (the root holds the overlays), shows through a circle over it.
// It is the effect of the window's root while it plays.
//
// With 精简 motion it is a crossfade; with none, there is none.
type themeReveal struct {
	a      *app
	origin ui.Point // the center of the control, in the window
	apply  func()   // changes the theme
	lite   bool     // a crossfade, for 精简
	dark   bool     // whether the theme was dark as it was chosen
	other  bool     // what changes is not the theme (revealChange)

	old     *ui.Canvas // the window as it was
	applied time.Time  // when apply ran, the old window kept
	start   time.Time  // when the theme had changed, the reveal starting
	done    bool
}

// How long the round takes to cover the window, and the crossfade.
const (
	revealGrow = 460 * time.Millisecond
	revealMain = 900 * time.Millisecond // the main source's, across the whole window from its foot: calmer
	revealFade = 180 * time.Millisecond
)

// revealTheme changes the theme with apply, revealing it from the control
// at from (a rect in the window).
func (a *app) revealTheme(from ui.Rect, apply func()) {
	if a.win == nil || a.motion == motionOff || a.reveal != nil {
		apply()
		return
	}
	a.reveal = &themeReveal{a: a, origin: ui.Point{X: from.X + from.W/2, Y: from.Y + from.H/2}, apply: apply, lite: a.motion == motionLite, dark: a.pal.dark}
	a.redraw()
}

// revealChange is revealTheme for a change of something else, the theme
// staying as it is: the main source (makeMain), whose window is revealed
// from its account row. It reveals what apply changed from the frame after.
func (a *app) revealChange(from ui.Rect, apply func()) {
	a.revealTheme(from, apply)
	if r := a.reveal; r != nil && r.apply != nil && r.old == nil {
		r.other = true
	}
}

// revealFrame, run as the view is built, keeps each reveal going: it sets
// the root's effect, starts it once the theme changed, and ends it.
func (a *app) revealFrame() {
	c := ui.Current()
	end := func(r *themeReveal) {
		a.reveal, r.old = nil, nil
		c.Root().Effect(nil)
	}
	var loop *ui.FrameLoop
	follow(func() *themeReveal { return a.reveal }, func(r, _ *themeReveal) {
		if loop != nil {
			loop.Stop()
		}
		root := c.Root()
		if r == nil {
			root.Effect(nil)
			return
		}
		root.Effect(r)
		loop = ui.OnFrame(func(f ui.Frame) bool {
			switch {
			case a.reveal != r:
				root.Effect(nil) // gone meanwhile, as to free its memory
				return false
			case r.done:
				end(r)
				return false
			case !r.applied.IsZero() && r.start.IsZero():
				if r.other || c.Theme().Dark != r.dark {
					r.start = f.Now
				} else if f.Now.Sub(r.applied) > 150*time.Millisecond {
					// The theme stayed as it was, though the source said
					// otherwise: nothing to reveal.
					end(r)
					return false
				}
			}
			root.Repaint()
			return true
		})
	})
}

func (r *themeReveal) EffectMargin() ui.Point { return ui.Point{} }

func (r *themeReveal) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	s := p.Scale()
	cw, ch := content.Size()
	at := ui.Rect{X: box.X - inset.X/s, Y: box.Y - inset.Y/s, W: float32(cw) / s, H: float32(ch) / s}
	now := p.Now()
	switch {
	case r.old == nil:
		// The window as it was, kept; then the theme changes.
		r.old = ui.NewCanvas(cw, ch)
		r.old.Draw(p, func(cp *ui.Painter) {
			cp.ImageRegion(content, ui.Rect{}, ui.Rect{W: float32(cw), H: float32(ch)}, ui.ImageOptions{})
		})
		p.ImageRegion(content, ui.Rect{}, at, ui.ImageOptions{})
		r.a.post(func() {
			r.applied = time.Now()
			r.apply()
			// The theme changes as its source is set: one that stayed as it
			// was (深色 and 跟随系统 on a dark desktop) reveals nothing, and
			// the window as it was must not hold the window still.
			if !r.other && mygo.Theme.IsDark() == r.dark && r.a.reveal == r {
				r.a.reveal, r.old = nil, nil
			}
		})
		return
	case r.start.IsZero():
		// Waiting for the theme to change: as it was.
		p.ImageRegion(r.old.Bitmap(), ui.Rect{}, at, ui.ImageOptions{})
		return
	}
	span := revealGrow
	if r.other {
		span = revealMain
	}
	if r.lite {
		span = revealFade
	}
	t := min(float32(now.Sub(r.start))/float32(span), 1)
	if t >= 1 {
		p.ImageRegion(content, ui.Rect{}, at, ui.ImageOptions{})
		if !r.done {
			r.done = true
			r.a.post(func() {})
		}
		return
	}
	p.AnimationFrame()
	// The old window and the new in one pass, pixel by pixel: the new
	// within the round, alone, so that where it is see-through (the
	// window's material, glass) shows what the window will show, not the
	// old window under it; the old outside. A pixel wide edge, smooth.
	k := float32(-1)
	if r.lite {
		k = 1 - (1-t)*(1-t)
	}
	grow := 1 - (1-t)*(1-t)*(1-t) // quick at first, settling at the far corner
	if r.other {
		grow = easeInOutCubic(t) // gathering, then settling: what the window shows changes whole
	}
	o := ui.Point{X: r.origin.X - box.X, Y: r.origin.Y - box.Y}
	far := float32(0)
	for _, corner := range [4]ui.Point{{}, {X: box.W}, {Y: box.H}, {X: box.W, Y: box.H}} {
		far = max(far, float32(math.Hypot(float64(corner.X-o.X), float64(corner.Y-o.Y))))
	}
	revealShader().Effect(shader.Options{
		Images:   [4]*ui.Bitmap{r.old.Bitmap()},
		Uniforms: map[string]any{"Center": [2]float32{o.X, o.Y}, "Radius": grow * far, "Fade": k, "Inset": [2]float32{inset.X, inset.Y}},
	}).PaintEffect(p, box, content, inset)
}

// revealShader is the old window and the new, the new within a round of
// Radius around Center (DIPs from the box's corner), or faded in by Fade
// where it is 0 or more. image0 is the old window, its pixels from the
// content's corner, the box's corner Inset into it.
var revealShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Center vec2
var Radius float
var Fade float
var Inset vec2

func LayerEffect(pos vec2) vec4 {
	now := layerAt(pos)
	old := image0At(pos*pixelScale() + Inset)
	k := clamp((Radius-length(pos-Center))*pixelScale()+0.5, 0, 1)
	if Fade >= 0 {
		k = Fade
	}
	return mix(old, now, k)
}
`)
})
