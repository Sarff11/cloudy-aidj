package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/legacy/ui"
	s "github.com/egoist/mygo/style"
	nui "github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

// notch is the quick player around the camera housing at the top of the
// screen: black like the housing, it grows out of it as music plays (the
// cover on the left, the music's levels on the right) and opens into the
// player under the pointer. On a display without a notch it hangs from the
// top of the screen all the same.
type notch struct {
	a   *app
	win *mygo.Window

	live *live

	w0, h0     float32 // the housing's size
	real       bool    // the display has one: else the notch hides until wanted
	winW, winH float32
	screenX    float32 // the window's left on the screen
	screenY    float32

	open       bool // the pointer is over it: it shows the player
	hello      bool // it shows itself, turned off, with a way to keep it
	enteredAt  time.Time
	lastInside time.Time
	passing    bool   // clicks pass through to what is under the window
	watched    bool   // the pointer's moves poll
	unwatch    func() // stops them polling, nil while they don't
	active     bool   // the app is active, when they go unseen over the menu bar
	polling    bool   // a poll is due

	bars  barState
	scrub scrubState
}

const (
	notchOpenW  = 468
	notchIdleW  = 330
	notchHelloW = 340
)

func newNotch(a *app) *notch {
	n := &notch{a: a}
	n.measure()
	n.winW, n.winH = notchOpenW+60, 240
	n.place()
	n.win = mygo.NewWindow(mygo.WindowOptions{
		Title:         mygo.App.Name() + "迷你播放器",
		Panel:         true,
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableShadow: true,
		DisableResize: true,
		X:             int(n.screenX),
		Y:             int(n.screenY),
		Width:         int(n.winW),
		Height:        int(n.winH),
		Content:       nui.View(n.view),
	})
	// Escape and the like close a panel: this one stays, until the app quits.
	n.win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
		}
	})
	raiseAboveMenuBar(n.win.NativeHandle())
	n.win.SetIgnoreMouseEvents(true)
	n.passing = true
	if a.settings.Notch {
		n.win.ShowInactive()
		pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
	}
	mygo.Screen.OnDisplaysChanged(func() {
		n.measure()
		n.place()
		pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
	})
	// The pointer's moves wake the notch: it polls only while one may
	// soon open or close it, and costs nothing at rest.
	n.active = true
	mygo.App.OnDidBecomeActive(func() { n.active = true; n.poll() })
	mygo.App.OnDidResignActive(func() { n.active = false })
	n.watch()
	n.poll()
	return n
}

// watch follows the pointer's moves while the notch shows, turned on or
// greeting. Otherwise it lets them be: each, anywhere on the screen, would
// wake the app for nothing.
func (n *notch) watch() {
	on := n.a.settings.Notch || n.hello
	switch {
	case on && n.unwatch == nil:
		n.unwatch, n.watched = watchPointer(n.poll)
	case !on && n.unwatch != nil:
		n.unwatch()
		n.unwatch, n.watched = nil, false
	}
}

// measure finds the housing of the display with the menu bar.
func (n *notch) measure() {
	n.w0, n.h0, n.real = 200, 32, false
	if w, h, ok := notchSize(); ok {
		n.w0, n.h0, n.real = float32(w), float32(h), true
	} else if h := menuBarHeight(); h > 0 {
		// A notch of its own, as high as the menu bar it hangs over.
		n.h0 = float32(h)
	}
	n.live.changed()
}

// place centers the window at the top of the display with the menu bar,
// where the pointer finds it.
func (n *notch) place() {
	d := mygo.Screen.PrimaryDisplay()
	n.screenX = float32(d.Bounds.X) + (float32(d.Bounds.Width)-n.winW)/2
	n.screenY = float32(d.Bounds.Y)
}

// setEnabled shows the notch player, or hides it for good, as the
// settings say.
func (n *notch) setEnabled(on bool) {
	if n.win == nil {
		return // as in tests
	}
	if on == n.win.IsVisible() {
		n.live.changed()
		n.watch()
		return
	}
	if on {
		n.win.ShowInactive()
		pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
		n.watch()
		n.poll()
		return
	}
	n.open, n.hello = false, false
	n.win.Hide()
	n.watch()
}

// greet shows the notch once, as the first song plays, to a listener who
// never turned it on: it grows out of the housing, or the top of a screen
// without one, with the song and a way to keep it, and goes back in.
func (n *notch) greet() {
	s := &n.a.settings
	if runtime.GOOS != "darwin" || s.Notch || s.NotchGreeted {
		return
	}
	s.NotchGreeted = true
	s.save()
	n.hello = true
	n.live.changed()
	if n.win == nil {
		return // as in tests
	}
	n.win.ShowInactive()
	pinToTop(n.win.NativeHandle(), float64(n.winW), float64(n.winH))
	n.watch()
	n.poll()
	n.byeSoon(7 * time.Second)
}

// byeSoon ends the greeting after d, unless the pointer is on it then.
func (n *notch) byeSoon(d time.Duration) {
	time.AfterFunc(d, func() {
		mygo.RunOnMain(func() {
			switch {
			case !n.hello:
			case n.open || !n.passing:
				n.byeSoon(2 * time.Second)
			default:
				n.bye()
			}
		})
	})
}

// bye ends the greeting: the notch goes back into the housing and, still
// turned off, hides there.
func (n *notch) bye() {
	n.hello = false
	n.live.changed()
	if n.a.settings.Notch {
		return
	}
	n.open = false
	n.passing = true
	n.win.SetIgnoreMouseEvents(true)
	time.AfterFunc(time.Second, func() {
		mygo.RunOnMain(func() {
			if !n.hello && !n.a.settings.Notch {
				n.win.Hide()
				n.watch()
			}
		})
	})
}

// keep turns the notch player on, from its greeting.
func (n *notch) keep() {
	n.hello = false
	n.live.changed()
	n.a.settings.Notch = true
	n.a.settings.save()
	n.setEnabled(true)
}

// target returns the size the shape goes to.
func (n *notch) target() (w, h float32) {
	tr := n.a.pl.Current()
	s := n.a.settings
	switch {
	case n.open && tr == nil:
		return notchIdleW, n.h0 + 72
	case n.open:
		return notchOpenW, n.h0 + 178
	case n.hello && tr != nil:
		return notchHelloW, n.h0 + 58
	case !n.real && !s.NotchVirtual:
		// Over a menu bar without a notch, it would hide the menus and
		// icons there: nothing shows until the pointer asks for it.
		return 0, 0
	case tr != nil && s.NotchActivity && s.Notch:
		// Wings just wide enough for the cover and the levels, so they
		// hide no more of the menu bar than they must.
		return n.w0 + 2*max(0, n.h0-12) + 20, n.h0
	default:
		return n.w0, n.h0
	}
}

// cursorPoint is where the pointer is on the screen.
var cursorPoint = func() mygo.Point { return mygo.Screen.CursorScreenPoint() }

// poll follows the pointer, which the window cannot always see: it lets
// clicks through where it draws nothing, and opens while over it.
func (n *notch) poll() {
	if !n.a.settings.Notch && !n.hello {
		return
	}
	pt := cursorPoint()
	w, h := n.target()
	x := n.screenX + (n.winW-w)/2
	px, py := float32(pt.X), float32(pt.Y)
	slack := float32(6)
	inside := px >= x-slack && px <= x+w+slack && py >= n.screenY-slack && py <= n.screenY+h+slack
	if !n.real && !n.a.settings.NotchVirtual && !n.open && !n.hello {
		// Without a notch, the pointer pressed against the top edge of
		// the screen, about its middle, opens it.
		cx := n.screenX + n.winW/2
		inside = px >= cx-n.w0/2 && px <= cx+n.w0/2 && py <= n.screenY+1
	}
	now := time.Now()
	changed := false
	if inside {
		if n.lastInside.IsZero() || now.Sub(n.lastInside) > 100*time.Millisecond {
			n.enteredAt = now
		}
		n.lastInside = now
		// A pointer passing by to the menu bar does not open it: one that
		// rests there does. While it greets it stays as it is, the pointer
		// on its button.
		if !n.open && !n.hello && now.Sub(n.enteredAt) >= 300*time.Millisecond {
			n.open, changed = true, true
		}
	} else if n.open && now.Sub(n.lastInside) > 300*time.Millisecond {
		n.open, changed = false, true
	}
	pass := !inside
	if n.win == nil {
		n.passing = pass
		n.live.changed()
		return // as in tests
	}
	if pass != n.passing {
		n.passing = pass
		n.win.SetIgnoreMouseEvents(pass)
	}
	if changed {
		n.live.changed()
	}
	n.pollAgain(inside)
}

// pollAgain polls again soon while the pointer is over the notch or it is
// open, for the times it rests and leaves; and, more slowly, while the app
// is active, when the pointer's moves outside its windows go unseen, or
// when they are never seen. Otherwise the next move polls.
func (n *notch) pollAgain(inside bool) {
	var d time.Duration
	switch {
	case inside || n.open:
		d = 33 * time.Millisecond
	case n.active || !n.watched:
		d = 100 * time.Millisecond
	}
	if d == 0 || n.polling {
		return
	}
	n.polling = true
	time.AfterFunc(d, func() {
		mygo.RunOnMain(func() {
			n.polling = false
			n.poll()
		})
	})
}

// shape returns the outline of the housing grown to w×h: straight sides
// that flare into the top edge, and a rounded foot.
func shape(cx, w, h, flare, foot float32) *ui.Path {
	const k = 0.5523 // a quarter circle's control points
	l, r := cx-w/2, cx+w/2
	p := &ui.Path{}
	p.MoveTo(l-flare, 0)
	p.CubeTo(l-flare+flare*k, 0, l, flare-flare*k, l, flare)
	p.LineTo(l, h-foot)
	p.CubeTo(l, h-foot+foot*k, l+foot-foot*k, h, l+foot, h)
	p.LineTo(r-foot, h)
	p.CubeTo(r-foot+foot*k, h, r, h-foot+foot*k, r, h-foot)
	p.LineTo(r, flare)
	p.CubeTo(r, flare-flare*k, r+flare-flare*k, 0, r+flare, 0)
	p.Close()
	return p
}

// spring is how the shape goes to what it opens into, and back.
func (n *notch) spring() nui.Animation {
	bounce := 0.12
	if n.open {
		bounce = 0.28
	}
	return nui.Animation{Spring: nui.SpringOptions{Duration: 520 * time.Millisecond, Bounce: bounce}}
}

func (n *notch) view() {
	a, l := n.a, newLive()
	n.live = l
	a.nFloatTheme(l, true)
	to := func(v func() float32) *nui.Animated {
		x := nui.NewAnimated(v(), n.spring())
		nui.Watch(from(l, v), func(v, _ float32) { x.Animate(v, n.spring()) })
		return x
	}
	// A spring overshoots: never below nothing.
	size := func(x *nui.Animated) func() float32 { return func() float32 { return max(0, x.Get()) } }
	w := size(to(func() float32 { w, _ := n.target(); return w }))
	h := size(to(func() float32 { _, h := n.target(); return h }))
	open, hello := to(func() float32 { return b2f(n.open) }), to(func() float32 { return b2f(n.hello) })
	foot := func() float32 { return 10 + 18*open.Get() }

	stage := nui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.TextColor(nWhite(1)))
	stage.Draw(drawn(func(p painter, r ui.Rect) {
		w, h, open, foot := w(), h(), open.Peek(), foot()
		if w < 1 || h < 1 {
			return
		}
		cx := n.winW / 2
		if open > 0.05 {
			p.Shadow(ui.Rect{X: r.X + cx - w/2, Y: r.Y + h - 40, W: w, H: 40}, foot, 0, 14, 30, -6, ui.RGBA(0, 0, 0, 0.45*open))
		}
		p.FillPath(shape(r.X+cx, w, h, 6+8*open, foot), ui.RGB(0, 0, 0))
	}))
	nui.Effect(func() {
		w()
		h()
		open.Get()
		stage.Repaint()
	})
	stage.Children(func() {
		// What the shape holds, clipped to it.
		nui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Overflow(s.Clip), s.Dynamic(func() s.Attr {
			return s.Of(s.Left(n.winW/2-w()/2), s.Width(w()), s.Height(h()), s.Radius(0, 0, foot(), foot()))
		})).Children(func() {
			// A part of it, wide across, in as shown says, from by above.
			part := func(wide, top, by float32, shown func() float32) s.Attr {
				return s.Of(s.Position(s.Absolute), s.Width(wide), s.Left(func() float32 { return (w() - wide) / 2 }), s.Top(from(l, func() float32 { return n.h0 + top })),
					nui.LiveOpacity(func() float32 { return clamp01(shown()*1.4 - 0.4) }),
					nui.LivePose(func() s.Transform { return s.Transform{Y: (1 - shown()) * by} }))
			}
			some := func(shown func() float32) func() bool { return func() bool { return shown() > 0.02 } }
			nui.Show(from(l, func() bool { return a.pl.Current() == nil }), func() {
				nui.Show(some(open.Get), func() { n.idle(part(notchIdleW, 4, 0, open.Get)) })
			}, func() {
				closed := func() float32 { return 1 - open.Get() }
				activity := from(l, func() bool { return a.settings.NotchActivity || !a.settings.Notch })
				nui.Show(func() bool { return activity() && closed() > 0.02 }, func() { n.compact(l, closed) })
				greets := func() float32 { return hello.Get() * closed() }
				nui.Show(some(greets), func() { n.helloRow(part(notchHelloW, 2, -8, greets)) })
				nui.Show(some(open.Get), func() { n.expanded(l, part(notchOpenW, 6, -10, open.Get)) })
			})
		})
	})
	nui.Effect(func() {
		l.rev.Get()
		nui.Current().Post(a.syncWindows)
	})
}

// cover is the cover of what plays, size across.
func (n *notch) cover(l *live, px int, size, radius float32) {
	nui.DynamicOn(from(l, func() string {
		if tr := n.a.pl.Current(); tr != nil {
			return tr.Album.ImageURL
		}
		return ""
	}), func(url string) { n.a.nCover(l, url, px, size, radius, nWhite(0.12), s.Transparent) })
}

// compact shows the cover on the housing's left and the levels on its right.
func (n *notch) compact(l *live, shown func() float32) {
	nui.DynamicOn(from(l, func() float32 { return n.h0 }), func(h0 float32) {
		size := h0 - 12
		nui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(h0), s.PaddingX(7), s.Align(s.Center),
			s.Justify(s.SpaceBetween), nui.LiveOpacity(func() float32 { return clamp01(shown()) })).Children(func() {
			n.cover(l, 96, size, size*0.28)
			n.levels(l, 16, size*0.7, 4)
		})
	})
}

// levels draws the music's levels in the cover's color.
func (n *notch) levels(l *live, w, h float32, count int) {
	a := n.a
	a.nLevels(l, &n.bars, w, h, count, 2.5, func() ui.Color {
		if tr := a.pl.Current(); tr != nil {
			if art := a.art.get(sizedImage(tr.Album.ImageURL, 96), false); art != nil && !art.failed {
				return art.tint.Mix(white, 0.35)
			}
		}
		return white
	})
}

func (n *notch) expanded(l *live, place s.Attr) {
	a := n.a
	pl := a.pl
	ticks := a.nTicks(l, true)
	quiet := nWhite(0.55)
	nui.Column().Style(place, s.Padding(8, 22, 16, 22), s.Gap(12)).Children(func() {
		nui.Row().Style(s.Gap(14), s.Align(s.Center)).Children(func() {
			nui.ButtonBase().Label("打开正在播放").FocusRing(false).OnClick(func() {
				a.nowPlaying = true
				a.showMain()
				a.redraw()
			}).Style(s.Width(60), s.Height(60), s.Shrink(0), nui.Animate(nCard), s.Hover(s.Scale(1.05))).
				Children(func() { n.cover(l, 200, 60, 12) })
			nui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				nui.Text(from(l, func() string {
					if tr := pl.Current(); tr != nil {
						return tr.Name
					}
					return ""
				})).Style(s.FontSize(15), s.FontWeight(s.Bold), s.SingleLine(true))
				nui.Show(from(l, pl.Loading), func() {
					nui.Text("正在缓冲…").Style(s.FontSize(12.5), s.TextColor(quiet), s.SingleLine(true))
				}, func() {
					a.nArtistLinks(l, pl.Current, white.Alpha(0.55), white, s.Of(s.FontSize(12.5), s.SingleLine(true)))
				})
			})
			a.nLikeButton(l, pl.Current, just(float32(17)), just(white.Alpha(0.6)), func() ui.Color { return a.pal.accent })
			n.levels(l, 26, 22, 5)
		})
		nui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			tm := s.Of(s.FontSize(10.5), s.FontFeatures("tnum"), s.TextColor(nWhite(0.5)), s.Shrink(0))
			nui.Text(func() string { ticks(); return clock(pl.Position()) }).Style(tm, s.Width(30))
			a.nScrubber(l, &n.scrub, ticks, just(white.Alpha(0.18)), just(white.Alpha(0.9)), just(ui.Color{}), 14).Style(s.Grow(1))
			nui.Text(func() string { ticks(); return "-" + clock(pl.Duration()-pl.Position()) }).Style(tm, s.Width(34), s.TextAlign(s.End))
		})
		a.nTransport(l, just(white), just(white.Alpha(0.4)), just(white), 20).Style(s.Margin(-6, 0, 0, 0))
	})
}

// notchPill is the look of a button with a word in the notch.
var notchPill = s.Of(s.Padding(6, 14), s.Radius(999), s.FontSize(12.5), s.FontWeight(s.Semibold), s.Shrink(0))

// helloRow says, under the housing, what the notch is, while it greets.
func (n *notch) helloRow(place s.Attr) {
	title, hint := "刘海里也能控制播放", "指针停在这里，即可暂停、切歌"
	if !n.real {
		title, hint = "屏幕顶部也能控制播放", "指针移到顶部中央，即可暂停、切歌"
	}
	nui.Row().Style(place, s.Padding(6, 14, 14, 20), s.Gap(12), s.Align(s.Center)).Children(func() {
		nui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			nui.Text(title).Style(s.FontSize(13.5), s.FontWeight(s.Bold), s.SingleLine(true))
			nui.Text(hint).Style(s.FontSize(11.5), s.TextColor(nWhite(0.55)), s.SingleLine(true))
		})
		nui.ButtonBase().Label("开启刘海播放器").FocusRing(false).OnClick(n.keep).
			Style(notchPill, s.Background(nc(n.a.pal.accent))).Children(func() { nui.Text("开启") })
	})
}

// idle is the notch with nothing to play: it opens on a way to the app.
func (n *notch) idle(place s.Attr) {
	a := n.a
	nui.Row().Style(place, s.Padding(10, 20, 14, 20), s.Gap(12), s.Align(s.Center)).Children(func() {
		nui.Row().Style(s.Width(36), s.Height(36), s.Radius(10), s.Shrink(0), s.Background(nc(a.pal.accent)), s.Align(s.Center), s.Justify(s.Center)).
			Children(func() { nui.Icon(nIcon(iconNote)).Style(s.Width(18), s.Height(18)) })
		nui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
			nui.Text(mygo.App.Name()).Style(s.FontSize(14), s.FontWeight(s.Bold))
			nui.Text("未在播放").Style(s.FontSize(12), s.TextColor(nWhite(0.5)))
		})
		nui.ButtonBase().Label("打开").FocusRing(false).OnClick(a.showMain).
			Style(notchPill, s.Background(nWhite(0.14))).Children(func() { nui.Text("打开") })
	})
}

// syncWindows redraws both windows when what plays changed in one of
// them, so the other shows it too.
func (a *app) syncWindows() {
	pl := a.pl
	var id music.TrackKey
	if tr := pl.Current(); tr != nil {
		id = tr.Key()
	}
	sig := playerSig{id, pl.Playing(), pl.Loading(), pl.Shuffle(), pl.Repeat(), a.volume, a.nowPlaying, pl.Err()}
	if sig != a.sig {
		a.sig = sig
		a.redraw()
		if sig.playing && !sig.loading && a.notch != nil {
			a.notch.greet()
		}
	}
}

type playerSig struct {
	track      music.TrackKey
	playing    bool
	loading    bool
	shuffle    bool
	repeat     player.RepeatMode
	volume     float64
	nowPlaying bool
	err        string
}
