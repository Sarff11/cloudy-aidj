package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

const pagePad = 40

// columns is how many cards of at least min DIPs fit across the page.
func (a *app) columns(min float32) func() int {
	return now(func() int {
		inner := a.pageWidth() - 2*pagePad
		return max(2, int((inner+20)/(min+20)))
	})
}

// chartColumns is how many charts go across the page.
func (a *app) chartColumns() func() int {
	cols := a.columns(260)
	return func() int { return min(4, max(2, cols())) }
}

func (a *app) heading(title, sub func() string) {
	ui.Column().Style(s.Gap(4), s.Margin(0, 0, 18, 0)).Children(func() {
		when(func() bool { return sub() != "" }, func() {
			ui.Text(now(sub)).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.muted), s.LetterSpacing(0.4))
		})
		ui.Text(now(title)).Style(s.FontSize(30), s.FontWeight(700), s.LetterSpacing(-0.6))
	})
}

func (a *app) section(title string) ui.Element {
	return ui.Text(title).Style(s.FontSize(19), s.FontWeight(700), s.LetterSpacing(-0.3), s.Margin(34, 0, 14, 0))
}

// sectionLarge is a section's title where the page turns on it, as the FM
// page does on heart mode and on roaming a style: set larger than the
// sections that only list things.
func (a *app) sectionLarge(title string) ui.Element {
	return ui.Text(title).Style(s.FontSize(24), s.FontWeight(700), s.LetterSpacing(-0.4), s.Margin(38, 0, 16, 0))
}

func (a *app) homePage() {
	const (
		noSource = iota
		mine
		failed
		loading
		shown
	)
	by(func() int {
		empty := len(a.featured) == 0 && len(a.charts) == 0
		switch {
		case a.noSource():
			return noSource
		case accountExtensions().Discover == nil && publicSource("charts") == "":
			return mine
		case empty && !a.homeLoading:
			return failed
		case empty:
			return loading
		}
		return shown
	}, func(kind int) {
		switch kind {
		case noSource:
			if a.showsPlugins() {
				a.addSourcePage()
			} else {
				a.notReadyPage()
			}
		case mine:
			a.mainHome()
		case failed:
			a.centered(func() string { return a.homeErr }, a.loadHome)
		default:
			a.pageScroller(pagePad, 48, func() {
				a.heading(a.hello, func() string {
					now := time.Now()
					return fmt.Sprintf("%d月%d日 %s", now.Month(), now.Day(), weekday(now))
				})
				if kind == loading {
					a.homeSkeleton(a.pageShimmer())
					return
				}
				a.homeDeck()
				// The sections, in the order the listener chose, those hidden
				// left out (#228).
				ui.For(ui.NewMemoFunc(now(a.homeSections), slices.Equal[[]string]), func(id string) string { return id }, a.homeSection)
			})
		}
	})
}

// hello greets the listener by the hour.
func (a *app) hello() string {
	hello := greeting(time.Now())
	if a.profile != nil {
		hello += "，" + a.profile.Name
	}
	return hello
}

// homeSections are the sections of the home page that show, in their order.
func (a *app) homeSections() []string {
	var ids []string
	for _, id := range a.settings.homeOrder() {
		if a.settings.homeOn(id) {
			ids = append(ids, id)
		}
	}
	return ids
}

func (a *app) homeSection(id string) {
	ui.Column().Children(func() {
		switch id {
		case "daily":
			when(func() bool { return len(a.recPlaylists) > 0 }, a.recommendedGrid)
		case "radar":
			a.radarSection()
		case "charts":
			a.section("官方榜单")
			a.officialCharts()
		case "playlists":
			a.recommendedPlaylists()
		}
	})
}

// officialCharts are the first charts, large.
func (a *app) officialCharts() {
	grid(a.chartColumns()).Style(s.Gap(20)).Children(func() {
		each(func() []music.Playlist { return a.charts[:min(4, len(a.charts))] }, func(_ int, pl *music.Playlist) { a.chartCard(pl) })
	})
}

// mainHome is the home page where no source picks songs and playlists, as
// a main source without Cloudy's discover: the listener's playlists there.
func (a *app) mainHome() {
	a.pageScroller(pagePad, 48, func() {
		a.heading(a.hello, accountSourceName)
		when(func() bool { return a.profile == nil }, func() {
			ui.Text(now(func() string { return "登录" + accountSourceName() + "后，这里是你在那里的歌单" })).Style(s.FontSize(13), s.TextColor(pal.muted))
			ui.Row().Style(s.Margin(14, 0, 0, 0)).Children(func() {
				pillButton(nil, "登录", pal.accent, pal.onAccent).OnClick(a.openLogin)
			})
		}, func() {
			a.section("我的歌单")
			by(func() [2]listID { return [2]listID{sliceID(a.mine), sliceID(a.saved)} }, func([2]listID) {
				lists := slices.Concat(a.mine, a.saved)
				if len(lists) == 0 {
					ui.Text("还没有歌单").Style(s.FontSize(13), s.TextColor(pal.muted))
					return
				}
				grid(a.columns(168)).Style(s.GapX(20), s.GapY(28)).Children(func() {
					for i := range lists {
						a.playlistCard(&lists[i])
					}
				})
			})
		})
	})
}

func weekday(t time.Time) string {
	return [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}[t.Weekday()]
}

func (a *app) chartsPage() {
	by(func() int {
		switch {
		case len(a.charts) > 0:
			return 2
		case a.homeLoading:
			return 1
		}
		return 0
	}, func(kind int) {
		if kind == 0 {
			a.centered(func() string { return a.homeErr }, a.loadHome)
			return
		}
		a.pageScroller(pagePad, 48, func() {
			a.heading(just("排行榜"), just("每日更新"))
			if kind == 1 {
				m := a.pageShimmer()
				a.chartCardsSkeleton(m)
				a.section("全部榜单")
				a.playlistCardsSkeleton(m, 2, 150, true)
				return
			}
			a.officialCharts()
			when(func() bool { return len(a.charts) > 4 }, func() {
				a.section("全部榜单")
				grid(a.columns(150)).Style(s.GapX(20), s.GapY(28)).Children(func() {
					each(func() []music.Playlist { return a.charts[min(4, len(a.charts)):] }, func(_ int, pl *music.Playlist) {
						a.listCard(music.Ref{Source: publicSource("charts"), ID: pl.ID}, pl)
					})
				})
			})
		})
	})
}

// listCard is playlistCard of a playlist at ref.
func (a *app) listCard(ref music.Ref, pl *music.Playlist) ui.Element {
	return a.coverCard(coverCard{
		name: pl.Name, cover: func() string { return a.playlistCover(ref, pl) }, plays: pl.PlayCount, sub: just(pl.Updates),
		play: func() { a.loadPlaylist(ref, true) },
		open: func() { a.open(route{page: pagePlaylist, ref: ref}) },
	})
}

// playlistCard is a square cover with the playlist's name below: it lifts
// under the pointer, where a play button shows on it. The playlist is one
// the account's source picked.
func (a *app) playlistCard(pl *music.Playlist) ui.Element {
	return a.listCard(accountRef(pl.ID), pl)
}

// A coverCard is a playlist's card, or a podcast's: its cover, with how many
// times it was played on it, over its name and a line under that. The
// button on the cover calls play, a click on the rest open.
type coverCard struct {
	name  string
	cover func() string
	plays float64
	sub   func() string // none, if it gives ""
	play  func()
	open  func()
}

// coverCard makes the card k says.
func (a *app) coverCard(k coverCard) ui.Element {
	// From the top: a grid stretches the cards of a row as tall as the
	// tallest, whose name or line under it takes two lines.
	card := ui.ButtonBase().Style(s.Direction(s.Vertical), s.Gap(10), s.Align(s.Stretch), s.Justify(s.Start)).FocusRing(false).Label(k.name)
	a.cardIn(card)
	hovered := a.hoverOr(card)
	var art ui.Element
	card.Children(func() {
		art = a.cardArt(card, hovered, -5, func() {
			a.coverFill(k.cover, 400, 14)
			if k.plays > 0 {
				ui.Row().Style(s.Position(s.Absolute), s.Top(8), s.Right(8), s.Padding(2, 7), s.Radius(999), s.Gap(3), s.Align(s.Center),
					s.Background(s.RGBA(0, 0, 0, 0.35)), s.TextColor(white)).Children(func() {
					ui.Icon(iconHeadset).Style(square(10))
					ui.Text(plays(k.plays)).Style(s.FontSize(10.5), s.FontWeight(600))
				})
			}
			a.coverPlayButton(hovered, k.play)
		})
		a.landBack(art, k.cover())
		ui.Text(k.name).Style(s.FontSize(13), s.FontWeight(500), s.MaxLines(2), s.LineHeight(1.35))
		when(func() bool { return k.sub() != "" }, func() {
			ui.Text(now(k.sub)).Style(s.FontSize(12), s.TextColor(pal.muted), s.SingleLine(true), s.Margin(-6, 0, 0, 0))
		})
	})
	return card.OnClick(func() {
		a.flyFrom(k.cover(), art.Bounds(), 14)
		k.open()
	})
}

// cardArt is the square of a card its cover fills, which lifts by up as the
// pointer comes over the card, and sinks as it is pressed.
func (a *app) cardArt(card ui.Element, hovered func() bool, up float32, content func()) ui.Element {
	pressed := pressing(card)
	art := ui.Box().Style(s.AspectRatio(1), s.Radius(14), s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Spread: -2, Color: pal.cardShade}),
		s.When(hovered, s.Shadow(s.BoxShadow{Y: 12, Blur: 28, Spread: -6, Color: pal.cardShade}), s.Y(up), s.Scale(1.015)),
		ui.Animate(&ui.Transition{Pose: true, Shadow: true, Animation: motionPress}))
	if a.motion == motionFull {
		art.Style(s.When(pressed.Get, s.Y(-1), s.Scale(0.97)))
	}
	return art.Children(content)
}

// coverFill fills its parent with a cover, its corners rounded by radius.
// The cover rounds itself rather than its parent clipping it: a clip moved
// by a transform, as a card lifting under the pointer, is drawn on the CPU.
func (a *app) coverFill(url func() string, px int, radius float32) {
	a.coverIn(coverOf{url: now(url), px: just(px)}, radius, nil)
}

// coverFillOf is coverFill of whose cover is key: another url of it keeps
// the one shown until it has loaded, and a smaller one of it fills in.
func (a *app) coverFillOf(key any, url func() string, px, smallPx int, radius float32) {
	of := coverOf{url: now(url), px: just(px), small: smallPx}
	if key != nil {
		of.same = just(key)
	}
	a.coverIn(of, radius, nil)
}

// coverPlayButton plays a playlist or a podcast from its card, without
// opening it.
func (a *app) coverPlayButton(shown func() bool, play func()) ui.Element {
	return a.coverPlay(shown, 38, "播放", false).Style(s.Position(s.Absolute), s.Bottom(10), s.Right(10)).OnClick(play)
}

// coverPlayControl reveals the private message play button on keyboard focus.
func (a *app) coverPlayControl(shown func() bool, size float32, label string) ui.Element {
	return a.coverPlay(shown, size, label, true)
}

func (a *app) coverPlay(shown func() bool, size float32, label string, revealOnFocus bool) ui.Element {
	scale := size / 38
	b := ui.ButtonBase().Label(label).FocusRing(false).Style(square(size), s.Radius(999), centered, s.TextColor(white),
		s.Shadow(s.BoxShadow{Y: 4 * scale, Blur: 12 * scale, Color: s.RGBA(0, 0, 0, 0.3)}), s.Background(pal.accent),
		s.Opacity(0), s.Scale(0.8), s.Y(6*scale), s.When(shown, s.Opacity(1), s.Scale(1), s.Y(0)),
		s.Hover(s.Opacity(1), s.Scale(1.08), s.Y(0)),
		ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: ui.Snappy}))
	if revealOnFocus {
		b.Style(s.FocusVisible(s.Opacity(1), s.Scale(1), s.Y(0)))
	}
	return b.Children(func() { ui.Icon(iconPlay).Style(square(15*scale), s.Margin(0, 0, 0, 2*scale)) })
}

// chartCard shows a chart of the account's source with its top three songs
// beside its cover.
func (a *app) chartCard(pl *music.Playlist) {
	ref := music.Ref{Source: publicSource("charts"), ID: pl.ID}
	cover := func() string { return a.playlistCover(ref, pl) }
	card := ui.ButtonBase().Style(s.Gap(14), s.Padding(12), s.Radius(14), s.Align(s.Center), s.Justify(s.Start),
		s.Background(pal.hover), s.Hover(s.Background(pal.press)), turnColors, a.pressTo(0.98)).FocusRing(false).Label(pl.Name)
	a.cardIn(card)
	var art ui.Element
	card.Children(func() {
		art = ui.Box().Style(square(84), s.Shrink(0), s.Radius(8), s.Shadow(s.BoxShadow{Y: 3, Blur: 10, Spread: -2, Color: pal.cardShade}))
		art.Children(func() { a.coverFill(cover, 200, 8) })
		a.landBack(art, cover())
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(5)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Baseline)).Children(func() {
				ui.Text(pl.Name).Style(s.FontSize(14), s.FontWeight(700), s.SingleLine(true))
				ui.Text(pl.Updates).Style(s.FontSize(11), s.TextColor(pal.faint), s.SingleLine(true))
			})
			for i, line := range pl.Preview {
				ui.Row().Style(s.Gap(7)).Children(func() {
					ui.Text(strconv.Itoa(i+1)).Style(s.FontSize(12), s.FontWeight(700), s.Width(10), s.FontFeatures("tnum"), s.TextColor(pal.muted))
					ui.RichText(func() {
						ui.Text(line.First).Style(s.FontWeight(500))
						ui.Text("  " + line.Second).Style(s.TextColor(pal.muted))
					}).Style(s.FontSize(12), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
				})
			}
		})
	})
	card.OnClick(func() {
		a.flyFrom(cover(), art.Bounds(), 8)
		a.open(route{page: pagePlaylist, ref: ref})
	})
}

func (a *app) playlistPage() {
	ref := a.route.ref
	pl := func() *music.Playlist { return a.playlists[ref] }
	by(func() int {
		switch {
		case pl() != nil:
			return 2
		case a.loadingPl[ref]:
			return 1
		}
		return 0
	}, func(kind int) {
		switch kind {
		case 0:
			a.centered(func() string { return a.plErr[ref] }, func() { a.load(route{page: pagePlaylist, ref: ref}) })
		case 1:
			m := a.pageShimmer()
			a.trackSkeleton(m, true, func() { a.playlistHeaderSkeleton(m) })
		default:
			held := pl()
			pl := func() *music.Playlist {
				if now := pl(); now != nil {
					held = now
				}
				return held
			}
			a.toolRows(func() []music.Track { return pl().Tracks }, true, func() { a.playlistHeader(ref, pl) })
		}
	})
}

func (a *app) playlistHeader(ref music.Ref, pl func() *music.Playlist) {
	ui.Row().Style(s.Gap(28), s.Align(s.End), s.Padding(0, 0, 26, 0)).Children(func() {
		a.headCover(func() string { return a.playlistCover(ref, pl()) })
		info := ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8))
		a.loadedIn(info, 0)
		info.Children(func() {
			ui.Text(now(func() string {
				if up := pl().Updates; up != "" {
					return "榜单 · " + up
				}
				return "歌单"
			})).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.accent))
			ui.Text(now(func() string { return pl().Name })).Style(s.FontSize(30), s.FontWeight(800), s.LetterSpacing(-0.6), s.MaxLines(2), s.LineHeight(1.2))
			ui.Text(now(func() string {
				var meta []string
				pl := pl()
				if pl.Owner != "" {
					meta = append(meta, pl.Owner)
				}
				if pl.PlayCount > 0 {
					meta = append(meta, plays(pl.PlayCount)+" 次播放")
				}
				if !a.savable(ref, pl) && pl.SavedCount > 0 {
					meta = append(meta, savedBy(pl.SavedCount))
				}
				return strings.Join(meta, " · ")
			})).Style(s.FontSize(13), s.TextColor(pal.muted))
			a.introLine("歌单简介", func() string { return pl().Description }, music.Ref{})
			when(func() bool { return a.batchActive(ref) }, func() {
				ui.Text(now(func() string {
					switch {
					case a.batch.order:
						return "按住歌曲拖到想要的位置；先点选几首，可以一起拖"
					case pl().Fixed:
						return "选择歌曲，完成后在下方选择下载、取消喜欢或加入队列"
					}
					return "选择歌曲，完成后在下方选择下载、喜欢、下一首播放或加入队列"
				})).Style(s.FontSize(12.5), s.TextColor(pal.muted), s.Margin(10, 0, 0, 0))
			}, func() { a.playlistButtons(ref, pl) })
		})
		a.coverStack(func() []music.Track { return pl().Tracks })
	})
}

// playlistButtons are what the head of a playlist does.
func (a *app) playlistButtons(ref music.Ref, pl func() *music.Playlist) {
	// Beside the drawer, or in a narrow window, the buttons that do without
	// their words do.
	words := now(func() bool { return !playlistTight(a.pageWidth()) })
	buttons, fit := a.headRow(func() bool { return !words() })
	a.loadedIn(buttons, 2)
	buttons.Children(func() {
		// Left midway, it goes on from there (#145).
		left := func() (int, time.Duration, bool) { return a.resumeAt(ref, pl()) }
		when(func() bool { _, _, ok := left(); return ok }, func() {
			pillButton(iconPlay, "继续播放", pal.accent, pal.onAccent).Tooltip(now(func() string {
				if i, _, ok := left(); ok {
					return "从「" + pl().Tracks[i].Name + "」继续"
				}
				return ""
			})).OnClick(func() {
				if i, at, ok := left(); ok {
					a.resumeList(pl(), i, at)
				}
			})
		}, func() {
			pillButton(iconPlay, "播放", pal.accent, pal.onAccent).OnClick(func() { a.playList(pl().Tracks, false) })
		})
		a.wordPill(iconShuffle, just("随机播放"), words).OnClick(func() { a.playList(pl().Tracks, true) })
		when(func() bool { return a.savable(ref, pl()) }, func() {
			a.savePill(func() bool { return a.isSaved(ref, pl()) }, func() int { return pl().SavedCount }, fit).OnClick(func() { a.toggleSaved(ref, *pl()) })
		})
		when(func() bool { return pl().Fixed }, func() {
			when(func() bool { return a.pl.Radio() == heartRadio }, func() {
				a.wordPill(iconX, just("退出心动模式"), words).OnClick(a.exitRadio)
			}, func() {
				a.wordPill(iconHeartFill, func() string {
					if a.radioStarting == heartRadio {
						return "正在开启…"
					}
					return "心动模式"
				}, words).OnClick(a.startHeartMode)
			})
		})
		a.commentPill(func() int { return pl().Comments }, fit)
		// Nobody else can open a private one's link.
		when(func() bool { return !pl().Private }, func() {
			a.sharePill("歌单", func() (string, string) { return pl().Name, pl().URL }, func() int { return pl().Shares }, fit)
		})
		// One ⋯, with what the listener can do to the playlist and
		// what there is to know of it, rather than two side by side.
		// The listener's own playlists have them too: they were
		// left with renaming and deleting alone.
		when(func() bool { return a.savable(ref, pl()) || pl().Fixed || a.editable(ref) != nil }, func() {
			more := iconButton(iconMore, 18, pal.text, now(func() string {
				if a.editable(ref) != nil {
					return "更多"
				}
				return "歌单详情"
			})).Style(s.MarginLeft(fit.bareGap))
			more.OnClick(func() { a.menuBelow(more, false, a.playlistDetailsMenu(ref, pl()), a.playlistDetailsHead(ref, pl())) })
		})
	})
}
