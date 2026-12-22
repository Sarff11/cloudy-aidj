package app

import (
	"math"
	"runtime"
	"time"

	"github.com/egoist/mygo/legacy/ui"
	s "github.com/egoist/mygo/style"
	nui "github.com/egoist/mygo/ui"
)

// deskToolsOutEase lets the tools go quickly, and gently at first.
var deskToolsOutEase = nui.CubicBezier(0.4, 0, 1, 1)

// deskTools change the lyrics' look and size, lock them where they are, and
// close them: a capsule of the mini window's stuff, in the color of what
// plays, to read over any style, centered just over the lyrics. It rises in
// as the pointer comes over them, over, and sinks away as it leaves.
//
// Each side the tools may be on has a capsule of its own, deskToolsGap from
// the lyrics, which grows out of their edge as it comes and goes back into it
// as it leaves (desk_edge.go): the tools going over to the other side of the
// lyrics, one leaves as the other comes, and neither crosses the lyrics. The
// lyrics stay put.
func (a *app) deskTools(l, laid *live, over func() bool) {
	for _, side := range deskSides(a.desk.vertical) {
		a.deskToolsOn(l, laid, side, over)
	}
}

// deskToolsOn is the capsule of tools on side of the lyrics.
func (a *app) deskToolsOn(l, laid *live, side deskSide, over func() bool) {
	d := &a.desk
	on := nui.NewMemo(from(l, func() bool { return over() && a.deskSideNow() == side }))
	// How far it has come in, 0 to 1: in on a soft spring, a little past and
	// back, and out quicker, all at once with motion off. On Linux it goes at
	// once, with its place in the input shape: entered again, it starts from
	// zero even if the window got no more frames after the pointer left.
	in := nui.NewAnimated(0, nui.Animation{})
	nui.Watch(on.Get, func(on, _ bool) {
		switch {
		case a.motion == motionOff || (runtime.GOOS == "linux" && !on):
			in.Jump(b2f(on))
		case on:
			in.Animate(1, nui.Animation{Spring: nui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.12}, NonMotion: true})
		default:
			in.Animate(0, nui.Animation{Duration: 140 * time.Millisecond, Ease: deskToolsOutEase, NonMotion: true})
		}
	})
	// Where it is: it glides after the lyrics as they grow or shrink, a line
	// coming or a reading over it, and slides along their side; away, it is
	// there at once.
	x, y := nui.NewAnimated(0, nui.Animation{}), nui.NewAnimated(0, nui.Animation{})
	sized := nui.NewSignal(nui.Size{})
	at := nui.NewMemo(func() ui.Rect {
		l.rev.Get()
		laid.rev.Get()
		sized.Get()
		return a.deskToolsAt(side)
	})
	nui.Watch(at.Get, func(r, _ ui.Rect) {
		if in.Peek() < 0.02 || a.motion == motionOff {
			x.Jump(r.X)
			y.Jump(r.Y)
		} else {
			glide := nui.Animation{Spring: nui.SpringOptions{Duration: 380 * time.Millisecond}}
			x.Animate(r.X, glide)
			y.Animate(r.Y, glide)
		}
	})
	there := nui.NewMemo(func() bool { return on.Get() || in.Get() > 0.002 })
	nui.Show(there.Get, func() {
		vertical := d.vertical
		bar := nui.Row()
		if vertical {
			bar = nui.Column().Style(s.Width(deskToolsThick))
		} else {
			bar.Style(s.Height(deskToolsThick))
		}
		full := a.motion == motionFull
		bar.IgnoreInput(func() bool { return !on.Get() }).Style(
			s.Position(s.Absolute), s.Left(0), s.Top(0), s.Padding(2), s.Gap(1), s.Radius(999), s.Align(s.Center),
			s.Background(from(l, func() s.Color { return nc(a.miniSurface().Alpha(0.94)) })), s.BorderWidth(1), s.BorderColor(nWhite(0.14)),
			s.Shadow(s.BoxShadow{Y: 6, Blur: 16, Spread: -6, Color: s.RGBA(0, 0, 0, 0.5)}),
			nui.LiveOpacity(func() float32 { return clamp01(in.Get()) }),
			nui.LivePose(func() s.Transform {
				t := s.Transform{X: x.Get(), Y: y.Get()}
				if !full {
					return t
				}
				// Out of the lyrics' edge: from it, toward where it goes.
				k := in.Get()
				away := (1 - k) * 10
				t.Scale, t.OriginX, t.OriginY = 0.9+0.1*k, s.Frac(0.5), s.Frac(0.5)
				switch side {
				case deskToolsOver:
					t.OriginY, t.Y = s.Frac(1), t.Y+away
				case deskToolsUnder:
					t.OriginY, t.Y = s.Frac(0), t.Y-away
				case deskToolsLeft:
					t.OriginX, t.X = s.Frac(1), t.X+away
				case deskToolsRight:
					t.OriginX, t.X = s.Frac(0), t.X-away
				}
				return t
			}),
		).Children(func() { a.deskToolsBar(l, vertical) })
		// As large as it is laid out, for placing it.
		nui.Watch(func() nui.Size { on.Get(); return bar.Size().Get() }, func(z, _ nui.Size) {
			if z.Width > 0 && on.Peek() {
				d.toolsAt.W, d.toolsAt.H = z.Width, z.Height
				sized.Set(z)
			}
		})
	})
	nui.Watch(func() ui.Rect {
		if !on.Get() || sized.Get().Width == 0 {
			return ui.Rect{}
		}
		return at.Get()
	}, func(r, _ ui.Rect) {
		if r.W > 0 {
			d.toolsAt = r
			a.updateDeskInput()
		}
	})
}

// deskToolsBar is what is in the capsule of tools.
func (a *app) deskToolsBar(l *live, vertical bool) {
	st := &a.settings
	// Every button keeps its width, whatever it says: one that changed
	// would move those beside it from under the pointer, between two
	// clicks.
	chip := func(says string, wide float32, hot s.Color, do func(), inside func()) {
		nui.ButtonBase().Label(says).OnClick(a.did(do)).FocusRing(false).Style(
			s.Width(wide), s.Height(26), s.Radius(13), s.Gap(6), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center),
			s.TextColor(nWhite(0.8)), s.Background(hot.Alpha(0)), nui.Animate(nCard),
			s.Hover(s.Background(hot), s.TextColor(nWhite(1))), a.nPress(0.9),
		).Children(inside)
	}
	letter := func(text string, size float32) func() {
		return func() { nui.Text(text).Style(s.FontSize(size), s.FontWeight(700)) }
	}
	icon := func(icon *ui.SVG, size float32) func() {
		return func() { nui.Icon(nIcon(icon)).Style(s.Width(size), s.Height(size)) }
	}
	rule := func() {
		w, h, across, along := float32(1), float32(14), float32(0), float32(4)
		if vertical {
			w, h, across, along = 14, 1, 4, 0
		}
		nui.Box().Style(s.Width(w), s.Height(h), s.Margin(across, along), s.Shrink(0), s.Background(nWhite(0.14)))
	}
	size := func(by float64) func() {
		return func() {
			if st.DeskScale == 0 {
				st.DeskScale = 1
			}
			st.DeskScale = math.Max(deskScaleMin, math.Min(math.Round((st.DeskScale+by)*10)/10, deskScaleMax))
			a.changed()
			a.fitDeskSize()
		}
	}
	style := func() int {
		for i, d := range deskStyles {
			if d.id == st.DeskStyle {
				return i
			}
		}
		return 0
	}
	hover := nWhite(0.12)

	// The style: a dot of its colors, the words' on what they lie on
	// or are edged with, and its name. A click goes on to the next.
	// Standing, the window is too narrow for the style's name: its dot
	// alone, the name in the more panel.
	lookW := float32(88)
	if vertical {
		lookW = 28
	}
	chip("换一种样式", lookW, hover, func() {
		next := (style() + 1) % len(deskStyles)
		st.DeskStyle = deskStyles[next].id
		a.changed()
		a.say("desk-style", "桌面歌词："+deskStyles[next].label)
	}, func() {
		look := from(l, func() deskLook { return a.deskLookOf(st.DeskStyle) })
		nui.Box().Style(s.Width(12), s.Height(12), s.Radius(999), s.Shrink(0), s.BorderWidth(2.5),
			s.Background(func() s.Color { return nc(look().sung) }),
			s.BorderColor(func() s.Color {
				switch look := look(); {
				case look.pill.A > 0:
					return nc(look.pill.Alpha(1))
				case look.edge.A > 0:
					return nc(look.edge)
				}
				return nWhite(0.35)
			}),
			s.Shadow(s.BoxShadow{Spread: 1, Color: nWhite(0.25)}))
		if !vertical {
			nui.Text(from(l, func() string { return deskStyles[style()].label })).Style(s.FontSize(12), s.FontWeight(600), s.SingleLine(true))
		}
	})
	rule()
	// The size, between a small A and a large one.
	chip("歌词字号减小", 28, hover, size(-0.1), letter("A", 11))
	chip("歌词字号增大", 28, hover, size(0.1), letter("A", 16))
	stand, standLabel := "竖", "竖排显示"
	if vertical {
		stand, standLabel = "横", "横排显示"
	}
	chip(standLabel, 28, hover, func() { a.setDeskVertical(!st.DeskVertical) }, letter(stand, 12))
	chip("更多选项", 28, hover, a.toggleDeskMore, icon(iconMore, 14))
	rule()
	chip("锁定桌面歌词", 28, hover, func() {
		st.DeskLock = true
		a.applyDeskLyrics()
		a.changed()
		a.toast = "桌面歌词已锁定，鼠标移到歌词上点锁形按钮即可解锁"
	}, icon(iconLock, 13))
	chip("关闭桌面歌词", 28, s.RGBA(232, 66, 63, 0.9), a.toggleDeskLyrics, icon(iconX, 13))
}

// deskUnlockView is the button that unlocks locked lyrics, in its window
// over them while the pointer is over them (showDeskUnlock): it comes in.
func (a *app) deskUnlockView() {
	l := newLive()
	a.desk.unlockLive = l
	a.nFloatTheme(l, true)
	in := nui.NewAnimated(1, nui.Animation{})
	nui.Watch(from(l, func() time.Time { return a.desk.unlockSince }), func(since, _ time.Time) {
		if since.IsZero() || a.motion == motionOff {
			return
		}
		in.Jump(0)
		in.Animate(1, nui.Animation{Duration: 160 * time.Millisecond, Ease: func(t float32) float32 { return easeRange(t, 0, 1) }, NonMotion: true})
	})
	nui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.Center), s.Align(s.Center),
		nui.LiveOpacity(in), nui.LivePose(func() s.Transform { return s.Transform{Scale: 0.85 + 0.15*in.Get()} }),
	).Children(func() {
		surface := func(alpha float32) func() s.Color {
			return from(l, func() s.Color { return nc(a.miniSurface().Alpha(alpha)) })
		}
		b := nui.ButtonBase().Label("解锁桌面歌词").FocusRing(false).OnClick(a.did(func() {
			a.toggleDeskLock()
			a.say("desk-lock", "桌面歌词已解锁")
		}))
		hot := nui.NewSignal(false)
		rest, over := surface(0.78), surface(0.96)
		b.OnHover(hot.Set).Style(s.Width(30), s.Height(30), s.Radius(999), s.Justify(s.Center), s.Align(s.Center),
			s.BorderWidth(1), s.BorderColor(nWhite(0.14)), s.Shadow(s.BoxShadow{Y: 6, Blur: 16, Spread: -6, Color: s.RGBA(0, 0, 0, 0.5)}),
			s.TextColor(nWhite(0.8)), s.Hover(s.TextColor(nWhite(1))), nui.Animate(nHover),
			s.Background(func() s.Color {
				if hot.Get() {
					return over()
				}
				return rest()
			}),
		).Children(func() { nui.Icon(nIcon(iconUnlock)).Style(s.Width(14), s.Height(14)) })
	})
}
