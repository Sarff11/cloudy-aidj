package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) privateMessagePane(panel ui.Element, content func()) {
	if a.settings.GlobalGlass || a.settings.glassIn(sceneDialog) {
		a.dialogPane(panel, 26, false)
		panel.Children(content)
		return
	}
	panel.Style(s.Radius(26), s.BorderWidth(.5), s.BorderColor(now(func() s.Color {
		if a.pal.dark {
			return white.Alpha(.12)
		}
		return s.RGBA(0, 0, 0, .12)
	})), s.Background(now(func() s.Color {
		if a.pal.dark {
			return s.Hex("#232327")
		}
		return s.Hex("#f6f6f8")
	})))
	panel.Children(func() {
		ui.Box().Key("dm-pane-surface").PassThrough(true).Cache().Style(s.Position(s.Absolute), s.Top(-.5), s.Left(-.5), s.Right(-.5), s.Bottom(-.5), s.Radius(26), s.Shadow(s.BoxShadow{Y: 18, Blur: 44, Spread: -12, Color: s.RGBA(0, 0, 0, .45)}))
		ui.Column().Key("dm-pane-content").Style(fills).Children(content)
	})
}
