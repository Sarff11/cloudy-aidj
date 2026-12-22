package app

import (
	"bytes"
	"fmt"
	"image"
	"log"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/legacy/ui"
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
	c, ink := k.c, k.ink
	st := &a.support
	wall := a.supportWall()

	k.back("support-back", "关于", func() { st.page = false })

	a.supportHead(c, ink, wall)
	a.supportPay(k, ink)

	a.supportWallCard(k, wall)

	// What helps besides money.
	k.title("不付钱也能帮忙")
	ui.Grid(c).Columns(3).GapX(12).Children(func() {
		a.supportTile(c, ink, "support-star", "给仓库点个 Star", supportIconStar, ui.Hex("#b97a1c"), func() { openLink(appSource) })
		a.supportTile(c, ink, "support-bilibili", "在 B 站一键三连", supportIconTV, ui.Hex("#d1527f"), func() { openLink(supportBilibili()) })
		a.supportTile(c, ink, "support-feedback", "告诉我哪里不好用", iconComment, ui.Hex("#5a6fc4"), func() {
			st.page = false
			a.settingsView.scroll[settingsAbout].Y = math.MaxFloat32
		})
	})

	// The fine print, once, at the foot.
	ui.Text(c, "Cloudy 与网易云音乐无关。赞助不换取任何功能，以后也不会。").FontSize(12.5).TextColor(ink.muted).TextAlign(ui.Center).Margin(22, 0, 0, 0)
}

// supportWallCard is the thanks wall as the page shows it: the hall open
// now, or the one picked, and the way to the whole of it.
func (a *app) supportWallCard(k *settingsKit, wall *supportData) {
	c, st := k.c, &a.support
	seated := wall.seated()
	_, next := supportSeats(seated)
	open := supportHall(next)
	held, enter, since := a.supportArriving(c, open)
	ui.Row(c).Margin(26, 0, 10, 0).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "感谢墙").FontSize(19).FontWeight(700).Margin(0, 0, 0, 16).Grow(1)
		if len(seated) == 0 {
			ui.Text(c, supportNoOne(1, 1)).FontSize(13).TextColor(k.ink.muted)
			return
		}
		all := k.button("support-all", fmt.Sprintf("进场看全部 %d 位", len(seated)), nil, false, false)
		if all.Clicked() {
			st.hall, st.all = st.pageHall, true
			// It opens from the middle of the window outward, on all sides
			// alike, not out of the button in the corner.
			w, h := c.Size()
			a.growFromRect("support-wall", ui.Rect{X: w/2 - 60, Y: h/2 - 50, W: 120, H: 100}, 26)
		}
	})
	v := hallView{hall: st.pageHall, open: open, next: next, seated: seated, radii: [2]float32{mainRadius, mainRadius}, enter: enter, pick: func(h int) { st.pageHall = h }}
	if v.hall < 1 || v.hall > open || held || enter < 1 {
		v.hall = open
	}
	if held {
		// The hall just full, as it stands, the light passing over it.
		v.hall, v.swept, v.enter = open-1, st.arrival.at, 1
	}
	box := ui.Column(c.Key("support-hall"))
	if since >= 0 {
		box.Draw(func(p *ui.Painter, r ui.Rect) { p.AnimationFrameRate(60) })
	}
	width := box.LayoutBounds().W
	if width <= 0 {
		width = hallW
	}
	box.Children(func() { a.supportHallView(c, v, width, width/hallW) })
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
func nyaPortrait(c *ui.Context, size float32) {
	bmp := supportNya()
	if bmp == nil {
		heartTile(c, size, size*0.3, size*0.45)
		return
	}
	radius := size * 0.26
	ui.Box(c).Size(size, size).Radius(radius).Shrink(0).
		Shadow(0, 10, 26, -4, ui.RGBA(0, 0, 0, 0.32)).
		Border(0.5, white.Alpha(0.14)).
		Children(func() { artImage(c, bmp, radius, 1) }).
		Label("nya")
}

// supportHead is the page's head: what it asks in a word, nya's own, beside
// the cup, and under them what came of it and how many have helped.
func (a *app) supportHead(c *ui.Context, ink paneInk, wall *supportData) {
	dark := a.pal.dark
	fill, _ := a.cardColors()
	soft := ui.Hex(pick2(dark, "#f4dfdf", "#5a3a3c"))
	ui.Column(c.Key("support-head")).Margin(4, 0, 0, 0).Radius(mainRadius).Background(fill).Children(func() {
		top := ui.Column(c).Height(cupArtH).Padding(32, 0, 0, 30).AlignItems(ui.Start)
		top.Draw(func(p *ui.Painter, r ui.Rect) { paintCup(p, r, dark) })
		top.Children(func() {
			// Clear of the cup, which stands at the right edge whatever the
			// width.
			room := top.LayoutBounds().W - 308
			if room <= 0 {
				room = 352
			}
			room = max(room, 232)
			title := float32(32)
			if room < 330 {
				title = 26
			}
			ui.Text(c, "让 Cloudy 一直唱下去").FontSize(title).FontWeight(700).LetterSpacing(-0.5).LineHeight(1.3).SingleLine()
			ui.Text(c, "Cloudy 是我业余时间一点点做出来的，一直免费、开源、没有广告。你的支持会变成更多的更新、更快的修复，也让我知道有人在听。").
				FontSize(14).LineHeight(1.75).TextColor(soft).MaxWidth(room).Margin(10, 0, 0, 0)
			ui.Row(c).Gap(12).AlignItems(ui.Center).Margin(20, 0, 0, 0).Children(func() {
				nyaPortrait(c, 52)
				ui.Column(c).Children(func() {
					ui.Text(c, "nya").FontSize(15).FontWeight(600)
					ui.Text(c, "Cloudy 的作者").FontSize(12.5).TextColor(soft)
				})
			})
		})
		// What came of it: the updates, and from GitHub, the issues solved
		// and the pull requests merged, each a way there; and who helped.
		type stat struct {
			n           int
			label, link string
		}
		issues, prs := a.supportWorkCounts(wall)
		ui.Row(c).Children(func() {
			for _, s := range []stat{
				{a.supportUpdates(wall), "次更新", ""},
				{issues, "个 Issue 已解决", supportIssuesPage},
				{prs, "个 PR 已合并", supportPRsPage},
				{len(wall.Supporters), "位朋友支持过", ""},
			} {
				if s.n > 0 {
					a.supportStat(c.Key(s.label), ink, s.n, s.label, s.link)
				}
			}
		})
	})
}

// supportStat is a number of the head, over what it counts; with a link,
// the way to what it counts on GitHub.
func (a *app) supportStat(c *ui.Context, ink paneInk, n int, label, link string) {
	cell := func(e ui.Element, color ui.Color) {
		e.Grow(1).Basis(0).MinWidth(0).Padding(14, 0, 14, 20).Children(func() {
			ui.Column(c).Gap(1).Children(func() {
				supportNum(c, fmt.Sprint(n), 32).LineHeight(1.06)
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Text(c, label).FontSize(12.5).TextColor(color).SingleLine()
					if link != "" {
						ui.Icon(c, iconExternal).Size(11, 11).TextColor(color)
					}
				})
			})
		})
	}
	if link == "" {
		cell(ui.Row(c), ink.muted)
		return
	}
	b := ui.ButtonBase(c).Justify(ui.Start).FocusRing(false).Cursor(ui.CursorPointer).
		Label(fmt.Sprintf("%d %s，在 GitHub 上看", n, label)).Tooltip("在 GitHub 上看")
	color := ink.muted
	if b.Hovered() {
		color = ink.text
	}
	cell(b, b.AnimateColor("label", color, motionHover))
	if b.Clicked() {
		openLink(link)
	}
}

// supportPay is the card of the codes: the code, covered until a click
// asks for it, the way to pay by it in three steps, and 爱发电.
func (a *app) supportPay(k *settingsKit, ink paneInk) {
	c := k.c
	st := &a.support
	m := supportMethods[st.method]
	fill, _ := a.cardColors()
	ui.Row(c.Key("support-pay")).Margin(16, 0, 0, 0).Padding(22).Gap(26).AlignItems(ui.Center).
		Radius(mainRadius).Background(fill).Children(func() {
		a.supportCode(c, m, 160)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Margin(0, 0, 14, 0).Children(func() {
				ui.Text(c, "请 nya 喝杯咖啡").FontSize(19).FontWeight(700).SingleLine().Grow(1).Shrink(1).MinWidth(0)
				a.segmentedControl(c.Key("support-method"), &st.method, []string{supportMethods[0].label, supportMethods[1].label}, true, nil)
			})
			for i, step := range []string{
				"打开" + m.app + "，扫左边的码",
				"金额随意，一块钱也是心意",
				"想上感谢墙，备注名字和网易云 UID，或者在 B 站私信 nya",
			} {
				ui.Row(c).Gap(12).AlignItems(ui.Start).Margin(0, 0, 10, 0).Children(func() {
					supportNum(c, fmt.Sprint(i+1), 19).LineHeight(1.16).TextColor(a.pal.accent).Width(14).Shrink(0)
					ui.Text(c, step).FontSize(14).LineHeight(1.57).Shrink(1).MinWidth(0)
				})
			}
			ui.Row(c).Gap(8).Margin(4, 0, 0, -8).Children(func() {
				if k.button("support-large", "放大收款码", nil, false, false).Clicked() {
					// Asked for large, it is asked for: no cover there either.
					st.shown, st.large = true, true
				}
				if k.button("support-afdian", "去爱发电，可以按月", iconExternal, false, false).
					Tooltip("在爱发电支持：可以按月赞助，留一句话就能上感谢墙").Clicked() {
					openLink(supportAfdian)
				}
			})
		})
	})
}

// supportCode is the code on its tint, covered at first: blurred past
// reading under a veil that says to click, and a click takes the cover
// off, as it fades away; shown, a click shows it large. The page covers
// it again each time it opens (st.shown).
func (a *app) supportCode(c *ui.Context, m struct {
	label, app string
	tint       ui.Color
}, size float32) {
	st := &a.support
	codes := supportCodes()
	label := "点一下显示" + m.label + "收款码"
	if st.shown {
		label = "放大" + m.label + "收款码"
	}
	code := ui.ButtonBase(c.Key("support-code")).Padding(9).Radius(20).FocusRing(false).Label(label).Cursor(ui.CursorPointer)
	k := float32(0)
	if st.shown {
		k = 1
	}
	if a.motion != motionOff {
		k = clamp01(code.AnimateTo("shown", k, supportReveal))
	}
	tint := code.AnimateColor("tint", m.tint, ui.Animation{Duration: 300 * time.Millisecond})
	lift := float32(1)
	if code.Hovered() {
		lift = 1.02
	}
	code.Background(tint).Shadow(0, 10, 28, 0, tint.Alpha(0.18+0.12*k)).
		AnimatePose(ui.Pose{Scale: lift}, ui.Snappy).
		Children(func() {
			face := ui.Box(c).Size(size, size).Radius(14).Clip()
			face.Children(func() {
				inner := ui.Box(c).Fill()
				if k < 1 {
					// Past reading while covered: a phone finds no code in it.
					inner.Blur(14 * (1 - k))
				}
				inner.Children(func() { supportCodeFace(c, codes[st.method], m.label, size) })
				if k >= 1 {
					return
				}
				// The veil and what it says, fading with the blur.
				ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(9).
					Background(ui.RGBA(18, 18, 22, 0.55)).Opacity(1 - k).PassThrough().Children(func() {
					ui.Box(c).Size(40, 40).Radius(999).Center().Background(white.Alpha(0.92)).
						Shadow(0, 4, 14, 0, ui.RGBA(0, 0, 0, 0.22)).Children(func() {
						ui.Icon(c, supportIconEye).Size(19, 19).TextColor(m.tint)
					})
					ui.Text(c, "点一下显示").FontSize(13).FontWeight(650).TextColor(white)
				})
			})
		})
	if code.Clicked() {
		if !st.shown {
			st.shown = true
		} else {
			a.pressedFrom(code, 20)
			st.large = true
		}
	}
}

// supportTile is a tile of what helps besides money: its mark on a round
// square of its color, and under it what to do, whole at any width; the
// whole tile is the button.
func (a *app) supportTile(c *ui.Context, ink paneInk, key, title string, icon *ui.SVG, tint ui.Color, act func()) {
	fill, _ := a.cardColors()
	b := ui.ButtonBase(c.Key(key)).Padding(16).Radius(14).MinWidth(0).
		FocusRing(false).Label(title).Cursor(ui.CursorPointer)
	bg := fill
	if b.Hovered() {
		bg = ink.hover.Over(fill)
	}
	b.Background(b.AnimateColor("bg", bg, motionHover)).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(12).Children(func() {
			ui.Box(c).Size(40, 40).Radius(14).Center().Shrink(0).Background(tint).Children(func() {
				ui.Icon(c, icon).Size(20, 20).TextColor(white)
			})
			ui.Text(c, title).FontSize(14).FontWeight(600).LineHeight(1.4).MinWidth(0)
		})
	})
	if b.Clicked() {
		act()
	}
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
