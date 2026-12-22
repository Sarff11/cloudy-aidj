package app

import (
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/legacy/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// 下载与缓存's picture is two shelves: the song cache as records on one, the
// images' as covers on the other, each as full as the cache is of the room
// it is given.

// shelfTints are the colors of what stands on the shelves.
var shelfTints = []ui.Color{ui.Hex("#e7a98b"), ui.Hex("#8f86d8"), ui.Hex("#6fa7c9"), ui.Hex("#e8c06a"), ui.Hex("#d9829a"), ui.Hex("#7fb893"), ui.Hex("#b98bd0"), ui.Hex("#d8936a")}

func shelfTint(i int) ui.Color { return shelfTints[(i*5+i/4)%len(shelfTints)] }

var (
	iconDir = strokeIcon(`<path d="M3 7a2 2 0 0 1 2-2h4l2 2.500h8a2 2 0 0 1 2 2V17a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`)
)

// The shelves: how much stands on each, and how tall it is.
const (
	shelfRecords             = 48
	shelfCovers, shelfAcross = 54, 18
	shelfH                   = 118
)

// shelf is a cache on its shelf: what stands on it, what it comes to of its
// limit, that limit to choose, and 清除, which asks again.
func (k *settingsKit) shelf(key, label, tip string, used int64, limitMB int, records bool, limits []string, chosen int, pick func(i int), clear func()) {
	k.block(label+"上限 已用 清除 占用空间", func() {
		a, c, ink := k.a, k.c, k.ink
		first := k.rows == 1
		n := shelfCovers
		if records {
			n = shelfRecords
		}
		full := 0
		if used > 0 && limitMB > 0 {
			full = int(math.Ceil(float64(used) / float64(int64(limitMB)<<20) * float64(n)))
			full = max(1, min(full, n))
		}
		words := cacheAmount(max(used, 0))
		switch {
		case used < 0:
			words = "正在计算…"
		case limitMB == 0:
			words += "，已关闭"
		}
		line := ink.line.Alpha(0.75)
		dark := a.pal.dark
		col := ui.Column(c.Key(key)).Padding(16, 0, 6, 0).Draw(func(p *ui.Painter, r ui.Rect) {
			if !first {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}, line, 0)
			}
		})
		on := float32(full)
		if a.motion != motionOff {
			on = col.AnimateTo("full", on, ui.Animation{Duration: 420 * time.Millisecond, Ease: ui.EaseOut})
		}
		col.Children(func() {
			ui.Box(c).Height(shelfH + 7).Label(label + " " + words).Draw(func(p *ui.Painter, r ui.Rect) {
				edge := ink.line
				stand := func(b ui.Rect, i int, radius float32) {
					if float32(i) >= on {
						p.Stroke(b, edge, radius, 1)
						return
					}
					tint := shelfTint(i)
					p.Fill(b, tint, radius)
					if records {
						// A spine is lit down its left and shaded down its right.
						p.Fill(ui.Rect{X: b.X, Y: b.Y + radius, W: 1.5, H: b.H - radius}, white.Alpha(0.28), 0)
						p.Fill(ui.Rect{X: b.X + b.W - 1.5, Y: b.Y + radius, W: 1.5, H: b.H - radius}, ui.RGBA(0, 0, 0, 0.18), 0)
					}
				}
				x, w, base := r.X+16, r.W-32, r.Y+shelfH
				board := ui.Hex(pick2(dark, "#5b4a44", "#c9aa91"))
				p.Shadow(ui.Rect{X: r.X, Y: base, W: r.W, H: 7}, 0, 0, 5, 9, -2, ui.RGBA(0, 0, 0, 0.22))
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
			ui.Row(c).MinHeight(48).Margin(6, 0, 0, 0).Padding(0, 12, 0, 16).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(14).FontWeight(600).Shrink(0).Tooltip(tip)
				ui.Text(c, words).FontSize(13).FontFeatures("tnum").TextColor(ink.muted).SingleLine().Shrink(1).MinWidth(0)
				ui.Spacer(c)
				ui.Text(c, "上限").FontSize(13).TextColor(ink.muted).Shrink(0).Margin(0, -4, 0, 0)
				k.choose(key, label+"上限", limits[chosen], limits, pick)
				k.confirm(key+"-clear", "清除", used <= 0, clear)
			})
		})
	})
}

// pathChips is where the next song downloaded goes, a chip for each folder
// on the way and one for the file.
func (a *app) pathChips(k *settingsKit) {
	c, ink := k.c, k.ink
	folders := strings.Split(shortPath(a.downloadFolder()), " › ")
	rel := strings.Split(filepath.ToSlash(a.downloadLayout().RelPath(downloadLayoutSample, "flac")), "/")
	folders = append(folders, rel[:len(rel)-1]...)
	file := rel[len(rel)-1]
	fill, _ := a.cardColors()
	ui.Row(c.Key("path")).Wrap().GapX(8).GapY(8).Padding(16).AlignItems(ui.Center).Label("新下载的歌会存成 " + strings.Join(rel, " / ")).
		Draw(func(p *ui.Painter, r ui.Rect) { a.barFill(p, r, ink, barFirst) }).Children(func() {
		chip := func(key any, icon *ui.SVG, tint, bg ui.Color, s string, weight int) {
			ui.Row(c.Key(key)).Height(36).Padding(0, 12, 0, 10).Gap(8).Radius(8).AlignItems(ui.Center).Background(bg).MaxWidth(300).Children(func() {
				ui.Icon(c, icon).Size(16, 16).Shrink(0).TextColor(tint)
				ui.Text(c, s).FontSize(13.5).FontWeight(weight).SingleLine().Shrink(1).MinWidth(0)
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
		labels, chosen := make([]string, len(cacheLimits)), 2
		for i, l := range cacheLimits {
			labels[i] = l.label
			if l.mb == s.CacheMB {
				chosen = i
			}
		}
		k.shelf("cache", "歌曲缓存", "听过的歌保存在本机，再听不用等也不耗流量；满了先删最久没听的，下载的歌不算在里面", a.cacheUsed, s.CacheMB, true, labels, chosen, func(i int) {
			s.CacheMB = cacheLimits[i].mb
			a.changed()
			a.applyCacheLimit()
		}, a.clearCache)
		if a.art.disk != nil {
			labels, chosen := make([]string, len(otherCacheLimits)), 2
			for i, l := range otherCacheLimits {
				labels[i] = l.label
				if l.mb == s.OtherCacheMB {
					chosen = i
				}
			}
			k.shelf("other-cache", "图片缓存", "专辑封面、头像等图片保存在本机，翻页和下次启动时不用重新下载", a.otherUsed, s.OtherCacheMB, false, labels, chosen, func(i int) {
				s.OtherCacheMB = otherCacheLimits[i].mb
				a.changed()
				a.applyOtherCacheLimit()
			}, a.clearOtherCache)
		}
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
	k.group("下载", func() {
		if !k.searching {
			a.pathChips(k)
		}
		a.downloadLayoutRows(k)
		if sourceExtensions(music.Ref{Source: music.NetEase}).Download != nil {
			k.row("下载音质", "可以和播放音质不同，只用于网易云的歌，其他音源的歌按各自的播放音质下载；无损、Hi-Res 与超清母带占用的空间大得多", func() {
				labels, needs := make([]string, len(downloadLevels)), make([]*music.Needs, len(downloadLevels))
				levels := levelsOf(music.NetEase)
				chosen := downloadLevels[0].label
				for i, d := range downloadLevels {
					labels[i] = d.label
					if at := slices.IndexFunc(levels, func(q music.Quality) bool { return q.ID == d.level }); at >= 0 {
						needs[i] = levels[at].Needs
					}
					if d.level == s.DownloadQuality {
						chosen = d.label
					}
				}
				k.chooseLevel("download-quality", "下载音质", chosen, labels, needs, func(i int) {
					s.DownloadQuality = downloadLevels[i].level
					a.changed()
				})
			})
		}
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
	a.localMusicGroup(k)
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
