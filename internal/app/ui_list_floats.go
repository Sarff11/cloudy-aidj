package app

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// listFloatAway is how many rows a list is scrolled past before its button
// back to the top shows.
const listFloatAway = 12

// listFloats are the two small round buttons at the lower right of a list
// of songs, over the rows: back to the top, once scrolled well away from
// it, and under it, to the song playing, when it is in the list and out of
// view. Long playlists and the daily songs had no way back but scrolling
// (viewers, 1.3.1).
func (a *app) listFloats(l *trackList, bottom func() float32) {
	view := now(func() [2]int {
		a.pageScroll.Y()
		first, last := l.list.Visible()
		return [2]int{first, last}
	})
	// The row of the song playing, or -1.
	playing := now(func() int {
		cur := a.pl.Current()
		if cur == nil || l.grid {
			return -1
		}
		ref := cur.Ref()
		i := slices.IndexFunc(l.tracks, func(tr music.Track) bool { return tr.Ref() == ref })
		if i < 0 || i >= len(a.trackRow) {
			return -1
		}
		return a.trackRow[i]
	})
	away := ui.NewMemo(func() bool {
		row, v := playing(), view()
		return row >= 0 && v[1] >= v[0] && (row < v[0] || row > v[1])
	})
	ui.Column().Style(s.Position(s.Absolute), s.Right(pagePad), s.Bottom(func() float32 { return bottom() + 16 }), s.Gap(10)).Children(func() {
		float := func(shown func() bool, label string, icon *ui.SVG, turn float32, do func()) {
			ui.Show(shown, func() {
				b := ui.ButtonBase().FocusRing(false).Label(label).Tooltip(label).OnClick(do)
				a.pane(b, 20, false).Style(square(40), centered, s.Radius(999), s.TextColor(pal.text.Alpha(0.8)), s.Hover(s.TextColor(pal.text)),
					s.Shadow(s.BoxShadow{Y: 4, Blur: 14, Spread: -4, Color: s.RGBA(0, 0, 0, 0.3)}))
				if a.motion != motionOff {
					b.Style(s.Enter(s.Opacity(0), s.Scale(0.6)), s.Exit(s.Opacity(0), s.Scale(0.6)), ui.Animate(&ui.Transition{Animation: motionPane, Opacity: true, Pose: true, Position: true}))
				}
				b.Children(func() { ui.Icon(icon).Style(square(16), s.Rotate(turn)) })
			})
		}
		// Both glide there, rather than jump (the user, 1.3.2-test.1).
		float(func() bool { return view()[0] > listFloatAway }, "回到顶部", iconDown, 180, func() { a.pageScroll.ScrollTo(0, 0, listGlide) })
		float(away.Get, "定位到正在播放", iconLocate, 0, func() {
			if row := ui.Untrack(playing); row >= 0 {
				l.list.ScrollTo(row, s.Center, listGlide)
			}
		})
	})
}

// listGlide is how the list glides to the top or to the song playing.
var listGlide = ui.Animation{Duration: 520 * time.Millisecond, Ease: ui.EaseInOut}
