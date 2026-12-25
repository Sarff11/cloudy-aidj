package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The pages of the listener's own songs (本地音乐, 下载歌曲, 我的音乐云盘)
// head their lists as a playlist or an album heads its: a cover, what kind
// of list it is, its name, a line of what it holds, and a row of buttons
// that starts with 播放 and 随机播放, has what the page does most, and ends
// in a ⋯ with the rest. A narrow window, or the drawer open beside it,
// leaves the buttons their icons alone, as on a playlist's page.

// listHead is what a page of the listener's own songs says at its head.
type listHead struct {
	kind        string
	title, meta func() string
	warn        func() string // what went wrong, under meta, in the accent
	cover       func() string
	covers      func() []string // stacked on the right, as a playlist's are
	tracks      func() []music.Track
	// hint takes the buttons' place while songs are being chosen.
	hint func() string
	// buttons are the page's own, after 播放 and 随机播放; words says
	// whether they keep theirs.
	buttons func(words func() bool)
	// more is what the ⋯ at the row's end opens; none, no ⋯.
	more func() [][]menuAction
	// below is under the buttons: a download on its way.
	below func()
}

// listHeader draws h as the head of a page of songs.
func (a *app) listHeader(h listHead) {
	ui.Row().Style(s.Gap(28), s.Align(s.End), s.Padding(0, 0, 26, 0)).Children(func() {
		a.headCover(h.cover)
		info := ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8))
		a.loadedIn(info, 0)
		info.Children(func() {
			ui.Text(h.kind).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.accent))
			ui.Text(now(h.title)).Style(s.FontSize(30), s.FontWeight(800), s.LetterSpacing(-0.6), s.MaxLines(2), s.LineHeight(1.2))
			ui.Text(now(h.meta)).Style(s.FontSize(13), s.TextColor(pal.muted))
			if h.warn != nil {
				when(func() bool { return h.warn() != "" }, func() { ui.Text(now(h.warn)).Style(s.FontSize(12.5), s.TextColor(pal.accent)) })
			}
			hint := h.hint
			if hint == nil {
				hint = just("")
			}
			when(func() bool { return hint() != "" }, func() {
				ui.Text(now(hint)).Style(s.FontSize(12.5), s.TextColor(pal.muted), s.Margin(10, 0, 0, 0))
			}, func() {
				words := now(func() bool { return !playlistTight(a.pageWidth()) })
				buttons, fit := a.headRow(func() bool { return !words() })
				a.loadedIn(buttons, 2)
				buttons.Children(func() {
					when(func() bool { return len(h.tracks()) > 0 }, func() {
						pillButton(iconPlay, "播放", pal.accent, pal.onAccent).OnClick(func() { a.playList(h.tracks(), false) })
						a.wordPill(iconShuffle, just("随机播放"), words).OnClick(func() { a.playList(h.tracks(), true) })
					})
					if h.buttons != nil {
						h.buttons(words)
					}
					if h.more != nil {
						more := iconButton(iconMore, 18, pal.text, "更多").Style(s.MarginLeft(fit.bareGap))
						more.OnClick(func() { a.menuBelow(more, false, h.more(), nil) })
					}
				})
			})
			if h.below != nil {
				h.below()
			}
		})
		a.coverStackURLs(h.covers)
	})
}

// listCovers are the first three different covers of tracks, to stack
// beside a head.
func listCovers(tracks []music.Track) []string {
	urls := make([]string, 0, 3)
	seen := map[string]bool{}
	for i := range tracks {
		url := tracks[i].Album.ImageURL
		if url != "" && !seen[url] {
			seen[url] = true
			urls = append(urls, url)
			if len(urls) == 3 {
				break
			}
		}
	}
	return urls
}
