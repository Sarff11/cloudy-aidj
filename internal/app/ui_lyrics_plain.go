package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

// plainLyrics shows lyrics without times, as a file's tags may carry them
// (lyrics.IsPlain): all of them alike, to scroll through, none lit and
// none followed, at size, centered when center. It returns what scrolls.
func (a *app) plainLyrics(lines []lyrics.Line, size func() float32, center bool) ui.Element {
	align := s.Start
	if center {
		align = s.Center
	}
	scroll := ui.ScrollView().Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Padding(24, 12, 48, 0))
	a.lyricFace(scroll).Children(func() {
		ui.Column().Style(s.Gap(func() float32 { return size() * 0.55 }), s.Align(align), s.Shrink(0)).Children(func() {
			ui.Text("歌词无时间轴，不随播放滚动").Style(s.FontSize(13), s.TextColor(white.Alpha(0.4)), s.Font(now(a.fontFamily)))
			for _, l := range lines {
				if l.Text == "" {
					ui.Box().Style(s.Height(func() float32 { return size() * 0.6 }))
					continue
				}
				line := ui.Text(l.Text).Style(s.FontSize(size), s.FontWeight(700), s.LineHeight(1.3), s.LetterSpacing(-0.3), s.TextColor(white.Alpha(0.78)), s.TextAlign(align))
				a.lyricLineMenu(line, l)
			}
		})
	})
	return scroll
}
