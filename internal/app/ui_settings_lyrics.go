package app

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 歌词's picture is a screen with the three places lyrics show: Now
// Playing's window, the line on the desktop and the one in the taskbar.
// The one chosen, there or in the tabs under it, is set under them; the
// picture is as they are set.

// lyricPlace is one of them.
type lyricPlace int

const (
	lyricsNowPlaying lyricPlace = iota
	lyricsDesk
	lyricsTaskbar
)

const lyricArtH = 344

var lyricDusk = themed(660, lyricArtH, func(bool) string {
	return `<path d="M0 214C90 170 170 204 250 186S430 150 520 190S620 206 660 192V344H0Z" fill="#6f5580"/><path d="M0 262C110 214 210 262 330 236S540 214 660 250V344H0Z" fill="#4a3f6b"/><path d="M0 306C120 276 260 316 400 288S590 284 660 300V344H0Z" fill="#2c2a4e"/>`
})

// sampleLyrics are the lines the pictures show, the third the one sung, as
// far as sampleSung and then sampleRest.
var sampleLyrics = []string{"城市慢慢安静", "你从街角走来", sampleSung + sampleRest, "让路灯先唱一句", "再说晚安"}

const sampleSung, sampleRest = "把晚风", "调小一点"

// previewLines are lyrics as Now Playing has them set, the line sung of
// size at their usual scale.
func (a *app) previewLines(size float32) ui.Element {
	s := &a.settings
	type lines struct {
		scale, glow  float64
		light, whole bool
		font         string
	}
	return ui.Column().Style(style.MinWidth(0), style.Justify(style.Center)).Children(func() {
		by(func() lines { return lines{s.LyricScale, s.GlowLevel, s.NpLight, s.NpWholeLines, a.lyricFamily()} }, func(lines) { a.previewLyricLines(size) })
	})
}

func (a *app) previewLyricLines(size float32) ui.Element {
	s := &a.settings
	if s.LyricScale > 0 {
		size *= float32(s.LyricScale)
	}
	lines := ui.Column().Style(style.MinWidth(0)).Style(style.Gap(size * 0.42)).Style(style.Align(style.Start)).Style(style.Justify(style.Center)).Style(style.Font(a.lyricFamily()))
	// Their arc is Now Playing's (placeLine), the line sung at its
	// rightmost.
	tilt := eased(func() float32 { return b2f(s.LyricPerspective) * 2 * clamp01(float32(s.LyricTilt)) }, ui.Animation{Duration: deskMove})
	bend := func(line ui.Element, i int) {

		r, dy := size*5, float32(i-2)*size*1.3
		dx := float32(math.Sqrt(float64(r*r - dy*dy)))
		angle := float32(math.Atan2(float64(dy), float64(dx))) * (0.45 * 180 / math.Pi)
		line.Style(style.Origin(0, .5), ui.LivePose(func() style.Transform { return style.Transform{Rotate: angle * tilt.Get(), X: -(r - dx) * tilt.Get()} }))
	}
	lines.Style(style.Padding(func() style.Edges { return style.Pad(0, 0, 0, size*.7*tilt.Get()) }), style.Origin(0, .5), style.RotateY(func() float32 { return -19 * tilt.Get() }), style.Perspective(700))

	glow := float32(0)
	if s.NpLight {
		glow = float32(0.35 + 0.65*s.GlowLevel)
	}
	return lines.Children(func() {
		for i, text := range sampleLyrics {
			d := float32(math.Abs(float64(i - 2)))
			if d == 0 {
				rest := white
				if !s.NpWholeLines {
					rest = white.Alpha(0.5)
				}
				ui.Box().Children(func() {
					if glow > 0 {
						ui.Text(pick2(s.NpWholeLines, text, sampleSung)).Style(style.FontSize(size)).Style(style.FontWeight(700)).Style(style.TextColor(white.Alpha(0.9 * glow))).Style(style.SingleLine(true)).Style(style.Position(style.Absolute)).Style(style.Left(0)).Style(style.Top(0)).Style(style.Blur(size * 0.3))
					}
					ui.Row().Children(func() {
						ui.Text(sampleSung).Style(style.FontSize(size)).Style(style.FontWeight(700)).Style(style.TextColor(white)).Style(style.SingleLine(true))
						ui.Text(sampleRest).Style(style.FontSize(size)).Style(style.FontWeight(700)).Style(style.TextColor(rest)).Style(style.SingleLine(true))
					})
				})
				continue
			}
			line := ui.Text(text).Style(style.FontSize(size * 0.72)).Style(style.FontWeight(500)).Style(style.TextColor(white.Alpha(0.9 - 0.24*d))).Style(style.SingleLine(true))
			blur := eased(func() float32 {
				if s.LyricBlur || s.LyricPerspective {
					return d * float32(.3+1.6*s.LyricBlurLevel)
				}
				return 0
			}, ui.Animation{Duration: deskMove})
			bend(line, i)
			line.Style(style.Blur(blur.Get))
		}
	})
}

// edged is a line of a desktop style: its words in color, on their edge.
func edged(s string, size float32, weight int, color, edge style.Color) {
	ui.Box().Key(s).Style(style.NoShrink(true)).Children(func() {
		text := func(key any, col style.Color) ui.Element {
			return ui.Text(s).Key(key).Style(style.FontSize(size), style.FontWeight(style.Weight(weight)), style.LineHeight(1.3), style.TextColor(col), style.SingleLine(true))
		}
		if edge.A == 0 {
			text("ink", color)
			return
		}
		// What is positioned paints over what is not: this holds the place
		// of the words, positioned over their edge.
		text("room", style.Transparent).Style(style.Opacity(0))
		width := max(1, size*0.055)
		for i := range 8 {
			turn := float64(i) * math.Pi / 4

			text(i, edge).Style(style.Position(style.Absolute), style.Left(width*float32(math.Cos(turn))), style.Top(width*float32(math.Sin(turn))))
		}
		text("ink", color).Style(style.Position(style.Absolute), style.Left(0), style.Top(0))
	})
}

// deskSample is the line on the desktop in style look, as it is set.
func (a *app) deskSample(look deskLook) {
	s := &a.settings
	size := float32(21)
	if s.DeskScale > 0 {
		size *= float32(s.DeskScale)
	}
	rest := look.unsung
	if !s.DeskWords {
		rest = look.sung
	}

	if s.DeskVertical {
		size *= 0.86
		ui.Column().Style(style.Padding(14, 11), style.Align(style.Center)).Children(func() {
			for i, r := range sampleSung + sampleRest {
				edged(string(r), size, 700, pick2(i < len(sampleSung), look.sung, rest), look.edge)
			}
		})
		return
	}
	ui.Column().Style(style.Padding(9, 22), style.Gap(2), style.Align(style.Center)).Children(func() {
		ui.Row().Children(func() {
			edged(sampleSung, size, 700, look.sung, look.edge)
			edged(sampleRest, size, 700, rest, look.edge)
		})
		edged("Turn the evening wind down", 12, 500, look.second, look.edge)
	})
}

// lyricPicture is the screen, and the tabs of its places.
func (a *app) lyricPicture(k *settingsKit) {
	ink, s, sv := k.ink, &a.settings, &a.settingsView
	by(func() string {
		return fmt.Sprint(s.DeskStyle, s.DeskScale, s.DeskWords, s.DeskVertical, s.TaskbarLyricsSide, s.TaskbarLyricsSpot, s.TaskbarLyricsInk, a.pal.dark, a.pal.accent)
	}, func(string) {
		windows := runtime.GOOS == "windows"
		// Dark words are for a light taskbar.
		bar, pill, clock, words := style.Hex("#1f1e2b"), style.Hex("#302e42"), style.Hex("#d9d8e2"), white
		if s.TaskbarLyricsInk == "dark" {
			bar, pill, clock, words = style.Hex("#e9e7f0"), style.Hex("#d6d3e2"), style.Hex("#3a3848"), style.RGB(0, 0, 0)
		}
		place := func(at lyricPlace, label string, radius float32) ui.Element {
			b := ui.ButtonBase().Style(style.Position(style.Absolute)).Style(style.Radius(radius)).FocusRing(false).Label("设置" + label + "的歌词").Style(style.Background(style.Transparent)).Style(style.TextColor(white)).Style(style.Cursor(style.CursorPointer))
			hot := hovering(b)
			strength := eased(func() float32 { return pick2(sv.lyricPlace == at, float32(1), pick2(hot.Get(), float32(.45), 0)) }, motionHover)
			redrawn(b, func() { strength.Get() })
			b.DrawOver(func(p *ui.Painter, r ui.Rect) {
				ring := strength.Get()
				if ring > 0.01 {
					p.Border(ui.Rect{X: r.X - 2, Y: r.Y - 2, W: r.W + 4, H: r.H + 4}, pick2(at == lyricsTaskbar, words, white).Alpha(ring), 2, radius+2)
				}
			})
			b.OnClick(func() {
				sv.lyricPlace = at
			})
			return b
		}
		shown := func(b ui.Element, on *bool) ui.Element {
			return b.Style(ui.LiveOpacity(eased(func() float32 { return pick2(*on, float32(1), .3) }, motionHover)))
		}
		ui.Box().Style(style.Height(lyricArtH)).Label("歌词示意图").Draw(func(p *ui.Painter, r ui.Rect) {
			clipTop(p, r, mainRadius, func() {
				p.FillGradient(r, stops(180, "#2b3a63", 0.0, "#a9718a", 0.62, "#f0a58c", 1.0), 0)
				p.Fill(ui.Rect{X: r.X + r.W*0.85 - 34, Y: r.Y + 116, W: 68, H: 68}, style.Hex("#ffe0c2"), 34)
				p.Image(lyricDusk(true), r, ui.FillBox)
				if windows {
					p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 40, W: r.W, H: 40}, bar, 0)
				}
			})
		}).Children(func() {
			np := place(lyricsNowPlaying, "播放页", 14).Style(style.Left(28)).Style(style.Top(24)).Style(style.Width(372)).Style(style.Height(214))
			np.Draw(func(p *ui.Painter, r ui.Rect) {
				p.Shadow(r, 14, 0, 12, 30, -4, style.RGBA(0, 0, 0, 0.4))
				p.FillGradient(r, stops(150, "#3a5877", 0.0, "#24314f", 1.0), 14)
			}).Children(func() {
				ui.Column().Style(style.Position(style.Absolute)).Style(style.Left(24)).Style(style.Top(46)).Style(style.Width(96)).Style(style.Gap(12)).Children(func() {
					a.sampleCover(96, 8)
					ui.Box().Style(style.Height(3)).Style(style.Radius(3)).Style(style.Background(white.Alpha(0.3))).Children(func() {
						ui.Box().Style(style.Width(42), style.Height(3)).Style(style.Radius(3)).Style(style.Background(white))
					})
				})
				ui.Column().Style(style.Position(style.Absolute)).Style(style.Left(146)).Style(style.Right(10)).Style(style.Top(0)).Style(style.Bottom(0)).Style(style.Justify(style.Center)).Children(func() { a.previewLines(19) })
			})

			look := a.deskLookOf(s.DeskStyle)
			desk := shown(place(lyricsDesk, "桌面", 14), &s.DeskLyrics)
			if s.DeskVertical {
				desk.Style(style.Right(40)).Style(style.Top(28))
			} else {
				desk.Style(style.Right(28)).Style(style.Bottom(54))
			}
			desk.Style(style.Background(look.pill)).Children(func() { a.deskSample(look) })
			if !windows {
				return
			}
			ui.Row().Style(style.Position(style.Absolute)).Style(style.Left(0)).Style(style.Right(0)).Style(style.Bottom(9)).Style(style.Gap(8)).Style(style.Justify(style.Center)).PassThrough(true).Children(func() {
				for _, col := range []string{"#5a86d8", "#d9d5e6", "#e2b45f", "#ef8d9c"} {
					ui.Box().Style(style.Width(22), style.Height(22)).Style(style.Radius(4)).Style(style.Background(style.Hex(col)))
				}
			})
			ui.Text(time.Now().Format("15:04")).Style(style.FontSize(12)).Style(style.FontFeatures("tnum")).Style(style.TextColor(clock)).Style(style.Position(style.Absolute)).Style(style.Right(14)).Style(style.Bottom(11))
			if tbSupported {
				tb := shown(place(lyricsTaskbar, "任务栏", 8), &s.TaskbarLyrics).Style(style.Bottom(4)).Style(style.Width(190)).Style(style.Height(32)).Style(style.Background(pill), style.TextColor(words))
				if s.TaskbarLyricsSide == "right" || s.TaskbarLyricsSide == "custom" && s.TaskbarLyricsSpot.At > 0.5 {
					tb.Style(style.Right(58))
				} else {
					tb.Style(style.Left(12))
				}
				tb.Children(func() {
					ui.Row().Style(style.Grow(1)).Style(style.Padding(0, 8, 0, 6)).Style(style.Gap(8)).Style(style.Align(style.Center)).Children(func() {
						a.sampleCover(20, 4)
						ui.Text(sampleSung + sampleRest).Style(style.FontSize(13)).Style(style.SingleLine(true))
					})
				})
			}
		})
		ui.Row().Style(style.Align(style.Stretch)).Children(func() {
			tab := func(at lyricPlace, name string, sw func()) {
				on := now(func() bool { return sv.lyricPlace == at })
				row := ui.Row().Style(style.Grow(1)).Style(style.Basis(0)).Style(style.MinWidth(0)).Style(style.MinHeight(48)).Style(style.Padding(0, 12, 0, 0)).Style(style.Align(style.Stretch))
				row.Style(style.When(on, style.Background(ink.text.Alpha(pick2(a.pal.dark, float32(.05), .07)))), turnColors)

				row.Children(func() {
					b := ui.ButtonBase().Style(style.Grow(1)).Style(style.MinWidth(0)).Style(style.Padding(0, 0, 0, 16)).Style(style.Justify(style.Start)).Style(style.Align(style.Center)).FocusRing(false).Label("歌词位置："+name).Checked(on).Style(style.Background(style.Transparent)).Style(style.TextColor(ink.muted), style.Hover(style.TextColor(ink.text)), style.When(on, style.TextColor(ink.text)), turnColors)
					b.Children(func() {
						ui.Text(name).Style(style.FontSize(14)).Style(style.FontWeight(600)).Style(style.SingleLine(true))
					})
					b.OnClick(func() {
						sv.lyricPlace = at
					})
					if sw != nil {
						ui.Row().Style(style.Align(style.Center)).Children(sw)
					}
				})
			}
			tab(lyricsNowPlaying, "播放页", nil)
			tab(lyricsDesk, "桌面", func() { a.deskLyricSwitch(k) })
			if tbSupported {
				tab(lyricsTaskbar, "任务栏", func() { a.taskbarLyricSwitch(k) })
			}
		})
	})
}

// deskLyricSwitch and taskbarLyricSwitch have the lyrics show there; turned on, what
// they have to set comes with them.
func (a *app) deskLyricSwitch(k *settingsKit) {
	k.toggle("desk-lyrics", "桌面歌词", &a.settings.DeskLyrics, false, func() {
		if a.settings.DeskLyrics {
			a.settingsView.lyricPlace = lyricsDesk
		}
		a.applyDeskLyrics()
	})
}

func (a *app) taskbarLyricSwitch(k *settingsKit) {
	k.toggle("taskbar-lyrics", "任务栏歌词", &a.settings.TaskbarLyrics, false, func() {
		if a.settings.TaskbarLyrics {
			a.settingsView.lyricPlace = lyricsTaskbar
		}
		a.applyTaskbarLyrics()
	})
}

// An onOff is a setting with nothing but a switch, among others of its
// kind: name is what the switch is called where its label is too short.
type onOff struct {
	key, label, name, desc string
	on                     *bool
	then                   func()
}

// switches are settings of on or off, two to a line; while searching, a
// row each.
func (k *settingsKit) switches(key string, all ...onOff) {
	if k.probe || k.searching {
		for _, o := range all {
			k.row(o.label, o.desc, func() { k.toggle(o.key, o.name, o.on, false, o.then) })
		}
		return
	}
	first := k.rows == 0
	k.rows++
	line := k.ink.line.Alpha(0.75)
	grid(just(2)).Style(style.GapX(24)).Style(style.Padding(4, 12, 4, 16)).Draw(func(p *ui.Painter, r ui.Rect) {
		if !first {
			p.Fill(ui.Rect{X: r.X + 16, Y: r.Y, W: r.W - 16, H: 1}, line, 0)
		}
	}).Children(func() {
		for _, o := range all {
			ui.Row().Style(style.Height(44)).Style(style.MinWidth(0)).Style(style.Gap(8)).Style(style.Align(style.Center)).Style(style.Justify(style.SpaceBetween)).Children(func() {
				ui.Text(o.label).Style(style.FontSize(14)).Style(style.SingleLine(true)).Style(style.Shrink(1)).Style(style.MinWidth(0)).Tooltip(o.desc)
				k.toggle(o.key, o.name, o.on, false, o.then)
			})
		}
	})
}

// nowPlayingLyricRows set Now Playing's lyrics.
func (a *app) nowPlayingLyricRows(k *settingsKit) {
	s := &a.settings
	k.row("歌词排版", "滚动，或当前句居中、上下沿圆弧排开的透视", func() {

		k.pickIndex("lyric-layout", "歌词排版", func() int { return int(b2f(s.LyricPerspective)) }, func(i int) {
			s.LyricPerspective = i == 1
			a.changed()
		}, "滚动", "透视")
	})
	k.sub("倾斜度", "0% 为直上直下", s.LyricPerspective, func() {
		a.settingSlider("倾斜度", &s.LyricTilt, 0.5, s.LyricPerspective, k.ink)
	})
	k.sub("回弹强度", "0% 为平滑滚动", s.LyricPerspective, func() {
		a.settingSlider("回弹强度", &s.LyricBounce, 0.5, s.LyricPerspective, k.ink)
	})
	k.row("歌词字号", "鼠标移到播放页也能调", func() {
		labels, values := scaleChoices(70, 160)
		k.choose("lyric-scale", "歌词字号", func() string { return scaleLabel(s.LyricScale) }, labels, func(i int) {
			s.LyricScale = values[i]
			a.changed()
		})
	})
	k.switches("np-lyrics",
		onOff{"np-words", "整行亮起", "整行亮起", "打开后当前这一行整行一起亮起；关闭时跟唱高亮，唱到哪里亮到哪里（逐字）", &s.NpWholeLines, nil},
		onOff{"lyric-held", "长音放大", "歌词长音放大", "拖长的字逐个放大、抬起，唱完落回；关闭时字不动，只发光。要有逐字歌词，界面动画设为关闭时不动", &s.LyricHeld, nil},
		onOff{"lyric-stagger", "逐行错开", "歌词逐行错开", "换句时从上到下一行比一行晚一点动；关闭时所有行一起移动。界面动画设为精简或关闭时不错开", &s.LyricStagger, nil},
		onOff{"lyric-blur", "模糊其余歌词", "模糊其余歌词", "离正在唱的一句越远越模糊", &s.LyricBlur, nil})
	// Only while some lyrics blur: the perspective ones always do.
	blurs := s.LyricBlur || s.LyricPerspective
	k.sub("模糊强度", "", blurs, func() {
		a.settingSlider("模糊强度", &s.LyricBlurLevel, 0.5, blurs, k.ink)
	})
}

// deskLyricRows set the desktop's.
func (a *app) deskLyricRows(k *settingsKit) {
	s := &a.settings
	k.block("样式 桌面歌词样式 深色胶囊 浅色胶囊 白字描边 彩色描边 无背景", func() { a.deskStyleRow(k) })
	k.row("字号", "", func() {
		labels, values := scaleChoices(int(deskScaleMin*100), int(deskScaleMax*100))
		k.choose("desk-scale", "桌面歌词字号", func() string { return scaleLabel(s.DeskScale) }, labels, func(i int) {
			s.DeskScale = values[i]
			a.changed()
		})
	})
	whole, vertical := !s.DeskWords, s.DeskVertical
	all := []onOff{
		{"desk-lock", "锁定", "锁定桌面歌词", "鼠标穿过歌词，不挡住下面的内容", &s.DeskLock, a.applyDeskLyrics},
		{"desk-vertical", "竖排", "竖排桌面歌词", "歌词竖着排列，一字一行，翻译在左侧", &vertical, func() { a.setDeskVertical(vertical) }},
		{"desk-words", "整行亮起", "桌面歌词整行亮起", "打开后当前这一句整句一起亮起；关闭时唱到哪里亮到哪里（逐字）", &whole, func() { s.DeskWords = !whole }},
		{"desk-hide-stopped", "停止播放时隐藏", "停止播放时隐藏桌面歌词", "暂停或停止后自动隐藏，继续播放时再出现", &s.DeskHideStopped, nil},
	}
	if runtime.GOOS == "windows" {
		all = append(all, onOff{"desk-over-fullscreen", "全屏时也显示", "全屏时也显示桌面歌词", "关闭时，玩全屏游戏或看全屏视频会自动隐藏桌面歌词，避免掉帧", &s.DeskOverFullscreen, nil})
	}
	k.switches("desk", all...)
}

// deskStyleRow is the desktop's styles, each a word set in it.
func (a *app) deskStyleRow(k *settingsKit) {
	s := &a.settings
	ui.Row().Style(style.MinHeight(60)).Style(style.Padding(8, 14, 8, 16)).Style(style.Gap(12)).Style(style.Align(style.Center)).Children(func() {
		ui.Text("样式").Style(style.FontSize(14)).Style(style.Grow(1)).Tooltip("鼠标移到歌词上点「样式」也能切换")
		for i, d := range deskStyles {
			look := a.deskLookOf(d.id)
			on := func() bool { return s.DeskStyle == d.id || i == 0 && s.DeskStyle == "" }
			b := ui.ButtonBase().Style(style.Width(62), style.Height(40)).Style(style.Radius(8)).Style(centered).Style(style.Shrink(0)).FocusRing(false).Label("桌面歌词样式：" + d.label).Tooltip(d.label).Checked(now(on)).Style(style.Background(style.Hex("#6f5580")))
			lit := easedOn(on, motionHover)
			redrawn(b, func() { lit.Get(); _ = a.pal.accent })
			b.DrawOver(func(p *ui.Painter, r ui.Rect) {
				if ring := lit.Get(); ring > 0.01 {
					p.Border(ui.Rect{X: r.X - 4, Y: r.Y - 4, W: r.W + 8, H: r.H + 8}, a.pal.accent.Alpha(ring), 2, 12)
				}
			})
			b.Children(func() {
				ui.Box().Style(style.Padding(2, 9)).Style(style.Radius(999)).Style(style.Background(look.pill)).Children(func() { edged("词", 14, 700, look.sung, look.edge) })
			})
			b.OnClick(func() {
				if on() {
					return
				}
				s.DeskStyle = d.id
				a.changed()
			})
		}
	})
}

// taskbarLyricRows set the taskbar's.
func (a *app) taskbarLyricRows(k *settingsKit) {
	s := &a.settings
	k.row("位置", "按住任务栏上的封面或歌词左右拖，可以停在任何一段空位里，靠近两头会贴住。自动：先放在应用图标左边，那里放不下就放到托盘旁边", func() {
		sides, names := []string{"", "left", "right", "custom"}, []string{"自动", "左侧", "右侧", "自定义"}
		k.choose("taskbar-lyrics-side", "任务栏歌词位置", func() string { return names[max(0, slices.Index(sides, s.TaskbarLyricsSide))] }, names,
			func(i int) { a.setTaskbarSide(sides[i]) })
	})
	k.row("文字颜色", "自动：跟着任务栏的深浅。任务栏透明、壁纸又太暗或太亮时，可以自己选", func() {
		inks := []string{"", "light", "dark"}
		k.pickIndex("taskbar-lyrics-ink", "任务栏歌词文字颜色", func() int { return max(0, slices.Index(inks, s.TaskbarLyricsInk)) },
			func(i int) { a.setTaskbarInk(inks[i]) }, "自动", "浅色", "深色")
	})
}

// settingsLyricsPage is 歌词.
func (a *app) settingsLyricsPage(k *settingsKit) {
	s := &a.settings
	if k.probe || k.searching {
		k.group("播放页歌词", func() {
			settingsBy(k, func() [2]bool { return [2]bool{s.LyricPerspective, s.LyricBlur} }, a.nowPlayingLyricRows)
		})
		k.group("桌面歌词", func() {
			k.row("桌面歌词", "在其他窗口之上显示当前歌词", func() { a.deskLyricSwitch(k) })
			a.deskLyricRows(k)
		})
		if tbSupported {
			k.group("任务栏歌词", func() {
				k.row("任务栏歌词", "在 Windows 任务栏的空白处显示当前歌词，鼠标移上去可以切歌", func() { a.taskbarLyricSwitch(k) })
				a.taskbarLyricRows(k)
			})
		}
	} else {
		k.lead("", func() {
			a.lyricPicture(k)
			by(func() lyricPlace { return a.settingsView.lyricPlace }, func(at lyricPlace) {
				ui.Column().Draw(func(p *ui.Painter, r ui.Rect) { a.barFill(p, r, k.ink, barLast) }).Children(func() {
					n := k.rows
					k.rows = 0
					switch at {
					case lyricsDesk:
						a.deskLyricRows(k)
					case lyricsTaskbar:
						a.taskbarLyricRows(k)
					default:
						settingsBy(k, func() [2]bool { return [2]bool{s.LyricPerspective, s.LyricBlur} }, a.nowPlayingLyricRows)
					}
					k.rows = n
				})
			})
		})
	}
	k.group("歌词内容", func() {
		k.row("原文下方", "意译是翻译，音译是日语、韩语等的读音；播放页歌词上方和播放栏的翻译按钮也能切换", func() {
			a.segmented(a.lyricUnder, a.setLyricUnder, lyricUnderLabels...)

		})
		k.row("其他来源逐字歌词", "歌曲只有逐行歌词时，从 AMLL 歌词库或酷狗找逐字歌词", func() {
			k.toggle("more-words", "其他来源逐字歌词", &s.MoreWords, false, func() { moreWordsOn.Store(s.MoreWords) })
		})
		k.row("隐藏制作信息", "不显示作词、作曲、编曲等行", func() {
			k.toggle("hide-credits", "隐藏制作信息", &s.HideCredits, false, nil)
		})
		if accountExtensions().Threads != nil {
			k.row("热评模式", "歌词处换成这首歌的热门评论，一条接一条地轮换", func() {
				// Turned on, it shows them all along; those who had them in
				// the quiet parts only keep that.
				k.toggle("hot-comments", "热评模式", &s.HotComments, false, func() { s.HotAll = s.HotComments })
			})
			k.sub("仅在间奏时显示热评", "只在前奏、间奏与尾奏时显示热评，有歌词的地方照常显示歌词", func() bool { return s.HotComments }, func() {

				k.toggle("hot-quiet", "仅在间奏时显示热评", func() bool { return !s.HotAll }, false, func() { s.HotAll = !s.HotAll })
			})
		}
		k.row("高清动态文字", "提升流光、云阶歌词放大和旋转时的清晰度，可能略微增加资源占用", func() {
			k.toggle("stage-hires", "高清动态文字", &s.StageHiRes, false, nil)
		})
	})
}
