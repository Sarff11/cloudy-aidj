package app

import (
	"bytes"
	"cmp"
	"image"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/legacy/ui"
	s "github.com/egoist/mygo/style"
	nui "github.com/egoist/mygo/ui"
)

// The controls of the windows on MyGo 1.0's engine (nui), which take over
// from legacy/ui a window at a time (#676): the app's colors, corners and
// motion as docs/ui.md has them. A view there runs once and what it shows
// follows signals, while the app's state is plain fields that redraw tells
// of. A live joins them: what is read through it is read again at each
// redraw, and only what came out different is laid out or painted.

// live is one window's follower of the app's state. Main thread only.
type live struct{ rev *nui.Signal[int] }

func newLive() *live { return &live{rev: nui.NewSignal(0)} }

// changed has everything read through l read again. A nil live, of a window
// whose view has not run, reads it all as it runs.
func (l *live) changed() {
	if l != nil {
		l.rev.Set(l.rev.Peek() + 1)
	}
}

// from is fn, followed: a value of the app's state for an attribute, a text
// or a memo.
func from[T any](l *live, fn func() T) func() T {
	return func() T {
		l.rev.Get()
		return fn()
	}
}

// nc is a color of the app's for the new engine.
func nc(c ui.Color) s.Color { return s.RGBA(c.R, c.G, c.B, float32(c.A)/255) }

// nWhite is white at an opacity, what the dark panes are drawn in.
func nWhite(alpha float32) s.Color { return s.RGBA(255, 255, 255, alpha) }

// How things move there: the set of motion_kit.go.
var (
	nEase     = nui.CubicBezier(0.22, 0.8, 0.24, 1)
	nOutCubic = func(t float32) float32 { return easeOutCubic(t) }
	nHover    = &nui.Transition{Colors: true, Animation: nui.Animation{Duration: 150 * time.Millisecond, Ease: nEase}}
	nCard     = &nui.Transition{Colors: true, Pose: true, Animation: nui.Snappy}
	nKnob     = nui.Animation{Spring: nui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.22}}
	nPaneIn   = nui.Animation{Spring: nui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.14}}
	nPop      = nui.Animation{Duration: 280 * time.Millisecond, Ease: nEase}
	nSwap     = nui.Animation{Spring: nui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0.3}}
	nArtFade  = nui.Animation{Duration: 320 * time.Millisecond, NonMotion: true}
)

// nIcon is icon, one of the set (icons.go), for the new engine.
func nIcon(icon *ui.SVG) *nui.SVG {
	if n, ok := nIcons.Load(icon); ok {
		return n.(*nui.SVG)
	}
	src, _ := iconSources.Load(icon)
	n, _ := nIcons.LoadOrStore(icon, nui.MustParseSVG([]byte(src.(string))))
	return n.(*nui.SVG)
}

// nIcons are the icons nIcon made.
var nIcons sync.Map

// nFamilies is a font for the new engine, families before the rest first: a
// language's own font goes before the one of all, as far as its letters go.
// Japanese's own, which has the characters too, is left out.
func nFamilies(families ...string) string {
	var list []string
	for _, f := range families {
		if f != "" && !slices.Contains(list, f) {
			list = append(list, f)
		}
	}
	return strings.Join(list, ", ")
}

// nFontFamily is the app's font for the new engine.
func (a *app) nFontFamily() string {
	st := &a.settings
	return nFamilies(ownFamily(st.FontLatin), familyOf(st.Font))
}

// nLyricFamily is lyricFamily for the new engine.
func (a *app) nLyricFamily() string {
	st := &a.settings
	if st.LyricFont != "" {
		return nFamilies(ownFamily(st.LyricFontLatin), familyOf(st.LyricFont))
	}
	return nFamilies(cmp.Or(ownFamily(st.LyricFontLatin), ownFamily(st.FontLatin)), familyOf(st.Font))
}

// nFloatTheme gives a floating window the app's font, dark or light, on
// nothing, and has it move as the settings say.
func (a *app) nFloatTheme(l *live, dark bool) {
	c := nui.Current()
	c.Root().Style(s.Background(s.Transparent))
	// The tips are dark on these windows, light or dark.
	c.SetTooltipStyle(s.Of(s.Background(nc(ui.LightTheme().Text)), s.TextColor(nWhite(1))))
	nui.Watch(from(l, a.nFontFamily), func(family, _ string) {
		t := nui.LightTheme()
		if dark {
			t = nui.DarkTheme()
		}
		t.Font = family
		c.SetTheme(t)
	})
	nui.Watch(from(l, func() nui.MotionSetting {
		switch {
		case a.settings.Motion == "off":
			return nui.MotionReduced
		case a.settings.IgnoreSystemMotion:
			return nui.MotionFull
		}
		return nui.MotionSystem
	}), func(m, _ nui.MotionSetting) { c.SetMotion(m) })
}

// nMotion is motionLevel for the window whose view runs.
func (a *app) nMotion() int {
	switch still := nui.Untrack(func() bool { return nui.Current().Preferences().ReduceMotion }); {
	case still || a.settings.Motion == "off":
		return motionOff
	case a.settings.Motion == "lite":
		return motionLite
	}
	return motionFull
}

// nComing goes from 0 to 1 as the window comes, in as in says: 1 from the
// start where the app does not move.
func (a *app) nComing(in nui.Animation) *nui.Animated {
	k := nui.NewAnimated(1, in)
	if a.nMotion() != motionOff {
		k.Jump(0)
		nui.Current().After(0, func() { k.Set(1) })
	}
	return k
}

// nPane is a floating window's card, in from a little lower and smaller as
// the window opens. edge is the room around it, for its shadow.
func (a *app) nPane(l *live, edge float32, fn func()) {
	in := a.nComing(nPaneIn)
	moves := a.nMotion() == motionFull
	pose := nui.LivePose(func() s.Transform {
		if !moves {
			return s.Transform{}
		}
		k := in.Get()
		return s.Transform{Y: 10 * (1 - k), Scale: 0.97 + 0.03*k}
	})
	nui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(edge)).Children(func() {
		nui.Column().Style(
			s.Width(s.Fill), s.Height(s.Fill), s.Radius(26), s.Overflow(s.Clip),
			s.Background(from(l, func() s.Color { return nc(a.miniSurface().Alpha(0.97)) })),
			s.BorderWidth(1), s.BorderColor(nWhite(0.12)),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 32, Spread: -10, Color: s.RGBA(0, 0, 0, 0.6)}),
			pose, nui.LiveOpacity(in),
		).Children(fn)
	})
}

// nPaneHead is a pane's head: what it is, and a button that closes it.
func nPaneHead(title string, shut func()) {
	nui.Row().Style(s.Padding(16, 14, 6, 18), s.Gap(11), s.Align(s.Center)).Children(func() {
		nui.Text(title).Style(nTitle, s.Grow(1))
		nShut(shut)
	})
}

// nTitle is the title of a pane.
var nTitle = s.Of(s.FontSize(15), s.FontWeight(s.Bold), s.TextColor(nWhite(1)))

// nShut is the button that closes a pane.
func nShut(shut func()) {
	nui.ButtonBase().Label("关闭").OnClick(shut).Style(
		s.Width(28), s.Height(28), s.Radius(14), s.Justify(s.Center), s.Align(s.Center),
		s.Background(nWhite(0.06)), s.TextColor(nWhite(0.7)), nui.Animate(nHover),
		s.Hover(s.Background(nWhite(0.14)), s.TextColor(nWhite(1))),
	).Children(func() { nui.Icon(nIcon(iconX)).Style(s.Width(11), s.Height(11)) })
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
	nui.Column().Style(s.Gap(7), s.Margin(10, 0, 0, 0)).Children(func() {
		nui.Text(heading).Style(nHeading)
		nui.Column().Style(nGroupCard, s.Padding(4)).Children(body)
	})
}

// nRule is a hairline between two rows of a group.
func nRule() {
	nui.Box().Style(s.Height(1), s.Margin(0, 12), s.Background(nWhite(0.06)))
}

// nToggle is a row of a group with a switch, lit in lamp while on, and what
// it does under its name, if note says it.
func nToggle(l *live, label string, note func() string, on func() bool, lamp func() ui.Color, press func()) {
	on = from(l, on)
	row := nui.ButtonBase().Label(label).Role(nui.RoleSwitch).Checked(on).OnClick(press).Style(
		s.PaddingX(10), s.Gap(12), s.Radius(14), s.Align(s.Center), s.Justify(s.Start),
		s.Background(nWhite(0)), nui.Animate(nHover), s.Hover(s.Background(nWhite(0.05))),
	)
	if note == nil {
		row.Style(s.Height(44))
	} else {
		row.Style(s.PaddingY(9))
	}
	row.Children(func() {
		nui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			nui.Text(label).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(nWhite(0.94)))
			if note != nil {
				nui.Text(from(l, note)).Style(s.FontSize(11), s.TextColor(nWhite(0.48)))
			}
		})
		nSwitch(l, on, lamp)
	})
}

// says is a note that never changes.
func says(note string) func() string { return func() string { return note } }

// nSwitch is a switch, on or off, lit in lamp.
func nSwitch(l *live, on func() bool, lamp func() ui.Color) {
	x := nui.AnimateTo(func() float32 {
		if on() {
			return 16
		}
		return 0
	}, nKnob)
	track := func(lit func(c ui.Color) ui.Color, off float32) func() s.Color {
		return from(l, func() s.Color {
			if on() {
				return nc(lit(lamp()))
			}
			return nWhite(off)
		})
	}
	nui.Box().Style(
		s.Width(38), s.Height(22), s.Radius(999), s.Shrink(0), s.BorderWidth(1),
		s.Background(track(func(c ui.Color) ui.Color { return c }, 0.12)),
		s.BorderColor(track(func(c ui.Color) ui.Color { return c.Mix(white, 0.3) }, 0.1)),
		nui.Animate(&nui.Transition{Colors: true, Animation: nui.Animation{Duration: 180 * time.Millisecond}}),
	).Children(func() {
		nui.Box().Style(
			s.Width(18), s.Height(18), s.Radius(999), s.Position(s.Absolute), s.Left(1), s.Top(1), s.Background(nWhite(1)),
			s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(0, 0, 0, 0.35)}),
			nui.LivePose(nui.AnimatedPose{X: x}),
		)
	})
}

// nCover shows the artwork at url, of px pixels, or while it loads a
// placeholder of the same size, a note in the color ink on bg.
func (a *app) nCover(l *live, url string, px int, size, radius float32, bg, ink s.Color) nui.Element {
	return nui.Box().Style(
		s.Width(size), s.Height(size), s.Radius(radius), s.Shrink(0), s.Overflow(s.Clip), s.Background(bg),
	).Children(func() {
		nui.Box().Style(s.Width(size), s.Height(size), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			nui.Icon(nIcon(iconNote)).Style(s.Width(size*0.3), s.Height(size*0.3), s.TextColor(ink))
		})
		a.nCoverFill(l, just(url), just(px), just(radius))
	})
}

// nCoverFill fills its parent with the artwork at url, of px pixels, its
// corners rounded by radius. Asked at another size, it stays as it is until
// that has loaded.
func (a *app) nCoverFill(l *live, url func() string, px func() int, radius func() float32) {
	var held *nui.Bitmap
	var of string
	pic := nui.NewMemo(from(l, func() *nui.Bitmap {
		u := url()
		if b := a.art.get(sizedImage(u, px()), false).picture(); b != nil {
			held, of = b, u
		} else if u != of {
			held, of = nil, u
		}
		return held
	}))
	in := nArtIn(func() bool { return pic.Get() != nil })
	nui.Show(func() bool { return pic.Get() != nil }, func() {
		nui.Image(func() nui.ImageSource { return pic.Get() }).Fit(nui.Cover).PassThrough(true).
			Style(s.Position(s.Absolute), s.Insets(0), s.Radius(radius), nui.LiveOpacity(in))
	})
}

// nArtIn is how far in an artwork is, there or not as it says: there as
// what holds it shows, all at once; else it fades in.
func nArtIn(there func() bool) *nui.Animated {
	in, had := nui.NewAnimated(0, nArtFade), false
	nui.Watch(there, func(is, _ bool) {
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

// picture is the cover for the new engine, nil while it loads: decoded the
// first time a window there shows it, from the data the cover keeps.
func (art *artwork) picture() *nui.Bitmap {
	if art == nil || art.pic == nil && art.data == nil {
		return nil
	}
	if art.pic == nil {
		img, _, err := image.Decode(bytes.NewReader(art.data))
		if err != nil {
			art.data = nil
			return nil
		}
		data := art.data
		art.pic = nui.NewBitmap(img)
		art.pic.ReleasePixelsWith(func() (image.Image, error) {
			img, _, err := image.Decode(bytes.NewReader(data))
			return img, err
		})
	}
	return art.pic
}

// nPlayingBars dance in the row of the track playing.
func (a *app) nPlayingBars(l *live) {
	a.nLevels(l, &barState{}, 16, 14, 4, 2.5, func() ui.Color { return a.pal.accent })
}

// nRoundButton is a borderless button size across in the color ink, which a
// soft circle marks under the pointer and which gives as it is pressed.
func (a *app) nRoundButton(size func() float32, ink func() ui.Color, label func() string, press func(), content func()) nui.Element {
	return nui.ButtonBase().Label(label).OnClick(press).Style(
		s.Width(size), s.Height(size), s.Radius(999), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center),
		s.TextColor(func() s.Color { return nc(ink()) }), s.Background(s.RGBA(128, 128, 128, 0)), nui.Animate(nCard),
		s.Hover(s.Background(s.RGBA(128, 128, 128, 0.14))), a.nPress(0.88),
	).Children(content)
}

// nPlayPause is the icon of a button that plays and pauses, size across: as
// it goes from one to the other, the icon going shrinks and fades as the one
// coming grows in, with a little spring.
func nPlayPause(playing func() bool, size func() float32) {
	v := nui.AnimateTo(func() float32 {
		if playing() {
			return 1
		}
		return 0
	}, nSwap)
	nui.Box().Style(s.Width(size), s.Height(size)).Children(func() {
		for _, icon := range []struct {
			svg   *ui.SVG
			shown func() float32
		}{{iconPlay, func() float32 { return 1 - v.Get() }}, {iconPause, v.Get}} {
			nui.Icon(nIcon(icon.svg)).Style(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(size), s.Height(size),
				nui.LivePose(func() s.Transform { return s.Transform{Scale: 0.4 + 0.6*max(icon.shown(), 0)} }),
				nui.LiveOpacity(func() float32 { return clamp01(icon.shown()) }),
			)
		}
	})
}

// noMenu is a context menu of nothing. An element where a right click opens
// something of the app's has it by its OnMenuPress, which runs only over a
// menu, anywhere on the element, its buttons too.
func noMenu(*nui.Menu) {}
