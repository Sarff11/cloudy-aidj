package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The order mode of the listener's own playlist, from its three dots: its
// rows are there to be dragged, a press on one chooses it rather than plays
// it, and those chosen are dragged together. Each move is kept as it is made;
// 完成 or Escape only leaves.

// startOrder enters the order mode of playlist ref, its songs in view.
func (a *app) startOrder(ref music.Ref) {
	a.batch = batchSelection{on: true, order: true, playlist: ref, selected: map[music.TrackKey]bool{}}
	// In the playlist's own order, all of it.
	v := &a.plView
	v.sort, v.query, v.album = 0, "", ""
	a.orderGlide++
	a.redraw()
}

// ordering reports whether the order of playlist ref is being changed.
func (a *app) ordering(ref music.Ref) bool { return a.batch.order && a.batchActive(ref) }

// orderGlides brings the songs up under the window's top as the order mode
// begins at the head of the page, which leaves room for few of them.
func (l *trackList) orderGlides(top float32) {
	a := l.a
	was := a.orderGlide
	follow(func() int { return a.orderGlide }, func(n, _ int) {
		if n == was {
			return
		}
		was = n
		// The line over the songs stays in view with them.
		afterPaint(func() {
			if first, _ := l.list.Visible(); first > 0 || !l.head.Valid() {
				return
			}
			h, list := l.head.LayoutBounds(), l.list.LayoutBounds()
			if y := h.Y + h.H - list.Y - top - 60; y > 0 {
				a.pageScroll.ScrollTo(0, min(a.pageScroll.Y()+y, a.pageScroll.MaxY()), listGlide)
			}
		})
	})
}

// songGrip is what a row is dragged by, as it shows: two columns of dots.
func songGrip(held func() bool) {
	ink := inkTo(func() s.Color {
		if held() {
			return pal.muted
		}
		return pal.faint
	}, motionHover)
	ui.Box().Style(s.Width(16), s.Height(20), s.Shrink(0), s.Columns(s.Repeat(2, s.Fixed(2.5))), s.Gap(3.5), s.Padding(3, 4)).Children(func() {
		for range 6 {
			ui.Box().Style(square(2.5), s.Radius(999), s.Background(ink.Get))
		}
	})
}

// orderBar is the row over the player bar in the order mode: what to do, or
// how many are chosen, and 完成.
func (a *app) orderBar(pl func() *music.Playlist) {
	n := now(func() int { return a.batchCount(pl()) })
	a.floatBar().Children(func() {
		ui.Icon(iconReorder).Style(square(16), s.Shrink(0), s.TextColor(pal.accent))
		ui.Show(func() bool { return n() > 0 }, func() {
			ui.Text(func() string { return fmt.Sprintf("已选 %d 首", n()) }).Style(s.FontSize(12.5), s.FontWeight(600), s.SingleLine(true), s.Shrink(0))
		})
		ui.Text(func() string {
			if n() > 0 {
				return "拖动其中一首，选中的会一起移动"
			}
			return "拖动歌曲调整顺序，松手即保存"
		}).Style(s.FontSize(12.5), s.TextColor(pal.muted), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
		ui.Show(func() bool { return n() > 0 }, func() {
			pillButton(nil, "取消选择", pal.solid, pal.text).OnClick(func() { a.batch.selected = map[music.TrackKey]bool{} })
		})
		pillButton(iconCheck, "完成", pal.accent, pal.onAccent).OnClick(a.cancelBatch)
	})
}
