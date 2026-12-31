package app

import (
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/download"
	"github.com/nya-owo/cloudy/internal/music"
)

type downloadDelete struct {
	open  bool
	track music.Track
	path  string
	items []download.Item
}

// confirmDeleteDownload asks before a file the listener downloaded leaves
// the disk. A file playing is left until another song is chosen.
func (a *app) confirmDeleteDownload(tr music.Track) {
	path := tr.LocalPath
	if path == "" {
		a.loadDownloads(false)
		for _, it := range a.dl.items {
			if it.Track.Ref() == tr.Ref() {
				path = it.Path
				break
			}
		}
	}
	if path == "" {
		a.toast = "没有找到这首歌的本地文件"
		a.redraw()
		return
	}
	if cur := a.pl.Current(); cur != nil && cur.LocalPath != "" && downloadPathKey(cur.LocalPath) == downloadPathKey(path) {
		a.toast = "这首歌正在播放，请先切歌再删除"
		a.redraw()
		return
	}
	a.dl.deletion = downloadDelete{open: true, track: tr, path: path}
	a.redraw()
}

func (a *app) confirmDeleteSelectedDownloads() {
	items := a.downloadBatchItems()
	if len(items) == 0 {
		return
	}
	a.dl.deletion = downloadDelete{open: true, items: items}
	a.redraw()
}

func (a *app) deleteDownload() {
	d := &a.dl.deletion
	if len(d.items) > 0 {
		a.deleteDownloadItems(d.items)
		return
	}
	if d.path == "" {
		d.open = false
		return
	}
	if err := (songFolders{}).remove(d.path); err != nil {
		a.toast = "无法删除本地文件，请先切歌后再试"
		a.redraw()
		return
	}
	dropEmptyDownloadDirs(a.downloadFolder(), d.path)
	keep := a.dl.items[:0]
	for _, it := range a.dl.items {
		if it.Track.Ref() != d.track.Ref() && downloadPathKey(it.Path) != downloadPathKey(d.path) {
			keep = append(keep, it)
		}
	}
	a.dl.items = keep
	a.noteDownloads()
	a.toast = "已从本地删除：" + d.track.Name
	a.saveDownloads(func() { a.toast = "已删除文件，但下载记录没有保存" })
	d.open = false
	a.redraw()
}

// deleteDownloadItems deletes the chosen files, keeping one that is playing
// and any one the file system refuses. Its index entries go with the files.
// There may be thousands: they go away from the window.
func (a *app) deleteDownloadItems(items []download.Item) {
	root, all := a.downloadFolder(), len(items)
	if playing := a.pl.Current(); playing != nil && playing.LocalPath != "" {
		items = slices.DeleteFunc(slices.Clone(items), func(it download.Item) bool {
			return downloadPathKey(playing.LocalPath) == downloadPathKey(it.Path)
		})
	}
	run := func() map[string]time.Time {
		removed, folders := make(map[string]time.Time, len(items)), songFolders{}
		for _, it := range items {
			if folders.remove(it.Path) == nil {
				dropEmptyDownloadDirs(root, it.Path)
				removed[downloadPathKey(it.Path)] = it.At
			}
		}
		return removed
	}
	finish := func(removed map[string]time.Time) {
		a.dl.items = slices.DeleteFunc(slices.Clone(a.dl.items), func(it download.Item) bool {
			at, ok := removed[downloadPathKey(it.Path)]
			return ok && at.Equal(it.At) // not one downloaded again since
		})
		a.noteDownloads()
		n := len(removed)
		if n < all {
			a.toast = fmt.Sprintf("已删除 %d 首，%d 首未删除", n, all-n)
		} else {
			a.toast = fmt.Sprintf("已从本地删除 %d 首", n)
		}
		a.saveDownloads(func() { a.toast = fmt.Sprintf("已删除 %d 首，但下载记录没有保存", n) })
		a.redraw()
	}
	a.batch = batchSelection{}
	a.dl.deletion.open = false
	if a.win == nil {
		finish(run()) // no window to come back to (tests)
		return
	}
	a.toast = fmt.Sprintf("正在删除 %d 首…", len(items))
	go func() {
		removed := run()
		a.post(func() { finish(removed) })
	}()
	a.redraw()
}

func (a *app) downloadDeleteDialog() {
	d := &a.dl.deletion
	a.dialog("download-delete", 0.35, &d.open, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Style(s.Width(400), s.TextColor(ink.text))
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			body := fmt.Sprintf("确定删除“%s”的本地文件吗？删除后需要重新下载。", d.track.Name)
			if len(d.items) > 0 {
				body = fmt.Sprintf("确定删除选中的 %d 首本地文件吗？删除后需要重新下载。", len(d.items))
			}
			close := func() { d.open = false }
			dialogHeader(ink, "从本地删除", body, close)
			dialogFooter(func() {
				settingButton(ink, "取消", nil, false, false).OnClick(close)
				dangerButton("删除", iconTrash).OnClick(a.deleteDownload)
			})
		})
	})
}
