package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// foldButton is 展开全部 n at the right of a section's title, which unfolds
// what the section holds past what it shows (foldGrid), and 收起 once open.
// 我的音乐, 私人雷达 and 今日为你推荐 have it.
func (a *app) foldButton(open func() bool, n func() int, toggle func()) ui.Element {
	label := now(func() string {
		if open() {
			return "收起"
		}
		return fmt.Sprintf("展开全部 %d", n())
	})
	b := ui.ButtonBase().Style(s.Height(28), s.PaddingX(12), s.Gap(6), s.Radius(999), s.Align(s.Center),
		s.Background(pal.hover), s.Hover(s.Background(pal.press)), turnColors).FocusRing(false).
		Role(ui.RoleDisclosure).Label(label).Expanded(now(open)).OnClick(toggle)
	return b.Children(func() {
		ui.Text(label).Style(s.FontSize(12.5), s.SingleLine(true))
		turn := eased(func() float32 { return b2f(open()) * 180 }, motionFast)
		ui.Icon(iconDown).Style(square(12), s.TextColor(pal.muted), ui.LivePose(func() s.Transform { return s.Transform{Rotate: turn.Get()} }))
	})
}
