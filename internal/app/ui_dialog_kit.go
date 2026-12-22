package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The dialogs share one head, one foot and one pair of buttons, the
// settings': a title of 20 with what it is about under it in 12.5 and a
// close button on the right; and at the foot, capsules of 32, the one that
// does what the dialog is for in the accent.

// dialogHeader is the head of a dialog: its title, a word under it if sub
// says one, and a button that closes it, if close is given.
func dialogHeader[T, S ui.StringValue](ink paneInk, title T, sub S, close func()) {
	ui.Row().Style(s.Padding(22, 20, 14, 28), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Text(title).Style(s.FontSize(20), s.FontWeight(s.Bold))
			if any(sub) != any("") {
				ui.Text(sub).Style(s.FontSize(12.5), s.TextColor(ink.muted), s.LineHeight(1.4))
			}
		})
		if close != nil {
			iconButton(iconX, 16, ink.muted, "关闭").OnClick(close)
		}
	})
}

// dialogFooter is the foot of a dialog, its buttons on the right.
func dialogFooter(buttons func()) {
	ui.Row().Style(s.Padding(14, 28, 22, 28), s.Gap(10), s.Align(s.Center), s.Justify(s.End)).Children(buttons)
}

// primaryButton is the button that does what a dialog is for: a capsule in
// the accent.
func primaryButton[L ui.StringValue](label L, icon *ui.SVG) ui.Element {
	return fillButton(label, icon, pal.accent, pal.onAccent)
}

// dangerButton is the button that deletes what a dialog names: red, whatever
// the accent.
func dangerButton[L ui.StringValue](label L, icon *ui.SVG) ui.Element {
	return fillButton(label, icon, dangerColor, white)
}

// fillButton is a capsule of 32 filled with fill. Disabled, it is dimmed.
func fillButton[L ui.StringValue](label L, icon *ui.SVG, fill, fg s.Color) ui.Element {
	return ui.ButtonBase().Label(label).FocusRing(false).Style(s.Height(32), s.PaddingX(18), s.Gap(6), s.Radius(999), s.Align(s.Center), s.Shrink(0),
		s.TextColor(fg), s.Background(fill), s.Hover(s.Background(lighter(fill))), s.Pressed(s.Scale(0.96)), turnCard,
		s.Disabled(s.Background(fill), s.Opacity(0.45), s.Scale(1))).Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(square(14))
		}
		ui.Text(label).Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.SingleLine(true))
	})
}
