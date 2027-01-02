package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// fieldBox is what a field of a pane is written in: soft, its line lit in
// the accent while it has the keyboard. The field in it is bare.
func fieldBox(ink paneInk, radius float32) ui.Element {
	return ui.Row().Style(s.Radius(radius), s.Align(s.Center), s.Background(ink.hover), s.BorderWidth(1), s.BorderColor(ink.line),
		s.FocusWithin(s.Shadow(s.BoxShadow{Spread: 3, Color: pal.accent.Alpha(0.25)}), s.BorderColor(pal.accent.Alpha(0.6))))
}

// fieldPill is the fieldBox of a line: a capsule.
func fieldPill(ink paneInk) ui.Element {
	return fieldBox(ink, 999).Style(s.Height(40), s.PaddingX(16))
}

// retryButton asks again for what did not load.
func (a *app) retryButton(label string, fn func()) ui.Element {
	return settingButton(a.inkOn(false), label, iconReload, false, false).OnClick(fn)
}
