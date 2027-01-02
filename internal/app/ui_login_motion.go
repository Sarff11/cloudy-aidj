package app

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The login window's motion (#665), after Folia's. Each source has a color,
// which the window takes on as it is picked. The side comes in anew as what
// it shows changes; the code's modules come and go as particles
// (ui_login_qr.go), and the color fills the code's tile once it is scanned. A sign-in that goes
// through floods the window with the color, the account landing in it;
// when that account is Cloudy's own, the window leaves and the account flies
// out of it to the account row at the foot of the sidebar, which takes it
// with a ring. Making a source the main one sends its account there too,
// and the window turns to the new source from there as it lands.
//
// With 精简 motion the side only fades, and nothing floods or flies; with
// none, nothing moves.

// How long the parts take.
const (
	loginRise   = 300 * time.Millisecond // the side coming in, as what it shows changes
	loginFill   = 420 * time.Millisecond // the color filling the code's tile, once scanned
	loginReveal = 480 * time.Millisecond // a code a plugin answers as a picture uncovered from its top left corner

	// A sign-in gone through, from when it did: the color fills the
	// window, the account lands, the window stays a moment and leaves, or
	// the color goes and the window stays.
	doneFlood = 460 * time.Millisecond
	doneLeave = 1260 * time.Millisecond
	doneGone  = 300 * time.Millisecond // the window leaving, or the color going
	doneStays = 1500 * time.Millisecond

	accountFly  = 520 * time.Millisecond // an account on its way to the account row
	accountRing = 700 * time.Millisecond // the ring there as it lands

	loginRowStep = 54 // a row of the login window's list and the gap after it
)

// neteaseColor is NetEase's red; neutralColor that of a source that names
// none.
var (
	neteaseColor = style.RGB(229, 72, 77)
	neutralColor = style.RGB(93, 93, 102)
)

// loginMotion is what the login window's motion keeps from frame to frame.
type loginMotion struct {
	scene   string    // what the side shows
	sceneAt time.Time // since when
	within  bool      // it is the same sign-in still, under the switch between its ways
	tiled   bool      // the side has the code's tile
	stays   bool      // which stays where it is, within a sign-in
	scanAt  time.Time // when the code was scanned, or signed in straight from waiting
	rows    map[string]int
	panel   ui.Rect // the window, laid out last
	tile    ui.Rect // the code's tile, laid out last
	face    ui.Rect // the account's picture on the side, laid out last
	filled  bool    // the tile took the color, scanned
	qr      qrTileState

	done     loginDone
	through  bool      // the window left as the account flew out, faded already
	mainLeft time.Time // when the window began to leave for 设为主平台
	mainThen func()    // what follows once it has, with 精简 motion

	fly       accountFlight
	slot      ui.Rect   // the picture in the account row, laid out last
	landed    time.Time // when an account last came down on it
	ringColor style.Color
}

// loginDone is a sign-in that went through, from at.
type loginDone struct {
	at              time.Time
	id, name        string
	picture, letter string
	color           style.Color
	out             bool    // the account leaves the window for the account row
	from            float32 // how far round the color was already, in the tile
	pic             ui.Rect // where the account landed in the window
}

// accountFlight is an account on its way to the account row.
type accountFlight struct {
	at              time.Time
	from            ui.Rect
	picture, letter string
	color           style.Color
	then            func() // what happens as it lands
}

// sourceColor is the color of the source id: NetEase's red, or what the
// plugin's manifest names, or a quiet grey.
func (a *app) sourceColor(id string) style.Color {
	if id == music.NetEase {
		return neteaseColor
	}
	if p := a.plugins.installed[id]; p != nil {
		if c, ok := hexColor(p.Manifest().Color); ok {
			return c
		}
	}
	return neutralColor
}

// hexColor reads #rrggbb.
func hexColor(s string) (style.Color, bool) {
	s, ok := strings.CutPrefix(strings.TrimSpace(s), "#")
	if !ok || len(s) != 6 {
		return style.Color{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return style.Color{}, false
	}
	return style.RGB(uint8(v>>16), uint8(v>>8), uint8(v)), true
}

// colorSurface is the face of a source's color: lighter at its top left,
// darker at its bottom right, in the same hue.
func colorSurface(c style.Color) ui.LinearGradient {
	return ui.LinearGradient{From: c.Mix(white, 0.16), To: c.Mix(style.RGB(0, 0, 0), 0.24), Angle: 135, Oklab: true}
}

// part is how far a change from from to to has gone by t, eased.
func part(t, from, to time.Duration, ease func(float32) float32) float32 {
	return ease(clamp01(float32(t-from) / float32(to-from)))
}

func linear(t float32) float32 { return t }

// easeOutQuint leaves fast and settles softly: for what arrives.
func easeOutQuint(t float32) float32 {
	t = 1 - clamp01(t)
	return 1 - t*t*t*t*t
}

// easeInOutCubic is slow at both ends: for what leaves one place for
// another.
func easeInOutCubic(t float32) float32 {
	t = clamp01(t)
	if t < 0.5 {
		return 4 * t * t * t
	}
	u := -2*t + 2
	return 1 - u*u*u/2
}

func rectCenter(r ui.Rect) (float32, float32) { return r.X + r.W/2, r.Y + r.H/2 }

// loginSceneOf names what the side shows for s, for it to come in anew as
// that changes.
func (a *app) loginSceneOf(s *loginSource) string {
	if s == nil {
		return ""
	}
	step := "out"
	l, pl := &a.login, &a.pluginUI.login
	switch {
	case s.main && a.plugins.mainSwitching:
		step = "switching"
	case s.p == nil && (s.prof == nil || l.finished):
		step = loginStep(l.cookie && !l.finished, l.finished, l.err != "", l.scanned, l.code != nil)
	case s.p != nil && pl.open && pl.p == s.p:
		step = loginStep(false, pl.finished, pl.err != "", pl.scanned, pl.code != nil || pl.picture != nil)
	case s.prof != nil:
		step = "account"
	}
	return s.id + ":" + step
}

func loginStep(cookie, finished, failed, scanned, code bool) string {
	switch {
	case cookie:
		return "cookie"
	case finished:
		return "done"
	case failed:
		return "failed"
	case scanned:
		return "scanned"
	case code:
		return "code"
	}
	return "waiting"
}

// loginSee notes what the side shows, and moves it in as that changes:
// risen a little and faded, as content arriving.
func (a *app) loginSee(side ui.Element, scene string) {
	c := ui.Current()
	m := &a.lm
	now := c.Now()
	if scene != m.scene {
		// The switch between the ways to sign in, once it is in, stays as
		// what is under it changes.
		was, step, _ := strings.Cut(m.scene, ":")
		is, _, _ := strings.Cut(scene, ":")
		m.within = was == is && step != "out" && step != "account" && step != "switching" &&
			a.pluginUI.login.open && len(a.pluginUI.login.methods) > 1 && (m.within || now.Sub(m.sceneAt) >= loginRise)
		m.stays = m.within && m.tiled
		if m.scene != "" && a.motion != motionOff && !strings.HasSuffix(scene, ":done") {
			m.sceneAt = now
		}
		if strings.HasSuffix(scene, ":scanned") || strings.HasSuffix(scene, ":done") && !strings.HasSuffix(m.scene, ":scanned") {
			m.scanAt = now
		}
		m.scene = scene
		if !strings.HasSuffix(scene, ":scanned") && !strings.HasSuffix(scene, ":done") {
			m.filled = false
		}
	}
	if !m.within {
		a.loginRiseIn(side)
	}
}

// loginRiseIn has el come in with the scene.
func (a *app) loginRiseIn(el ui.Element) {
	if a.lm.sceneAt.IsZero() || a.motion == motionOff {
		return
	}
	t := loginElapsed(a.lm.sceneAt, loginRise)
	k := func() float32 { return part(t(), 0, loginRise, easeOutQuint) }
	el.Style(ui.LiveOpacity(k))
	if a.motion == motionFull {
		el.Style(ui.LivePose(func() style.Transform { return style.Transform{Y: 6 * (1 - k())} }))
	}
}

// loginTint washes the window in the color of the source picked, from its
// top right corner, the color moving over as another is picked.
func (a *app) loginTint() {
	color := inkTo(func() style.Color { return a.sourceColor(a.login.pick).Alpha(.2) }, motionPage)
	ui.Box().Key("login-tint").PassThrough(true).Style(fills, style.Radius(26), style.Dynamic(now(func() style.Attr {
		c := color.Get()
		if a.motion == motionOff {
			c = a.sourceColor(a.login.pick).Alpha(.2)
		}
		return ui.GradientFill(ui.LinearGradient{From: c, To: c.Alpha(0), Angle: 225, End: .62})
	})))
}

// loginTileMotion moves the code's tile: it notes where the tile is, for
// the flood, and while scanned fills it with the source's color from its
// middle, under what stands on it, once the modules gathered half way.
func (a *app) loginTileMotion(tile ui.Element, id string, scanned bool) {
	m := &a.lm
	loginBounds(tile, &m.tile)
	if !scanned || a.motion == motionOff {
		return
	}
	surface := colorSurface(a.sourceColor(id))
	scan := m.scanAt
	full := a.motion == motionFull
	if !full {
		m.filled = true
	}
	ui.Box().Key("login-fill").PassThrough(true).Style(fills).Draw(func(p *ui.Painter, r ui.Rect) {
		k := float32(1)
		if full {
			k = part(p.Now().Sub(scan), fillAfter, fillAfter+loginFill, easeOutQuint)
			if k < 1 {
				p.AnimationFrame()
			}
			if k <= 0 {
				return
			}
		}
		m.filled = true
		half := r.W / 2 * k
		grown := ui.Rect{X: r.X + r.W/2 - half, Y: r.Y + r.H/2 - half, W: 2 * half, H: 2 * half}
		p.Clip(grown, lerp(half, 14, k), func() { p.FillGradient(r, surface, 14) })
	})
}

// loginReveal uncovers a code that just came, from its top left corner to
// its bottom right, drawn over it.
func (a *app) loginRevealOver(tile ui.Element) {
	if a.motion != motionFull || !strings.HasSuffix(a.lm.scene, ":code") {
		return
	}
	start := a.lm.sceneAt
	tile.DrawOver(func(p *ui.Painter, r ui.Rect) {
		k := part(p.Now().Sub(start), 0, loginReveal, easeOutQuint)
		if k < 1 {
			p.AnimationFrame()
			if path := uncovered(r, (r.W+r.H)*k); path != nil {
				p.FillPath(path, white)
			}
		}
	})
}

// uncovered is the part of r beyond the line x+y = d, from r's corner.
func uncovered(r ui.Rect, d float32) *ui.Path {
	if d >= r.W+r.H {
		return nil
	}
	corners := [][2]float32{{0, 0}, {r.W, 0}, {r.W, r.H}, {0, r.H}}
	var pts [][2]float32
	beyond := func(q [2]float32) bool { return q[0]+q[1] >= d }
	for i, q := range corners {
		n := corners[(i+1)%4]
		if beyond(q) {
			pts = append(pts, q)
		}
		if beyond(q) != beyond(n) {
			t := (d - q[0] - q[1]) / (n[0] + n[1] - q[0] - q[1])
			pts = append(pts, [2]float32{lerp(q[0], n[0], t), lerp(q[1], n[1], t)})
		}
	}
	if len(pts) < 3 {
		return nil
	}
	path := &ui.Path{}
	path.MoveTo(r.X+pts[0][0], r.Y+pts[0][1])
	for _, q := range pts[1:] {
		path.LineTo(r.X+q[0], r.Y+q[1])
	}
	return path.Close()
}

// loginWentThrough begins the flood of a sign-in to the source id that went
// through, as prof. It reports whether the window's motion takes over from
// here, closing it or not: with full motion only.
func (a *app) loginWentThrough(id string, prof *music.Account) bool {
	if a.motion != motionFull {
		return false
	}
	name := id
	for _, s := range a.loginSources() {
		if s.id == id {
			name = s.name
		}
	}
	who, picture := name, ""
	if prof != nil {
		who, picture = cmp0(prof.Name, name), prof.ImageURL
	}
	from := float32(0)
	if a.lm.filled {
		from = 1
	}
	a.lm.done = loginDone{at: time.Now(), id: id, name: who, picture: picture, letter: firstLetter(name),
		color: a.sourceColor(id), out: id == accountSource() && a.lm.slot.W > 0, from: from}
	a.redraw()
	return true
}

func cmp0(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func firstLetter(s string) string {
	for _, r := range s {
		return string(r)
	}
	return ""
}

// loginLeaving is how far the window has left as the account flew out of
// it, from 0 to 1: it grows a little and fades, as passed through.
func (a *app) loginLeaving(now time.Time) float32 {
	if m := &a.lm; !m.mainLeft.IsZero() {
		return part(now.Sub(m.mainLeft), 0, doneGone, smoothstep01)
	}
	d := &a.lm.done
	if d.at.IsZero() || !d.out {
		return 0
	}
	return part(now.Sub(d.at), doneLeave, doneLeave+doneGone, smoothstep01)
}

func smoothstep01(t float32) float32 { return smoothstep(0, 1, t) }

// loginDoneView draws the flood of the sign-in gone through over the
// window, while it plays, and moves it on: the account off to the account
// row, the window closed or left on the account.
func (a *app) loginDoneView() {
	by(func() time.Time { return a.lm.done.at }, func(start time.Time) {
		if start.IsZero() {
			return
		}
		d := a.lm.done
		elapsed := loginElapsed(start, doneStays+doneGone)
		ui.Watch(func() int {
			g := elapsed()
			if d.out && g >= doneLeave+doneGone || !d.out && g >= doneStays+doneGone {
				return 2
			}
			if d.out && g >= doneLeave {
				return 1
			}
			return 0
		}, func(stage, _ int) {
			if stage == 0 || a.lm.done.at != start {
				return
			}
			if d.out && !a.accountFlying() && a.lm.done.pic.W > 0 {
				a.lm.fly = accountFlight{at: ui.Current().Now(), from: a.lm.done.pic, picture: d.picture, letter: firstLetter(d.name), color: d.color}
			}
			if stage == 2 {
				if d.out {
					a.growKeep("login").use = false
					a.lm.through = true
					a.login.open = false
				} else if d.id == music.NetEase {
					a.login.finished = false
				}
				a.pluginUI.login.open = false
				a.lm.done = loginDone{}
			}
			a.redraw()
		})
		panel := a.lm.panel
		pw, ph := float32(720), float32(500)
		if panel.W > 0 {
			pw, ph = panel.W, panel.H
		}
		cx, cy := pw/2+116, ph/2
		if t := a.lm.tile; t.W > 0 && panel.W > 0 {
			cx, cy = rectCenter(t)
			cx, cy = cx-panel.X, cy-panel.Y
		}

		reach := float32(math.Hypot(float64(max(cx, pw-cx)), float64(max(cy, ph-cy)))) + 8
		from := a.lm.tile.W / 2 * d.from
		radius := func() float32 { return lerp(from, reach, part(elapsed(), 0, doneFlood, easeInOutCubic)) }
		ui.Box().Key("login-flood-in").PassThrough(true).Style(fills, style.Radius(26), style.Overflow(style.Clip), ui.LiveOpacity(func() float32 {
			if d.out {
				return 1
			}
			return 1 - part(elapsed(), doneStays, doneStays+doneGone, smoothstep01)
		})).Children(func() {
			flood := ui.Box().Key("login-flood").PassThrough(true).Style(at(func() ui.Rect {
				r := radius()
				if r >= reach {
					return ui.Rect{W: pw, H: ph}
				}
				return ui.Rect{X: cx - r, Y: cy - r, W: 2 * r, H: 2 * r}
			}), style.Radius(func() float32 {
				if r := radius(); r < reach {
					return r
				}
				return 0
			}), style.Overflow(style.Clip))
			flood.DrawOver(func(p *ui.Painter, r ui.Rect) {
				g := p.Now().Sub(start)
				light := .16 * part(g, 0, 110*time.Millisecond, smoothstep01) * (1 - part(g, 320*time.Millisecond, doneFlood, smoothstep01))
				if light > 0 {
					in := max(r.W/2-11, 0)
					p.Border(ui.Rect{X: r.X + r.W/2 - in, Y: r.Y + r.H/2 - in, W: 2 * in, H: 2 * in}, white.Alpha(light), 18, in)
				}
			})
			flood.Children(func() {
				ui.Box().Style(at(func() ui.Rect {
					r := radius()
					if r >= reach {
						return ui.Rect{W: pw, H: ph}
					}
					return ui.Rect{X: r - cx, Y: r - cy, W: pw, H: ph}
				}), ui.GradientFill(colorSurface(d.color)), style.TextColor(white)).Children(func() { a.loginDoneFace(elapsed, cy, ph) })
			})
		})
	})
}

// loginDoneFace is what the flood shows: the source's letter as a large
// quiet mark, the account landing, a tick, and two lines.
func (a *app) loginDoneFace(g func() time.Duration, tileY, ph float32) {
	d := a.lm.done
	ms := time.Millisecond
	words := func() float32 { return 1 - part(g(), doneLeave, doneLeave+140*ms, smoothstep01) }
	mark := func() float32 { return part(g(), 220*ms, 620*ms, smoothstep01) * words() }
	for _, ring := range []float32{448, 340} {
		alpha := float32(.07)
		if ring == 340 {
			alpha = .13
		}
		b := ui.Box().Style(style.Position(style.Absolute), style.Right(78-ring/2), style.Top((ph-ring)/2), square(ring), style.Radius(ring/2), style.BorderWidth(1.5), style.BorderColor(white.Alpha(alpha)), centered, ui.LiveOpacity(mark), ui.LivePose(func() style.Transform {
			drift := 1 - part(g(), 140*ms, 940*ms, easeOutQuint)
			scale := float32(1)
			if ring == 340 {
				scale += .08 * drift
			}
			return style.Transform{X: 30 * drift, Scale: scale}
		}))
		if ring == 340 {
			b.Children(func() {
				ui.Text(d.letter).Style(style.FontSize(196), style.FontWeight(800), style.TextColor(white.Alpha(.1)))
			})
		}
	}
	landed := func() float32 { return part(g(), 200*ms, 640*ms, easeOutQuint) }
	ui.Row().Style(style.Position(style.Absolute), style.Left(280), style.Top(ph/2-47), style.Height(94), style.Gap(22), style.Align(style.Center)).Children(func() {
		pic := ui.Box().Key("login-done-pic").Style(square(94), style.Radius(94/2), style.Background(white), centered, style.Shrink(0), style.Shadow(func() []style.BoxShadow {
			k := landed()
			return []style.BoxShadow{{Y: lerp(30, 14, k), Blur: lerp(56, 30, k), Spread: -8, Color: style.RGBA(0, 0, 0, lerp(.2, .4, k))}}
		}), ui.LiveOpacity(now(func() float32 {
			if a.accountFlying() {
				return 0
			}
			return part(g(), 200*ms, 340*ms, smoothstep01)
		})), ui.LivePose(func() style.Transform {
			return style.Transform{Y: (tileY - ph/2) * (1 - part(g(), 200*ms, 640*ms, easeInOutCubic)), Scale: lerp(1.2, 1, landed())}
		}))
		ui.AfterFrame(func() {
			if b := pic.LayoutBounds(); b.W > 0 {
				a.lm.done.pic = ui.Rect{X: b.X + 3, Y: b.Y + 3, W: b.W - 6, H: b.H - 6}
			}
		})
		pic.Children(func() {
			a.accountPicture(d.picture, d.letter, d.color, 88)
			ping := func() float32 { return part(g(), 520*ms, 960*ms, linear) }
			ui.Box().Style(style.Position(style.Absolute), square(94), style.Radius(94/2), style.BorderWidth(1.5), style.BorderColor(white.Alpha(.5)), ui.LiveOpacity(func() float32 {
				if ping() == 0 {
					return 0
				}
				return 1 - ping()
			}), ui.LivePose(func() style.Transform { return style.Transform{Scale: lerp(1, 1.7, ping())} }))
			tick := func() float32 { return part(g(), 560*ms, 740*ms, easeOutQuint) * words() }
			ui.Box().Style(style.Position(style.Absolute), style.Right(-6), style.Bottom(-6), square(32), style.Radius(32/2), style.Background(d.color), centered, ui.LiveOpacity(tick), ui.LivePose(func() style.Transform { return style.Transform{Scale: lerp(.5, 1, tick())} })).Children(func() {
				ui.Box().Style(square(26), style.Radius(13), style.Background(white), centered).Children(func() { ui.Icon(iconCheck).Style(square(14), style.TextColor(d.color.Mix(style.RGB(0, 0, 0), .15))) })
			})
		})
		ui.Column().Style(style.Gap(2), style.MinWidth(0)).Children(func() {
			one := func() float32 { return part(g(), 250*ms, 530*ms, easeOutQuint) * words() }
			two := func() float32 { return part(g(), 290*ms, 610*ms, easeOutQuint) * words() }
			ui.Text("登录成功！").Style(style.FontSize(13), style.FontWeight(500), ui.LiveOpacity(one), style.Y(func() float32 { return 10 * (1 - one()) }))
			ui.Text(d.name).Style(style.FontSize(28), style.FontWeight(600), style.SingleLine(true), style.MaxWidth(280), ui.LiveOpacity(two), style.Y(func() float32 { return 12 * (1 - two()) }))
		})
	})
}

// accountPicture is an account's picture, round, size across, or its
// source's letter on its color where it has none. It asks for one size of
// the picture, whatever size it shows at, as it shrinks on its way.
func (a *app) accountPicture(url, letter string, color style.Color, size float32) {
	box := ui.Box().Style(square(size), style.Radius(size/2), style.Shrink(0), centered)
	if url == "" {
		box.Style(ui.GradientFill(colorSurface(color))).Children(func() { ui.Text(letter).Style(style.FontSize(size*.4), style.FontWeight(700), style.TextColor(white)) })
		return
	}
	box.Children(func() {
		pic := a.picture(coverOf{url: just(url), px: just(264)})
		in := nArtIn(func() bool { return pic.Get() != nil })
		box.Style(style.When(func() bool { return in.Get() < 1 }, style.Background(color)))
		artImage(pic.Get, size/2, in)
	})
}

// accountFlightView draws the account on its way to the account row, over
// all else, and the ring there as it lands.
func (a *app) accountFlightView() {
	m := &a.lm
	by(func() time.Time { return m.fly.at }, func(start time.Time) {
		if start.IsZero() {
			return
		}
		f := m.fly
		elapsed := loginElapsed(start, accountFly)
		t := func() float32 { return part(elapsed(), 0, accountFly, linear) }
		across := func() float32 { return easeInOutCubic(t()) }
		ui.Overlay(func() {
			fx, fy := rectCenter(f.from)
			ui.Box().Key("account-flight").PassThrough(true).Style(square(f.from.W), style.Position(style.Absolute), style.Left(fx-f.from.W/2), style.Top(fy-f.from.W/2), style.Radius(f.from.W/2), ui.LivePose(func() style.Transform {
				tx, ty := rectCenter(m.slot)
				return style.Transform{X: (tx - fx) * across(), Y: (ty - fy) * smoothstep01(t()), Scale: lerp(1, m.slot.W/f.from.W, across())}
			}), style.Shadow(func() []style.BoxShadow {
				k := across()
				return []style.BoxShadow{{Y: lerp(14, 4, k), Blur: lerp(30, 10, k), Spread: -8, Color: style.RGBA(0, 0, 0, .4*(1-k))}}
			}), style.BorderWidth(func() float32 { return 3 * (1 - across()) }), style.BorderColor(func() style.Color { return white.Alpha(1 - across()) })).Children(func() { a.accountPicture(f.picture, f.letter, f.color, f.from.W) })
		})
		ui.Watch(func() bool { return t() >= 1 }, func(done, _ bool) {
			if done && m.fly.at == start {
				m.landed, m.ringColor = ui.Current().Now(), f.color
				m.fly = accountFlight{}
				if f.then != nil {
					f.then()
				}
				a.redraw()
			}
		})
	})
	by(func() time.Time { return m.landed }, func(start time.Time) {
		if start.IsZero() {
			return
		}
		elapsed := loginElapsed(start, accountRing)
		ui.Overlay(func() {
			k := func() float32 { return part(elapsed(), 0, accountRing, easeOutQuint) }
			ui.Box().Key("account-landed").PassThrough(true).Style(at(func() ui.Rect { return m.slot }), style.Radius(m.slot.W/2), style.BorderWidth(2), style.BorderColor(m.ringColor.Alpha(.9)), ui.LiveOpacity(func() float32 { return 1 - k() }), ui.LivePose(func() style.Transform { return style.Transform{Scale: lerp(1, 2.6, k())} }))
		})
		ui.Watch(func() bool { return elapsed() >= accountRing }, func(done, _ bool) {
			if done {
				m.landed = time.Time{}
				a.redraw()
			}
		})
	})
}

// accountFlying reports whether an account is on its way to the account
// row, which hides its picture until it lands.
func (a *app) accountFlying() bool { return !a.lm.fly.at.IsZero() }

// makeMain makes the source of s the main one, and closes the window: it
// grows a little and fades as it does after a sign-in, while the account
// flies from its picture to the account row; the main window turns to the
// new source as it lands, a round of it growing out of the account row (the
// owner's one exception to that being for light and dark, 2026-12-21). 精简
// fades the window, then reveals; with no motion it switches and closes.
func (a *app) makeMain(s loginSource, button ui.Element) {
	c := ui.Current()
	change := func() {
		if err := a.setMainSource(s.id); err != nil {
			a.say("plugin", pluginError(err))
		}
	}
	reveal := func() {
		if a.lm.slot.W > 0 {
			a.revealChange(a.lm.slot, change)
		} else {
			change()
		}
	}
	m := &a.lm
	if a.motion == motionOff || !m.mainLeft.IsZero() || !m.fly.at.IsZero() {
		change()
		a.login.open = false
		return
	}
	m.mainLeft = c.Now()
	from := m.face
	if from.W == 0 {
		b := button.Bounds()
		size := min(b.H, float32(40))
		cx, cy := rectCenter(b)
		from = ui.Rect{X: cx - size/2, Y: cy - size/2, W: size, H: size}
	}
	if a.motion != motionFull || m.slot.W == 0 || from.W == 0 {
		m.mainThen = reveal
		return
	}
	picture, name := "", s.name
	if s.prof != nil {
		picture, name = s.prof.ImageURL, cmp0(s.prof.Name, s.name)
	}
	m.fly = accountFlight{at: c.Now(), from: from, picture: picture, letter: firstLetter(name), color: a.sourceColor(s.id), then: reveal}
}

// mainLeaving closes the window once it has left for 设为主平台.
func (a *app) mainLeaving() {
	m := &a.lm
	follow(func() time.Time { return m.mainLeft }, func(start, _ time.Time) {
		if start.IsZero() {
			return
		}
		ui.OnFrame(func(f ui.Frame) bool {
			if start != m.mainLeft {
				return false
			}
			if a.login.open && f.Now.Sub(start) < doneGone {
				return true
			}
			a.growKeep("login").use = false
			m.through = true
			a.login.open = false
			a.pluginUI.login.open = false
			then := m.mainThen
			m.mainLeft, m.mainThen = time.Time{}, nil
			if then != nil {
				then()
			}
			a.redraw()
			return false
		})
	})
}

// loginRowMoved slides a row of the login window's list to where it is
// now, from where it was, as the main source goes to the top.
func (a *app) loginRowMoved(row ui.Element, id string, at int, next map[string]int) {
	next[id] = at
	if was, ok := a.lm.rows[id]; ok && was != at && a.motion == motionFull {
		dy := ui.NewAnimated(float32((was-at)*loginRowStep), lensSlide)
		dy.Set(0)
		row.Style(ui.LivePose(ui.AnimatedPose{Y: dy}))
	}

}

// loginLens is the highlight under the row picked, which slides from one
// to the next, a bar of the source's color at its start.
func (a *app) loginLens(ink paneInk, list []loginSource) {
	to := func() float32 {
		for i, v := range list {
			if v.id == a.login.pick {
				return float32(i * loginRowStep)
			}
		}
		return -loginRowStep
	}
	y := eased(to, lensSlide)
	color := inkTo(func() style.Color { return a.sourceColor(a.login.pick) }, motionPage)
	ui.Box().Key("login-lens").PassThrough(true).Style(style.Position(style.Absolute), style.Left(0), style.Right(barLane), style.Height(52), style.Radius(14), style.Background(ink.press), style.Top(now(func() float32 {
		if a.motion == motionFull {
			return y.Get()
		}
		return to()
	})), style.When(now(func() bool { return to() < 0 }), style.Opacity(0))).Children(func() {
		ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(16), style.Width(3), style.Height(20), style.Radius(1.5), style.Background(now(func() style.Color {
			if a.motion == motionOff {
				return a.sourceColor(a.login.pick)
			}
			return color.Get()
		})))
	})
}

// accountSlot builds the picture of the account row, noting where it is for
// an account to fly to, and hides it while one is on its way.
func (a *app) accountSlot(picture func()) {
	slot := ui.Box().Style(square(26), style.Shrink(0), ui.LiveOpacity(now(func() float32 { return b2f(!a.accountFlying() && !a.lm.done.out) })))
	loginBounds(slot, &a.lm.slot)
	slot.Children(picture)
}

// scannedFace stands on the code's tile once it is scanned: who scanned it,
// or a phone where the service doesn't say, white on the source's color,
// or dark on the paling code with no motion.
func (a *app) scannedFace(picture, name string) {
	if a.motion == motionOff {
		a.scannedFaceOf(style.Hex("#1d1d1f"), picture, name)
		return
	}
	if a.motion != motionFull {
		a.scannedFaceOf(white, picture, name)
		return
	}
	t := loginElapsed(a.lm.scanAt, fillAfter+520*time.Millisecond)
	k := func() float32 { return part(t()-fillAfter, 120*time.Millisecond, 520*time.Millisecond, easeOutQuint) }
	ui.Column().Style(style.Align(style.Center), style.Gap(10), ui.LiveOpacity(k), ui.LivePose(func() style.Transform { return style.Transform{Y: 10 * (1 - k())} })).Children(func() { a.scannedFaceOf(white, picture, name) })
}

func (a *app) scannedFaceOf(ink style.Color, picture, name string) {
	if picture != "" {
		pic := a.picture(coverOf{url: just(picture), px: just(160)})
		ui.Show(func() bool { return pic.Get() != nil }, func() {
			box := ui.Box().Style(square(72), style.Radius(36), style.Shadow(style.BoxShadow{Y: 6, Blur: 16, Spread: -4, Color: style.RGBA(0, 0, 0, .3)}))
			if ink == white {
				box.Style(style.BorderWidth(2.5), style.BorderColor(white))
			}
			box.Children(func() { artImage(pic.Get, 36, nArtIn(func() bool { return pic.Get() != nil })) })
		})
	} else {
		ui.Box().Style(square(64), style.Radius(64/2), centered, style.Background(ink.Alpha(.14))).Children(func() { ui.Icon(iconPhone).Style(square(28), style.TextColor(ink)) })
	}
	if name != "" {
		ui.Text(name).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(ink), style.SingleLine(true), style.MaxWidth(180))
	}
}

// loginTilePop brings the code's tile in from a little smaller, as it first
// shows for a sign-in.
func (a *app) loginTilePop(tile ui.Element) {
	if a.motion != motionFull || a.lm.stays || (!strings.HasSuffix(a.lm.scene, ":code") && !strings.HasSuffix(a.lm.scene, ":waiting")) {
		return
	}
	t := loginElapsed(a.lm.sceneAt, loginRise)
	tile.Style(ui.LivePose(func() style.Transform {
		return style.Transform{Scale: lerp(.94, 1, part(t(), 0, loginRise, easeOutQuint))}
	}))
}

// loginElapsed follows a timed part of a scene only until its last frame.
func loginElapsed(start time.Time, end time.Duration) func() time.Duration {
	t := ui.NewSignal(ui.Current().Now().Sub(start))
	if t.Peek() < end {
		ui.OnFrame(func(f ui.Frame) bool { elapsed := f.Now.Sub(start); t.Set(elapsed); return elapsed < end })
	}
	return t.Get
}

func loginBounds(el ui.Element, r *ui.Rect) {
	ui.AfterFrame(func() {
		if b := el.LayoutBounds(); b.W > 0 {
			*r = b
		}
	})
}
