package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// recentState is the songs played in Cloudy on this computer, as the
// 最近播放 page lists them: kept in history.json, as history.go does.
type recentState struct {
	played   []playedSong
	loaded   bool // whether history.json was read
	shown    []music.Track
	shownCur music.TrackKey
	tracks   []music.Track
	// sure is the 清空 button asked again, its next click clearing.
	sure bool
}

// recentPage lists the songs played on this computer, the one playing and
// then the latest first. It needs no account: the songs are this
// computer's own.
func (a *app) recentPage() {
	when(func() bool { return len(a.recentSongs()) == 0 }, func() {
		a.centered(just("还没有播放记录：在 Cloudy 里听过的歌会出现在这里"), nil)
	}, func() { a.toolRows(a.recentSongs, true, a.recentHeader) })
}

func (a *app) recentHeader() {
	r := &a.recent
	a.heading(just("最近播放"), func() string {
		if n := len(a.recentSongs()); n > 0 {
			return fmt.Sprintf("在这台电脑上用 Cloudy 听过的 %d 首", n)
		}
		return "在这台电脑上用 Cloudy 听过的歌曲"
	})
	ui.Row().Style(s.Gap(10), s.Margin(0, 0, 18, 0)).Children(func() {
		pillButton(iconPlay, "播放全部", pal.accent, pal.onAccent).OnClick(func() { a.playList(a.recentSongs(), false) })
		pillButton(iconShuffle, "随机播放", pal.solid, pal.text).OnClick(func() { a.playList(a.recentSongs(), true) })
		when(func() bool { return len(r.played) > 0 }, func() {
			clear := pillButton(iconTrash, now(func() string {
				if r.sure {
					return "再点一次清空"
				}
				return "清空记录"
			}), pal.solid, pal.text).Style(s.When(now(func() bool { return r.sure }), s.TextColor(pal.accent)))
			clear.OnClick(func() {
				if r.sure {
					a.clearHistory()
				}
				r.sure = !r.sure
			}).OnHover(func(in bool) {
				if !in {
					// Moved away from, it asks again from the start.
					r.sure = false
				}
			})
		})
	})
}
