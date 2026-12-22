package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func explicitBadge(ink, under s.Color, size float32) ui.Element {
	return ui.Box().Key("explicit").Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(3), s.Align(s.Center), s.Justify(s.Center), s.Background(ink.Alpha(0.75))).
		Label("Explicit").Tooltip("Explicit：含有不适合未成年人的内容").Children(func() {
		ui.Text("E").Style(s.FontSize(size*0.72), s.FontWeight(800), s.TextColor(under), s.SingleLine(true))
	})
}

// originalBadge marks the song a search's covers are of, put first among
// its songs (#484). Outlined, as VIP is, in the muted ink: a fact, not a
// warning.
func originalBadge(ink s.Color) ui.Element {
	return ui.Box().Key("original-song").Style(s.NoShrink(true), s.Padding(0, 4), s.Radius(3), s.BorderWidth(1), s.BorderColor(ink.Alpha(0.5))).
		Label("原唱").Tooltip("搜到的翻唱大多翻自这首").Children(func() {
		ui.Text("原唱").Style(s.FontSize(9), s.FontWeight(800), s.TextColor(ink), s.SingleLine(true))
	})
}
