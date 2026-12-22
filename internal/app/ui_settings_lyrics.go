package app

import (
	"math"
	"runtime"

	"github.com/egoist/mygo/legacy/ui"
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
func (a *app) previewLines(c *ui.Context, size float32) ui.Element {
	s := &a.settings
	if s.LyricScale > 0 {
		size *= float32(s.LyricScale)
	}
	lines := ui.Column(c.Key("lines")).MinWidth(0).Gap(size * 0.42).AlignItems(ui.Start).Justify(ui.Center).Font(a.lyricFamily())
	// Their arc is Now Playing's (placeLine), the line sung at its
	// rightmost.
	tilt := lines.AnimateTo("tilt", b2f(s.LyricPerspective)*2*clamp01(float32(s.LyricTilt)), ui.Animation{Duration: deskMove})
	bend := func(line ui.Element, i int) {
		if tilt < 0.01 {
			return
		}
		r, dy := size*5, float32(i-2)*size*1.3
		dx := float32(math.Sqrt(float64(r*r - dy*dy)))
		angle := float32(math.Atan2(float64(dy), float64(dx))) * (0.45 * 180 / math.Pi)
		line.TransformOrigin(0, 0.5).Rotate(angle*tilt).Translate(-(r-dx)*tilt, 0)
	}
	if tilt > 0.01 {
		lines.Padding(0, 0, 0, size*0.7*tilt).TransformOrigin(0, 0.5).RotateY(-19 * tilt).Perspective(700)
	}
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
				ui.Box(c.Key(i)).Children(func() {
					if glow > 0 {
						ui.Text(c.Key("glow"), pick2(s.NpWholeLines, text, sampleSung)).FontSize(size).FontWeight(700).TextColor(white.Alpha(0.9 * glow)).SingleLine().
							Absolute().Left(0).Top(0).Blur(size * 0.3)
					}
					ui.Row(c).Children(func() {
						ui.Text(c, sampleSung).FontSize(size).FontWeight(700).TextColor(white).SingleLine()
						ui.Text(c, sampleRest).FontSize(size).FontWeight(700).TextColor(rest).SingleLine()
					})
				})
				continue
			}
			line := ui.Text(c.Key(i), text).FontSize(size * 0.72).FontWeight(500).TextColor(white.Alpha(0.9 - 0.24*d)).SingleLine()
			blur := float32(0)
			if s.LyricBlur || s.LyricPerspective {
				blur = d * float32(0.3+1.6*s.LyricBlurLevel)
			}
			bend(line, i)
			line.Blur(line.AnimateTo("blur", blur, ui.Animation{Duration: deskMove}))
		}
	})
}

// edged is a line of a desktop style: its words in color, on their edge.
func edged(c *ui.Context, s string, size float32, weight int, color, edge ui.Color) {
	ui.Box(c.Key(s)).Shrink(0).Children(func() {
		text := func(key any, col ui.Color) ui.Element {
			return ui.Text(c.Key(key), s).FontSize(size).FontWeight(weight).LineHeight(1.3).TextColor(col).SingleLine()
		}
		if edge.A == 0 {
			text("ink", color)
			return
		}
		// What is positioned paints over what is not: this holds the place
		// of the words, positioned over their edge.
		text("room", ui.Transparent).Opacity(0)
		width := max(1, size*0.055)
		for i := range 8 {
			turn := float64(i) * math.Pi / 4
			text(i, edge).Absolute().Left(width * float32(math.Cos(turn))).Top(width * float32(math.Sin(turn)))
		}
		text("ink", color).Absolute().Left(0).Top(0)
	})
}

// deskSample is the line on the desktop in style look, as it is set.
func (a *app) deskSample(c *ui.Context, look deskLook) {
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
		ui.Column(c).Padding(14, 11).AlignItems(ui.Center).Children(func() {
			for i, r := range sampleSung + sampleRest {
				edged(c, string(r), size, 700, pick2(i < len(sampleSung), look.sung, rest), look.edge)
			}
		})
		return
	}
	ui.Column(c).Padding(9, 22).Gap(2).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Children(func() {
			edged(c, sampleSung, size, 700, look.sung, look.edge)
			edged(c, sampleRest, size, 700, rest, look.edge)
		})
		edged(c, "Turn the evening wind down", 12, 500, look.second, look.edge)
	})
}

// lyricPicture is the screen, and the tabs of its places.
func (a *app) lyricPicture(k *settingsKit) {
	c, ink, s, sv := k.c, k.ink, &a.settings, &a.settingsView
	windows := runtime.GOOS == "windows"
	place := func(at lyricPlace, label string, radius float32) ui.Element {
		b := ui.ButtonBase(c.Key("place").Key(int(at))).Absolute().Radius(radius).FocusRing(false).Label("设置" + label + "的歌词").
			Background(ui.Transparent).TextColor(white).Cursor(ui.CursorPointer)
		ring := b.AnimateTo("ring", pick2(sv.lyricPlace == at, float32(1), pick2(b.Hovered(), float32(0.45), 0)), motionHover)
		b.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if ring > 0.01 {
				p.Stroke(ui.Rect{X: r.X - 2, Y: r.Y - 2, W: r.W + 4, H: r.H + 4}, white.Alpha(ring), radius+2, 2)
			}
		})
		if b.Clicked() {
			sv.lyricPlace = at
		}
		return b
	}
	shown := func(b ui.Element, on bool) ui.Element {
		return b.Opacity(b.AnimateTo("shown", pick2(on, float32(1), 0.3), motionHover))
	}
	ui.Box(c.Key("lyric-screen")).Height(lyricArtH).Label("歌词示意图").Draw(func(p *ui.Painter, r ui.Rect) {
		clipTop(p, r, mainRadius, func() {
			p.FillGradient(r, stops(180, "#2b3a63", 0.0, "#a9718a", 0.62, "#f0a58c", 1.0), 0)
			p.Fill(ui.Rect{X: r.X + r.W*0.85 - 34, Y: r.Y + 116, W: 68, H: 68}, ui.Hex("#ffe0c2"), 34)
			p.Image(lyricDusk(true), r, ui.FillBox)
			if windows {
				p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 40, W: r.W, H: 40}, ui.Hex("#1f1e2b"), 0)
			}
		})
	}).Children(func() {
		np := place(lyricsNowPlaying, "播放页", 14).Left(28).Top(24).Width(372).Height(214)
		np.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Shadow(r, 14, 0, 12, 30, -4, ui.RGBA(0, 0, 0, 0.4))
			p.FillGradient(r, stops(150, "#3a5877", 0.0, "#24314f", 1.0), 14)
		}).Children(func() {
			ui.Column(c).Absolute().Left(24).Top(46).Width(96).Gap(12).Children(func() {
				a.sampleCover(c, 96, 8)
				ui.Box(c).Height(3).Radius(3).Background(white.Alpha(0.3)).Children(func() { ui.Box(c).Size(42, 3).Radius(3).Background(white) })
			})
			ui.Column(c).Absolute().Left(146).Right(10).Top(0).Bottom(0).Justify(ui.Center).Children(func() { a.previewLines(c, 19) })
		})

		look := a.deskLookOf(s.DeskStyle)
		desk := shown(place(lyricsDesk, "桌面", 14), s.DeskLyrics)
		if s.DeskVertical {
			desk.Right(40).Top(28)
		} else {
			desk.Right(28).Bottom(54)
		}
		desk.Background(look.pill).Children(func() { a.deskSample(c, look) })
		if !windows {
			return
		}
		ui.Row(c.Key("icons")).Absolute().Left(0).Right(0).Bottom(9).Gap(8).Justify(ui.Center).PassThrough().Children(func() {
			for i, col := range []string{"#5a86d8", "#d9d5e6", "#e2b45f", "#ef8d9c"} {
				ui.Box(c.Key(i)).Size(22, 22).Radius(4).Background(ui.Hex(col))
			}
		})
		ui.Text(c, c.Now().Format("15:04")).FontSize(12).FontFeatures("tnum").TextColor(ui.Hex("#d9d8e2")).Absolute().Right(14).Bottom(11)
		if tbSupported {
			tb := shown(place(lyricsTaskbar, "任务栏", 8), s.TaskbarLyrics).Bottom(4).Width(190).Height(32).Background(ui.Hex("#302e42"))
			if s.TaskbarLyricsSide == "right" {
				tb.Right(58)
			} else {
				tb.Left(12)
			}
			tb.Children(func() {
				ui.Row(c).Grow(1).Padding(0, 8, 0, 6).Gap(8).AlignItems(ui.Center).Children(func() {
					a.sampleCover(c, 20, 4)
					ui.Text(c, sampleSung+sampleRest).FontSize(13).SingleLine()
				})
			})
		}
	})
	ui.Row(c.Key("lyric-tabs")).AlignItems(ui.Stretch).Children(func() {
		tab := func(at lyricPlace, name string, sw func()) {
			on := sv.lyricPlace == at
			row := ui.Row(c.Key(int(at))).Grow(1).Basis(0).MinWidth(0).MinHeight(48).Padding(0, 12, 0, 0).AlignItems(ui.Stretch)
			lit := row.AnimateTo("lit", b2f(on), motionHover)
			row.Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, ink.text.Alpha(pick2(a.pal.dark, float32(0.05), 0.07)*lit), 0)
			})
			row.Children(func() {
				b := ui.ButtonBase(c.Key("tab")).Grow(1).MinWidth(0).Padding(0, 0, 0, 16).Justify(ui.Start).AlignItems(ui.Center).FocusRing(false).
					Label("歌词位置：" + name).Selected(on).Background(ui.Transparent).TextColor(pick2(on || row.Hovered(), ink.text, ink.muted))
				b.Children(func() { ui.Text(c, name).FontSize(14).FontWeight(600).SingleLine() })
				if b.Clicked() {
					sv.lyricPlace = at
				}
				if sw != nil {
					ui.Row(c).AlignItems(ui.Center).Children(sw)
				}
			})
		}
		tab(lyricsNowPlaying, "播放页", nil)
		tab(lyricsDesk, "桌面", func() { a.deskLyricSwitch(k) })
		if tbSupported {
			tab(lyricsTaskbar, "任务栏", func() { a.taskbarLyricSwitch(k) })
		}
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
	c, line := k.c, k.ink.line.Alpha(0.75)
	ui.Grid(c.Key(key)).Columns(2).GapX(24).Padding(4, 12, 4, 16).Draw(func(p *ui.Painter, r ui.Rect) {
		if !first {
			p.Fill(ui.Rect{X: r.X + 16, Y: r.Y, W: r.W - 16, H: 1}, line, 0)
		}
	}).Children(func() {
		for _, o := range all {
			ui.Row(c.Key(o.key)).Height(44).MinWidth(0).Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, o.label).FontSize(14).SingleLine().Shrink(1).MinWidth(0).Tooltip(o.desc)
				k.toggle(o.key, o.name, o.on, false, o.then)
			})
		}
	})
}

// nowPlayingLyricRows set Now Playing's lyrics.
func (a *app) nowPlayingLyricRows(k *settingsKit) {
	c, s := k.c, &a.settings
	k.row("歌词排版", "滚动，或当前句居中、上下沿圆弧排开的透视", func() {
		i := int(b2f(s.LyricPerspective))
		if k.pick("lyric-layout", "歌词排版", &i, "滚动", "透视") {
			s.LyricPerspective = i == 1
			a.changed()
		}
	})
	k.sub("倾斜度", "0% 为直上直下", s.LyricPerspective, func() {
		a.settingSlider(c.Key("lyric-tilt"), "倾斜度", &s.LyricTilt, s.LyricPerspective, k.ink)
	})
	k.sub("回弹强度", "0% 为平滑滚动", s.LyricPerspective, func() {
		a.settingSlider(c.Key("lyric-bounce"), "回弹强度", &s.LyricBounce, s.LyricPerspective, k.ink)
	})
	k.row("歌词字号", "鼠标移到播放页也能调", func() {
		labels, values := scaleChoices(70, 160)
		k.choose("lyric-scale", "歌词字号", scaleLabel(s.LyricScale), labels, func(i int) {
			s.LyricScale = values[i]
			a.changed()
		})
	})
	k.switches("np-lyrics",
		onOff{"np-words", "整行亮起", "整行亮起", "打开后当前这一行整行一起亮起；关闭时跟唱高亮，唱到哪里亮到哪里（逐字）", &s.NpWholeLines, nil},
		onOff{"lyric-blur", "模糊其余歌词", "模糊其余歌词", "离正在唱的一句越远越模糊", &s.LyricBlur, nil})
	// Only while some lyrics blur: the perspective ones always do.
	blurs := s.LyricBlur || s.LyricPerspective
	k.sub("模糊强度", "", blurs, func() {
		a.settingSlider(c.Key("lyric-blur-level"), "模糊强度", &s.LyricBlurLevel, blurs, k.ink)
	})
}

// deskLyricRows set the desktop's.
func (a *app) deskLyricRows(k *settingsKit) {
	s := &a.settings
	k.block("样式 桌面歌词样式 深色胶囊 浅色胶囊 白字描边 彩色描边 无背景", func() { a.deskStyleRow(k) })
	k.row("字号", "", func() {
		labels, values := scaleChoices(int(deskScaleMin*100), int(deskScaleMax*100))
		k.choose("desk-scale", "桌面歌词字号", scaleLabel(s.DeskScale), labels, func(i int) {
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
	c, s := k.c, &a.settings
	ui.Row(c.Key("desk-styles")).MinHeight(60).Padding(8, 14, 8, 16).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "样式").FontSize(14).Grow(1).Tooltip("鼠标移到歌词上点「样式」也能切换")
		for i, d := range deskStyles {
			look := a.deskLookOf(d.id)
			on := s.DeskStyle == d.id || i == 0 && s.DeskStyle == ""
			b := ui.ButtonBase(c.Key(d.id)).Size(62, 40).Radius(8).Center().Shrink(0).FocusRing(false).Label("桌面歌词样式：" + d.label).Tooltip(d.label).
				Selected(on).Background(ui.Hex("#6f5580"))
			ring := b.AnimateTo("ring", b2f(on), motionHover)
			b.DrawOver(func(p *ui.Painter, r ui.Rect) {
				if ring > 0.01 {
					p.Stroke(ui.Rect{X: r.X - 4, Y: r.Y - 4, W: r.W + 8, H: r.H + 8}, a.pal.accent.Alpha(ring), 12, 2)
				}
			})
			b.Children(func() {
				ui.Box(c).Padding(2, 9).Radius(999).Background(look.pill).Children(func() { edged(c, "词", 14, 700, look.sung, look.edge) })
			})
			if b.Clicked() && !on {
				s.DeskStyle = d.id
				a.changed()
			}
		}
	})
}

// taskbarLyricRows set the taskbar's.
func (a *app) taskbarLyricRows(k *settingsKit) {
	s := &a.settings
	k.row("位置", "自动：任务栏居中时放在开始按钮左边，靠左时放在托盘旁边", func() {
		sides := []string{"", "left", "right"}
		i := 0
		for j, side := range sides {
			if side == s.TaskbarLyricsSide {
				i = j
			}
		}
		if k.pick("taskbar-lyrics-side", "任务栏歌词位置", &i, "自动", "左侧", "右侧") {
			s.TaskbarLyricsSide = sides[i]
			a.tb.placed = tbRect{}
			a.placeTaskbarLyrics()
			a.changed()
		}
	})
}

// settingsLyricsPage is 歌词.
func (a *app) settingsLyricsPage(k *settingsKit) {
	s := &a.settings
	if k.probe || k.searching {
		k.group("播放页歌词", func() { a.nowPlayingLyricRows(k) })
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
			at := a.settingsView.lyricPlace
			ui.Column(k.c.Key("lyric-pane").Key(int(at))).Draw(func(p *ui.Painter, r ui.Rect) { a.barFill(p, r, k.ink, barLast) }).Children(func() {
				n := k.rows
				k.rows = 0
				switch at {
				case lyricsDesk:
					a.deskLyricRows(k)
				case lyricsTaskbar:
					a.taskbarLyricRows(k)
				default:
					a.nowPlayingLyricRows(k)
				}
				k.rows = n
			})
		})
	}
	k.group("歌词内容", func() {
		k.row("原文下方", "意译是翻译，音译是日语、韩语等的读音；播放页歌词上方和播放栏的翻译按钮也能切换", func() {
			under := a.lyricUnder()
			a.segmentedControl(k.c.Key("lyric-under"), &under, lyricUnderLabels, true, a.setLyricUnder)
		})
		k.row("其他来源逐字歌词", "音源只有逐行歌词时，从 AMLL 歌词库或酷狗找逐字歌词", func() {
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
			k.sub("仅在间奏时显示热评", "只在前奏、间奏与尾奏时显示热评，有歌词的地方照常显示歌词", s.HotComments, func() {
				quiet := !s.HotAll
				k.toggle("hot-quiet", "仅在间奏时显示热评", &quiet, false, func() { s.HotAll = !quiet })
			})
		}
		k.row("高清动态文字", "提升流光、云阶歌词放大和旋转时的清晰度，可能略微增加资源占用", func() {
			k.toggle("stage-hires", "高清动态文字", &s.StageHiRes, false, nil)
		})
	})
}
