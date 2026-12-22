package app

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/legacy/ui"
	s "github.com/egoist/mygo/style"
	nui "github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

// The desktop lyrics' more panel: what shows with the line (its
// translation, its reading, the next line), the color they light in, their
// style and their own font. A window of its own beside the lyrics, never
// over them, so that what changes shows as it changes, of the tools' stuff.

const (
	deskMoreW, deskMoreH = 340, 584
	deskMoreEdge         = 18 // around the panel, for its shadow
	deskMoreGap          = 14 // between it and the lyrics
	// deskDefaultFont is DeskFont for the app's default font, which ""
	// isn't: that follows the lyrics' font.
	deskDefaultFont = "default"
	// deskFontRow is how tall a font is in the font list.
	deskFontRow = 36
)

// deskMore is the panel's own state.
type deskMore struct {
	live  *live
	fonts bool // the font list is open
	pick  bool // the color picker is open
	// The hue, saturation and value of the listener's own color.
	h, sat, val float32
	dragging    bool // a color or the opacity being dragged, saved as it is let go
	names       []string
	at          mygo.Point // where placeDeskMore put it
}

// deskColors are the colors the desktop lyrics can light in, besides the
// cover's, the app's and one of the listener's own.
var deskColors = []struct {
	id, label string
	color     ui.Color
}{
	{"sakura", "樱花粉", ui.RGB(255, 138, 176)},
	{"coral", "珊瑚橙", ui.RGB(255, 136, 92)},
	{"lemon", "柠檬黄", ui.RGB(246, 210, 72)},
	{"mint", "薄荷绿", ui.RGB(74, 214, 160)},
	{"cyan", "青碧", ui.RGB(56, 204, 214)},
	{"sky", "天空蓝", ui.RGB(84, 164, 255)},
	{"grape", "葡萄紫", ui.RGB(168, 122, 255)},
	{"rose", "玫瑰红", ui.RGB(240, 72, 104)},
	{"snow", "纯白", ui.RGB(255, 255, 255)},
	{"gold", "香槟金", ui.RGB(222, 186, 120)},
}

// deskColorOf returns the color of id: one of deskColors, or one of the
// listener's own as #rrggbb.
func deskColorOf(id string) (ui.Color, bool) {
	if hex, ok := strings.CutPrefix(id, "#"); ok && len(hex) == 6 {
		if n, err := strconv.ParseUint(hex, 16, 32); err == nil {
			return ui.RGB(uint8(n>>16), uint8(n>>8), uint8(n)), true
		}
	}
	for _, d := range deskColors {
		if d.id == id {
			return d.color, true
		}
	}
	return ui.Color{}, false
}

// hsv returns the color of hue h, saturation s and value v, each 0 to 1.
func deskHSV(h, s, v float32) ui.Color {
	h = float32(math.Mod(float64(h), 1)) * 6
	i := int(h)
	f := h - float32(i)
	p, q, t := v*(1-s), v*(1-s*f), v*(1-s*(1-f))
	var r, g, b float32
	switch i % 6 {
	case 0:
		r, g, b = v, t, p
	case 1:
		r, g, b = q, v, p
	case 2:
		r, g, b = p, v, t
	case 3:
		r, g, b = p, q, v
	case 4:
		r, g, b = t, p, v
	default:
		r, g, b = v, p, q
	}
	return ui.RGB(uint8(r*255+0.5), uint8(g*255+0.5), uint8(b*255+0.5))
}

// toHSV returns the hue, saturation and value of c, each 0 to 1.
func toHSV(c ui.Color) (h, s, v float32) {
	r, g, b := float32(c.R)/255, float32(c.G)/255, float32(c.B)/255
	hi, lo := max(r, g, b), min(r, g, b)
	v, d := hi, hi-lo
	if hi > 0 {
		s = d / hi
	}
	switch {
	case d == 0:
		h = 0
	case hi == r:
		h = float32(math.Mod(float64((g-b)/d), 6)) / 6
	case hi == g:
		h = ((b-r)/d + 2) / 6
	default:
		h = ((r-g)/d + 4) / 6
	}
	if h < 0 {
		h++
	}
	return h, s, v
}

// toggleDeskMore opens the more panel, or closes it.
func (a *app) toggleDeskMore() {
	if a.desk.moreWin != nil {
		a.closeDeskMore()
		return
	}
	// The press on the button closed it, as one outside it: not opened
	// again by the click it ends in.
	if time.Since(a.desk.moreShut) < 400*time.Millisecond {
		return
	}
	a.openDeskMore()
}

// openDeskMore opens the more panel beside the lyrics. On nothing, as the
// lyrics' own window is: a flyout of the tray's icon where there is one,
// that takes the keyboard, for the font search and the color's numbers,
// and closes as a menu does, on a press outside it or Escape.
func (a *app) openDeskMore() {
	if a.deskWin == nil {
		return
	}
	w, h := deskMoreW+2*deskMoreEdge, deskMoreH+2*deskMoreEdge
	var win *mygo.Window
	if a.tray != nil {
		win = mygo.NewFlyout(mygo.FlyoutOptions{Tray: a.tray, Hidden: true, Focusable: true, Width: w, Height: h, Content: nui.View(a.deskMoreView)})
	} else {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title: mygo.App.Name() + " 桌面歌词设置", Panel: true, Hidden: true, Frameless: true, Transparent: true,
			DisableShadow: true, DisableResize: true, AlwaysOnTop: true, SkipTaskbar: true,
			Width: w, Height: h, Content: nui.View(a.deskMoreView),
		})
	}
	win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			a.closeDeskMore()
		}
	})
	m := &a.desk.more
	m.fonts = false
	c, _ := deskColorOf(a.settings.DeskColor)
	if strings.HasPrefix(a.settings.DeskColor, "#") {
		m.h, m.sat, m.val = toHSV(c)
	} else if m.val == 0 {
		m.h, m.sat, m.val = 0.92, 0.45, 1
	}
	a.desk.moreWin = win
	// A flyout goes back by its anchor, the tray's icon, as windows of the
	// app move or change size (the lyrics' own, as a line is added): put
	// back beside the lyrics then.
	win.OnMove(func() {
		if a.desk.moreWin == win {
			if b := win.Bounds(); (mygo.Point{X: b.X, Y: b.Y}) != a.desk.more.at {
				a.post(a.placeDeskMore)
			}
		}
	})
	showPanel(win)
	a.placeDeskMore()
	win.SetAlwaysOnTop(true)
}

// placeDeskMore puts the more panel beside the lyrics, where it is open: to
// their right, their left, over their window or under it, the first where
// it is on their screen whole, else where most of it is.
func (a *app) placeDeskMore() {
	win := a.desk.moreWin
	if win == nil || a.deskWin == nil {
		return
	}
	b := a.deskWin.Bounds()
	body := mygo.Rectangle{X: b.X + int(a.desk.bodyAt.X), Y: b.Y + int(a.desk.bodyAt.Y), Width: int(a.desk.bodyAt.W), Height: int(a.desk.bodyAt.H)}
	if body.Width == 0 {
		body = b
	}
	w, h := deskMoreW+2*deskMoreEdge, deskMoreH+2*deskMoreEdge
	wa := mygo.Screen.DisplayNearestPoint(mygo.Point{X: body.X + body.Width/2, Y: body.Y + body.Height/2}).WorkArea
	clampX := func(x int) int { return max(wa.X, min(x, wa.X+wa.Width-w)) }
	clampY := func(y int) int { return max(wa.Y, min(y, wa.Y+wa.Height-h)) }
	cy := clampY(body.Y + body.Height/2 - h/2)
	cx := clampX(body.X + body.Width/2 - w/2)
	type spot struct{ x, y int }
	spots := []spot{
		{body.X + body.Width + deskMoreGap - deskMoreEdge, cy}, // right
		{body.X - deskMoreGap - w + deskMoreEdge, cy},          // left
		{cx, b.Y - h + deskMoreEdge - 4},                       // over the window, tools and all
		{cx, b.Y + b.Height - deskMoreEdge + 4},                // under it
	}
	best, bestIn := spots[0], -1
	for _, at := range spots {
		// How much of it is on the screen.
		in := max(0, min(at.x+w, wa.X+wa.Width)-max(at.x, wa.X)) * max(0, min(at.y+h, wa.Y+wa.Height)-max(at.y, wa.Y))
		if in == w*h {
			best = at
			break
		}
		if in > bestIn {
			best, bestIn = at, in
		}
	}
	a.desk.more.at = mygo.Point{X: clampX(best.x), Y: clampY(best.y)}
	win.SetPosition(a.desk.more.at.X, a.desk.more.at.Y)
}

// closeDeskMore closes the more panel, if open.
func (a *app) closeDeskMore() {
	if a.desk.moreWin == nil {
		return
	}
	a.desk.moreShut = time.Now()
	if a.desk.more.dragging {
		a.desk.more.dragging = false
		a.changed()
	}
	a.dropFloat(&a.desk.moreWin)
	if a.deskWin != nil {
		a.deskWin.Invalidate()
	}
}

// deskMoreSet saves a change from the panel and shows it on the lyrics: the
// window grown or shrunk too if fit, for the lines it shows.
func (a *app) deskMoreSet(fit bool) {
	a.changed()
	if fit {
		a.fitDeskSize()
	}
	a.deskMoreShow()
}

// deskMoreShow shows a change on the lyrics and in the panel, unsaved.
func (a *app) deskMoreShow() {
	if a.deskWin != nil {
		a.deskWin.Invalidate()
	}
	a.desk.more.live.changed()
}

// deskLamp is the color the lyrics light in, on the dark panel.
func (a *app) deskLamp() ui.Color { return a.deskLookOf("glass").sung }

// deskMoreView is the more panel: a card of the tools' stuff, its head and
// its groups one under another, scrolling if they don't fit.
func (a *app) deskMoreView() {
	l := newLive()
	a.desk.more.live = l
	st := &a.settings
	a.nFloatTheme(l, true)
	a.nPane(l, deskMoreEdge, func() {
		// A glow of the lyrics' color at the top, faint.
		nui.Box().PassThrough(true).Style(
			s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Height(120),
			s.Dynamic(from(l, func() s.Attr {
				lamp := a.deskLamp()
				return nui.GradientFill(nui.LinearGradient{From: nc(lamp.Alpha(0.16)), To: nc(lamp.Alpha(0)), Angle: 180})
			})),
		)
		a.deskMoreHead(l)
		nui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(2, 14, 16, 14), s.Gap(4)).Children(func() {
			// What a line of the song has, or that none does.
			note := func(says, what string, has func(lyrics.Line) bool) func() string {
				return func() string {
					lines, _ := a.shownLyrics()
					if len(lines) == 0 || slices.ContainsFunc(lines, has) {
						return says
					}
					return "当前歌曲没有" + what
				}
			}
			nGroup("外语歌词", func() {
				a.deskToggle("意译", note("中文翻译，显示在原文下方（竖排在左侧）", "翻译", func(l lyrics.Line) bool { return l.Translation != "" }), &st.DeskTrans, true)
				nRule()
				a.deskToggle("音译", note("按读音标在原文上方（竖排在右侧），可与意译同时显示", "音译", func(l lyrics.Line) bool { return l.Roman != "" }), &st.DeskRoman, true)
			})
			nGroup("显示", func() {
				a.deskToggle("下一句", says("没有翻译时在下方预告下一句"), &st.DeskNext, false)
				nRule()
				a.deskToggleNot("整行亮起", says("当前这一句整句一起亮起；关闭时唱到哪里亮到哪里"), &st.DeskWords)
				nRule()
				a.deskToggleNot("换句动画", says("新的一句从下方浮上，上一句向上淡出"), &st.DeskStill)
				nRule()
				a.deskToggle("停止播放时隐藏", says("继续播放时自动出现"), &st.DeskHideStopped, false)
				if runtime.GOOS == "windows" {
					// The same switch as the settings' 全屏时也显示: off, a
					// game or a video full screen hides them (fullscreenInFront).
					nRule()
					a.deskToggle("全屏时也显示", says("关闭时，全屏游戏或视频会自动隐藏歌词"), &st.DeskOverFullscreen, false)
				}
			})
			nGroup("窗口", func() {
				nToggle(l, "固定在桌面", says("放在其他窗口下面，不挡住正在用的软件"), func() bool { return st.DeskDown }, a.deskLamp, func() {
					st.DeskDown = !st.DeskDown
					a.deskMoreSet(false)
					a.applyDeskLyrics()
				})
				nRule()
				a.deskToggle("锁定后隐藏解锁按钮", says("防止误点，可从托盘菜单或快捷键解锁"), &st.DeskNoUnlock, false)
			})
			nGroup("排版", func() {
				nui.Show(from(l, func() bool { return !st.DeskVertical }), func() {
					a.deskAlignPicks(l)
					nRule()
				})
				a.deskOpacitySlider(l)
			})
			nGroup("样式", func() { a.deskStylePicks(l) })
			nGroup("配色", func() { a.deskSwatches(l) })
			nGroup("字体", func() { a.deskFontSelect(l) })
		})
	})
}

// deskMoreHead is the panel's head: what it is, over what it does, and a
// button that closes it.
func (a *app) deskMoreHead(l *live) {
	lamp := func(alpha float32) func() s.Color {
		return from(l, func() s.Color { return nc(a.deskLamp().Alpha(alpha)) })
	}
	nui.Row().Style(s.Padding(16, 14, 10, 16), s.Gap(11), s.Align(s.Center)).Children(func() {
		nui.Box().Style(
			s.Width(34), s.Height(34), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
			s.Background(lamp(0.18)), s.BorderWidth(1), s.BorderColor(lamp(0.3)), s.TextColor(lamp(1)),
		).Children(func() { nui.Icon(nIcon(iconLyrics)).Style(s.Width(17), s.Height(17)) })
		nui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			nui.Text("桌面歌词").Style(nTitle)
			nui.Text("改动会立刻显示在歌词上").Style(s.FontSize(11), s.TextColor(nWhite(0.5)))
		})
		nShut(func() { a.post(a.closeDeskMore) })
	})
}

// deskToggle is a row of a group that turns a setting on or off.
func (a *app) deskToggle(label string, note func() string, on *bool, fit bool) {
	nToggle(a.desk.more.live, label, note, func() bool { return *on }, a.deskLamp, func() {
		*on = !*on
		a.deskMoreSet(fit)
	})
}

// deskToggleNot is a row whose switch is on while the setting is off.
func (a *app) deskToggleNot(label string, note func() string, off *bool) {
	nToggle(a.desk.more.live, label, note, func() bool { return !*off }, a.deskLamp, func() {
		*off = !*off
		a.deskMoreSet(false)
	})
}

// deskPickFill is the fill of a choice of the panel, lit while it is chosen.
func (a *app) deskPickFill(chosen func() bool) func() s.Attr {
	return func() s.Attr {
		if chosen() {
			return s.Background(nc(a.deskLamp().Alpha(0.2)))
		}
		return s.Background(nWhite(0.06))
	}
}

// deskPickInk is the color of its words.
func deskPickInk() ui.Color { return white.Alpha(0.92) }

// deskAlignPicks are where lying lines line up, a capsule each (#173).
func (a *app) deskAlignPicks(l *live) {
	st := &a.settings
	nChoiceRows(len(deskAligns), func(i int) {
		d := deskAligns[i]
		chosen := func() bool { return st.DeskAlign == d.id }
		a.nChoice(l, d.label, chosen, a.deskPickFill(chosen), deskPickInk, func() {
			st.DeskAlign = d.id
			a.deskMoreSet(false)
		})
	})
}

// deskOpacitySlider sets how opaque the lyrics are, from deskOpacityMin to
// whole, by 5 %: a track lit in lamp up to its knob, the value beside its
// name (#173). Saved once let go, not at every step of a drag.
func (a *app) deskOpacitySlider(l *live) {
	st, m := &a.settings, &a.desk.more
	at := nui.NewSignal(float64(a.deskOpacity()))
	nui.Watch(from(l, a.deskOpacity), func(v, _ float32) { at.Set(math.Round(float64(v)*20) / 20) })
	nui.Watch(at.Get, func(v, _ float64) {
		o := math.Round(v*20) / 20
		if o >= 1 {
			o = 0
		}
		if o == st.DeskOpacity || o == 0 && a.deskOpacity() == 1 {
			return
		}
		st.DeskOpacity = o
		if m.dragging {
			a.deskMoreShow()
		} else {
			a.deskMoreSet(false)
		}
	})
	nui.Column().Style(s.Gap(8), s.Padding(10, 10, 12, 10)).Children(func() {
		nui.Row().Style(s.Align(s.Center)).Children(func() {
			nui.Text("不透明度").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(nWhite(0.94)), s.Grow(1))
			nui.Text(func() string { return fmt.Sprintf("%d%%", int(math.Round(at.Get()*100))) }).
				Style(s.FontSize(12), s.FontFeatures("tnum"), s.TextColor(nWhite(0.6)))
		})
		bar := nui.SliderBase(at, deskOpacityMin, 1, nui.SliderOptions{Step: 0.05}).Label("歌词不透明度").
			Style(s.Height(20), s.Cursor(s.CursorPointer))
		bar.OnPointer(func(e nui.PointerEvent) { a.deskDragged(e) })
		bar.Draw(func(p *nui.Painter, r nui.Rect) {
			k := float32((at.Peek() - deskOpacityMin) / (1 - deskOpacityMin))
			track := nui.Rect{X: r.X, Y: r.Y + r.H/2 - 3, W: r.W, H: 6}
			p.Fill(track, nWhite(0.12), 3)
			p.Fill(nui.Rect{X: track.X, Y: track.Y, W: track.W * k, H: track.H}, nc(a.deskLamp()), 3)
			x := max(r.X+9, min(r.X+k*r.W, r.X+r.W-9))
			knob := nui.Rect{X: x - 9, Y: r.Y + r.H/2 - 9, W: 18, H: 18}
			p.Shadow(knob, 9, 0, 1, 4, 0, s.RGBA(0, 0, 0, 0.35))
			p.Fill(knob, nWhite(1), 9)
		})
		nui.Effect(func() {
			at.Get()
			l.rev.Get()
			bar.Repaint()
		})
	})
}

// deskDragged follows a drag that changes a setting at each step, which is
// saved as it ends.
func (a *app) deskDragged(e nui.PointerEvent) {
	m := &a.desk.more
	switch e.Kind {
	case nui.PointerPress:
		m.dragging = e.Button == 0
	case nui.PointerRelease, nui.PointerCancel:
		if m.dragging {
			m.dragging = false
			a.changed()
		}
	}
}
