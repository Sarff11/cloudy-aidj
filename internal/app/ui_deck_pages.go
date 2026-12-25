package app

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The pages of the home page's calendar beyond the daily card and 风格推荐:
// the personal FM, playing there; 私人雷达, with the other radars beside
// it; and 听歌周报, the songs played most in the last seven days. Which of
// them the calendar holds, and in what order, the listener picks, in the
// settings or under the bookmarks at the calendar's side.

// deckAll is every page the calendar may hold, in the order it holds them
// unless the listener orders them otherwise.
var deckAll = []deckPage{deckDaily, deckStyle, deckRadar, deckFM, deckWeek}

// deckID names a page in the settings.
func deckID(pg deckPage) string {
	return [...]string{"daily", "style", "fm", "radar", "week"}[pg]
}

// deckName names a page, for the strip that flips to it and the settings.
func deckName(pg deckPage) string {
	return [...]string{"每日推荐", "风格推荐", "私人 FM", "私人雷达", "听歌周报"}[pg]
}

// deckShort is a page's name on its bookmark, two characters, one over
// the other.
func deckShort(pg deckPage) string {
	return [...]string{"日推", "风格", "FM", "雷达", "周报"}[pg]
}

// deckOrder is the pages in the order the listener put them in, those
// they never placed after, as deckAll has them.
func (s *settings) deckOrder() []deckPage {
	var order []deckPage
	for _, id := range s.DeckOrder {
		for _, pg := range deckAll {
			if deckID(pg) == id && !slices.Contains(order, pg) {
				order = append(order, pg)
			}
		}
	}
	for _, pg := range deckAll {
		if !slices.Contains(order, pg) {
			order = append(order, pg)
		}
	}
	return order
}

// deckOn reports whether the calendar holds pg.
func (s *settings) deckOn(pg deckPage) bool {
	return !slices.Contains(s.DeckOff, deckID(pg))
}

// deckRemove takes pg out of the calendar, keeping one page in it at
// least.
func (a *app) deckRemove(pg deckPage) {
	s := &a.settings
	if !s.deckOn(pg) || len(a.deckKept()) <= 1 {
		return
	}
	s.DeckOff = append(s.DeckOff, deckID(pg))
	a.changed()
}

// deckAdd puts pg back in the calendar, after the pages in it.
func (a *app) deckAdd(pg deckPage) {
	s := &a.settings
	if s.deckOn(pg) {
		return
	}
	s.DeckOff = slices.DeleteFunc(s.DeckOff, func(id string) bool { return id == deckID(pg) })
	kept := a.deckKept()
	order := slices.DeleteFunc(s.deckOrder(), func(p deckPage) bool { return p == pg })
	at := 0
	for i, p := range order {
		if slices.Contains(kept, p) {
			at = i + 1
		}
	}
	a.deckSetOrder(slices.Insert(order, at, pg))
}

// deckKept is the pages the calendar keeps, in their order.
func (a *app) deckKept() []deckPage {
	var kept []deckPage
	for _, pg := range a.settings.deckOrder() {
		if a.settings.deckOn(pg) {
			kept = append(kept, pg)
		}
	}
	return kept
}

// deckSetOrder keeps order as the calendar's.
func (a *app) deckSetOrder(order []deckPage) {
	ids := make([]string, len(order))
	for k, p := range order {
		ids[k] = deckID(p)
	}
	a.settings.DeckOrder = ids
	a.changed()
}

// deckHas reports whether pg has what it shows.
func (a *app) deckHas(pg deckPage) bool {
	switch pg {
	case deckDaily:
		return accountExtensions().Discover != nil && len(a.daily) > 0
	case deckStyle:
		return a.profile != nil && accountExtensions().Discover != nil && a.styleCardShown()
	case deckFM:
		return a.profile != nil && accountExtensions().Radio != nil
	case deckRadar:
		return a.profile != nil && accountExtensions().Discover != nil && hasRadars()
	case deckWeek:
		if a.profile == nil {
			return false
		}
		r, _ := a.deckWeekReport(time.Now())
		return len(r.songs) > 0
	}
	return false
}

// deckCover is the cover whose colors a page takes, if it has one yet.
func (a *app) deckCover(pg deckPage) string {
	switch pg {
	case deckDaily:
		if len(a.daily) > 0 {
			return a.daily[0].Album.ImageURL
		}
	case deckStyle:
		return styleCover(a.style.songs.Tracks)
	case deckFM:
		if tr := a.fmPlaying(); tr != nil {
			return tr.Album.ImageURL
		}
	case deckRadar:
		return a.radarCover(radars[0])
	case deckWeek:
		if r, _ := a.deckWeekReport(time.Now()); len(r.songs) > 0 {
			return r.songs[0].Track.Album.ImageURL
		}
	}
	return ""
}

// deckTint is a page's color, for its bookmark: as its card's.
func (a *app) deckTint(pg deckPage) s.Color {
	var art *artwork
	if url := a.deckCover(pg); url != "" {
		art = a.art.get(sizedImage(url, 600), true)
	}
	_, rich, _ := deckColors(art, a.pageTone())
	return rich
}

// deckInner is how wide the calendar's pages are.
func (a *app) deckInner() float32 { return a.pageWidth() - 2*pagePad - deckTabW }

// deckSheet is a page of the calendar laid out as the daily card is: a
// card as tall, in the colors of cover, words at the left and side at the
// right; clicked, it opens what open opens, if anything. Lying under
// another page (back), it keeps still and takes no pointer.
func (a *app) deckSheet(pg deckPage, back func() bool, cover func() string, open func(), words func(), side func(hovered func() bool)) {
	// The glow is behind the cover at the right; 听歌周报's page, with bars
	// there and covers beside them, has none.
	glows := pg != deckWeek
	// Its middle, from the right: the large cover's, or the small one's on
	// narrow pages.
	glowAt := now(func() float32 {
		if a.deckInner() < 620 {
			return dailyPadX + 12 + deckSmallCover/2
		}
		return dailyPadX + 12 + 75
	})
	art := now(func() *artwork {
		if url := cover(); url != "" {
			return a.art.get(sizedImage(url, 600), true)
		}
		return nil
	})
	c := ui.Current()
	card := ui.ButtonBase().Style(s.Height(dailyHeight), s.Radius(dailyRadius), s.TextColor(white)).FocusRing(false).Label(deckName(pg))
	over := hovering(card)
	hovered := now(func() bool { return over.Get() && !back() })
	a.deckGrip(card, pg)
	fade := ui.Animation{Duration: 600 * time.Millisecond}
	shade := func(i int) *ui.AnimatedColor {
		return inkTo(func() s.Color {
			var three [3]s.Color
			three[0], three[1], three[2] = deckColors(art(), a.pageTone())
			return three[i]
		}, fade)
	}
	deep, rich, glow := shade(0), shade(1), shade(2)
	card.Style(s.Background(deep.Get))
	lift := easedOn(hovered, ui.Snappy)
	a.deckCardShadow(card, pg, lift.Get)
	sweep := a.deckSweep(func() bool { return hovered() && !c.Preferences().ReduceMotion })
	card.Draw(func(p *ui.Painter, r ui.Rect) {
		drawStyleBackdrop(p, r, backdrop(art()), deep.Get(), rich.Get(), glow.Get(), glows, r.X+r.W-glowAt(), r.Y+r.H/2, lift.Get(), sweep.Get())
	})
	redrawn(card, func() {
		backdrop(art())
		glowAt()
		deep.Get()
		rich.Get()
		glow.Get()
		lift.Get()
		sweep.Get()
	})
	card.Children(func() {
		ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Padding(0, dailyPadX), s.Gap(28), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(6)).Children(words)
			side(func() bool { return hovered() && !c.Preferences().ReduceMotion })
		})
	})
	if open != nil {
		card.OnClick(func() {
			if a.deckClicked(true) {
				open()
			}
		})
	}
}

// deckSweep is the sheen that sweeps once across a card of the calendar as
// the pointer comes in: how far it has gone while on holds.
func (a *app) deckSweep(on func() bool) *ui.Animated {
	sweep := ui.NewAnimated(0, ui.Animation{Duration: 1100 * time.Millisecond, Ease: ui.EaseInOut})
	follow(on, func(on, _ bool) {
		if on {
			sweep.Set(1)
		} else {
			sweep.Jump(0)
		}
	})
	return sweep
}

// deckLabel is the small line over a page's title: an icon and words.
func deckLabel[L ui.StringValue](icon *ui.SVG, words L) {
	ui.Row().Style(s.Gap(6), s.Align(s.Center), s.TextColor(white.Alpha(0.66))).Children(func() {
		ui.Icon(icon).Style(square(13))
		ui.Text(words).Style(s.FontSize(12), s.FontWeight(600), s.LetterSpacing(0.3), s.MaxLines(1))
	})
}

// deckTitle is a page's title, as large as the daily card's.
func deckTitle[L ui.StringValue](words L) {
	ui.Text(words).Style(s.FontSize(32), s.FontWeight(800), s.LetterSpacing(-0.8), s.LineHeight(1.15), s.MaxLines(1))
}

// deckCoverArt is a cover at the right of a page, large, or an icon in its
// place while there is none.
func (a *app) deckCoverArt(key string, url func() string, icon *ui.SVG, hovered func() bool, size float32) {
	box := ui.Box().Key(key).Style(square(size), s.Shrink(0), s.Radius(14), s.Shadow(s.BoxShadow{Y: 10, Blur: 24, Spread: -6, Color: s.RGBA(0, 0, 0, 0.45)}), s.Margin(0, 12, 0, 0))
	k := easedOn(hovered, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.3}})
	box.Style(ui.LivePose(func() s.Transform {
		k := k.Get()
		return s.Transform{Y: -3 * k, Scale: 1 + 0.03*k, Rotate: -1.5 * k}
	}))
	box.Children(func() {
		when(func() bool { return url() == "" }, func() {
			ui.Box().Style(fills, s.Radius(14), s.Background(white.Alpha(0.12)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(icon).Style(square(56), s.TextColor(white.Alpha(0.8)))
			})
		}, func() { a.coverFill(url, 400, 14) })
	})
}

// fmPlaying is the song the personal FM plays, if it plays.
func (a *app) fmPlaying() *music.Track {
	radio := a.pl.Radio()
	if strings.HasPrefix(radio, "fm:") || isRoam(radio) {
		return a.pl.Current()
	}
	return nil
}

// fmSheet is the personal FM's page: what it plays, with its controls, or
// a button that starts it. The rest of it opens the FM's page.
func (a *app) fmSheet(back func() bool) {
	cover := func() string {
		if tr := a.fmPlaying(); tr != nil {
			return tr.Album.ImageURL
		}
		return ""
	}
	dark := s.Hex("#1d1d1f")
	a.deckSheet(deckFM, back, cover, func() { a.open(route{page: pageFM}) }, func() {
		a.fmModeRow()
		when(func() bool { return a.fmPlaying() == nil }, func() {
			deckTitle("听见更多好音乐")
			ui.Text("根据你的口味，一首接一首，不停推荐").Style(s.FontSize(13), s.TextColor(white.Alpha(0.8)), s.MaxLines(1))
			ui.Row().Style(s.Gap(10), s.Margin(12, 0, 0, 0)).Children(func() {
				label := now(func() string {
					if strings.HasPrefix(a.radioStarting, "fm:") {
						return "正在调频…"
					}
					return "开始收听"
				})
				pillButton(iconPlay, label, white, dark).OnClick(a.playFM)
				a.djToggleButton(just(white.Alpha(0.85)), just(white), 20, 36)
			})
		}, func() {
			track := func() *music.Track { return a.fmPlaying() }
			deckTitle(now(func() string {
				if tr := track(); tr != nil {
					return tr.Name
				}
				return ""
			}))
			a.artistLinks(track, white.Alpha(0.8), white).Style(s.FontSize(13), s.MaxLines(1))
			ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Margin(12, 0, 0, 0)).Children(func() {
				playing := now(func() bool { return a.pl.Playing() })
				pillBase(white, dark).Label(now(func() string {
					if playing() {
						return "暂停"
					}
					return "播放"
				})).OnClick(a.pl.TogglePlay).Children(func() {
					ui.Icon(func() *ui.SVG {
						if playing() {
							return iconPause
						}
						return iconPlay
					}).Style(square(14))
					ui.Text(func() string {
						if playing() {
							return "暂停"
						}
						return "播放"
					}).Style(s.FontSize(14), s.FontWeight(600), s.SingleLine(true))
				})
				iconButton(iconNext, 20, white.Alpha(0.85), "下一首").OnClick(a.pl.Next)
				when(func() bool { return a.profile != nil }, func() {
					iconButton(iconTrash, 19, white.Alpha(0.85), "不喜欢").OnClick(a.trashFM)
				})
				a.likeButton(track, 20, white.Alpha(0.85))
				a.djToggleButton(just(white.Alpha(0.85)), just(white), 20, 36)
			})
		})
	}, func(hovered func() bool) {
		by(func() float32 {
			switch inner := a.deckInner(); {
			case inner >= 620:
				return 150
			case inner >= deckSmallMin:
				return deckSmallCover
			}
			return 0
		}, func(size float32) {
			if size > 0 {
				a.deckCoverArt("fm-cover", cover, iconRadio, hovered, size)
			}
		})
	})
}

// radarSheet is 私人雷达's page: the day's title NetEase gave it and a
// button that plays it, the other radars beside it on wide pages, each
// opening its playlist. The rest of it opens 私人雷达's playlist.
func (a *app) radarSheet(back func() bool) {
	r := radars[0]
	cover := func() string { return a.radarCover(r) }
	a.deckSheet(deckRadar, back, cover, func() { a.open(route{page: pagePlaylist, ref: accountRef(r.id)}) }, func() {
		deckLabel(iconRadar, "私人雷达 · 每天更新")
		deckTitle(now(func() string { return radarTitle(r, a.radar.lists[r.id]) }))
		ui.Text(now(func() string {
			if radarTitle(r, a.radar.lists[r.id]) == r.desc {
				return "根据你的听歌口味，每天更新"
			}
			return r.desc
		})).Style(s.FontSize(13), s.TextColor(white.Alpha(0.8)), s.MaxLines(1))
		ui.Row().Style(s.Gap(10), s.Margin(12, 0, 0, 0)).Children(func() {
			pillButton(iconPlay, "播放", white, s.Hex("#1d1d1f")).OnClick(func() { a.loadPlaylist(accountRef(r.id), true) })
		})
	}, func(hovered func() bool) {
		when(func() bool { return a.deckInner() >= 1040 }, func() {
			ui.Row().Style(s.Gap(14), s.Shrink(0)).Children(func() {
				for _, o := range radars[1:5] {
					b := ui.ButtonBase().Style(s.Direction(s.Vertical), s.Width(72), s.Gap(6), s.Align(s.Center)).FocusRing(false).Label(o.name)
					up := easedOn(hovering(b).Get, ui.Snappy)
					url := func() string { return a.radarCover(o) }
					b.OnClick(func() { a.open(route{page: pagePlaylist, ref: accountRef(o.id)}) })
					b.Children(func() {
						ui.Box().Style(square(72), s.Radius(14), s.Shadow(s.BoxShadow{Y: 8, Blur: 18, Spread: -6, Color: s.RGBA(0, 0, 0, 0.4)}),
							ui.LivePose(func() s.Transform { return s.Transform{Y: -3 * up.Get()} })).Children(func() {
							when(func() bool { return url() != "" }, func() { a.coverFill(url, 200, 14) }, func() {
								ui.Box().Style(fills, s.Radius(14), s.Background(white.Alpha(0.12)))
							})
						})
						ui.Text(strings.TrimSuffix(o.name, "雷达")+"雷达").Style(s.FontSize(11.5), s.FontWeight(600),
							s.TextColor(func() s.Color { return white.Alpha(0.7 + 0.3*up.Get()) }), s.SingleLine(true))
					})
				}
			})
		})
		by(func() float32 {
			switch inner := a.deckInner(); {
			case inner >= 620:
				return 150
			case inner >= deckSmallMin:
				return deckSmallCover
			}
			return 0
		}, func(size float32) {
			if size > 0 {
				a.deckCoverArt("radar-cover", cover, iconRadar, hovered, size)
			}
		})
	})
}

// deckTabs are the calendar's bookmarks, at its right: one a page, the
// front page's out the farthest and lit, each flipping to its page when
// clicked, the pages before it flipping by in turn; and one under them
// that opens what the calendar holds.
func (a *app) deckTabs(pages []deckPage) {
	d := &a.deck
	// All of them, the one that edits too, beside the front page, which is
	// all of the calendar at rest: shorter, as many as there are need.
	tall := min(deckTabH, (dailyHeight-2*deckTabTop-deckEditH)/float32(max(len(pages), 1))-deckTabGap)
	// The strip of a bookmark standing out as far as out, colored by look.
	face := func(out *ui.Animated, look ...s.Attr) ui.Element {
		return ui.Column().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(func() float32 { return 4 - out.Get() }), s.Width(deckTabW+dailyRadius-4),
			s.Radius(8), s.Padding(0, 0, 0, dailyRadius), s.Align(s.Center), s.Justify(s.Center)).Style(look...)
	}
	size := s.Width(deckTabW + dailyRadius)
	ui.Column().Style(s.Position(s.Absolute), s.Top(deckTabTop), s.Right(0), size, s.Gap(deckTabGap), s.ZIndex(1)).Children(func() {
		for _, pg := range pages {
			front := func() bool { return pg == d.front && !d.flipping || d.targeting && pg == d.target }
			tab := ui.ButtonBase().Style(s.Height(tall), size).FocusRing(false).Label("翻到" + deckName(pg))
			over := hovering(tab)
			out := eased(func() float32 { return b2f(front())*4 + b2f(over.Get())*3 }, ui.Snappy)
			lit := eased(func() float32 { return 0.55 + 0.45*b2f(front() || over.Get()) }, ui.Animation{Duration: 160 * time.Millisecond})
			tint := inkTo(func() s.Color { return a.deckTint(pg) }, ui.Animation{Duration: 600 * time.Millisecond})
			// The front page's, and one under the pointer, in the page's
			// colors; the rest plain, as the one that edits.
			k := now(func() float32 { return clamp01((lit.Get() - 0.55) / 0.45) })
			tab.OnClick(func() {
				if !(pg == d.front && !d.flipping) {
					d.target, d.targeting = pg, true
					a.deckLearned()
				}
			})
			tab.Children(func() {
				face(out, s.Background(now(func() s.Color { return a.pal.faint.Alpha(0.6).Mix(tint.Get(), k()) })),
					s.Shadow(func() []s.BoxShadow {
						return []s.BoxShadow{{Y: 4, Blur: 10, Spread: -4, Color: s.RGBA(0, 0, 0, 0.3*k())}}
					}),
					s.TextColor(now(func() s.Color { return a.pal.muted.Mix(white, k()) }))).Children(func() {
					// Characters one over the other; Latin letters stay side by side.
					if short := deckShort(pg); short == "FM" {
						ui.Text(short).Style(s.FontSize(10), s.FontWeight(800), s.SingleLine(true))
					} else {
						// A half of the bookmark each, the character centered in
						// it: the line a font's metrics ask for is taller than a
						// half of the shortest bookmark, and would run out of it.
						for _, ch := range short {
							ui.Box().Style(s.Height((tall-2)/2), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								ui.Text(string(ch)).Style(s.FontSize(10.5), s.FontWeight(700), s.LineHeight(1))
							})
						}
					}
				})
			})
		}
		edit := ui.ButtonBase().Style(s.Height(deckEditH), size).FocusRing(false).Label("编辑台历")
		over := hovering(edit)
		open := func() bool { return over.Get() || d.editing }
		out := eased(func() float32 { return b2f(open()) * 3 }, ui.Snappy)
		edit.OnClick(func() {
			switch {
			case d.editing:
				d.editing = false
			case !a.growJustShut("deck-edit"):
				d.editing = true
			}
		})
		edit.Children(func() {
			face(out, s.Background(now(func() s.Color { return a.pal.faint.Alpha(0.6 + 0.4*b2f(open())) }))).Children(func() {
				ui.Icon(iconSettings).Style(square(12), s.TextColor(pal.text))
			})
		})
		a.deckEditPane(edit)
	})
}

// deckDesc says what a page shows.
func deckDesc(pg deckPage) string {
	return [...]string{"今天的 30 首推荐", "按你选的风格挑选", "无尽推荐，直接在首页收听", "每天更新的雷达歌单", "最近 7 天听得最多的歌"}[pg]
}

// drawer builds fn under what comes before it while open, growing into
// view as it opens and shrinking away as it closes, clipped.
func drawer(open func() bool, fn func()) {
	when(open, func() {
		ui.Column().Style(s.Shrink(0), s.Overflow(s.Clip), s.Enter(s.Opacity(0), s.Collapse(true)), s.Exit(s.Opacity(0), s.Collapse(true)),
			ui.Animate(&ui.Transition{Opacity: true, Size: true, Animation: ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseOut}})).Children(fn)
	})
}

// deckSort is a page of the calendar dragged to a new place in the
// drawer of what it holds: which, and how far it was dragged.
type deckSort struct {
	pg       deckPage
	dragging bool
	dy       float32
}

// The rows of the drawer of what the calendar holds.
const (
	deckRowH   = 50
	deckRowGap = 6
	// deckCaptionH is the room of 可添加 over the pages taken out.
	deckCaptionH = 30
	// deckSwapRide is how long a page taken out or added back rides over
	// the rows, lifted, on its way.
	deckSwapRide = 420 * time.Millisecond
)

// deckSwap is the page last taken out of the calendar or added back, and
// when, in the drawer of what it holds.
type deckSwap struct {
	pg deckPage
	at time.Time
}

// deckManager is what the calendar holds: the pages it keeps, in their
// order, each dragged by its row to a new place, the others making room,
// each with a button that takes it out, the last one staying; and the
// pages taken out, each with a button that adds it back after the rest.
func (a *app) deckManager(ink paneInk) {
	c := ui.Current()
	out := func() []deckPage {
		kept := a.deckKept()
		var out []deckPage
		for _, pg := range a.settings.deckOrder() {
			if !slices.Contains(kept, pg) {
				out = append(out, pg)
			}
		}
		return out
	}
	words := func(pg deckPage) {
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(deckName(pg)).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(ink.text), s.SingleLine(true))
			ui.Text(deckDesc(pg)).Style(s.FontSize(12), s.TextColor(ink.muted), s.SingleLine(true))
		})
	}
	const step = deckRowH + deckRowGap
	d := &a.deckSort
	// Where the dragged row would go.
	drag := func(kept []deckPage) (from, to int) {
		if from = slices.Index(kept, d.pg); !d.dragging || from < 0 {
			return -1, -1
		}
		return from, max(0, min(len(kept)-1, from+int(math.Round(float64(d.dy/step)))))
	}
	glide := ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.15}}
	if a.motion != motionFull {
		// Lite or off, the rows are where they go at once.
		glide = ui.Animation{Duration: time.Millisecond}
	}
	// Where the rows of the pages taken out begin: under the kept, and the
	// caption over them.
	keptH := now(func() float32 { return float32(len(a.deckKept()))*step - deckRowGap })
	outTop := func() float32 { return keptH() + deckRowGap + deckCaptionH }
	// A page is one row wherever it is: taken out, it glides down among
	// those that may be added, the rows under it closing up; added, it
	// glides back up after the last kept. What it offers fades in.
	swapIn := func(el ui.Element) { a.enters(el, came{fade: true}, motionFade) }
	lifted := func() s.Color {
		if a.pal.dark {
			return s.Hex("#323238")
		}
		return s.Hex("#ffffff")
	}
	// The row's own ground, as the theme has it, to mix with.
	ground := func() s.Color {
		light, dark, ok := ink.hover.Pair()
		switch {
		case !ok:
			return ink.hover
		case a.pal.dark:
			return dark
		}
		return light
	}
	// The page on its way from one list to the other rides over the rows it
	// passes, lifted as a dragged one is, until it lands.
	swap := &a.deckSwap
	moving := func(pg deckPage) bool {
		return swap.pg == pg && c.Now().Sub(swap.at) < deckSwapRide && a.motion == motionFull
	}
	swapped := func(pg deckPage) {
		*swap = deckSwap{pg: pg, at: c.Now()}
		c.After(deckSwapRide, a.redraw)
	}
	type place struct {
		y, scale float32
		dragged  bool
	}
	placeOf := func(pg deckPage) place {
		kept := a.deckKept()
		i := slices.Index(kept, pg)
		if i < 0 {
			return place{y: outTop() + float32(slices.Index(out(), pg))*step, scale: 1}
		}
		from, to := drag(kept)
		switch {
		case from < 0:
		case i == from:
			lo, hi := -float32(i)*step-6, float32(len(kept)-1-i)*step+6
			return place{y: float32(i)*step + max(lo, min(hi, d.dy)), scale: 1.02, dragged: true}
		case from < i && i <= to:
			i--
		case to <= i && i < from:
			i++
		}
		return place{y: float32(i) * step, scale: 1}
	}
	row := func(pg deckPage) {
		at := now(func() place { return placeOf(pg) })
		kept := func() bool { return slices.Contains(a.deckKept(), pg) }
		first := ui.Untrack(at)
		y, scale := ui.NewAnimated(first.y, glide), ui.NewAnimated(first.scale, glide)
		follow(at, func(p, _ place) {
			anim := glide
			if p.dragged {
				anim = ui.Animation{Spring: ui.SpringOptions{Duration: 70 * time.Millisecond}}
			}
			y.Animate(p.y, anim)
			scale.Animate(p.scale, anim)
		})
		// Lifted at once, so that what it passes never shows through it,
		// and set down slowly as it lands.
		k := ui.NewAnimated(0, motionFade)
		follow(func() bool { return moving(pg) }, func(on, _ bool) {
			if on {
				k.Jump(1)
			} else {
				k.Animate(0, motionFade)
			}
		})
		r := ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(deckRowH), s.Gap(10), s.Padding(6, 8, 6, 8), s.Radius(14), s.Align(s.Center),
			ui.LivePose(func() s.Transform { return s.Transform{Y: y.Get(), Scale: scale.Get()} }),
			s.ZIndex(now(func() int {
				switch {
				case at().dragged:
					return 3
				case moving(pg):
					return 2
				}
				return 1
			})),
			s.Background(now(func() s.Color {
				if at().dragged {
					return lifted()
				}
				return ground().Mix(lifted(), k.Get())
			})),
			s.Shadow(now(func() []s.BoxShadow {
				dark := 0.3 * k.Get()
				switch {
				case at().dragged:
					dark = 0.35
				case k.Get() <= 0.01:
					return nil
				}
				return []s.BoxShadow{{Y: 10, Blur: 24, Spread: -8, Color: s.RGBA(0, 0, 0, dark)}}
			})),
			s.Cursor(now(func() s.CursorShape {
				switch {
				case at().dragged:
					return s.CursorGrabbing
				case kept():
					return s.CursorGrab
				}
				return s.CursorDefault
			}))).Label(now(func() string {
			if kept() {
				return "拖动排序 " + deckName(pg)
			}
			return ""
		}))
		pressed, pressY := false, float32(0)
		r.OnPointer(func(e ui.PointerEvent) {
			switch e.Kind {
			case ui.PointerPress:
				pressed, pressY = e.Button == 0 && kept(), e.Window.Y
			case ui.PointerMove:
				dy := e.Window.Y - pressY
				if pressed && (d.dragging && d.pg == pg || dy > 3 || dy < -3) {
					*d = deckSort{pg: pg, dragging: true, dy: dy}
				}
			case ui.PointerRelease, ui.PointerCancel:
				pressed = false
				if !d.dragging || d.pg != pg {
					return
				}
				list := a.deckKept()
				if from, to := drag(list); from >= 0 && to != from {
					moved := slices.Delete(slices.Clone(list), from, from+1)
					a.deckReorder(slices.Insert(moved, to, pg))
				}
				d.dragging = false
			}
		})
		type offer struct{ kept, removable bool }
		r.Children(func() {
			by(func() offer { return offer{kept(), len(a.deckKept()) > 1} }, func(o offer) {
				if !o.kept {
					plus := ui.Box().Style(s.Width(14), s.Height(20), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center))
					plus.Children(func() { ui.Icon(iconPlus).Style(square(12), s.TextColor(ink.faint)) })
					swapIn(plus)
					words(pg)
					add := settingButton(ink, "添加", iconPlus, false, false).Label("添加 " + deckName(pg))
					swapIn(add)
					add.OnClick(func() {
						swapped(pg)
						a.deckAdd(pg)
					})
					return
				}
				// The grip: two columns of dots.
				grip := ui.Box().Style(s.Width(14), s.Height(20), s.Shrink(0))
				swapIn(grip)
				grip.Draw(func(p *ui.Painter, b ui.Rect) {
					for x := range 2 {
						for y := range 3 {
							p.Fill(ui.Rect{X: b.X + 3 + float32(x)*6, Y: b.Y + 3 + float32(y)*6, W: 2.5, H: 2.5}, ink.faint, 1.25)
						}
					}
				})
				words(pg)
				if o.removable {
					remove := iconButton(iconTrash, 16, dangerColor, "删除 "+deckName(pg))
					swapIn(remove)
					remove.OnClick(func() {
						swapped(pg)
						a.deckRemove(pg)
					})
				}
			})
		})
	}
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text("已添加 · 拖动调整顺序，从上到下就是台历的页序").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(ink.muted), s.Margin(10, 0, 4, 4))
		// One box for both lists, its height easing as a page goes from
		// one to the other, and the pane's with it.
		height := eased(func() float32 {
			if n := len(out()); n > 0 {
				return outTop() + float32(n)*step - deckRowGap
			}
			return keptH()
		}, glide)
		ui.Box().Style(s.Height(height.Get)).Children(func() {
			// 可添加 comes once the page taken out has landed under it, and
			// goes at once as the last is added back.
			some := func() bool { return len(out()) > 0 }
			shown := ui.NewAnimated(b2f(ui.Untrack(some)), motionFade)
			follow(some, func(some, _ bool) {
				fade := motionLeave
				if some {
					fade = motionFade
					fade.Delay = deckSwapRide / 2
				}
				if a.motion == motionOff {
					fade = ui.Animation{Duration: time.Millisecond}
				}
				shown.Animate(b2f(some), fade)
			})
			y := eased(func() float32 { return keptH() + deckRowGap + 10 }, glide)
			ui.Text("可添加").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(ink.muted), s.Position(s.Absolute), s.Top(0), s.Left(4),
				ui.LiveOpacity(shown), ui.LivePose(func() s.Transform { return s.Transform{Y: y.Get()} })).PassThrough(true)
			for _, pg := range deckAll {
				row(pg)
			}
		})
	})
}

// deckReorder keeps kept as the order of the pages the calendar keeps, those
// taken out where they were.
func (a *app) deckReorder(kept []deckPage) {
	order := a.settings.deckOrder()
	k := 0
	for i, pg := range order {
		if a.settings.deckOn(pg) {
			order[i] = kept[k]
			k++
		}
	}
	a.deckSetOrder(order)
}

// deckSummary names the pages the calendar keeps, in their order.
func (a *app) deckSummary() string {
	kept := a.deckKept()
	names := make([]string, len(kept))
	for i, pg := range kept {
		names[i] = deckShort(pg)
	}
	return fmt.Sprintf("%d 页：%s", len(kept), strings.Join(names, " · "))
}

// deckSettings is the calendar's group in the settings: a row naming what
// it holds, whose button opens a drawer under it to change that.
func (a *app) deckSettings(k *settingsKit) {
	k.group("首页", func() {
		open := func() bool { return a.deckDrawer }
		settingsBy(k, a.deckSummary, func(k *settingsKit) {
			k.opens("deck-manage", managing(open, "台历内容"), "台历内容", a.deckSummary(), open, func() { a.deckDrawer = !a.deckDrawer })
		})
		if !k.probe {
			drawer(open, func() {
				ui.Column().Style(s.Padding(0, 20, 16, 20)).Children(func() { a.deckManager(k.ink) })
			})
		}
		// The sections under the calendar, in the same group: a group of
		// one row is not one (#228).
		a.homeSettings(k)
	})
}

// deckEditPane is what the calendar holds, in a pane that grows out of the
// bookmark under its bookmarks, up and to the left, over the calendar's
// right side: the bookmarks stay in view beside it, in the order its rows
// are dragged to. It floats, as the queue does, rather than open a drawer
// under the calendar that left the page empty to its left.
func (a *app) deckEditPane(from ui.Element) {
	d := &a.deck
	l := here()
	a.growing("deck-edit", func() bool { return d.editing }, growOpen, func(g *grown) {
		if at := from.Bounds(); at.W > 0 {
			g.from, g.radius, g.use = at, 8, true
		}
		ink := a.inkOn(false)
		ui.Overlay(func() {
			const w = 400
			full := func() ui.Rect {
				l.rev.Get()
				r := from.LayoutBounds()
				if r.W <= 0 {
					r = g.from
				}
				h := g.h
				if h <= 0 {
					h = 400
				}
				top, _ := a.insets()
				// Its right edge a little inside the calendar's, left of the
				// bookmarks that stand out past it; its foot on the
				// bookmark's, or lower where the window is short.
				right := r.X + dailyRadius - 12
				return ui.Rect{X: right - w, Y: max(top+8, r.Y+r.H-h), W: w}
			}
			shape := a.growPane(g, growSpec{full: full, guess: 400, radius: 20}, func(panel ui.Element) {
				panel.Style(s.Padding(10, 8, 12, 8), s.TextColor(ink.text)).Label("编辑台历")
				ui.Row().Style(s.PaddingX(10), s.Height(30), s.Align(s.Center)).Children(func() {
					ui.Text("编辑台历").Style(s.FontSize(15), s.FontWeight(700), s.Grow(1))
					iconButton(iconX, 12, ink.muted, "关闭").Style(square(26)).OnClick(func() { d.editing = false })
				})
				ui.Box().Style(s.PaddingX(8)).Children(func() { a.deckManager(ink) })
			})
			shut := func() {
				if g.open() {
					d.editing = false
					a.growShut("deck-edit")
				}
			}
			shape.OnPressOutside(shut).OverlayShortcut(0, ui.KeyEscape, shut)
		})
	})
}

// fmModeRow is the FM's label with its modes beside it, 推荐, 熟悉 and
// 探索, the one chosen lit, as the FM's page has them: choosing one while
// the FM plays tunes it anew; else the next start plays it. While a style
// roams in its place, none is lit.
func (a *app) fmModeRow() {
	chosen := now(func() string {
		if a.radioStarting != "" {
			return a.radioStarting
		}
		return a.pl.Radio()
	})
	follow(func() string { return chosen() }, func(chosen, _ string) {
		for i, m := range fmModes {
			if chosen == fmRadio(m.mode) && a.fmMode != i {
				a.fmMode = i
				a.redraw()
			}
		}
	})
	roaming := func() bool { return isRoam(chosen()) }
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		deckLabel(iconRadio, "私人 FM")
		ui.Row().Style(s.Height(24), s.Padding(2), s.Gap(2), s.Radius(999), s.Background(white.Alpha(0.14)), s.Align(s.Center)).Children(func() {
			for i, m := range fmModes {
				on := now(func() bool { return i == a.fmMode && !roaming() })
				b := ui.ButtonBase().Style(s.Height(20), s.PaddingX(10), s.Radius(999), s.Align(s.Center), s.Justify(s.Center)).FocusRing(false).
					Role(ui.RoleRadio).Label("私人 FM " + m.label).Checked(on)
				over := hovering(b)
				fill := inkTo(func() s.Color {
					switch {
					case on():
						return white
					case over.Get():
						return white.Alpha(0.14)
					}
					return white.Alpha(0)
				}, motionHover)
				b.Style(s.Background(fill.Get))
				b.OnClick(func() {
					if !on() {
						a.chooseFMMode(i)
					}
				})
				b.Children(func() {
					ui.Text(m.label).Style(s.FontSize(11.5), s.FontWeight(650), s.TextColor(func() s.Color {
						if on() {
							return s.Hex("#1d1d1f")
						}
						return white.Alpha(0.85)
					}), s.SingleLine(true))
				})
			}
		})
		when(roaming, func() {
			ui.Text(now(func() string { return radioLabel(chosen()) })).Style(s.FontSize(11.5), s.TextColor(white.Alpha(0.6)), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
		})
		when(a.aidjOverlayActive, a.djVoiceBadge)
	})
}
