package app

import (
	"fmt"
	"strconv"
	"time"

	"github.com/egoist/mygo/legacy/ui"
)

// 外观's picture is Cloudy's window in small, as the settings under it have
// it: its theme, its accent, what it is made of and how its bar lies.

const lookArtH = 306

// lookPage is what the window in small shows: some playlists.
var lookPage = []struct{ name, from, to string }{
	{"晨间通勤", "#d98e73", "#7b4a69"}, {"雨天书店", "#6c93b8", "#2f4a72"},
	{"深夜电台", "#7b6ac2", "#2e2759"}, {"周末厨房", "#d9b466", "#8a5a34"},
}

// lookPicture is that window.
func (a *app) lookPicture(k *settingsKit) {
	c, s, dark := k.c, &a.settings, a.pal.dark
	tint, accent := a.thumbTint(), a.pal.accent
	base := ui.Hex(pick2(dark, "#17161a", "#fbfafc"))
	sideFlat := ui.Hex(pick2(dark, "#201f24", "#f0eff3"))
	colored := func(on bool, flat ui.Color) (from, to ui.Color) {
		switch {
		case !on:
			return flat, flat
		case dark:
			return base.Mix(tint, 0.42), base.Mix(tint, 0.12)
		}
		return base.Mix(tint, 0.36), base.Mix(tint, 0.1)
	}
	from, to := colored(s.mainGlass(), base)
	ink := ui.Hex(pick2(dark, "#f5f5f7", "#1d1d1f"))
	muted := ink.Alpha(0.6)
	const size = 12 // larger with all the rest, as 界面缩放 has it
	page := &a.pageImg
	image := a.pageImageOn() && page.bmp != nil
	glass := s.playerGlass()

	ui.Box(c.Key("look")).Height(lookArtH).Label("窗口示意图").Padding(22, 36).Draw(func(p *ui.Painter, r ui.Rect) {
		clipTop(p, r, mainRadius, func() {
			if dark {
				p.FillGradient(r, stops(150, "#3a3942", 0.0, "#26252b", 1.0), 0)
			} else {
				p.FillGradient(r, stops(150, "#d6d3de", 0.0, "#e9e7ee", 1.0), 0)
			}
		})
	}).Children(func() {
		win := ui.Box(c.Key("window")).Height(lookArtH - 44).Radius(14).TextColor(ink).PassThrough()
		win.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Shadow(r, 14, 0, 18, 44, -6, ui.RGBA(0, 0, 0, pick2(dark, float32(0.5), 0.26)))
			p.Fill(r, base, 14)
			p.FillGradient(r, ui.LinearGradient{Angle: 150, Stops: []ui.GradientStop{{Color: from, At: 0}, {Color: to, At: 1}}}, 14)
			if s.GlobalGlass {
				// The cover's colors, clear: what the glass has to show.
				p.Clip(r, 14, func() { p.Image(lookGlow(tint, dark), r, ui.FillBox) })
			}
		})
		win.Children(func() {
			if image {
				ui.Image(c.Key("page"), page.bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Radius(14).Opacity(s.pageImageShowOf())
			}
			side := ui.Column(c.Key("side")).Absolute().Left(0).Top(0).Bottom(0).Width(132).Padding(14, 8).Gap(2).Radius(14, 0, 0, 14)
			switch {
			case s.GlobalGlass || image:
				side.Background(base.Alpha(0.34))
			case s.sidebarGlass():
				side.Background(pick2(dark, ui.RGBA(0, 0, 0, 0.2), white.Alpha(0.4)))
			default:
				side.Background(sideFlat)
			}
			side.Children(func() {
				for i, name := range []string{"为你推荐", "私人 FM", "排行榜", "播客", "最近播放"} {
					row := ui.Row(c.Key(i)).Padding(5, 8).Gap(7).Radius(8).AlignItems(ui.Center)
					fg, dot, weight := ink, muted, 400
					if i == 0 {
						fg, dot, weight = accent, accent, 600
						row.Background(accent.Alpha(0.16))
					}
					row.Children(func() {
						ui.Box(c).Size(8, 8).Radius(3).Shrink(0).Background(dot)
						ui.Text(c, name).FontSize(size).FontWeight(weight).TextColor(fg).SingleLine().Shrink(1).MinWidth(0)
					})
				}
			})
			ui.Column(c.Key("main")).Absolute().Left(150).Right(16).Top(14).Gap(8).Children(func() {
				ui.Text(c, "为你推荐").FontSize(size * 1.5).FontWeight(700).SingleLine()
				ui.Row(c).Gap(10).Children(func() {
					// As many as there is room for.
					n := len(lookPage)
					if w := win.LayoutBounds().W; w > 0 {
						n = max(1, min(n, int((w-156)/84)))
					}
					for i, l := range lookPage[:n] {
						ui.Column(c.Key(i)).Grow(1).Basis(0).MinWidth(0).Gap(4).Children(func() {
							ui.Box(c).Height(82).Radius(8).Gradient(ui.Hex(l.from), ui.Hex(l.to), 140)
							ui.Text(c, l.name).FontSize(size).SingleLine()
						})
					}
				})
			})
			bar := ui.Row(c.Key("bar")).Absolute().Gap(10).AlignItems(ui.Center)
			round := float32(999)
			if s.BarDocked {
				round = 0
				bar.Left(132).Right(0).Bottom(0).Height(50).Padding(0, 14, 0, 12).Radius(0, 0, 14, 0)
			} else {
				bar.Left(146).Right(14).Bottom(12).Height(46).Padding(0, 12, 0, 7).Radius(999)
			}
			switch {
			case glass && !s.BarFrost && round > 0:
				// The glass the bar is of.
				bar.Shadow(0, 8, 20, -8, ui.RGBA(0, 0, 0, 0.3)).
					Material(barGlass{dark: dark, clear: s.glassClear(dark), bend: float32(s.GlassBend), surface: true, veil: [2]float32{0.05, 0.1}})
			case glass:
				bar.Background(ui.Hex(pick2(dark, "#2b2a30", "#ffffff")).Alpha(0.72))
			default:
				bar.Background(ui.Hex(pick2(dark, "#2b2a30", "#ffffff")))
				if round > 0 {
					bar.Shadow(0, 4, 14, 0, ui.RGBA(0, 0, 0, 0.18))
				}
			}
			bar.Children(func() {
				a.lookDisc(c, 32)
				name, _, _ := a.sampleSong()
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, name).FontSize(size).FontWeight(600).LineHeight(1.25).SingleLine()
					ui.Box(c).Height(3).Draw(func(p *ui.Painter, r ui.Rect) {
						p.Fill(r, ink.Alpha(0.2), 1.5)
						p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * 0.44, H: r.H}, accent, 1.5)
					})
				})
				if w := win.LayoutBounds().W; w == 0 || w > 330 {
					ui.Icon(c.Key("prev"), iconPrev).Size(15, 15).Shrink(0)
				}
				ui.Box(c).Size(28, 28).Radius(999).Center().Shrink(0).Background(accent).Children(func() {
					ui.Icon(c, iconPause).Size(14, 14).TextColor(a.pal.onAccent)
				})
				ui.Icon(c.Key("next"), iconNext).Size(15, 15).Shrink(0)
			})
		})
	})
}

// lookGlow is the cover's colors in soft lights, for the window in small to
// be of global glass over.
func lookGlow(tint ui.Color, dark bool) *ui.SVG {
	k := lookGlowKey{tint, dark}
	if lookGlowOf.svg == nil || lookGlowOf.key != k {
		body := ""
		for i, l := range []struct {
			x, y, r int
			c       ui.Color
		}{{130, 60, 200, tint.Mix(white, 0.3)}, {520, 50, 230, tint.Mix(ui.Hex("#6a4fb0"), 0.5)}, {360, 270, 260, tint.Mix(ui.Hex("#3c4fa8"), 0.55)}} {
			hex := fmt.Sprintf("#%02x%02x%02x", l.c.R, l.c.G, l.c.B)
			body += fmt.Sprintf(`<radialGradient id="g%d" gradientUnits="userSpaceOnUse" cx="%d" cy="%d" r="%d"><stop offset="0" stop-color="%s" stop-opacity=".85"/><stop offset="1" stop-color="%s" stop-opacity="0"/></radialGradient><path d="M0 0H588V262H0Z" fill="url(#g%d)"/>`,
				i, l.x, l.y, l.r, hex, hex, i)
		}
		lookGlowOf.key, lookGlowOf.svg = k, artSVG(588, 262, body)
	}
	return lookGlowOf.svg
}

type lookGlowKey struct {
	tint ui.Color
	dark bool
}

// lookGlowOf is the last made, for the color it is of.
var lookGlowOf struct {
	key lookGlowKey
	svg *ui.SVG
}

// lookDisc is the bar's cover, turning as it does while music plays.
func (a *app) lookDisc(c *ui.Context, size float32) {
	var bmp *ui.Bitmap
	if _, _, url := a.sampleSong(); url != "" {
		bmp = bitmap(a.art.get(sizedImage(url, 120), false))
	}
	spins := a.spins() && a.supportMoves()
	ui.Box(c.Key("disc")).Size(size, size).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		angle := float32(0)
		if spins {
			angle = 360 * wave(p, 9)
			p.After(50 * time.Millisecond)
		}
		p.Clip(r, size/2, func() {
			p.Transform(ui.Rotation(angle), r.X+size/2, r.Y+size/2, func() {
				if bmp != nil {
					p.Image(bmp, r, ui.Cover)
					return
				}
				p.Image(sampleArt(true), r, ui.Cover)
			})
		})
	})
}

// 首页与侧栏's picture is the home page with its sidebar in small, as they
// are set: each of its three parts, chosen there or in the tabs under it,
// has the list of what it holds under them.
type homePart int

const (
	partSide homePart = iota
	partDeck
	partSections
)

const homeArtH = 356

// deckTints are the pages' bookmarks in the picture.
var deckTints = map[deckPage]ui.Color{
	deckDaily: ui.Hex("#3f6a60"), deckStyle: ui.Hex("#8a6a3c"), deckRadar: ui.Hex("#4d6591"), deckFM: ui.Hex("#7a5488"), deckWeek: ui.Hex("#96565b"),
}

func (a *app) homePicture(k *settingsKit) {
	c, ink, s, dark := k.c, k.ink, &a.settings, a.pal.dark
	accent := a.pal.accent
	discover := accountExtensions().Discover != nil
	part := func(at homePart, label string, radii ...float32) ui.Element {
		b := ui.ButtonBase(c.Key("part").Key(int(at))).FocusRing(false).Label("设置" + label).Background(ui.Transparent).TextColor(ink.text).
			Cursor(ui.CursorPointer).Justify(ui.Start).AlignItems(ui.Start).Radius(radii...)
		ring := b.AnimateTo("ring", pick2(a.homePart == at, float32(1), pick2(b.Hovered(), float32(0.4), 0)), motionHover)
		b.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if ring < 0.01 {
				return
			}
			p.Clip(r, 0, func() {
				if at == partSide {
					// Its corners but the card's are square.
					p.Stroke(ui.Rect{X: r.X, Y: r.Y, W: r.W + mainRadius, H: r.H + mainRadius}, accent.Alpha(ring), mainRadius, 2)
					p.Fill(ui.Rect{X: r.X + r.W - 2, Y: r.Y, W: 2, H: r.H}, accent.Alpha(ring), 0)
					p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 2, W: r.W, H: 2}, accent.Alpha(ring), 0)
					return
				}
				p.Stroke(r, accent.Alpha(ring), 14, 2)
			})
		})
		if b.Clicked() {
			a.homePart = at
		}
		return b
	}
	var side []string
	for _, id := range s.sideOrder() {
		if a.sideAvailable(id) && s.sideOn(id) {
			side = append(side, id)
		}
	}
	width, high, text := float32(150), float32(29), float32(13)
	switch s.SidebarSize {
	case "large":
		width, high, text = 172, 32, 14.5
	case "huge":
		width, high, text = 194, 36, 16
	}
	ui.Row(c.Key("home-art")).Height(homeArtH).AlignItems(ui.Stretch).Draw(func(p *ui.Painter, r ui.Rect) {
		clipTop(p, r, mainRadius, func() { p.Fill(r, ui.Hex(pick2(dark, "#151418", "#fbfafc")), 0) })
	}).Children(func() {
		el := part(partSide, "侧栏", mainRadius, 0, 0, 0)
		el.Width(el.AnimateTo("width", width, ui.Snappy)).Shrink(0).Padding(14, 10).Background(ui.Hex(pick2(dark, "#201f24", "#efeef2")))
		el.Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				for i, id := range side[:min(len(side), int((homeArtH-24)/high))] {
					it, _ := sideItemOf(id)
					row := ui.Row(c.Key(id)).Height(high).Padding(0, 8).Gap(8).Radius(8).AlignItems(ui.Center)
					fg, dot, weight := ink.text, ink.faint, 400
					if i == 0 {
						fg, dot, weight = accent, accent, 600
						row.Background(accent.Alpha(0.14))
					}
					row.Children(func() {
						ui.Icon(c, it.icon).Size(high*0.5, high*0.5).TextColor(dot).Shrink(0)
						ui.Text(c, it.label).FontSize(text).FontWeight(weight).TextColor(fg).SingleLine().Shrink(1).MinWidth(0)
					})
				}
			})
		})
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Padding(12).Gap(10).Children(func() {
			tiles := func(key any, seed int, h float32) {
				for j := range 5 {
					ui.Box(c.Key(key).Key(j)).Grow(1).Basis(0).Height(h).Radius(8).Background(shelfTints[(seed*3+j*5)%len(shelfTints)].Mix(ui.Hex("#17161a"), pick2(dark, float32(0.18), 0)))
				}
			}
			if !discover {
				// The page of a source with no recommendations.
				for i := range 4 {
					ui.Row(c.Key(i)).Gap(8).Opacity(0.5).Children(func() { tiles("t", i, 75) })
				}
				return
			}
			kept := a.deckKept()
			deck := part(partDeck, "台历", 14).Height(152).Padding(10, 46, 10, 10)
			deck.Children(func() {
				ui.Box(c.Key("page")).Grow(1).Height(132).TextColor(white).Draw(func(p *ui.Painter, r ui.Rect) {
					p.FillGradient(r, stops(120, "#34544d", 0.0, "#1d2f2d", 1.0), 14)
				}).Children(func() {
					now := c.Now()
					supportNum(c, strconv.Itoa(now.Day()), 52).LineHeight(1).Absolute().Left(20).Top(16)
					ui.Text(c, strconv.Itoa(int(now.Month()))+" 月，星期"+string([]rune("日一二三四五六")[now.Weekday()])).FontSize(12).TextColor(ui.Hex("#c4d5cf")).Absolute().Left(20).Top(72)
					if len(kept) > 0 {
						ui.Text(c, deckName(kept[0])).FontSize(14).FontWeight(600).Absolute().Left(20).Bottom(14)
					}
					ui.Box(c.Key("cover")).Absolute().Right(24).Top(21).Radius(8).Shadow(0, 8, 20, 0, ui.RGBA(0, 0, 0, 0.3)).Children(func() { a.sampleCover(c, 90, 8) })
				})
				ui.Column(c.Key("marks")).Absolute().Right(8).Top(20).Gap(3).Children(func() {
					for _, pg := range kept {
						ui.Box(c.Key(pg)).Size(38, 20).Radius(0, 8, 8, 0).Center().Background(deckTints[pg]).Children(func() {
							ui.Text(c, deckShort(pg)).FontSize(11).TextColor(white)
						})
					}
				})
			})
			secs := part(partSections, "首页模块", 14).Grow(1).Padding(12)
			secs.Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(7).Children(func() {
					for _, id := range s.homeOrder() {
						if !s.homeOn(id) {
							continue
						}
						sec, _ := homeSectionOf(id)
						ui.Row(c.Key(id)).Height(32).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, sec.label).FontSize(12).FontWeight(600).SingleLine().Width(82).Shrink(0)
							tiles("t", int(id[0]), 32)
						})
					}
				})
			})
		})
	})
	if !discover {
		a.homePart = partSide
		return
	}
	ui.Row(c.Key("home-tabs")).AlignItems(ui.Stretch).Children(func() {
		sections := s.homeShown()
		for _, t := range []struct {
			at   homePart
			name string
			n    int
		}{{partSide, "侧栏", len(side)}, {partDeck, "台历", len(a.deckKept())}, {partSections, "首页模块", sections}} {
			on := a.homePart == t.at
			b := ui.ButtonBase(c.Key(int(t.at))).Grow(1).Basis(0).MinWidth(0).Height(48).Padding(0, 16).Gap(8).Justify(ui.Start).AlignItems(ui.Center).
				FocusRing(false).Label(t.name + "内容").Selected(on).Background(ui.Transparent)
			b.TextColor(pick2(on || b.Hovered(), ink.text, ink.muted))
			lit := b.AnimateTo("lit", b2f(on), motionHover)
			b.Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, ink.text.Alpha(pick2(dark, float32(0.05), 0.07)*lit), 0)
			})
			b.Children(func() {
				ui.Text(c, t.name).FontSize(14).FontWeight(600).SingleLine()
				ui.Text(c, strconv.Itoa(t.n)+" 项").FontSize(12.5).TextColor(ink.muted).SingleLine()
			})
			if b.Clicked() {
				a.homePart = t.at
			}
		}
	})
}

// settingsHomePage is 首页与侧栏.
func (a *app) settingsHomePage(k *settingsKit) {
	s := &a.settings
	if k.probe || k.searching {
		if accountExtensions().Discover != nil {
			a.deckSettings(k)
		}
	} else {
		k.lead("", func() {
			a.homePicture(k)
			ui.Column(k.c.Key("home-pane").Key(int(a.homePart))).Padding(0, 16, 16, 16).
				Draw(func(p *ui.Painter, r ui.Rect) { a.barFill(p, r, k.ink, barLast) }).Children(func() {
				switch a.homePart {
				case partDeck:
					a.deckManager(k.c, k.ink)
				case partSections:
					a.homeManager(k.c, k.ink)
				default:
					a.sideManager(k.c, k.ink)
				}
			})
		})
	}
	k.group("侧边栏", func() {
		if k.probe || k.searching {
			a.sideSettings(k)
		}
		k.rowOf(settingRow{label: "侧边栏大小", desc: "歌单、专辑的封面和文字大小",
			tip: "拖动侧边栏右边缘可以调整宽度，双击边缘恢复"}, func() {
			labels := make([]string, len(sidebarSizes))
			i := 0
			for j, sz := range sidebarSizes {
				labels[j] = sz.label
				if sz.id == s.SidebarSize {
					i = j
				}
			}
			if k.pick("sidebar-size", "侧边栏大小", &i, labels...) {
				s.SidebarSize = sidebarSizes[i].id
				a.changed()
			}
		})
		if accountExtensions().Library != nil {
			k.row("列出全部歌单", "关闭时每组只列出前 8 个，其余在「我的主页」里", func() {
				k.toggle("sidebar-all", "侧边栏列出全部歌单", &s.SidebarAll, false, func() { a.mineSidebar.expanded = nil })
			})
			k.row("歌单按最近播放排序", "「我喜欢的音乐」固定在最前，其余按在这台电脑上最近播放的先后排列；打开时不能拖动调整顺序", func() {
				k.toggle("sidebar-recent", "侧边栏歌单按最近播放排序", &s.SidebarRecent, false, nil)
			})
		}
	})
}
