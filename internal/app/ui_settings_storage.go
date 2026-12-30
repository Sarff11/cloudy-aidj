package app

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// 下载与缓存's picture is two shelves: the song cache as records on one, the
// images' as covers on the other, each as full as the cache is of the room
// it is given.

// shelfTints are the colors of what stands on the shelves.
var shelfTints = []style.Color{style.Hex("#e7a98b"), style.Hex("#8f86d8"), style.Hex("#6fa7c9"), style.Hex("#e8c06a"), style.Hex("#d9829a"), style.Hex("#7fb893"), style.Hex("#b98bd0"), style.Hex("#d8936a")}

func shelfTint(i int) style.Color { return shelfTints[(i*5+i/4)%len(shelfTints)] }

var (
	iconDir = strokeIcon(`<path d="M3 7a2 2 0 0 1 2-2h4l2 2.500h8a2 2 0 0 1 2 2V17a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`)
)

// The shelves: how much stands on each, and how tall it is.
const (
	shelfRecords             = 48
	shelfCovers, shelfAcross = 54, 18
	shelfH                   = 118
)

// shelfRoom is how many megabytes a full shelf stands for: the limit, or, for
// a cache with none, the largest there is to choose, most. Without it the
// shelf of a cache of 31 GB stood empty.
func shelfRoom(limitMB, most int) int {
	if limitMB == cacheUnlimited {
		return most
	}
	return limitMB
}

// shelf is a cache on its shelf: what stands on it, what it comes to of its
// room (shelfRoom), the limit to choose, and 清除, which asks again.
func (k *settingsKit) shelf(key, label, tip string, usedNow func() int64, roomMB func() int, records bool, limits []string, chosen func() int, pick func(i int), clear func()) {
	k.block(label+"上限 已用 清除 占用空间", func() {
		a, ink := k.a, k.ink
		first := k.rows == 1
		n := shelfCovers
		if records {
			n = shelfRecords
		}
		full := func() float32 {
			used, room := usedNow(), roomMB()
			if used <= 0 || room <= 0 {
				return 0
			}
			full := int(math.Ceil(float64(used) / float64(int64(room)<<20) * float64(n)))
			return float32(max(1, min(full, n)))
		}
		words := now(func() string {
			used := usedNow()
			switch {
			case used < 0:
				return "正在计算…"
			case roomMB() == 0:
				return cacheAmount(used) + "，已关闭"
			}
			return cacheAmount(used)
		})
		line := ink.line.Alpha(0.75)
		col := ui.Column().Style(style.Padding(16, 0, 6, 0)).Draw(func(p *ui.Painter, r ui.Rect) {
			if !first {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}, line, 0)
			}
		})
		col.Children(func() {
			filled := eased(full, ui.Animation{Duration: 420 * time.Millisecond, Ease: ui.EaseOut})
			art := ui.Box().Style(style.Height(shelfH + 7)).Label(now(func() string { return label + " " + words() }))
			art.Draw(func(p *ui.Painter, r ui.Rect) {
				edge, dark, on := ink.line, a.pal.dark, filled.Get()
				stand := func(b ui.Rect, i int, radius float32) {
					if float32(i) >= on {
						p.Border(b, edge, 1, radius)
						return
					}
					tint := shelfTint(i)
					p.Fill(b, tint, radius)
					if records {
						// A spine is lit down its left and shaded down its right.
						p.Fill(ui.Rect{X: b.X, Y: b.Y + radius, W: 1.5, H: b.H - radius}, white.Alpha(0.28), 0)
						p.Fill(ui.Rect{X: b.X + b.W - 1.5, Y: b.Y + radius, W: 1.5, H: b.H - radius}, style.RGBA(0, 0, 0, 0.18), 0)
					}
				}
				x, w, base := r.X+16, r.W-32, r.Y+shelfH
				board := style.Hex(pick2(dark, "#5b4a44", "#c9aa91"))
				p.Shadow(ui.Rect{X: r.X, Y: base, W: r.W, H: 7}, 0, 0, 5, 9, -2, style.RGBA(0, 0, 0, 0.22))
				// What stands on it is cut off at the board: its foot is square.
				p.Clip(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: shelfH}, 0, func() {
					if records {
						each := w / shelfRecords
						for i := range n {
							h := float32(88 + i*37%5*6)
							stand(ui.Rect{X: x + float32(i)*each, Y: base - h, W: each - 2, H: h + 4}, i, 3)
						}
						return
					}
					each := (w + 4) / shelfAcross
					for i := range n {
						row, at := i/shelfAcross, i%shelfAcross
						stand(ui.Rect{X: x + float32(at)*each, Y: base - 4 - float32(row+1)*36 + 4, W: each - 4, H: 32}, i, 4)
					}
				})
				p.Fill(ui.Rect{X: r.X, Y: base, W: r.W, H: 7}, board, 0)
			})
			redrawn(art, func() { filled.Get() })
			ui.Row().Style(style.MinHeight(48)).Style(style.Margin(6, 0, 0, 0)).Style(style.Padding(0, 12, 0, 16)).Style(style.Gap(8)).Style(style.Align(style.Center)).Children(func() {
				ui.Text(label).Style(style.FontSize(14)).Style(style.FontWeight(600)).Style(style.Shrink(0)).Tooltip(tip)
				ui.Text(words).Style(style.FontSize(13)).Style(style.FontFeatures("tnum")).Style(style.TextColor(ink.muted)).Style(style.SingleLine(true)).Style(style.Shrink(1)).Style(style.MinWidth(0))
				ui.Spacer()
				ui.Text("上限").Style(style.FontSize(13)).Style(style.TextColor(ink.muted)).Style(style.Shrink(0)).Style(style.Margin(0, -4, 0, 0))
				k.choose(key, label+"上限", func() string { return limits[chosen()] }, limits, pick)
				k.confirm(key+"-clear", "清除", func() bool { return usedNow() <= 0 }, clear)
			})
		})
	})
}

// pathChips is where the next song downloaded goes, a chip for each folder
// on the way and one for the file.
func (a *app) pathChips(k *settingsKit) {
	ink := k.ink
	folders := strings.Split(shortPath(a.downloadFolder()), " › ")
	rel := strings.Split(filepath.ToSlash(a.downloadLayout().RelPath(downloadLayoutSample, "flac")), "/")
	folders = append(folders, rel[:len(rel)-1]...)
	file := rel[len(rel)-1]
	fill, _ := a.cardColors()
	ui.Row().Style(style.Wrap(true)).Style(style.GapX(8)).Style(style.GapY(8)).Style(style.Padding(16)).Style(style.Align(style.Center)).Label("新下载的歌会存成 " + strings.Join(rel, " / ")).Draw(func(p *ui.Painter, r ui.Rect) { a.barFill(p, r, ink, barFirst) }).Children(func() {
		chip := func(key any, icon *ui.SVG, tint, bg style.Color, s string, weight int) {
			ui.Row().Style(style.Height(36)).Style(style.Padding(0, 12, 0, 10)).Style(style.Gap(8)).Style(style.Radius(8)).Style(style.Align(style.Center)).Style(style.Background(bg)).Style(style.MaxWidth(300)).Children(func() {
				ui.Icon(icon).Style(style.Width(16), style.Height(16)).Style(style.Shrink(0)).Style(style.TextColor(tint))
				ui.Text(s).Style(style.FontSize(13.5)).Style(style.FontWeight(weight)).Style(style.SingleLine(true)).Style(style.Shrink(1)).Style(style.MinWidth(0))
			})
		}
		for i, f := range folders {
			chip(i, iconDir, ink.muted, fill, f, 400)
		}
		chip("file", iconNote, a.pal.accent, a.pal.accent.Alpha(pick2(a.pal.dark, float32(0.2), 0.12)), file, 600)
	})
}

// settingsStoragePage is 下载与缓存: the caches on their shelves, where
// downloads go and as what, and the folders of local music.
func (a *app) settingsStoragePage(k *settingsKit) {
	s := &a.settings
	k.lead("", func() {
		labels := make([]string, len(cacheLimits))
		for i, l := range cacheLimits {
			labels[i] = l.label
		}
		chosen := func() int {
			for i, l := range cacheLimits {
				if l.mb == s.CacheMB {
					return i
				}
			}
			return 2
		}
		k.shelf("cache", "歌曲缓存", "听过的歌保存在本机，再听不用等也不耗流量；满了先删最久没听的，下载的歌不算在里面", func() int64 { return a.cacheUsed }, func() int { return shelfRoom(s.CacheMB, cacheMost) }, true, labels, chosen, func(i int) {
			s.CacheMB = cacheLimits[i].mb
			a.changed()
			a.applyCacheLimit()
		}, a.clearCache)
		if a.art.disk != nil {
			labels := make([]string, len(otherCacheLimits))
			for i, l := range otherCacheLimits {
				labels[i] = l.label
			}
			chosen := func() int {
				for i, l := range otherCacheLimits {
					if l.mb == s.OtherCacheMB {
						return i
					}
				}
				return 2
			}
			k.shelf("other-cache", "图片缓存", "专辑封面、头像等图片保存在本机，翻页和下次启动时不用重新下载", func() int64 { return a.otherUsed }, func() int { return shelfRoom(s.OtherCacheMB, otherCacheMost) }, false, labels, chosen, func(i int) {
				s.OtherCacheMB = otherCacheLimits[i].mb
				a.changed()
				a.applyOtherCacheLimit()
			}, a.clearOtherCache)
		}
		settingsBy(k, func() string { return s.CacheFolder }, func(k *settingsKit) {
			where := songCacheDir(s.CacheFolder)
			k.row("缓存位置", "缓存文件夹："+where+"；换位置时原来的缓存会被清除", func() {
				actions := []string{"在资源管理器中打开", "更改位置…"}
				if s.CacheFolder != "" {
					actions = append(actions, "恢复默认位置")
				}
				k.menu("cache-folder", "缓存文件夹", shortPath(where), actions, func(i int) {
					switch i {
					case 0:
						a.openCacheFolder()
					case 1:
						a.pickCacheFolder()
					case 2:
						a.setCacheFolder("")
					}
				})
			})
		})
	})
	k.group("下载", func() {
		if !k.searching && !k.probe {
			by(func() [3]string { return [3]string{s.DownloadDirs, s.DownloadName, s.DownloadFolder} }, func([3]string) { a.pathChips(k) })
		}
		a.downloadLayoutRows(k)
		if sourceExtensions(music.Ref{Source: music.NetEase}).Download != nil {
			which := ""
			if a.showsPlugins() {
				which = "，只用于网易云的歌，其他音源的歌按各自的播放音质下载"
			}
			k.row("下载音质", "可以和播放音质不同"+which+"；无损、Hi-Res 与超清母带占用的空间大得多", func() {
				labels, needs := make([]string, len(downloadLevels)), make([]*music.Needs, len(downloadLevels))
				levels := levelsOf(music.NetEase)
				chosen := func() string {
					for _, d := range downloadLevels {
						if d.level == s.DownloadQuality {
							return d.label
						}
					}
					return downloadLevels[0].label
				}
				for i, d := range downloadLevels {
					labels[i] = d.label
					if at := slices.IndexFunc(levels, func(q music.Quality) bool { return q.ID == d.level }); at >= 0 {
						needs[i] = levels[at].Needs
					}

				}
				k.chooseLevel("download-quality", "下载音质", chosen, labels, needs, func(i int) {
					s.DownloadQuality = downloadLevels[i].level
					a.changed()
				})
			})
		}
		settingsBy(k, a.downloadFolder, func(k *settingsKit) {
			folder := a.downloadFolder()
			k.row("存放位置", "下载文件夹："+folder+"\n歌名、歌手、封面和歌词会写进 MP3 和 FLAC；歌词另存一份同名的 .lrc", func() {
				k.menu("download-folder", "下载文件夹", shortPath(folder), []string{"在资源管理器中打开", "更改位置…"}, func(i int) {
					if i == 0 {
						a.openDownloadFolder()
					} else {
						a.pickDownloadFolder()
					}
				})
			})
		})
	})
	settingsBy(k, func() string { return fmt.Sprint(s.LocalFolders, a.openWithOn != nil && *a.openWithOn) }, a.localMusicGroup)
}

// localMusicGroup is the folders of local music, and what is done with
// their files.
func (a *app) localMusicGroup(k *settingsKit) {
	s := &a.settings
	k.group("本地音乐", func() {
		for _, dir := range s.LocalFolders {
			k.row(filepath.Base(dir), dir, func() {
				k.menu("local-"+dir, filepath.Base(dir), shortPath(dir), []string{"在资源管理器中打开", "从本地音乐移除"}, func(i int) {
					if i == 0 {
						mygo.Shell.OpenPath(dir)
					} else {
						a.removeLibraryFolder(dir)
					}
				})
			})
		}
		k.addRow("local-add", "添加文件夹", a.pickLibraryFolder)
		k.row("优先播放本地同名歌曲", "在线歌曲和本地音乐、下载文件夹里的文件歌名、歌手相同且时长相差 2 秒以内时，直接播放本地文件", func() {
			k.toggle("prefer-local", "优先播放本地同名歌曲", &s.PreferLocal, false, a.noteLocalFiles)
		})
		if canRegisterOpenWith {
			if a.openWithOn == nil {
				on := openWithRegistered()
				a.openWithOn = &on
			}
			k.row("用 Cloudy 打开音乐文件", "加入 MP3、FLAC 的「打开方式」；要设为默认播放器，请在系统的默认应用设置里选择 Cloudy", func() {
				value, first := "未加入", "加入打开方式"
				if *a.openWithOn {
					value, first = "已加入", "从打开方式移除"
				}
				k.menu("open-with", "用 Cloudy 打开音乐文件", value, []string{first, "系统默认应用设置"}, func(i int) {
					switch {
					case i == 1:
						mygo.Shell.OpenExternal("ms-settings:defaultapps")
						return
					case *a.openWithOn:
						if err := unregisterOpenWith(); err != nil {
							a.toast = "移除失败：" + err.Error()
						} else {
							a.toast = "已移除；如果 Cloudy 是默认播放器，请在系统的默认应用设置里换一个"
						}
					default:
						if err := registerOpenWith(); err != nil {
							a.toast = "添加失败：" + err.Error()
						} else {
							a.toast = "已添加：在音乐文件上右键「打开方式」就能选择 Cloudy"
						}
					}
					on := openWithRegistered()
					a.openWithOn = &on
				})
			})
		}
	})
}
