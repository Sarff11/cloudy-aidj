package app

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// downloadsPage lists the songs saved to disk, and what is on its way.
func (a *app) downloadsPage() {
	follow(func() bool { return a.dl.loaded }, func(loaded, _ bool) {
		if !loaded {
			a.loadDownloads(false)
		}
	})
	const (
		listed = iota
		failed
		scanning
		none
	)
	by(func() int {
		on, _, _ := a.scanningDownloads()
		switch {
		case len(a.dl.items) > 0:
		case a.dl.err != "" && a.dl.queue.running == nil:
			return failed
		case on:
			return scanning
		case a.dl.queue.running == nil && len(a.dl.queue.waiting) == 0:
			return none
		}
		return listed
	}, func(kind int) {
		switch kind {
		case failed:
			a.centered(func() string { return a.dl.err }, func() { a.loadDownloads(true) })
		case scanning:
			a.centered(scanText(a.scanningDownloads), nil)
		case none:
			a.downloadsEmpty()
		default:
			a.toolRows(a.downloadTracks, true, a.downloadsHeader)
		}
	})
}

// downloadArtURL is the cover of the newest song saved, or of the one
// arriving while there is no other.
func (a *app) downloadArtURL() string {
	if len(a.dl.items) > 0 {
		return a.dl.items[0].Track.Album.ImageURL
	}
	if tr, ok := a.dl.queue.current(); ok {
		return tr.Album.ImageURL
	}
	return ""
}

// downloadCovers are the covers the page can stack beside its title.
func (a *app) downloadCovers() []string {
	urls := make([]string, 0, 3)
	seen := map[string]bool{}
	for _, it := range a.dl.items {
		url := it.Track.Album.ImageURL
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

// downloadsHeader is the page as a playlist is (listHeader): its newest
// cover, what it says, and what plays, shows or reads it.
func (a *app) downloadsHeader() {
	scan := scanText(a.scanningDownloads)
	a.listHeader(listHead{
		kind: "下载", title: just("下载歌曲"), meta: func() string {
			meta := "保存在本机"
			if len(a.dl.items) > 0 {
				var total time.Duration
				tracks := a.downloadTracks()
				for i := range tracks {
					total += tracks[i].Length()
				}
				meta = fmt.Sprintf("保存在本机 · %d 首 · %s · %s", len(a.dl.items), longTime(total), sizeText(a.downloadBytes()))
			}
			if at := scan(); at != "" {
				meta += " · " + at
			}
			return meta
		},
		cover: a.downloadArtURL, covers: a.downloadCovers, tracks: a.downloadTracks,
		buttons: func(words func() bool) {
			a.countPill(iconQueue, just("下载队列"), func() int { return a.downloadQueueCount() + len(a.dl.queue.failed) }, words).OnClick(a.openDownloadQueue)
		},
		more: func() [][]menuAction {
			var groups [][]menuAction
			if len(a.dl.items) > 0 {
				groups = append(groups, []menuAction{{label: "批量删除", icon: iconTrash, do: a.startDownloadBatch}})
			}
			return append(groups, []menuAction{
				{label: "打开文件夹", icon: iconFolder, do: a.openDownloadFolder},
				{label: "更换文件夹…", icon: iconFolderSwap, do: a.pickDownloadFolder},
				{label: "重新扫描", icon: iconReload, do: func() {
					a.loadDownloads(true)
					a.toast = "已重新读取下载歌曲"
				}},
			})
		},
		below: a.downloadProgress,
		hint: func() string {
			if a.downloadBatchActive() {
				return "选择歌曲，完成后在下方删除"
			}
			return ""
		},
	})
}

// downloadProgress shows the song arriving, how far it has come, and what
// waits behind it.
func (a *app) downloadProgress() {
	q := &a.dl.queue
	when(func() bool { _, ok := q.current(); return ok }, func() {
		share := now(func() float32 {
			if q.size <= 0 {
				return 0
			}
			return min(float32(q.done)/float32(q.size), 1)
		})
		ui.Column().Style(s.Gap(5), s.Margin(6, 0, 0, 0)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Icon(iconDownload).Style(square(13), s.TextColor(pal.accent))
				ui.Text(now(func() string { tr, _ := q.current(); return "正在下载 · " + tr.Name })).Style(s.FontSize(12), s.FontWeight(600), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
				pillButton(nil, "取消", pal.solid, pal.text).OnClick(a.cancelDownload)
			})
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Grow(1), s.MinWidth(40), s.Height(5), s.Radius(3), s.Background(pal.press)).Children(func() {
					ui.Box().Style(s.Height(5), s.Radius(3), s.Background(pal.accent), s.Width(func() s.Length { return s.Percent(100 * share()) }))
				})
				ui.Text(now(func() string {
					if q.size > 0 {
						return fmt.Sprintf("%s / %s", sizeText(q.done), sizeText(q.size))
					}
					return sizeText(q.done)
				})).Style(s.FontSize(10.5), s.FontFeatures("tnum"), s.TextColor(pal.muted))
				when(func() bool { return len(q.waiting) > 0 }, func() {
					ui.Text(now(func() string { return fmt.Sprintf("还有 %d 首", len(q.waiting)) })).Style(s.FontSize(10.5), s.TextColor(pal.faint))
				})
			})
		})
	})
}

// downloadsEmpty is the page with nothing saved: where downloads go, and
// how to start one.
func (a *app) downloadsEmpty() {
	a.emptyPage(iconDownload, "还没有下载歌曲", just("在任意歌曲的右键菜单里选择「下载到本机」，也可以点歌曲旁的「更多」。下载会按设置里的音质保存到本机。"), func() {
		pillButton(iconFolder, "打开文件夹", pal.solid, pal.text).OnClick(a.openDownloadFolder)
		pillButton(iconFolder, "更换文件夹", pal.solid, pal.text).OnClick(a.pickDownloadFolder)
		pillButton(iconReload, "重新扫描", pal.solid, pal.text).OnClick(func() { a.loadDownloads(true) })
		pillButton(iconHome, "去为你推荐", pal.solid, pal.text).OnClick(func() { a.open(route{page: pageHome}) })
	})
}

// sizeText says bytes in the unit that keeps them short.
func sizeText(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
