package app

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// countBadge is how many wait in what a capsule opens, as a small capsule
// of the accent: the caller places it.
func countBadge(n func() int, bg, ink s.Color) ui.Element {
	return ui.Box().PassThrough(true).Style(s.MinWidth(15), s.Height(15), s.PaddingX(4), s.Shrink(0), s.Radius(999), s.Background(bg), centered).Children(func() {
		ui.Text(now(func() string { return countText(n()) })).Style(s.FontSize(10.5), s.FontWeight(600), s.LineHeight(1), s.TextAlign(s.Center),
			s.TextColor(ink), s.SingleLine(true), s.Y(-0.5))
	})
}

// countBadgeWidth is about how wide countBadge of n is, with its margin, for
// a row that makes room for it; none, 0.
func countBadgeWidth(n int) float32 {
	if n <= 0 {
		return 0
	}
	return 6 + max(15, 8+6.5*float32(len(countText(n))))
}

func countText(n int) string {
	if n >= 100 {
		return "99+"
	}
	return strconv.Itoa(n)
}

// One quiet NetEase-style badge for conversations.
func privateUnreadBadge(count func() int, label func() string) {
	when(func() bool { return count() > 0 }, func() {
		ui.Box().PassThrough(true).Label(now(label)).Style(s.MinWidth(18), s.Height(18), s.PaddingX(4), s.Shrink(0), s.Radius(999), s.Background(dangerColor), centered).Children(func() {
			// Digits have no descenders: optically center their ink rather than
			// the font's line box, which reserves space below the baseline.
			ui.Text(now(func() string { return countText(count()) })).Style(s.FontSize(10.5), s.FontWeight(600), s.LineHeight(1), s.TextAlign(s.Center),
				s.TextColor(white), s.SingleLine(true), s.Y(-0.5))
		})
	})
}
