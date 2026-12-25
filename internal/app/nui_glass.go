package app

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// nPaneSurface is paneSurfaceAt for a window that floats: it glazes e, a pane of
// the scene, as the listener chose, or fills it where there is no glass.
func (a *app) nPaneSurface(e ui.Element, radius float32, scene glassScene) {
	dark := a.pal.dark
	e.Style(s.Radius(radius))
	line := s.RGBA(0, 0, 0, 0.1)
	if dark {
		line = nWhite(0.14)
	}
	switch {
	case !a.settings.glassIn(scene):
		plate, line := a.pal.pane, s.RGBA(0, 0, 0, 0.12)
		if dark {
			plate, line = a.paneOverDark(), white.Alpha(0.12)
		}
		e.Style(s.Background(plate), s.BorderWidth(0.5), s.BorderColor(line))
	case !a.settings.frosted(scene):
		e.Material(a.paneGlass(dark, 0, scene))
	case dark:
		e.Material(glass.Glass{Tint: s.RGBA(14, 14, 18, 0.62)}).Style(s.BorderWidth(0.5), s.BorderColor(line))
	default:
		e.Material(glass.Glass{Tint: s.RGBA(250, 250, 252, 0.58)}).Style(s.BorderWidth(0.5), s.BorderColor(line))
	}
}
