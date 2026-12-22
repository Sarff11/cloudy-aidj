package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/legacy/ui"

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
func (a *app) sampleCover(c *ui.Context, size, radius float32) ui.Element {
	if _, _, url := a.sampleSong(); url != "" {
		return a.cover(c, url, int(size*2), size, radius).Shrink(0)
	}
	return ui.Box(c).Size(size, size).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Clip(r, radius, func() { p.Image(sampleArt(true), r, ui.Cover) })
	})
}

// deskPicture is the desktop.
func (a *app) deskPicture(k *settingsKit) {
	c, s, sv := k.c, &a.settings, &a.settingsView
	mac := runtime.GOOS == "darwin"
	open, running := sv.desk == deskOpen, sv.desk != deskGone
	name, _, _ := a.sampleSong()
	back := func() { sv.desk = deskOpen }
	box := ui.Box(c.Key("desk")).Height(deskArtH).TextColor(white).Label("桌面示意图").Draw(func(p *ui.Painter, r ui.Rect) {
		clipTop(p, r, mainRadius, func() {
			p.FillGradient(r, stops(155, "#24506b", 0.0, "#3f7f86", 0.52, "#d9a77c", 1.0), 0)
			p.Image(deskHills(true), r, ui.FillBox)
			if mac {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 26}, ui.RGBA(20, 26, 34, 0.55), 0)
				return
			}
			p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 46, W: r.W, H: 46}, ui.RGBA(20, 26, 34, 0.94), 0)
		})
	})
	mark := func(size float32, look cloudmark.Look) {
		ui.Box(c).Size(size, size).Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillPathGradient(markPath(cloudmark.Mark(), r.X+r.W/2, r.Y+r.H/2, r.W*0.42), splashGradient(look.Mark, 1))
		})
	}
	width := box.LayoutBounds().W
	if width <= 0 {
		width = 660
	}
	box.Children(func() {
		// The window, which shrinks into the tray as it is hidden there.
		win := ui.Column(c.Key("win")).Absolute().Left(34).Top(34).Width(344).Height(212).Radius(14).Background(ui.Hex("#1d1c20")).
			Shadow(0, 16, 38, 0, ui.RGBA(0, 0, 0, 0.36))
		pose := ui.Pose{}
		switch sv.desk {
		case deskTray:
			pose = ui.Pose{Scale: 0.06, X: width - 80 - 206, Y: deskArtH - 23 - 140, Fade: 1}
			if mac {
				pose.Y = 13 - 140
			}
		case deskGone:
			pose = ui.Pose{Scale: 0.94, Fade: 1}
		}
		if a.motion != motionFull {
			pose.Scale, pose.X, pose.Y = 0, 0, 0
		}
		win.AnimatePose(pose, ui.Animation{Duration: deskMove, Ease: ui.CubicBezier(0.3, 0.7, 0.2, 1)})
		if !open {
			win.PassThrough()
		}
		win.Children(func() {
			ui.Row(c).Height(36).AlignItems(ui.Center).Children(func() {
				shut := func() ui.Element {
					b := ui.ButtonBase(c.Key("shut")).FocusRing(false).Label("关闭示意图里的窗口").Cursor(ui.CursorPointer).Disabled(!open)
					if b.Clicked() {
						sv.desk = deskTray
						if s.CloseQuits {
							sv.desk = deskGone
						}
					}
					return b
				}
				if mac {
					shut().Size(12, 12).Radius(999).Background(ui.Hex("#ff5f57")).Margin(0, 0, 0, 12)
					ui.Text(c, "Cloudy").FontSize(12.5).FontWeight(600).Margin(0, 0, 0, 12)
					return
				}
				ui.Text(c, "Cloudy").FontSize(12.5).FontWeight(600).Padding(0, 0, 0, 12).Grow(1)
				b := shut().Size(46, 36).Center().Radius(0, 14, 0, 0)
				red := ui.Hex("#d9434d")
				if b.Hovered() {
					red = ui.Hex("#f0525b")
				}
				b.Background(red).Children(func() { ui.Icon(c, iconX).Size(13, 13).TextColor(white) })
			})
			ui.Row(c).Padding(12, 14, 0, 14).Gap(9).Children(func() {
				for i, g := range [][2]string{{"#2f4a44", "#1d2f2d"}, {"#6c93b8", "#2f4a72"}, {"#d9b466", "#8a5a34"}} {
					grow := float32(1)
					if i == 0 {
						grow = 1.5
					}
					ui.Box(c.Key(i)).Grow(grow).Basis(0).Height(82).Radius(8).Gradient(ui.Hex(g[0]), ui.Hex(g[1]), 130)
				}
			})
			ui.Spacer(c)
			ui.Row(c).Height(42).Margin(0, 14, 12, 14).Padding(0, 14, 0, 6).Gap(9).Radius(999).AlignItems(ui.Center).Background(ui.Hex("#302f36")).Children(func() {
				a.sampleCover(c, 30, 15)
				ui.Text(c, name).FontSize(12).SingleLine().Grow(1).Shrink(1).MinWidth(0)
				ui.Icon(c, iconPause).Size(14, 14)
			})
		})

		fade := ui.Animation{Duration: deskMove}
		// What the system shows of the song, its cover as sharp as it is given.
		media := ui.Row(c.Key("media")).Absolute().Right(18).Bottom(58).Width(212).Height(76).Radius(14).Padding(10).Gap(11).Background(ui.RGBA(28, 34, 44, 0.93))
		media.Opacity(media.AnimateTo("on", b2f(running), fade)).Children(func() {
			soft := float32(1.1)
			switch s.MediaCover {
			case 1080:
				soft = 0.4
			case -1:
				soft = 0
			}
			cover := ui.Box(c).Size(56, 56).Shrink(0)
			if soft > 0 {
				cover.Blur(soft)
			}
			cover.Children(func() { a.sampleCover(c, 56, 8) })
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Margin(3, 0, 0, 0).Children(func() {
				ui.Text(c, name).FontSize(12.5).FontWeight(600).SingleLine()
				ui.Text(c, "系统媒体控件").FontSize(12).TextColor(ui.Hex("#c3cbd6"))
			})
		})

		// The taskbar, or the Dock, with Cloudy's icon the fourth in it.
		bar := ui.Row(c.Key("bar")).Absolute().Left(0).Right(0).Bottom(0).Height(46).Justify(ui.Center).AlignItems(ui.Center).PassThrough()
		bar.Children(func() {
			dock := ui.Row(c).Gap(12).AlignItems(ui.Center)
			if mac {
				dock.Padding(4, 10).Radius(14).Background(ui.RGBA(230, 236, 242, 0.28)).Margin(0, 0, 6, 0)
			}
			dock.Children(func() {
				for i, col := range []string{"#5a9bd8", "#e2b45f", "#c9d2dc"} {
					ui.Box(c.Key(i)).Size(28, 28).Radius(8).Background(ui.Hex(col))
				}
				task := ui.ButtonBase(c.Key("task")).Size(40, 38).Radius(8).FocusRing(false).Label("示意图任务栏里的 Cloudy").Cursor(ui.CursorPointer)
				bg := ui.Transparent
				if open {
					bg = white.Alpha(0.14)
				}
				task.Background(task.AnimateColor("bg", bg, fade)).Children(func() {
					ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Gap(3).Children(func() {
						ui.Box(c).Size(26, 26).Radius(8).Center().Background(ui.Hex("#ece6fb")).Children(func() { mark(22, cloudmark.Gradient) })
						if !mac && s.TaskbarProgress && open {
							ui.Box(c).Size(30, 3).Radius(999).Background(white.Alpha(0.25)).Children(func() {
								ui.Box(c).Size(13, 3).Radius(999).Background(ui.Hex("#58c777"))
							})
						}
					})
				})
				if task.Clicked() {
					back()
				}
			})
		})
		tray := ui.Row(c.Key("tray")).Absolute().Right(16).Gap(12).AlignItems(ui.Center)
		if mac {
			tray.Top(0).Height(26)
		} else {
			tray.Bottom(0).Height(46)
		}
		tray.Children(func() {
			b := ui.ButtonBase(c.Key("tray-icon")).Size(28, pick2(mac, float32(22), 28)).Radius(8).Center().FocusRing(false).
				Label("示意图托盘里的 Cloudy").Cursor(ui.CursorPointer).Disabled(!running)
			bg := ui.Transparent
			if sv.desk == deskTray {
				bg = white.Alpha(0.24)
			}
			b.Background(b.AnimateColor("bg", bg, fade)).Opacity(b.AnimateTo("on", b2f(running), fade)).
				Children(func() { mark(20, cloudmark.GradientDark) })
			if b.Clicked() {
				back()
			}
			ui.Text(c, c.Now().Format("15:04")).FontSize(12.5).FontFeatures("tnum")
		})
	})
	// What has just happened, and the way back.
	ui.Row(c.Key("desk-bar")).MinHeight(52).Padding(0, 12, 0, 16).Gap(12).AlignItems(ui.Center).
		Draw(func(p *ui.Painter, r ui.Rect) { a.barFill(p, r, k.ink, barMiddle) }).Children(func() {
		tray := pick2(mac, "菜单栏", "托盘")
		said := "点一下图里窗口的关闭按钮试试"
		switch sv.desk {
		case deskTray:
			said = "已隐藏到" + tray + "，音乐继续播放"
		case deskGone:
			said = "Cloudy 已退出，音乐也停了"
		}
		ui.Text(c, said).FontSize(14).Grow(1).Shrink(1).MinWidth(0)
		if !open && k.button("desk-back", "回到主窗口", nil, false, false).Clicked() {
			back()
		}
	})
}

// settingsSystemPage is 系统: the window and what of Cloudy the system
// shows, then how it starts.
func (a *app) settingsSystemPage(k *settingsKit) {
	s := &a.settings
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
			i := int(b2f(s.CloseQuits))
			if k.pick("close-action", "点击关闭按钮时", &i, "隐藏到托盘", "退出") {
				s.CloseQuits = i == 1
				a.settingsView.desk = deskOpen
				a.changed()
			}
		})
		k.row("任务栏播放进度", "在任务栏图标上显示当前歌曲播放到哪里，暂停时显示为黄色", func() {
			k.toggle("taskbar-progress", "任务栏播放进度", &s.TaskbarProgress, false, a.syncProgress)
		})
		choices := []string{"标准", "高清", "原图"}
		sizes := []int{600, 1080, -1}
		chosen := 0
		for i, n := range sizes {
			if s.MediaCover == n {
				chosen = i
			}
		}
		k.row("系统媒体封面", "系统媒体控件和读取它的壁纸、小组件拿到的封面：标准 600 像素，高清 1080 像素；原图最清晰，但每首歌要多下载几 MB", func() {
			if k.pick("media-cover", "系统媒体封面清晰度", &chosen, choices...) {
				s.MediaCover = sizes[chosen]
				a.changed()
				a.useMediaCover(true)
			}
		})
		k.row("迷你窗口", "用一个置顶的小窗口代替主窗口；托盘菜单里也能打开", func() {
			if k.button("mini", "打开", nil, false, false).Clicked() {
				a.settingsView.open = false
				a.showMini()
			}
		})
		k.row("重置窗口位置", "桌面歌词和迷你窗口回到主屏幕的默认位置，找不到它们时用", func() {
			if k.button("reset-spots", "重置", nil, false, false).Clicked() {
				a.resetFloatSpots()
				a.say("reset-spots", "桌面歌词和迷你窗口已回到默认位置")
			}
		})
	})
	k.group("启动", func() {
		login := a.openAtLogin()
		k.row("开机时启动", onSystem("登录", "后自动打开 Cloudy"), func() {
			on := login
			if settingSwitch(k.c.Key("open-at-login"), &on).Label("开机时启动").Changed() {
				a.setOpenAtLogin(on)
			}
		})
		k.sub("隐藏到托盘", "开机自动打开时不弹出窗口，从托盘图标打开", login, func() {
			k.toggle("start-hidden", "开机启动时隐藏到托盘", &s.StartHidden, false, nil)
		})
	})
	// Only on macOS, the one with a notch player (#375): its greeting turns
	// it on, and here it is turned off.
	if a.notch != nil {
		k.group("刘海播放器", func() {
			k.row("显示刘海播放器", "像灵动岛一样，指针在屏幕顶部的刘海处停一下，展开迷你播放器", func() {
				k.toggle("notch", "显示刘海播放器", &s.Notch, false, nil)
			})
			k.sub("播放时显示封面和波形", "显示在刘海两侧，可能遮挡刘海旁的菜单栏图标", s.Notch, func() {
				k.toggle("notch-activity", "播放时显示封面和波形", &s.NotchActivity, false, nil)
			})
			k.sub("在没有刘海的屏幕上常驻", "关闭时，把指针推到屏幕顶部中央才会出现，不遮挡菜单栏", s.Notch, func() {
				k.toggle("notch-virtual", "在没有刘海的屏幕上常驻", &s.NotchVirtual, false, nil)
			})
		})
	}
}
