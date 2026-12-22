package app

import (
	"sync"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	nui "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// nGlass is barGlass for the new engine: the same shader, of the same source.
type nGlass struct{ barGlass }

var nGlassShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(barGlassSource) })

// PaintMaterial paints the glass over box; on the CPU, the plugin's (see
// barGlass.PaintMaterial).
func (g nGlass) PaintMaterial(p *nui.Painter, box nui.Rect, radii [4]float32) {
	if !p.Accelerated() {
		tint := nWhite(0.78)
		if g.dark {
			tint = s.RGBA(0, 0, 0, 0.78)
		}
		glass.Paint(p, box, radii[0], glass.Glass{Tint: tint})
		return
	}
	blur, uniforms := g.uniforms(box.W, box.H, radii[0])
	nGlassShader().Draw(p, box, shader.Options{Radius: radii[0], BackdropBlur: blur, Uniforms: uniforms})
}

// nPaneSurface is paneSurfaceAt for the new engine: it glazes e, a pane of
// the scene, as the listener chose, or fills it where there is no glass.
func (a *app) nPaneSurface(e nui.Element, radius float32, scene glassScene) {
	dark := a.pal.dark
	e.Style(s.Radius(radius))
	line := s.RGBA(0, 0, 0, 0.1)
	if dark {
		line = nWhite(0.14)
	}
	switch {
	case !a.settings.glassIn(scene):
		plate, line := a.pal.pane, ui.RGBA(0, 0, 0, 0.12)
		if dark {
			plate, line = a.paneOverDark(), white.Alpha(0.12)
		}
		e.Style(s.Background(nc(plate)), s.BorderWidth(0.5), s.BorderColor(nc(line)))
	case !a.settings.frosted(scene):
		e.Material(nGlass{a.paneGlass(dark, 0, scene)})
	case dark:
		e.Material(glass.Glass{Tint: s.RGBA(14, 14, 18, 0.62)}).Style(s.BorderWidth(0.5), s.BorderColor(line))
	default:
		e.Material(glass.Glass{Tint: s.RGBA(250, 250, 252, 0.58)}).Style(s.BorderWidth(0.5), s.BorderColor(line))
	}
}
