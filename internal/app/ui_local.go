package app

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// localPage lists the listener's own music, in the folders they chose, as
// a playlist is listed: searched, sorted, and by album or artist under
// titles of their own.
func (a *app) localPage() {
	follow(func() int { return len(a.settings.LocalFolders) }, func(_, _ int) { a.loadLibrary(false) })
	const (
		noFolder = iota
		scanning
		none
		listed
	)
	by(func() int {
		on, _, _ := a.scanningLibrary()
		switch {
		case len(a.settings.LocalFolders) == 0:
			return noFolder
		case len(a.lib.tracks) > 0:
			return listed
		case on:
			return scanning
		}
		return none
	}, func(kind int) {
		switch kind {
		case noFolder:
			a.localEmpty("还没有添加本地音乐文件夹",
				just("添加存放音乐的文件夹后，Cloudy 会读取其中支持的音频（包括子文件夹），按歌手、专辑整理，文件夹有变化时自动更新。"))
		case scanning:
			a.centered(a.libraryScanText(), nil)
		case none:
			a.localEmpty("没有找到音乐", func() string {
				if a.lib.err != "" {
					return a.lib.err
				}
				return "这些文件夹里没有找到支持的音频文件。"
			})
		default:
			a.toolRows(func() []music.Track { return a.lib.tracks }, true, a.localHeader)
		}
	})
}

// libraryScanText says how far the reading of the folders has come, looking
// again as it goes on; "" once it is done.
func (a *app) libraryScanText() func() string { return scanText(a.scanningLibrary) }

// scanText says how far a folder's reading, as at tells of it, has come,
// looking again while it goes on; "" once it is done.
func scanText(at func() (on bool, done, all int)) func() string {
	tick := ticking(just(300*time.Millisecond), func() bool { on, _, _ := at(); return on })
	return now(func() string {
		tick()
		on, done, all := at()
		switch {
		case !on:
			return ""
		case all == 0:
			return "正在读取文件夹…"
		}
		return fmt.Sprintf("正在读取文件夹 %d/%d", done, all)
	})
}

// localEmpty says why the page lists nothing, and what to do.
func (a *app) localEmpty(title string, body func() string) {
	a.emptyPage(iconFolder, title, now(body), func() {
		pillButton(iconPlus, "添加文件夹", pal.accent, pal.onAccent).OnClick(a.pickLibraryFolder)
		when(func() bool { return len(a.settings.LocalFolders) > 0 }, func() {
			a.localFoldersButton(just(true))
			softPill(iconReload, "重新扫描", pal.text).OnClick(func() { a.scanLibraryLater(true) })
		})
	})
}

// emptyPage is a page with nothing to list: an icon, what is missing, how to
// start, and the buttons that do.
func (a *app) emptyPage(icon *ui.SVG, title string, body func() string, buttons func()) {
	top, bottom := a.insets()
	ui.Column().Style(fills, s.Padding(top, 0, bottom, 0), centered, s.Gap(14)).Children(func() {
		ui.Icon(icon).Style(square(56), s.TextColor(pal.faint))
		ui.Text(title).Style(s.FontSize(15), s.FontWeight(600))
		ui.Text(body).Style(s.FontSize(12.5), s.TextColor(pal.muted), s.MaxWidth(560), s.TextAlign(s.Center))
		ui.Row().Style(s.Wrap(true), s.GapX(10), s.GapY(8)).Children(buttons)
	})
}

// localHeader is the page as a playlist is (listHeader): a cover of its
// songs, what it says, and what plays it or changes its folders.
func (a *app) localHeader() {
	scan := a.libraryScanText()
	meta := func() string {
		tracks := a.lib.tracks
		var total time.Duration
		var size int64
		for i := range tracks {
			total += tracks[i].Length()
		}
		for i := range a.lib.items {
			size += a.lib.items[i].Size
		}
		text := fmt.Sprintf("%d 首 · %s · %s · %d 个文件夹", len(tracks), longTime(total), sizeText(size), len(a.settings.LocalFolders))
		if at := scan(); at != "" {
			text += " · " + at
		}
		return text
	}
	covers := func() []string { return listCovers(a.lib.tracks) }
	a.listHeader(listHead{
		kind: "本地", title: just("本地音乐"), meta: meta, warn: func() string { return a.lib.err },
		cover: func() string {
			if urls := covers(); len(urls) > 0 {
				return urls[0]
			}
			return ""
		}, covers: covers, tracks: func() []music.Track { return a.lib.tracks },
		buttons: a.localFoldersButton,
		more: func() [][]menuAction {
			return [][]menuAction{{
				{label: "添加文件夹…", icon: iconPlus, do: a.pickLibraryFolder},
				{label: "重新扫描", icon: iconReload, do: func() {
					a.scanLibraryLater(true)
					a.toast = "正在重新读取本地音乐"
				}},
			}}
		},
	})
}

// localFoldersButton lists the library's folders, each to open or take out.
// words leaves it its words, as the buttons beside it.
func (a *app) localFoldersButton(words func() bool) {
	b := a.wordPill(iconFolder, func() string { return fmt.Sprintf("文件夹 %d", len(a.settings.LocalFolders)) }, words)
	b.OnClick(func() {
		var acts []menuAction
		for _, dir := range a.settings.LocalFolders {
			acts = append(acts, menuAction{label: dir, title: filepath.Base(dir), note: filepath.Dir(dir), icon: iconFolder,
				sub: [][]menuAction{{
					{label: "打开文件夹", icon: iconExternal, do: func() { mygo.Shell.OpenPath(dir) }},
					{label: "从本地音乐移除", icon: iconTrash, do: func() { a.removeLibraryFolder(dir) }},
				}}})
		}
		a.menuBelow(b, false, [][]menuAction{acts, {{label: "添加文件夹…", icon: iconPlus, do: a.pickLibraryFolder}}}, nil)
	})
}
