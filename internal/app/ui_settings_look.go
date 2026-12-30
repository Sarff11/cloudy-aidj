package app

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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
	s := &a.settings
	by(func() string {
		return fmt.Sprint(a.pal.dark, a.pal.accent, a.thumbTint(), s.mainGlass(), s.SidebarGlass, s.BarDocked, s.playerGlass(), s.BarFrost, s.glassClear(a.pal.dark), s.GlassBend, s.glassStyle(), a.pageImageOn(), a.pageImg.bmp != nil, s.pageImageShowOf(), s.GlobalGlass, s.sidebarGlass(), a.spins(), a.supportMoves(), a.motion)
	}, func(string) {
		dark := a.pal.dark
		tint, accent := a.thumbTint(), a.pal.accent
		base := style.Hex(pick2(dark, "#17161a", "#fbfafc"))
		sideFlat := style.Hex(pick2(dark, "#201f24", "#f0eff3"))
		colored := func(on bool, flat style.Color) (from, to style.Color) {
			switch {
			case !on:
				return flat, flat
			case dark:
				return base.Mix(tint, 0.42), base.Mix(tint, 0.12)
			}
			return base.Mix(tint, 0.36), base.Mix(tint, 0.1)
		}
		from, to := colored(s.mainGlass(), base)
		ink := style.Hex(pick2(dark, "#f5f5f7", "#1d1d1f"))
		muted := ink.Alpha(0.6)
		const size = 12 // larger with all the rest, as 界面缩放 has it
		page := &a.pageImg
		image := a.pageImageOn() && page.bmp != nil
		glass := s.playerGlass()

		ui.Box().Style(style.Height(lookArtH)).Label("窗口示意图").Style(style.Padding(22, 36)).Draw(func(p *ui.Painter, r ui.Rect) {
			clipTop(p, r, mainRadius, func() {
				if dark {
					p.FillGradient(r, stops(150, "#3a3942", 0.0, "#26252b", 1.0), 0)
				} else {
					p.FillGradient(r, stops(150, "#d6d3de", 0.0, "#e9e7ee", 1.0), 0)
				}
			})
		}).Children(func() {
			win := ui.Box().Style(style.Height(lookArtH - 44)).Style(style.Radius(14)).Style(style.TextColor(ink)).PassThrough(true)
			win.Draw(func(p *ui.Painter, r ui.Rect) {
				p.Shadow(r, 14, 0, 18, 44, -6, style.RGBA(0, 0, 0, pick2(dark, float32(0.5), 0.26)))
				p.Fill(r, base, 14)
				p.FillGradient(r, ui.LinearGradient{Angle: 150, Stops: []ui.GradientStop{{Color: from, At: 0}, {Color: to, At: 1}}}, 14)
				if s.GlobalGlass {
					// The cover's colors, clear: what the glass has to show.
					p.Clip(r, 14, func() { p.Image(lookGlow(tint, dark), r, ui.FillBox) })
				}
			})
			win.Children(func() {
				if image {
					ui.Image(page.bmp).Fit(ui.Cover).Style(style.Position(style.Absolute)).Style(style.Top(0)).Style(style.Left(0)).Style(style.Right(0)).Style(style.Bottom(0)).Style(style.Radius(14)).Style(style.Opacity(s.pageImageShowOf()))
				}
				side := ui.Column().Style(style.Position(style.Absolute)).Style(style.Left(0)).Style(style.Top(0)).Style(style.Bottom(0)).Style(style.Width(132)).Style(style.Padding(14, 8)).Style(style.Gap(2)).Style(style.Radius(14, 0, 0, 14))
				switch {
				case s.GlobalGlass || image:
					side.Style(style.Background(base.Alpha(0.34)))
				case s.sidebarGlass():
					side.Style(style.Background(pick2(dark, style.RGBA(0, 0, 0, 0.2), white.Alpha(0.4))))
				default:
					side.Style(style.Background(sideFlat))
				}
				side.Children(func() {
					for i, name := range []string{"为你推荐", "私人 FM", "排行榜", "播客", "最近播放"} {
						row := ui.Row().Style(style.Padding(5, 8)).Style(style.Gap(7)).Style(style.Radius(8)).Style(style.Align(style.Center))
						fg, dot, weight := ink, muted, 400
						if i == 0 {
							fg, dot, weight = accent, accent, 600
							row.Style(style.Background(accent.Alpha(0.16)))
						}
						row.Children(func() {
							ui.Box().Style(style.Width(8), style.Height(8)).Style(style.Radius(3)).Style(style.Shrink(0)).Style(style.Background(dot))
							ui.Text(name).Style(style.FontSize(size)).Style(style.FontWeight(weight)).Style(style.TextColor(fg)).Style(style.SingleLine(true)).Style(style.Shrink(1)).Style(style.MinWidth(0))
						})
					}
				})
				ui.Column().Style(style.Position(style.Absolute)).Style(style.Left(150)).Style(style.Right(16)).Style(style.Top(14)).Style(style.Gap(8)).Children(func() {
					ui.Text("为你推荐").Style(style.FontSize(size * 1.5)).Style(style.FontWeight(700)).Style(style.SingleLine(true))
					ui.Row().Style(style.Gap(10)).Children(func() {
						// As many as there is room for.
						by(func() int { return max(1, min(len(lookPage), int((win.Size().Get().Width-156)/84))) }, func(n int) {
							for _, l := range lookPage[:n] {
								ui.Column().Style(style.Grow(1)).Style(style.Basis(0)).Style(style.MinWidth(0)).Style(style.Gap(4)).Children(func() {
									ui.Box().Style(style.Height(82)).Style(style.Radius(8)).Draw(func(p *ui.Painter, r ui.Rect) { p.FillGradient(r, stops(140, l.from, 0., l.to, 1.), 8) })
									ui.Text(l.name).Style(style.FontSize(size)).Style(style.SingleLine(true))
								})

							}
						})
					})
				})
				bar := ui.Row().Style(style.Position(style.Absolute)).Style(style.Gap(10)).Style(style.Align(style.Center))
				round := float32(999)
				if s.BarDocked {
					round = 0
					bar.Style(style.Left(132)).Style(style.Right(0)).Style(style.Bottom(0)).Style(style.Height(50)).Style(style.Padding(0, 14, 0, 12)).Style(style.Radius(0, 0, 14, 0))
				} else {
					bar.Style(style.Left(146)).Style(style.Right(14)).Style(style.Bottom(12)).Style(style.Height(46)).Style(style.Padding(0, 12, 0, 7)).Style(style.Radius(999))
				}
				switch {
				case glass && !s.BarFrost && round > 0:
					// The glass the bar is of.
					bar.Style(style.Shadow(style.BoxShadow{Y: 8, Blur: 20, Spread: -8, Color: style.RGBA(0, 0, 0, 0.3)})).Material(barGlass{dark: dark, clear: s.glassClear(dark), bend: float32(s.GlassBend), surface: true, style: s.glassStyle(), veil: [2]float32{0.05, 0.1}})
				case glass:
					bar.Style(style.Background(style.Hex(pick2(dark, "#2b2a30", "#ffffff")).Alpha(0.72)))
				default:
					bar.Style(style.Background(style.Hex(pick2(dark, "#2b2a30", "#ffffff"))))
					if round > 0 {
						bar.Style(style.Shadow(style.BoxShadow{Y: 4, Blur: 14, Spread: 0, Color: style.RGBA(0, 0, 0, 0.18)}))
					}
				}
				bar.Children(func() {
					a.lookDisc(32)
					name := now(func() string { n, _, _ := a.sampleSong(); return n })
					ui.Column().Style(style.Grow(1)).Style(style.Shrink(1)).Style(style.MinWidth(0)).Style(style.Gap(3)).Children(func() {
						ui.Text(name).Style(style.FontSize(size)).Style(style.FontWeight(600)).Style(style.LineHeight(1.25)).Style(style.SingleLine(true))
						ui.Box().Style(style.Height(3)).Draw(func(p *ui.Painter, r ui.Rect) {
							p.Fill(r, ink.Alpha(0.2), 1.5)
							p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * 0.44, H: r.H}, accent, 1.5)
						})
					})
					when(func() bool { return win.Size().Get().Width > 330 }, func() {
						ui.Icon(iconPrev).Style(style.Width(15), style.Height(15)).Style(style.Shrink(0))
					})
					ui.Box().Style(style.Width(28), style.Height(28)).Style(style.Radius(999)).Style(centered).Style(style.Shrink(0)).Style(style.Background(accent)).Children(func() {
						ui.Icon(iconPause).Style(style.Width(14), style.Height(14)).Style(style.TextColor(a.pal.onAccent))
					})
					ui.Icon(iconNext).Style(style.Width(15), style.Height(15)).Style(style.Shrink(0))
				})
			})
		})
	})
}

// lookGlow is the cover's colors in soft lights, for the window in small to
// be of global glass over.
func lookGlow(tint style.Color, dark bool) *ui.SVG {
	k := lookGlowKey{tint, dark}
	if lookGlowOf.svg == nil || lookGlowOf.key != k {
		body := ""
		for i, l := range []struct {
			x, y, r int
			c       style.Color
		}{{130, 60, 200, tint.Mix(white, 0.3)}, {520, 50, 230, tint.Mix(style.Hex("#6a4fb0"), 0.5)}, {360, 270, 260, tint.Mix(style.Hex("#3c4fa8"), 0.55)}} {
			hex := fmt.Sprintf("#%02x%02x%02x", l.c.R, l.c.G, l.c.B)
			body += fmt.Sprintf(`<radialGradient id="g%d" gradientUnits="userSpaceOnUse" cx="%d" cy="%d" r="%d"><stop offset="0" stop-color="%s" stop-opacity=".85"/><stop offset="1" stop-color="%s" stop-opacity="0"/></radialGradient><path d="M0 0H588V262H0Z" fill="url(#g%d)"/>`,
				i, l.x, l.y, l.r, hex, hex, i)
		}
		lookGlowOf.key, lookGlowOf.svg = k, artSVG(588, 262, body)
	}
	return lookGlowOf.svg
}

type lookGlowKey struct {
	tint style.Color
	dark bool
}

// lookGlowOf is the last made, for the color it is of.
var lookGlowOf struct {
	key lookGlowKey
	svg *ui.SVG
}

// lookDisc is the bar's cover, turning as it does while music plays.
func (a *app) lookDisc(size float32) {
	pic := a.picture(coverOf{url: func() string { _, _, url := a.sampleSong(); return url }, px: just(120)})
	spins := a.spins() && a.supportMoves()
	disc := ui.Box().Key("disc").Style(style.Width(size), style.Height(size), style.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		angle := float32(0)
		if spins {
			angle = 360 * wave(p, 9)
			p.RepaintAfter(50 * time.Millisecond)
		}
		p.Clip(r, size/2, func() {
			p.Transform(ui.Rotation(angle).Around(r.X+size/2, r.Y+size/2), func() {
				if bmp := pic.Get(); bmp != nil {
					p.Image(bmp, r, ui.Cover)
					return
				}
				p.Image(sampleArt(true), r, ui.Cover)
			})
		})
	})
	redrawn(disc, func() { pic.Get() })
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
var deckTints = map[deckPage]style.Color{
	deckDaily: style.Hex("#3f6a60"), deckStyle: style.Hex("#8a6a3c"), deckRadar: style.Hex("#4d6591"), deckFM: style.Hex("#7a5488"), deckWeek: style.Hex("#96565b"),
}

func (a *app) homePicture(k *settingsKit) {
	ink, s := k.ink, &a.settings
	by(func() string {
		return fmt.Sprint(a.pal.dark, a.pal.accent, s.SideOrder, s.SideHidden, s.HomeOrder, s.HomeHidden, s.DeckOrder, s.DeckOff,
			slices.DeleteFunc(s.sideOrder(), func(id string) bool { return !a.sideAvailable(id) }), accountExtensions().Discover != nil)
	}, func(string) {
		dark := a.pal.dark
		accent := a.pal.accent
		discover := accountExtensions().Discover != nil
		part := func(at homePart, label string, radii ...float32) ui.Element {
			b := ui.ButtonBase().FocusRing(false).Label("设置" + label).Style(style.Background(style.Transparent)).Style(style.TextColor(ink.text)).Style(style.Cursor(style.CursorPointer)).Style(style.Justify(style.Start)).Style(style.Align(style.Start)).Style(style.Radius(radii[0], radii[1:]...))
			hot := hovering(b)
			strength := eased(func() float32 { return pick2(a.homePart == at, float32(1), pick2(hot.Get(), float32(.4), 0)) }, motionHover)
			redrawn(b, func() { strength.Get() })
			b.DrawOver(func(p *ui.Painter, r ui.Rect) {
				ring := strength.Get()
				if ring < 0.01 {
					return
				}
				p.Clip(r, 0, func() {
					if at == partSide {
						// Its corners but the card's are square.
						p.Border(ui.Rect{X: r.X, Y: r.Y, W: r.W + mainRadius, H: r.H + mainRadius}, accent.Alpha(ring), 2, mainRadius)
						p.Fill(ui.Rect{X: r.X + r.W - 2, Y: r.Y, W: 2, H: r.H}, accent.Alpha(ring), 0)
						p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 2, W: r.W, H: 2}, accent.Alpha(ring), 0)
						return
					}
					p.Border(r, accent.Alpha(ring), 2, 14)
				})
			})
			b.OnClick(func() {
				a.homePart = at
			})
			return b
		}
		var side []string
		for _, id := range s.sideOrder() {
			if a.sideAvailable(id) && s.sideOn(id) {
				side = append(side, id)
			}
		}
		sized := func() (width, high, text float32) {
			switch s.SidebarSize {
			case "large":
				return 172, 32, 14.5
			case "huge":
				return 194, 36, 16
			}
			return 150, 29, 13
		}
		ui.Row().Style(style.Height(homeArtH)).Style(style.Align(style.Stretch)).Draw(func(p *ui.Painter, r ui.Rect) {
			clipTop(p, r, mainRadius, func() { p.Fill(r, style.Hex(pick2(dark, "#151418", "#fbfafc")), 0) })
		}).Children(func() {
			el := part(partSide, "侧栏", mainRadius, 0, 0, 0)
			el.Style(style.Shrink(0)).Style(style.Padding(14, 10)).Style(style.Background(style.Hex(pick2(dark, "#201f24", "#efeef2"))))
			width := eased(func() float32 { w, _, _ := sized(); return w }, ui.Snappy)
			el.Style(style.Width(func() float32 { return width.Get() }))
			el.Children(func() {
				by(func() string { return s.SidebarSize }, func(string) {
					_, high, text := sized()
					ui.Column().Style(style.Grow(1)).Style(style.MinWidth(0)).Children(func() {
						for i, id := range side[:min(len(side), int((homeArtH-24)/high))] {
							it, _ := sideItemOf(id)
							row := ui.Row().Style(style.Height(high)).Style(style.Padding(0, 8)).Style(style.Gap(8)).Style(style.Radius(8)).Style(style.Align(style.Center))
							fg, dot, weight := ink.text, ink.faint, 400
							if i == 0 {
								fg, dot, weight = accent, accent, 600
								row.Style(style.Background(accent.Alpha(0.14)))
							}
							row.Children(func() {
								ui.Icon(it.icon).Style(style.Width(high*0.5), style.Height(high*0.5)).Style(style.TextColor(dot)).Style(style.Shrink(0))
								ui.Text(it.label).Style(style.FontSize(text)).Style(style.FontWeight(weight)).Style(style.TextColor(fg)).Style(style.SingleLine(true)).Style(style.Shrink(1)).Style(style.MinWidth(0))
							})
						}
					})
				})
			})
			ui.Column().Style(style.Grow(1)).Style(style.Basis(0)).Style(style.MinWidth(0)).Style(style.Padding(12)).Style(style.Gap(10)).Children(func() {
				tiles := func(key any, seed int, h float32) {
					for j := range 5 {
						ui.Box().Style(style.Grow(1)).Style(style.Basis(0)).Style(style.Height(h)).Style(style.Radius(8)).Style(style.Background(shelfTints[(seed*3+j*5)%len(shelfTints)].Mix(style.Hex("#17161a"), pick2(dark, float32(0.18), 0))))
					}
				}
				if !discover {
					// The page of a source with no recommendations.
					for i := range 4 {
						ui.Row().Style(style.Gap(8)).Style(style.Opacity(0.5)).Children(func() { tiles("t", i, 75) })
					}
					return
				}
				kept := a.deckKept()
				deck := part(partDeck, "台历", 14).Style(style.Height(152)).Style(style.Padding(10, 46, 10, 10))
				deck.Children(func() {
					ui.Box().Style(style.Grow(1)).Style(style.Height(132)).Style(style.TextColor(white)).Draw(func(p *ui.Painter, r ui.Rect) {
						p.FillGradient(r, stops(120, "#34544d", 0.0, "#1d2f2d", 1.0), 14)
					}).Children(func() {
						now := time.Now()
						supportNum(strconv.Itoa(now.Day()), 52).Style(style.LineHeight(1)).Style(style.Position(style.Absolute)).Style(style.Left(20)).Style(style.Top(16))
						ui.Text(strconv.Itoa(int(now.Month())) + " 月，星期" + string([]rune("日一二三四五六")[now.Weekday()])).Style(style.FontSize(12)).Style(style.TextColor(style.Hex("#c4d5cf"))).Style(style.Position(style.Absolute)).Style(style.Left(20)).Style(style.Top(72))
						if len(kept) > 0 {
							ui.Text(deckName(kept[0])).Style(style.FontSize(14)).Style(style.FontWeight(600)).Style(style.Position(style.Absolute)).Style(style.Left(20)).Style(style.Bottom(14))
						}
						ui.Box().Style(style.Position(style.Absolute)).Style(style.Right(24)).Style(style.Top(21)).Style(style.Radius(8)).Style(style.Shadow(style.BoxShadow{Y: 8, Blur: 20, Spread: 0, Color: style.RGBA(0, 0, 0, 0.3)})).Children(func() { a.sampleCover(90, 8) })
					})
					ui.Column().Style(style.Position(style.Absolute)).Style(style.Right(8)).Style(style.Top(20)).Style(style.Gap(3)).Children(func() {
						for _, pg := range kept {
							ui.Box().Style(style.Width(38), style.Height(20)).Style(style.Radius(0, 8, 8, 0)).Style(centered).Style(style.Background(deckTints[pg])).Children(func() {
								ui.Text(deckShort(pg)).Style(style.FontSize(11)).Style(style.TextColor(white))
							})
						}
					})
				})
				secs := part(partSections, "首页模块", 14).Style(style.Grow(1)).Style(style.Padding(12))
				secs.Children(func() {
					ui.Column().Style(style.Grow(1)).Style(style.MinWidth(0)).Style(style.Gap(7)).Children(func() {
						for _, id := range s.homeOrder() {
							if !s.homeOn(id) {
								continue
							}
							sec, _ := homeSectionOf(id)
							ui.Row().Style(style.Height(32)).Style(style.Gap(8)).Style(style.Align(style.Center)).Children(func() {
								ui.Text(sec.label).Style(style.FontSize(12)).Style(style.FontWeight(600)).Style(style.SingleLine(true)).Style(style.Width(82)).Style(style.Shrink(0))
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
		ui.Row().Style(style.Align(style.Stretch)).Children(func() {
			sections := s.homeShown()
			for _, t := range []struct {
				at   homePart
				name string
				n    int
			}{{partSide, "侧栏", len(side)}, {partDeck, "台历", len(a.deckKept())}, {partSections, "首页模块", sections}} {
				on := now(func() bool { return a.homePart == t.at })
				b := ui.ButtonBase().Style(style.Grow(1)).Style(style.Basis(0)).Style(style.MinWidth(0)).Style(style.Height(48)).Style(style.Padding(0, 16)).Style(style.Gap(8)).Style(style.Justify(style.Start)).Style(style.Align(style.Center)).FocusRing(false).Label(t.name + "内容").Checked(on).Style(style.Background(style.Transparent))
				b.Style(style.TextColor(ink.muted), style.Hover(style.TextColor(ink.text)), style.When(on, style.TextColor(ink.text), style.Background(ink.text.Alpha(pick2(dark, float32(.05), .07)))), turnColors)

				b.Children(func() {
					ui.Text(t.name).Style(style.FontSize(14)).Style(style.FontWeight(600)).Style(style.SingleLine(true))
					ui.Text(strconv.Itoa(t.n) + " 项").Style(style.FontSize(12.5)).Style(style.TextColor(ink.muted)).Style(style.SingleLine(true))
				})
				b.OnClick(func() {
					a.homePart = t.at
				})
			}
		})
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
			ui.Column().Style(style.Padding(0, 16, 16, 16)).Draw(func(p *ui.Painter, r ui.Rect) { a.barFill(p, r, k.ink, barLast) }).Children(func() {
				by(func() homePart { return a.homePart }, func(part homePart) {
					switch part {
					case partDeck:
						a.deckManager(k.ink)
					case partSections:
						a.homeManager(k.ink)
					default:
						a.sideManager(k.ink)
					}
				})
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
			for j, sz := range sidebarSizes {
				labels[j] = sz.label
			}
			k.pickIndex("sidebar-size", "侧边栏大小", func() int {
				for j, sz := range sidebarSizes {
					if sz.id == s.SidebarSize {
						return j
					}
				}
				return 0
			}, func(i int) {
				s.SidebarSize = sidebarSizes[i].id
				a.changed()
			}, labels...)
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
