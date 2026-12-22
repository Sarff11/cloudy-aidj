package app

import (
	"bytes"
	"fmt"
	"image"
	"log"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The support page: a head that says it in a word beside a cup of coffee
// and shows what came of it, the code kept covered until asked for, the
// wall, and what helps besides money, as tiles.

var (
	supportIconEye = strokeIcon(`<path d="M2.1 12.3a1 1 0 0 1 0-.6C3.6 7.6 7.5 5 12 5s8.4 2.6 9.9 6.7a1 1 0 0 1 0 .6C20.4 16.4 16.5 19 12 19s-8.4-2.6-9.9-6.7"/><circle cx="12" cy="12" r="3"/>`)
)

// supportReveal is how the code comes out from under its cover.
var supportReveal = ui.Animation{Duration: 420 * time.Millisecond, Ease: ui.CubicBezier(0.22, 1, 0.36, 1)}

// supportPage is the page: why, what came of it, the codes, the wall, and
// what helps besides money.
func (a *app) supportPage(k *settingsKit) {
	ink := k.ink
	st := &a.support

	k.back("support-back", "关于", func() { st.page = false })

	by(func() listID { return sliceID(a.supportWall().Supporters) }, func(listID) {
		a.supportHead(ink, a.supportWall())
	})
	a.supportPay(k, ink)

	by(func() listID { return sliceID(a.supportWall().Supporters) }, func(listID) {
		a.supportWallCard(k, a.supportWall())
	})

	// What helps besides money.
	k.title("不付钱也能帮忙")
	grid(just(3)).Style(style.GapX(12)).Children(func() {
		a.supportTile(ink, "support-star", "给仓库点个 Star", supportIconStar, style.Hex("#b97a1c"), func() { openLink(appSource) })
		a.supportTile(ink, "support-bilibili", "在 B 站一键三连", supportIconTV, style.Hex("#d1527f"), func() { openLink(supportBilibili()) })
		a.supportTile(ink, "support-feedback", "告诉我哪里不好用", iconComment, style.Hex("#5a6fc4"), func() {
			st.page = false
			a.settingsView.scroll[settingsAbout].ScrollTo(0, math.MaxFloat32)
		})
	})

	// The fine print, once, at the foot.
	ui.Text("Cloudy 与网易云音乐无关。赞助不换取任何功能，以后也不会。").Style(style.FontSize(12.5), style.TextColor(ink.muted), style.TextAlign(style.Center), style.Margin(22, 0, 0, 0))
}

// supportWallCard is the thanks wall as the page shows it: the hall open
// now, or the one picked, and the way to the whole of it.
func (a *app) supportWallCard(k *settingsKit, wall *supportData) {
	st := &a.support
	c := ui.Current()
	seated := wall.seated()
	_, next := supportSeats(seated)
	open := supportHall(next)
	// An arrival, started here where a hall has opened since, plays frame by
	// frame.
	a.supportArriving(c, open)
	tick := ticking(just(16*time.Millisecond), func() bool { return st.arrival.hall != 0 })
	held := now(func() bool { tick(); held, _, _ := a.supportArriving(c, open); return held })
	enter := now(func() float32 { tick(); _, enter, _ := a.supportArriving(c, open); return enter })
	ui.Row().Style(style.Margin(26, 0, 10, 0), style.Align(style.Center)).Children(func() {
		ui.Text("感谢墙").Style(style.FontSize(19), style.FontWeight(700), style.Margin(0, 0, 0, 16), style.Grow(1))
		if len(seated) == 0 {
			ui.Text(supportNoOne(1, 1)).Style(style.FontSize(13), style.TextColor(k.ink.muted))
			return
		}
		k.button("support-all", fmt.Sprintf("进场看全部 %d 位", len(seated)), nil, false, false).OnClick(func() {
			st.hall, st.all = st.pageHall, true
			// It opens from the middle of the window outward, on all sides
			// alike, not out of the button in the corner.
			size := c.Size().Peek()
			a.growFromRect("support-wall", ui.Rect{X: size.Width/2 - 60, Y: size.Height/2 - 50, W: 120, H: 100}, 26)
		})
	})
	box := ui.Column()
	size := box.Size()
	type shown struct {
		hall  int
		held  bool
		width float32
	}
	box.Children(func() {
		by(func() shown {
			is := shown{hall: st.pageHall, held: held(), width: size.Get().Width}
			if is.hall < 1 || is.hall > open || is.held || enter() < 1 {
				is.hall = open
			}
			if is.width <= 0 {
				is.width = hallW
			}
			return is
		}, func(is shown) {
			v := hallView{hall: is.hall, open: open, next: next, seated: seated, radii: [2]float32{mainRadius, mainRadius}, enter: enter, pick: func(h int) { st.pageHall = h }}
			if is.held {
				// The hall just full, as it stands, the light passing over it.
				v.hall, v.swept, v.enter = open-1, st.arrival.at, just(float32(1))
			}
			a.supportHallView(v, is.width, is.width/hallW)
		})
	})
}

// supportNya is nya's own picture, the one on GitHub and in the middle of
// the codes (support/nya.jpg), nil where the app has none.
var supportNya = sync.OnceValue(func() *ui.Bitmap {
	b, err := supportFiles.ReadFile("support/nya.jpg")
	if err != nil {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		log.Printf("support: nya.jpg: %v", err)
		return nil
	}
	return ui.NewBitmap(img)
})

// nyaPortrait is nya's picture beside what nya says, as it signs it: a
// rounded square, as the picture's own, lifted off the card. The heart
// stands in where the app has no picture.
func nyaPortrait(size float32) {
	bmp := supportNya()
	if bmp == nil {
		heartTile(size, size*0.3, size*0.45)
		return
	}
	radius := size * 0.26
	ui.Box().Style(style.Width(size), style.Height(size), style.Radius(radius), style.Shrink(0),
		style.Shadow(style.BoxShadow{X: 0, Y: 10, Blur: 26, Spread: -4, Color: style.RGBA(0, 0, 0, 0.32)}),
		style.BorderWidth(0.5), style.BorderColor(white.Alpha(0.14))).
		Label("nya").Children(func() { artImage(func() *ui.Bitmap { return bmp }, radius, nil) })
}

// supportHead is the page's head: what it asks in a word, nya's own, beside
// the cup, and under them what came of it and how many have helped.
func (a *app) supportHead(ink paneInk, wall *supportData) {
	fill := now(func() style.Color { fill, _ := a.cardColors(); return fill })
	soft := now(func() style.Color { return style.Hex(pick2(a.pal.dark, "#f4dfdf", "#5a3a3c")) })
	ui.Column().Style(style.Margin(4, 0, 0, 0), style.Radius(mainRadius), style.Background(fill)).Children(func() {
		top := ui.Column().Style(style.Height(cupArtH), style.Padding(32, 0, 0, 30), style.Align(style.Start))
		redrawn(top, func() { _ = a.pal.dark })
		top.Draw(func(p *ui.Painter, r ui.Rect) { paintCup(p, r, a.pal.dark) })
		size := top.Size()
		// Clear of the cup, which stands at the right edge whatever the
		// width.
		room := func() float32 {
			room := size.Get().Width - 308
			if room <= 0 {
				room = 352
			}
			return max(room, 232)
		}
		top.Children(func() {
			ui.Text("让 Cloudy 一直唱下去").Style(style.FontSize(func() float32 {
				if room() < 330 {
					return 26
				}
				return 32
			}), style.FontWeight(700), style.LetterSpacing(-0.5), style.LineHeight(1.3), style.SingleLine(true))
			ui.Text("Cloudy 是我业余时间一点点做出来的，一直免费、开源、没有广告。你的支持会变成更多的更新、更快的修复，也让我知道有人在听。").
				Style(style.FontSize(14), style.LineHeight(1.75), style.TextColor(soft), style.MaxWidth(room), style.Margin(10, 0, 0, 0))
			ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Margin(20, 0, 0, 0)).Children(func() {
				nyaPortrait(52)
				ui.Column().Children(func() {
					ui.Text("nya").Style(style.FontSize(15), style.FontWeight(600))
					ui.Text("Cloudy 的作者").Style(style.FontSize(12.5), style.TextColor(soft))
				})
			})
		})
		// What came of it: the updates, and from GitHub, the issues solved
		// and the pull requests merged, each a way there; and who helped.
		type stat struct {
			n           int
			label, link string
		}
		ui.Row().Children(func() {
			type counts struct{ updates, issues, prs int }
			by(func() counts {
				issues, prs := a.supportWorkCounts(wall)
				return counts{a.supportUpdates(wall), issues, prs}
			}, func(is counts) {
				for _, s := range []stat{
					{is.updates, "次更新", ""},
					{is.issues, "个 Issue 已解决", supportIssuesPage},
					{is.prs, "个 PR 已合并", supportPRsPage},
					{len(wall.Supporters), "位朋友支持过", ""},
				} {
					if s.n > 0 {
						a.supportStat(ink, s.n, s.label, s.link)
					}
				}
			})
		})
	})
}

// supportStat is a number of the head, over what it counts; with a link,
// the way to what it counts on GitHub.
func (a *app) supportStat(ink paneInk, n int, label, link string) {
	var cell ui.Element
	color := func() style.Color { return ink.muted }
	if link == "" {
		cell = ui.Row()
	} else {
		cell = ui.ButtonBase().FocusRing(false).Style(style.Justify(style.Start), style.Cursor(style.CursorPointer)).
			Label(fmt.Sprintf("%d %s，在 GitHub 上看", n, label)).Tooltip("在 GitHub 上看")
		hot := hovering(cell)
		color = func() style.Color {
			if hot.Get() {
				return ink.text
			}
			return ink.muted
		}
		cell.OnClick(func() { openLink(link) })
	}
	cell.Style(style.Grow(1), style.Basis(0), style.MinWidth(0), style.Padding(14, 0, 14, 20)).Children(func() {
		ui.Column().Style(style.Gap(1)).Children(func() {
			supportNum(fmt.Sprint(n), 32).Style(style.LineHeight(1.06))
			ui.Row().Style(style.Gap(4), style.Align(style.Center)).Children(func() {
				ui.Text(label).Style(style.FontSize(12.5), style.TextColor(color), style.SingleLine(true), turnColors)
				if link != "" {
					ui.Icon(iconExternal).Style(style.Width(11), style.Height(11), style.TextColor(color), turnColors)
				}
			})
		})
	})
}

// supportPay is the card of the codes: the code, covered until a click
// asks for it, the way to pay by it in three steps, and 爱发电.
func (a *app) supportPay(k *settingsKit, ink paneInk) {
	st := &a.support
	fill := now(func() style.Color { fill, _ := a.cardColors(); return fill })
	app := now(func() string { return supportMethods[st.method].app })
	ui.Row().Style(style.Margin(16, 0, 0, 0), style.Padding(22), style.Gap(26), style.Align(style.Center),
		style.Radius(mainRadius), style.Background(fill)).Children(func() {
		a.supportCode(160)
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
			ui.Row().Style(style.Gap(12), style.Align(style.Center), style.Margin(0, 0, 14, 0)).Children(func() {
				ui.Text("请 nya 喝杯咖啡").Style(style.FontSize(19), style.FontWeight(700), style.SingleLine(true), style.Grow(1), style.Shrink(1), style.MinWidth(0))
				a.segmented(func() int { return st.method }, func(i int) { st.method = i }, supportMethods[0].label, supportMethods[1].label)
			})
			for i, step := range []func() string{
				func() string { return "打开" + app() + "，扫左边的码" },
				just("金额随意，一块钱也是心意"),
				just("想上感谢墙，备注名字和网易云 UID，或者在 B 站私信 nya"),
			} {
				ui.Row().Style(style.Gap(12), style.Align(style.Start), style.Margin(0, 0, 10, 0)).Children(func() {
					supportNum(fmt.Sprint(i+1), 19).Style(style.LineHeight(1.16), style.TextColor(pal.accent), style.Width(14), style.Shrink(0))
					ui.Text(step).Style(style.FontSize(14), style.LineHeight(1.57), style.Shrink(1), style.MinWidth(0))
				})
			}
			ui.Row().Style(style.Gap(8), style.Margin(4, 0, 0, -8)).Children(func() {
				k.button("support-large", "放大收款码", nil, false, false).OnClick(func() {
					// Asked for large, it is asked for: no cover there either.
					st.shown, st.large = true, true
				})
				k.button("support-afdian", "去爱发电，可以按月", iconExternal, false, false).
					Tooltip("在爱发电支持：可以按月赞助，留一句话就能上感谢墙").OnClick(func() { openLink(supportAfdian) })
			})
		})
	})
}

// supportCode is the code on its tint, covered at first: blurred past
// reading under a veil that says to click, and a click takes the cover
// off, as it fades away; shown, a click shows it large. The page covers
// it again each time it opens (st.shown).
func (a *app) supportCode(size float32) {
	st := &a.support
	codes := supportCodes()
	label := now(func() string {
		if st.shown {
			return "放大" + supportMethods[st.method].label + "收款码"
		}
		return "点一下显示" + supportMethods[st.method].label + "收款码"
	})
	code := ui.ButtonBase().Style(style.Padding(9), style.Radius(20), style.Cursor(style.CursorPointer)).FocusRing(false).Label(label)
	shown := now(func() bool { return st.shown })
	moving := ui.AnimateTo(func() float32 { return b2f(shown()) }, supportReveal)
	k := func() float32 {
		if a.motion == motionOff {
			return b2f(shown())
		}
		return clamp01(moving.Get())
	}
	tint := inkTo(func() style.Color { return supportMethods[st.method].tint }, ui.Animation{Duration: 300 * time.Millisecond})
	code.Style(style.Background(tint.Get), style.Shadow(func() style.BoxShadow {
		return style.BoxShadow{Y: 10, Blur: 28, Color: tint.Get().Alpha(0.18 + 0.12*k())}
	}), style.Hover(style.Scale(1.02)), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Snappy}))
	code.Children(func() {
		face := ui.Box().Style(style.Width(size), style.Height(size), style.Radius(14), style.Overflow(style.Clip))
		face.Children(func() {
			inner := ui.Box().Style(fills)
			// Past reading while covered: a phone finds no code in it.
			inner.Blur(func() float64 { return 14 * (1 - float64(k())) })
			inner.Children(func() {
				by(func() int { return st.method }, func(method int) {
					supportCodeFace(codes[method], supportMethods[method].label, size)
				})
			})
			// The veil and what it says, fading with the blur.
			ui.Show(func() bool { return k() < 1 }, func() {
				ui.Column().Style(fills, centered, style.Gap(9), style.Background(style.RGBA(18, 18, 22, 0.55)),
					ui.LiveOpacity(func() float32 { return 1 - k() })).PassThrough(true).Children(func() {
					ui.Box().Style(style.Width(40), style.Height(40), style.Radius(999), centered, style.Background(white.Alpha(0.92)),
						style.Shadow(style.BoxShadow{Y: 4, Blur: 14, Color: style.RGBA(0, 0, 0, 0.22)})).Children(func() {
						ui.Icon(supportIconEye).Style(style.Width(19), style.Height(19), style.TextColor(now(func() style.Color { return supportMethods[st.method].tint })))
					})
					ui.Text("点一下显示").Style(style.FontSize(13), style.FontWeight(650), style.TextColor(white))
				})
			})
		})
	})
	code.OnClick(func() {
		if !st.shown {
			st.shown = true
		} else {
			a.pressedFrom(code, 20)
			st.large = true
		}
	})
}

// supportTile is a tile of what helps besides money: its mark on a round
// square of its color, and under it what to do, whole at any width; the
// whole tile is the button.
func (a *app) supportTile(ink paneInk, key, title string, icon *ui.SVG, tint style.Color, act func()) {
	fill := now(func() style.Color { fill, _ := a.cardColors(); return fill })
	b := ui.ButtonBase().Style(style.Padding(16), style.Radius(14), style.MinWidth(0), style.Cursor(style.CursorPointer), style.Background(fill)).
		FocusRing(false).Label(title)
	lit := easedOn(hovering(b).Get, motionHover)
	b.Children(func() {
		ui.Box().Style(fills, style.Radius(14), style.Background(ink.hover), ui.LiveOpacity(lit)).PassThrough(true)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(12)).Children(func() {
			ui.Box().Style(style.Width(40), style.Height(40), style.Radius(14), centered, style.Shrink(0), style.Background(tint)).Children(func() {
				ui.Icon(icon).Style(style.Width(20), style.Height(20), style.TextColor(white))
			})
			ui.Text(title).Style(style.FontSize(14), style.FontWeight(600), style.LineHeight(1.4), style.MinWidth(0))
		})
	})
	b.OnClick(act)
}

// A hall that opened since the page last showed arrives once: the hall
// just full stays a moment with a light passing over it, then folds up into
// its strip, the new one showing under it.
type supportArrival struct {
	hall int       // the hall arriving; 0, none
	at   time.Time // when the light starts
}

const (
	supportArriveWait  = 350 * time.Millisecond // the page settles first
	supportArriveHold  = 1100 * time.Millisecond
	supportArriveEnter = 450 * time.Millisecond
)

// supportArriving says, for the hall open now, whether the hall before it
// is still held, how far the new one has come in (1, in), and 0 while an
// arrival is under way (-1, none).
func (a *app) supportArriving(c *ui.Context, open int) (held bool, enter float32, since float32) {
	st, s := &a.support, &a.settings
	if s.WallHall != open {
		if s.WallHall > 0 && open > s.WallHall && a.motion != motionOff {
			st.arrival = supportArrival{hall: open, at: c.Now().Add(supportArriveWait)}
		}
		s.WallHall = open
		s.save()
	}
	if st.arrival.hall != open {
		return false, 1, -1
	}
	el := c.Now().Sub(st.arrival.at)
	hold, in := supportArriveHold, supportArriveEnter
	if a.motion != motionFull {
		// Less motion: no light, no fold; the new hall fades in.
		hold, in = -supportArriveWait, 200*time.Millisecond
	}
	if el < hold {
		return true, 0, 0
	}
	x := clamp01(float32((el - hold).Seconds() / in.Seconds()))
	if x >= 1 {
		st.arrival = supportArrival{}
		return false, 1, -1
	}
	return false, 1 - (1-x)*(1-x)*(1-x), 0
}
