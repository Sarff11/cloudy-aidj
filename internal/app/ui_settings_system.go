package app

import (
	"runtime"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/cloudmark"
)

// 系统's picture is a desktop in small, with Cloudy's window, its icons and
// the system's media controls on it: closing the window there shows what
// 点击关闭按钮时 has it do. It touches nothing outside the picture.

// deskAt is where Cloudy is on the desktop drawn.
type deskAt int

const (
	deskOpen deskAt = iota // its window is open
	deskTray               // hidden to the tray
	deskGone               // quit
)

const deskArtH = 330

// deskMove is how long the window takes to its icon.
const deskMove = 360 * time.Millisecond

// deskHills are the wallpaper's hills, stretched over its width.
var deskHills = themed(660, deskArtH, func(bool) string {
	return `<path d="M0 214C120 160 210 250 340 206S560 150 660 196V330H0Z" fill="#2c6470" fill-opacity=".8"/><path d="M0 262C150 224 260 292 420 250S600 232 660 246V330H0Z" fill="#1d4656"/>`
})

// sampleArt is a cover, for the pictures to have one while nothing plays.
var sampleArt = themed(96, 96, func(bool) string {
	return `<rect width="96" height="96" fill="#e7a98b"/><circle cx="62" cy="36" r="17" fill="#fff0d9"/><path d="M0 62C24 48 44 66 66 56S90 54 96 58V96H0Z" fill="#a25b6d"/><path d="M0 78C26 66 52 84 96 72V96H0Z" fill="#553c63"/>`
})

// sampleSong is what the pictures say plays: what does, or a song made up.
func (a *app) sampleSong() (name, artist, cover string) {
	if t := a.pl.Current(); t != nil && t.Name != "" {
		if len(t.Artists) > 0 {
			artist = t.Artists[0].Name
		}
		return t.Name, artist, t.Album.ImageURL
	}
	return "把晚风调小一点", "示例歌曲", ""
}

// sampleCover is that song's cover.
func (a *app) sampleCover(size, radius float32) ui.Element {
	return ui.Box().Style(square(size), style.Shrink(0)).Children(func() {
		by(func() string { _, _, url := a.sampleSong(); return url }, func(url string) {
			if url != "" {
				a.cover(url, int(size*2), size, radius)
				return
			}
			ui.Box().Style(square(size)).Draw(func(p *ui.Painter, r ui.Rect) { p.Clip(r, radius, func() { p.Image(sampleArt(true), r, ui.Cover) }) })
		})
	})
}

// deskPicture is the desktop.
func (a *app) deskPicture(k *settingsKit) {
	s, sv := &a.settings, &a.settingsView
	mac := runtime.GOOS == "darwin"
	open := now(func() bool { return sv.desk == deskOpen })
	running := func() bool { return sv.desk != deskGone }
	name := now(func() string { n, _, _ := a.sampleSong(); return n })
	back := func() { sv.desk = deskOpen }
	box := ui.Box().Style(style.Height(deskArtH)).Style(style.TextColor(white)).Label("桌面示意图").Draw(func(p *ui.Painter, r ui.Rect) {
		clipTop(p, r, mainRadius, func() {
			p.FillGradient(r, stops(155, "#24506b", 0.0, "#3f7f86", 0.52, "#d9a77c", 1.0), 0)
			p.Image(deskHills(true), r, ui.FillBox)
			if mac {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 26}, style.RGBA(20, 26, 34, 0.55), 0)
				return
			}
			p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 46, W: r.W, H: 46}, style.RGBA(20, 26, 34, 0.94), 0)
		})
	})
	mark := func(size float32, look cloudmark.Look) {
		ui.Box().Style(style.Width(size), style.Height(size)).Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillPathGradient(markPath(cloudmark.Mark(), r.X+r.W/2, r.Y+r.H/2, r.W*0.42), splashGradient(look.Mark, 1))
		})
	}

	box.Children(func() {
		// The window, which shrinks into the tray as it is hidden there.
		win := ui.Column().Style(style.Position(style.Absolute)).Style(style.Left(34)).Style(style.Top(34)).Style(style.Width(344)).Style(style.Height(212)).Style(style.Radius(14)).Style(style.Background(style.Hex("#1d1c20"))).Style(style.Shadow(style.BoxShadow{Y: 16, Blur: 38, Spread: 0, Color: style.RGBA(0, 0, 0, 0.36)}))
		anim := ui.Animation{Duration: deskMove, Ease: ui.CubicBezier(.3, .7, .2, 1)}
		trayPos := easedOn(func() bool { return a.motion == motionFull && sv.desk == deskTray }, anim)
		gone := easedOn(func() bool { return a.motion == motionFull && sv.desk == deskGone }, anim)
		win.PassThrough(func() bool { return !open() }).Style(ui.LiveOpacity(easedOn(open, anim)), ui.LivePose(func() style.Transform {
			k := trayPos.Get()
			return style.Transform{Scale: 1 - .94*k - .06*gone.Get(), X: k * (box.Size().Get().Width - 286), Y: k * pick2(mac, float32(-127), deskArtH-163)}
		}))

		win.Children(func() {
			ui.Row().Style(style.Height(36)).Style(style.Align(style.Center)).Children(func() {
				shut := func() ui.Element {
					b := ui.ButtonBase().FocusRing(false).Label("关闭示意图里的窗口").Style(style.Cursor(style.CursorPointer)).Disabled(func() bool { return !open() })
					b.OnClick(func() {
						sv.desk = deskTray
						if s.CloseQuits {
							sv.desk = deskGone
						}
					})
					return b
				}
				if mac {
					shut().Style(style.Width(12), style.Height(12)).Style(style.Radius(999)).Style(style.Background(style.Hex("#ff5f57"))).Style(style.Margin(0, 0, 0, 12))
					ui.Text("Cloudy").Style(style.FontSize(12.5)).Style(style.FontWeight(600)).Style(style.Margin(0, 0, 0, 12))
					return
				}
				ui.Text("Cloudy").Style(style.FontSize(12.5)).Style(style.FontWeight(600)).Style(style.Padding(0, 0, 0, 12)).Style(style.Grow(1))
				b := shut().Style(style.Width(46), style.Height(36)).Style(centered).Style(style.Radius(0, 14, 0, 0))
				red := style.Hex("#d9434d")
				b.Style(style.Hover(style.Background(style.Hex("#f0525b"))))

				b.Style(style.Background(red)).Children(func() { ui.Icon(iconX).Style(style.Width(13), style.Height(13)).Style(style.TextColor(white)) })
			})
			ui.Row().Style(style.Padding(12, 14, 0, 14)).Style(style.Gap(9)).Children(func() {
				for i, g := range [][2]string{{"#2f4a44", "#1d2f2d"}, {"#6c93b8", "#2f4a72"}, {"#d9b466", "#8a5a34"}} {
					grow := float32(1)
					if i == 0 {
						grow = 1.5
					}
					ui.Box().Style(style.Grow(grow)).Style(style.Basis(0)).Style(style.Height(82)).Style(style.Radius(8)).Draw(func(p *ui.Painter, r ui.Rect) { p.FillGradient(r, stops(130, g[0], 0., g[1], 1.), 8) })
				}
			})
			ui.Spacer()
			ui.Row().Style(style.Height(42)).Style(style.Margin(0, 14, 12, 14)).Style(style.Padding(0, 14, 0, 6)).Style(style.Gap(9)).Style(style.Radius(999)).Style(style.Align(style.Center)).Style(style.Background(style.Hex("#302f36"))).Children(func() {
				a.sampleCover(30, 15)
				ui.Text(name).Style(style.FontSize(12)).Style(style.SingleLine(true)).Style(style.Grow(1)).Style(style.Shrink(1)).Style(style.MinWidth(0))
				ui.Icon(iconPause).Style(style.Width(14), style.Height(14))
			})
		})

		fade := ui.Animation{Duration: deskMove}
		// What the system shows of the song, its cover as sharp as it is given.
		media := ui.Row().Style(style.Position(style.Absolute)).Style(style.Right(18)).Style(style.Bottom(58)).Style(style.Width(212)).Style(style.Height(76)).Style(style.Radius(14)).Style(style.Padding(10)).Style(style.Gap(11)).Style(style.Background(style.RGBA(28, 34, 44, 0.93)))
		media.Style(ui.LiveOpacity(easedOn(running, fade))).Children(func() {
			cover := ui.Box().Style(square(56), style.Shrink(0), style.Blur(now(func() float32 {
				switch s.MediaCover {
				case -1:
					return 0
				case 1080:
					return .4
				}
				return 1.1
			})))
			cover.Children(func() { a.sampleCover(56, 8) })
			ui.Column().Style(style.Grow(1)).Style(style.Shrink(1)).Style(style.MinWidth(0)).Style(style.Gap(1)).Style(style.Margin(3, 0, 0, 0)).Children(func() {
				ui.Text(name).Style(style.FontSize(12.5)).Style(style.FontWeight(600)).Style(style.SingleLine(true))
				ui.Text("系统媒体控件").Style(style.FontSize(12)).Style(style.TextColor(style.Hex("#c3cbd6")))
			})
		})

		// The taskbar, or the Dock, with Cloudy's icon the fourth in it.
		bar := ui.Row().Style(style.Position(style.Absolute)).Style(style.Left(0)).Style(style.Right(0)).Style(style.Bottom(0)).Style(style.Height(46)).Style(style.Justify(style.Center)).Style(style.Align(style.Center)).PassThrough(true)
		bar.Children(func() {
			dock := ui.Row().Style(style.Gap(12)).Style(style.Align(style.Center))
			if mac {
				dock.Style(style.Padding(4, 10)).Style(style.Radius(14)).Style(style.Background(style.RGBA(230, 236, 242, 0.28))).Style(style.Margin(0, 0, 6, 0))
			}
			dock.Children(func() {
				for _, col := range []string{"#5a9bd8", "#e2b45f", "#c9d2dc"} {
					ui.Box().Style(style.Width(28), style.Height(28)).Style(style.Radius(8)).Style(style.Background(style.Hex(col)))
				}
				task := ui.ButtonBase().Style(style.Width(40), style.Height(38)).Style(style.Radius(8)).FocusRing(false).Label("示意图任务栏里的 Cloudy").Style(style.Cursor(style.CursorPointer))
				task.Style(style.When(open, style.Background(white.Alpha(.14))), turnColors).Children(func() {

					ui.Column().Style(style.Grow(1)).Style(style.Align(style.Center)).Style(style.Justify(style.Center)).Style(style.Gap(3)).Children(func() {
						ui.Box().Style(style.Width(26), style.Height(26)).Style(style.Radius(8)).Style(centered).Style(style.Background(style.Hex("#ece6fb"))).Children(func() { mark(22, cloudmark.Gradient) })
						when(func() bool { return !mac && s.TaskbarProgress && open() }, func() {
							ui.Box().Style(style.Width(30), style.Height(3)).Style(style.Radius(999)).Style(style.Background(white.Alpha(0.25))).Children(func() {
								ui.Box().Style(style.Width(13), style.Height(3)).Style(style.Radius(999)).Style(style.Background(style.Hex("#58c777")))
							})
						})
					})
				})
				task.OnClick(func() {
					back()
				})
			})
		})
		tray := ui.Row().Style(style.Position(style.Absolute)).Style(style.Right(16)).Style(style.Gap(12)).Style(style.Align(style.Center))
		if mac {
			tray.Style(style.Top(0)).Style(style.Height(26))
		} else {
			tray.Style(style.Bottom(0)).Style(style.Height(46))
		}
		tray.Children(func() {
			b := ui.ButtonBase().Style(style.Width(28), style.Height(pick2(mac, float32(22), 28))).Style(style.Radius(8)).Style(centered).FocusRing(false).Label("示意图托盘里的 Cloudy").Style(style.Cursor(style.CursorPointer)).Disabled(now(func() bool { return !running() }))
			b.Style(style.When(now(func() bool { return sv.desk == deskTray }), style.Background(white.Alpha(.24))), turnColors, ui.LiveOpacity(easedOn(running, fade))).Children(func() { mark(20, cloudmark.GradientDark) })

			b.OnClick(func() {
				back()
			})
			ui.Text(now(func() string { return time.Now().Format("15:04") })).Style(style.FontSize(12.5)).Style(style.FontFeatures("tnum"))
		})
	})
	// What has just happened, and the way back.
	ui.Row().Style(style.MinHeight(52)).Style(style.Padding(0, 12, 0, 16)).Style(style.Gap(12)).Style(style.Align(style.Center)).Draw(func(p *ui.Painter, r ui.Rect) { a.barFill(p, r, k.ink, barMiddle) }).Children(func() {
		tray := pick2(mac, "菜单栏", "托盘")
		said := now(func() string {
			said := "点一下图里窗口的关闭按钮试试"
			switch sv.desk {
			case deskTray:
				said = "已隐藏到" + tray + "，音乐继续播放"
			case deskGone:
				said = "Cloudy 已退出，音乐也停了"
			}
			return said
		})
		ui.Text(said).Style(style.FontSize(14)).Style(style.Grow(1)).Style(style.Shrink(1)).Style(style.MinWidth(0))
		when(func() bool { return !open() }, func() { k.button("desk-back", "回到主窗口", nil, false, false).OnClick(back) })

	})
}

// settingsSystemPage is 系统: the window and what of Cloudy the system
// shows, then how it starts.
func (a *app) settingsSystemPage(k *settingsKit) {
	s := &a.settings
	perf := func() {
		gpu := "、GPU"
		if runtime.GOOS != "windows" {
			gpu = ""
		}
		k.row("性能面板", "在标题栏显示内存、CPU"+gpu+" 和帧率（FPS），点一下展开。遇到卡顿、掉帧或占内存时打开，复制报告发给作者", func() {
			k.toggle("perf-pane", "性能面板", &s.PerfPane, false, nil)
		})
	}
	k.lead("", func() {
		if !k.searching {
			a.deskPicture(k)
		}
		if runtime.GOOS == "darwin" {
			k.row("在程序坞（Dock）中显示", "关掉后只留顶部菜单栏图标：窗口开着也不在程序坞和 Command-Tab 里，也没有 Cloudy 的菜单栏（⌘Q 不可用），从菜单栏图标打开窗口或退出", func() {
				showInDock := s.AppIcon != "menubar"
				k.toggle("show-in-dock", "在程序坞（Dock）中显示", &showInDock, false, func() {
					s.AppIcon = "menubar"
					if showInDock {
						s.AppIcon = "dock-and-menubar"
					}
					a.applyTray()
					a.syncDock()
				})
			})
		}
		k.row("点击关闭按钮时", "隐藏到托盘时音乐继续播放，从托盘图标打开", func() {

			k.pickIndex("close-action", "点击关闭按钮时", func() int { return int(b2f(s.CloseQuits)) }, func(i int) {
				s.CloseQuits = i == 1
				a.settingsView.desk = deskOpen
				a.changed()
			}, "隐藏到托盘", "退出")
		})
		k.row("任务栏播放进度", "在任务栏图标上显示当前歌曲播放到哪里，暂停时显示为黄色", func() {
			k.toggle("taskbar-progress", "任务栏播放进度", &s.TaskbarProgress, false, a.syncProgress)
		})
		choices := []string{"标准", "高清", "原图"}
		sizes := []int{600, 1080, -1}
		k.row("系统媒体封面", "系统媒体控件和读取它的壁纸、小组件拿到的封面：标准 600 像素，高清 1080 像素；原图最清晰，但每首歌要多下载几 MB", func() {
			k.pickIndex("media-cover", "系统媒体封面清晰度", func() int { return max(0, slices.Index(sizes, s.MediaCover)) }, func(chosen int) {
				s.MediaCover = sizes[chosen]
				a.changed()
				a.useMediaCover(true)
			}, choices...)
		})
		k.row("迷你窗口", "用一个置顶的小窗口代替主窗口；托盘菜单里也能打开", func() {
			k.button("mini", "打开", nil, false, false).OnClick(func() {
				a.settingsView.open = false
				a.showMini()
			})
		})
		k.row("重置窗口位置", "桌面歌词和迷你窗口回到主屏幕的默认位置，找不到它们时用", func() {
			k.button("reset-spots", "重置", nil, false, false).OnClick(func() {
				a.resetFloatSpots()
				a.say("reset-spots", "桌面歌词和迷你窗口已回到默认位置")
			})
		})
		if runtime.GOOS != "windows" {
			perf() // no 显示 of its own there
		}
	})
	k.group("启动", func() {
		k.row("启动时继续播放", "打开 Cloudy 后从上次的位置继续播放队列", func() {
			k.toggle("play-on-start", "启动时继续播放", &s.PlayOnStart, false, nil)
		})

		k.row("开机时启动", onSystem("登录", "后自动打开 Cloudy"), func() {

			settingSwitch(a.openAtLogin, func() {
				a.setOpenAtLogin(!a.openAtLogin())
			}).Label("开机时启动")
		})
		k.sub("隐藏到托盘", "开机自动打开时不弹出窗口，从托盘图标打开", a.openAtLogin, func() {
			k.toggle("start-hidden", "开机启动时隐藏到托盘", &s.StartHidden, false, nil)
		})
	})
	if runtime.GOOS == "windows" {
		k.group("显示", func() {
			k.row("兼容显示模式", "画面花屏、颜色错乱或闪烁时打开，换一种方式把画面送到屏幕，也能避开 RTSS 等悬浮层弄花画面；全局玻璃会变成纯色，重启 Cloudy 后生效", func() {
				k.toggle("compat-display", "兼容显示模式", &s.CompatDisplay, false, nil)
			})
			pending := func() bool { return s.CompatDisplay != a.compatDisplay }
			k.sub("重启 Cloudy 后生效", "", pending, func() {
				k.button("compat-restart", "立即重启", nil, now(func() bool { return !pending() }), false).OnClick(func() { relaunchApp() })
			})
			perf()
		})
	}
	// Only on macOS, the one with a notch player (#375): its greeting turns
	// it on, and here it is turned off.
	if a.notch != nil {
		k.group("刘海播放器", func() {
			k.row("显示刘海播放器", "像灵动岛一样，指针在屏幕顶部的刘海处停一下，展开迷你播放器", func() {
				k.toggle("notch", "显示刘海播放器", &s.Notch, false, nil)
			})
			k.sub("播放时显示封面和波形", "显示在刘海两侧，可能遮挡刘海旁的菜单栏图标", func() bool { return s.Notch }, func() {
				k.toggle("notch-activity", "播放时显示封面和波形", &s.NotchActivity, false, nil)
			})
			k.sub("在没有刘海的屏幕上常驻", "关闭时，把指针推到屏幕顶部中央才会出现，不遮挡菜单栏", func() bool { return s.Notch }, func() {
				k.toggle("notch-virtual", "在没有刘海的屏幕上常驻", &s.NotchVirtual, false, nil)
			})
		})
	}
}
