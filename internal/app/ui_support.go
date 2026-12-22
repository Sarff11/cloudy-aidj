package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// supportEpoch is when what repeats on the page, and in the settings' pictures,
// began.
var supportEpoch = time.Now()

// The support page (支持 Cloudy): a strip under 关于 opens it, in place of
// 关于's page, as does a line at the foot of 更新内容. It asks nothing of
// anyone elsewhere: no popup, no dot, nothing given in return.

var (
	supportIconStar = strokeIcon(`<path d="M12 3.2l2.7 5.6 6.1.8-4.5 4.2 1.1 6-5.4-2.9-5.4 2.9 1.1-6-4.5-4.2 6.1-.8z"/>`)
	supportIconTV   = strokeIcon(`<rect x="2.8" y="5.5" width="18.4" height="14" rx="3"/><path d="M7.5 2.8 10 5.5M16.5 2.8 14 5.5M9.5 11v3M14.5 11v3"/>`)
	supportIconNext = strokeIcon(`<path d="m9 6 6 6-6 6"/>`)
)

// supportMethods are the codes the page offers, and the tint of each.
var supportMethods = [2]struct {
	label, app string
	tint       style.Color
}{
	{"微信", "微信", style.Hex("#2fb36b")},
	{"支付宝", "支付宝", style.Hex("#3a86f0")},
}

// supportAfdian is the author's page on 爱发电, where support can be
// monthly and come with a note.
const supportAfdian = "https://ifdian.net/a/nya12138"

// supportBilibili is the author's Bilibili space, where the videos are.
func supportBilibili() string {
	return fmt.Sprintf("https://space.bilibili.com/%d", feedbackBilibiliUID)
}

// supportMoves says whether what repeats does: in full motion, and not to
// save power.
func (a *app) supportMoves() bool {
	return a.motion == motionFull && !a.settings.PowerSaver
}

// heartTile is the heart on its round square, in the reds of the app.
func heartTile(size, radius, icon float32) {
	ui.Box().Style(style.Width(size), style.Height(size), style.Radius(radius), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true), style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: 0, Color: style.Hex("#e5484d").Alpha(0.32)})).
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{From: style.Hex("#f07a7e"), To: style.Hex("#a52a40"), Angle: 145}, radius)
			p.Fill(ui.Rect{X: r.X + radius, Y: r.Y, W: r.W - 2*radius, H: 1}, white.Alpha(0.35), 0)
		}).
		Children(func() {
			ui.Icon(iconHeart).Style(style.Width(icon), style.Height(icon), style.TextColor(white))
		})
}

// supportRound is a supporter's picture, or the first letter of the name
// on a round of its color while it has none or it is not read yet, ringed
// in the card's fill. The picture fades in over the letter.
func (a *app) supportRound(s supporter, size, font float32) ui.Element {
	pic := now(func() *ui.Bitmap { return a.supportAvatar(s) })
	in := nArtIn(func() bool { return pic() != nil })
	round := ui.Box().Style(style.Width(size), style.Height(size), style.Radius(999), centered, style.Shrink(0), style.Background(supportTint(s.Name)),
		style.BorderWidth(2), style.BorderColor(style.RGBA(0, 0, 0, 0.12)))
	return round.Children(func() {
		ui.Show(func() bool { return in.Get() < 1 }, func() {
			ui.Text(supportInitial(s.Name)).Style(style.FontSize(font), style.FontWeight(700), style.TextColor(white), ui.LiveOpacity(func() float32 { return 1 - in.Get() }))
		})
		artImage(pic, size/2, in)
	})
}

// supportCodeFace is a pay code on white, or where the app has none, a
// box that says so.
func supportCodeFace(bmp *ui.Bitmap, label string, size float32) {
	ui.Box().Style(style.Width(size), style.Height(size), style.Radius(8), style.Background(white), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		if bmp != nil {
			// A wider white edge than the code's own, for phones to find it.
			ui.Image(bmp).Fit(ui.Contain).Style(style.Width(size*0.88), style.Height(size*0.88))
			return
		}
		dark := style.Hex("#1d1d1f")
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			f := size * 0.22
			for _, at := range [][2]float32{{0, 0}, {1, 0}, {0, 1}} {
				x := r.X + 8 + at[0]*(r.W-16-f)
				y := r.Y + 8 + at[1]*(r.H-16-f)
				p.Fill(ui.Rect{X: x, Y: y, W: f, H: f}, dark, 6)
				p.Fill(ui.Rect{X: x + 5, Y: y + 5, W: f - 10, H: f - 10}, white, 3)
				p.Fill(ui.Rect{X: x + 9, Y: y + 9, W: f - 18, H: f - 18}, dark, 2)
			}
		})
		ui.Text(label+"收款码\n还没有放").Style(style.FontSize(12), style.LineHeight(1.5), style.TextColor(style.Hex("#55555a")), style.TextAlign(style.Center), style.Position(style.Absolute))
	})
}

// supportCodeDialog shows the code chosen large, for a phone held to it.
func (a *app) supportCodeDialog() {
	st := &a.support
	follow(func() bool { return st.large && !a.settingsView.open }, func(gone, _ bool) {
		if gone {
			st.large = false
			a.redraw()
		}
	})
	a.dialog("support-code-large", 0.35, &st.large, func(panel ui.Element) {
		ink := a.inkOn(false)
		label := now(func() string { return supportMethods[st.method].label + "收款码" })
		panel.Style(style.Width(400), style.TextColor(ink.text)).Label(label)
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			by(func() int { return st.method }, func(method int) {
				m := supportMethods[method]
				dialogHeader(ink, "用"+m.app+"扫一扫", "金额随意，谢谢你", func() { st.large = false })
				ui.Row().Style(style.Justify(style.Center), style.Padding(4, 28, 0, 28)).Children(func() {
					ui.Box().Style(style.Padding(10), style.Radius(20), style.Background(m.tint)).Children(func() {
						supportCodeFace(supportCodes()[method], m.label, 300)
					})
				})
				dialogFooter(func() {
					other := supportMethods[1-method]
					settingButton(ink, "换成"+other.label, nil, false, false).OnClick(func() { st.method = 1 - method })
					primaryButton("好的", nil).OnClick(func() { st.large = false })
				})
			})
		})
	})
}

// supportLine is the line at the foot of 更新内容 that opens the page.
func (a *app) supportLine(ink paneInk, then func()) {
	b := ui.ButtonBase().Style(style.Height(32), style.Gap(6), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(0),
		style.Cursor(style.CursorPointer), style.TextColor(ink.muted), style.Hover(style.TextColor(pal.accent)), turnColors).
		FocusRing(false).Label("支持一下 nya")
	b.Children(func() {
		ui.Icon(iconHeart).Style(style.Width(13), style.Height(13), style.TextColor(pal.accent))
		ui.Text("喜欢这次更新？支持一下 nya").Style(style.FontSize(12.5), style.SingleLine(true), style.Shrink(1), style.MinWidth(0))
		ui.Icon(supportIconNext).Style(style.Width(11), style.Height(11))
	})
	b.OnClick(then)
}

// supportWords are what a search of the settings finds the strip by.
var supportWords = strings.Join([]string{"支持", "赞助", "捐赠", "打赏", "感谢墙", "收款码", "咖啡", "奶茶", "Cloudy"}, " ")
