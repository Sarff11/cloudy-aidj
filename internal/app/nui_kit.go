package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The controls of the windows that float, dark whatever the theme: the app's
// colors, corners and motion as docs/ui.md has them.

// nWhite is white at an opacity, what the dark panes are drawn in.
func nWhite(alpha float32) s.Color { return s.RGBA(255, 255, 255, alpha) }

// How things move there: the set of motion_kit.go.
var (
	nEase     = ui.CubicBezier(0.22, 0.8, 0.24, 1)
	nOutCubic = func(t float32) float32 { return easeOutCubic(t) }
	nHover    = &ui.Transition{Colors: true, Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: nEase}}
	nCard     = &ui.Transition{Colors: true, Pose: true, Animation: ui.Snappy}
	nKnob     = ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.22}}
	nPaneIn   = ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.14}}
	nPop      = ui.Animation{Duration: 280 * time.Millisecond, Ease: nEase}
	nSwap     = ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}}
	nArtFade  = ui.Animation{Duration: 320 * time.Millisecond, NonMotion: true}
)

// nFloatTheme gives a floating window the app's font, dark or light, on
// nothing, and has it move as the settings say.
func (a *app) nFloatTheme(l *live, dark bool) {
	c := ui.Current()
	c.Root().Style(s.Background(s.Transparent))
	// The tips are dark on these windows, light or dark.
	c.SetTooltipStyle(s.Of(s.Background(ui.LightTheme().Text), s.TextColor(nWhite(1))))
	ui.Watch(from(l, a.fontFamily), func(family, _ string) {
		t := ui.LightTheme()
		if dark {
			t = ui.DarkTheme()
		}
		t.Font, t.InactiveAccent = family, s.Color{}
		c.SetTheme(t)
	})
	ui.Watch(from(l, func() ui.MotionSetting {
		switch {
		case a.settings.Motion == "off":
			return ui.MotionReduced
		case a.settings.IgnoreSystemMotion:
			return ui.MotionFull
		}
		return ui.MotionSystem
	}), func(m, _ ui.MotionSetting) { c.SetMotion(m) })
}

// nMotion is motionLevel for the window whose view runs.
func (a *app) nMotion() int {
	switch still := ui.Untrack(func() bool { return ui.Current().Preferences().ReduceMotion }); {
	case still || a.settings.Motion == "off":
		return motionOff
	case a.settings.Motion == "lite":
		return motionLite
	}
	return motionFull
}

// nComing goes from 0 to 1 as the window comes, in as in says: 1 from the
// start where the app does not move.
func (a *app) nComing(in ui.Animation) *ui.Animated {
	k := ui.NewAnimated(1, in)
	if a.nMotion() != motionOff {
		k.Jump(0)
		ui.Current().After(0, func() { k.Set(1) })
	}
	return k
}

// nPane is a floating window's card, in from a little lower and smaller as
// the window opens. edge is the room around it, for its shadow.
func (a *app) nPane(l *live, edge float32, fn func()) {
	in := a.nComing(nPaneIn)
	moves := a.nMotion() == motionFull
	pose := ui.LivePose(func() s.Transform {
		if !moves {
			return s.Transform{}
		}
		k := in.Get()
		return s.Transform{Y: 10 * (1 - k), Scale: 0.97 + 0.03*k}
	})
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(edge)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Radius(26), s.Overflow(s.Clip),
			s.Background(from(l, func() s.Color { return a.miniSurface().Alpha(0.97) })),
			s.BorderWidth(1), s.BorderColor(nWhite(0.12)),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 32, Spread: -10, Color: s.RGBA(0, 0, 0, 0.6)}),
			pose, ui.LiveOpacity(in),
		).Children(fn)
	})
}

// nPaneHead is a pane's head: what it is, and a button that closes it.
func nPaneHead(title string, shut func()) {
	ui.Row().Style(s.Padding(16, 14, 6, 18), s.Gap(11), s.Align(s.Center)).Children(func() {
		ui.Text(title).Style(nTitle, s.Grow(1))
		nShut(shut)
	})
}

// nTitle is the title of a pane.
var nTitle = s.Of(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(nWhite(1)))

// nShut is the button that closes a pane.
func nShut(shut func()) {
	ui.ButtonBase().Label("关闭").OnClick(shut).Style(
		s.Width(28), s.Height(28), s.Radius(14), s.Justify(s.Center), s.Align(s.Center),
		s.Background(nWhite(0.06)), s.TextColor(nWhite(0.7)), ui.Animate(nHover),
		s.Hover(s.Background(nWhite(0.14)), s.TextColor(nWhite(1))),
	).Children(func() { ui.Icon(iconX).Style(s.Width(11), s.Height(11)) })
}

// nPress is how a control gives under a press, shrunk to scale, where the app
// moves.
func (a *app) nPress(scale float32) s.Attr {
	if a.nMotion() != motionFull {
		return s.Attr{}
	}
	return s.Pressed(s.Scale(scale))
}

// nHeading is the heading over a card of a pane.
var nHeading = s.Of(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(nWhite(0.5)), s.Margin(0, 4))

// nGroupCard is a card of a pane, what a heading is over.
var nGroupCard = s.Of(s.Radius(14), s.Background(nWhite(0.045)), s.BorderWidth(1), s.BorderColor(nWhite(0.07)))

// nGroup is a group of a pane: its heading over a card of what it holds.
func nGroup(heading string, body func()) {
	ui.Column().Style(s.Gap(7), s.Margin(10, 0, 0, 0)).Children(func() {
		ui.Text(heading).Style(nHeading)
		ui.Column().Style(nGroupCard, s.Padding(4)).Children(body)
	})
}

// nRule is a hairline between two rows of a group.
func nRule() {
	ui.Box().Style(s.Height(1), s.Margin(0, 12), s.Background(nWhite(0.06)))
}

// nToggle is a row of a group with a switch, lit in lamp while on, and what
// it does under its name, if note says it.
func nToggle(l *live, label string, note func() string, on func() bool, lamp func() s.Color, press func()) {
	on = from(l, on)
	row := ui.ButtonBase().Label(label).Role(ui.RoleSwitch).Checked(on).OnClick(press).Style(
		s.PaddingX(10), s.Gap(12), s.Radius(14), s.Align(s.Center), s.Justify(s.Start),
		s.Background(nWhite(0)), ui.Animate(nHover), s.Hover(s.Background(nWhite(0.05))),
	)
	if note == nil {
		row.Style(s.Height(44))
	} else {
		row.Style(s.PaddingY(9))
	}
	row.Children(func() {
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(nWhite(0.94)))
			if note != nil {
				ui.Text(from(l, note)).Style(s.FontSize(11), s.TextColor(nWhite(0.48)))
			}
		})
		nSwitch(l, on, lamp)
	})
}

// says is a note that never changes.
func says(note string) func() string { return func() string { return note } }

// nSwitch is a switch, on or off, lit in lamp.
func nSwitch(l *live, on func() bool, lamp func() s.Color) {
	x := ui.AnimateTo(func() float32 {
		if on() {
			return 16
		}
		return 0
	}, nKnob)
	track := func(lit func(c s.Color) s.Color, off float32) func() s.Color {
		return from(l, func() s.Color {
			if on() {
				return lit(lamp())
			}
			return nWhite(off)
		})
	}
	ui.Box().Style(
		s.Width(38), s.Height(22), s.Radius(999), s.Shrink(0), s.BorderWidth(1),
		s.Background(track(func(c s.Color) s.Color { return c }, 0.12)),
		s.BorderColor(track(func(c s.Color) s.Color { return c.Mix(white, 0.3) }, 0.1)),
		ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 180 * time.Millisecond}}),
	).Children(func() {
		ui.Box().Style(
			s.Width(18), s.Height(18), s.Radius(999), s.Position(s.Absolute), s.Left(1), s.Top(1), s.Background(nWhite(1)),
			s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(0, 0, 0, 0.35)}),
			ui.LivePose(ui.AnimatedPose{X: x}),
		)
	})
}

// nCover shows the artwork at url, of px pixels, or while it loads a
// placeholder of the same size, a note in the color ink on bg.
func (a *app) nCover(l *live, url string, px int, size, radius float32, bg, ink s.Color) ui.Element {
	return ui.Box().Style(
		s.Width(size), s.Height(size), s.Radius(radius), s.Shrink(0), s.Overflow(s.Clip), s.Background(bg),
	).Children(func() {
		ui.Box().Style(s.Width(size), s.Height(size), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(iconNote).Style(s.Width(size*0.3), s.Height(size*0.3), s.TextColor(ink))
		})
		a.nCoverFill(l, just(url), just(px), just(radius))
	})
}

// nCoverFill fills its parent with the artwork at url, of px pixels, its
// corners rounded by radius. Asked at another size, it stays as it is until
// that has loaded.
func (a *app) nCoverFill(l *live, url func() string, px func() int, radius func() float32) {
	var held *ui.Bitmap
	var of string
	pic := ui.NewMemo(from(l, func() *ui.Bitmap {
		u := url()
		if b := bitmap(a.art.get(sizedImage(u, px()), false)); b != nil {
			held, of = b, u
		} else if u != of {
			held, of = nil, u
		}
		return held
	}))
	in := nArtIn(func() bool { return pic.Get() != nil })
	ui.Show(func() bool { return pic.Get() != nil }, func() {
		ui.Image(func() ui.ImageSource { return pic.Get() }).Fit(ui.Cover).PassThrough(true).
			Style(s.Position(s.Absolute), s.Insets(0), s.Radius(radius), ui.LiveOpacity(in))
	})
}

// nArtIn is how far in an artwork is, there or not as it says: there as
// what holds it shows, all at once; else it fades in.
func nArtIn(there func() bool) *ui.Animated {
	in, had := ui.NewAnimated(0, nArtFade), false
	ui.Watch(there, func(is, _ bool) {
		switch {
		case is && !had:
			in.Jump(1)
		case is:
			in.Set(1)
		default:
			in.Jump(0)
		}
		had = true
	})
	return in
}

// nPlayingBars dance in the row of the track playing.
func (a *app) nPlayingBars(l *live) {
	a.nLevels(l, &barState{}, 16, 14, 4, 2.5, func() s.Color { return a.pal.accent })
}

// nRoundButton is a borderless button size across in the color ink, which a
// soft circle marks under the pointer and which gives as it is pressed.
func (a *app) nRoundButton(size func() float32, ink func() s.Color, label func() string, press func(), content func()) ui.Element {
	return ui.ButtonBase().Label(label).OnClick(press).Style(
		s.Width(size), s.Height(size), s.Radius(999), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center),
		s.TextColor(func() s.Color { return ink() }), s.Background(s.RGBA(128, 128, 128, 0)), ui.Animate(nCard),
		s.Hover(s.Background(s.RGBA(128, 128, 128, 0.14))), a.nPress(0.88),
	).Children(content)
}

// nPlayPause is the icon of a button that plays and pauses, size across: as
// it goes from one to the other, the icon going shrinks and fades as the one
// coming grows in, with a little spring.
func nPlayPause(playing func() bool, size func() float32) {
	v := ui.AnimateTo(func() float32 {
		if playing() {
			return 1
		}
		return 0
	}, nSwap)
	ui.Box().Style(s.Width(size), s.Height(size)).Children(func() {
		for _, icon := range []struct {
			svg   *ui.SVG
			shown func() float32
		}{{iconPlay, func() float32 { return 1 - v.Get() }}, {iconPause, v.Get}} {
			ui.Icon(icon.svg).Style(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(size), s.Height(size),
				ui.LivePose(func() s.Transform { return s.Transform{Scale: 0.4 + 0.6*max(icon.shown(), 0)} }),
				ui.LiveOpacity(func() float32 { return clamp01(icon.shown()) }),
			)
		}
	})
}

// noMenu is a context menu of nothing. An element where a right click opens
// something of the app's has it by its OnMenuPress, which runs only over a
// menu, anywhere on the element, its buttons too.
func noMenu(*ui.Menu) {}
