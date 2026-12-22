package app

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/legacy/ui"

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
	neteaseColor = ui.RGB(229, 72, 77)
	neutralColor = ui.RGB(93, 93, 102)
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
	ringColor ui.Color
}

// loginDone is a sign-in that went through, from at.
type loginDone struct {
	at              time.Time
	id, name        string
	picture, letter string
	color           ui.Color
	out             bool    // the account leaves the window for the account row
	from            float32 // how far round the color was already, in the tile
	pic             ui.Rect // where the account landed in the window
}

// accountFlight is an account on its way to the account row.
type accountFlight struct {
	at              time.Time
	from            ui.Rect
	picture, letter string
	color           ui.Color
	then            func() // what happens as it lands
}

// sourceColor is the color of the source id: NetEase's red, or what the
// plugin's manifest names, or a quiet grey.
func (a *app) sourceColor(id string) ui.Color {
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
func hexColor(s string) (ui.Color, bool) {
	s, ok := strings.CutPrefix(strings.TrimSpace(s), "#")
	if !ok || len(s) != 6 {
		return ui.Color{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return ui.Color{}, false
	}
	return ui.RGB(uint8(v>>16), uint8(v>>8), uint8(v)), true
}

// colorSurface is the face of a source's color: lighter at its top left,
// darker at its bottom right, in the same hue.
func colorSurface(c ui.Color) ui.LinearGradient {
	return ui.LinearGradient{From: c.Mix(white, 0.16), To: c.Mix(ui.RGB(0, 0, 0), 0.24), Angle: 135, Oklab: true}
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
func (a *app) loginSee(c *ui.Context, side ui.Element, scene string) {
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
		a.loginRiseIn(c, side)
	}
}

// loginRiseIn has el come in with the scene.
func (a *app) loginRiseIn(c *ui.Context, el ui.Element) {
	m := &a.lm
	t := c.Now().Sub(m.sceneAt)
	if m.sceneAt.IsZero() || t >= loginRise {
		return
	}
	k := part(t, 0, loginRise, easeOutQuint)
	el.Opacity(k)
	if a.motion == motionFull {
		el.Translate(0, 6*(1-k))
	}
	c.AnimationFrame()
}

// loginTint washes the window in the color of the source picked, from its
// top right corner, the color moving over as another is picked.
func (a *app) loginTint(c *ui.Context, id string) {
	tint := ui.Box(c.Key("login-tint")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(26).PassThrough()
	color := a.sourceColor(id).Alpha(0.2)
	if a.motion != motionOff {
		color = tint.AnimateColor("tint", color, motionPage)
	}
	tint.LinearGradient(ui.LinearGradient{From: color, To: color.Alpha(0), Angle: 225, End: 0.62})
}

// loginTileMotion moves the code's tile: it notes where the tile is, for
// the flood, and while scanned fills it with the source's color from its
// middle, under what stands on it, once the modules gathered half way.
func (a *app) loginTileMotion(c *ui.Context, tile ui.Element, id string, scanned bool) {
	m := &a.lm
	m.tile = tile.Bounds()
	if !scanned || a.motion == motionOff {
		return
	}
	surface := colorSurface(a.sourceColor(id))
	k := float32(1)
	if a.motion == motionFull {
		k = part(c.Now().Sub(m.scanAt), fillAfter, fillAfter+loginFill, easeOutQuint)
		if k < 1 {
			c.AnimationFrame()
		}
		if k <= 0 {
			return
		}
	}
	m.filled = true
	ui.Box(c.Key("login-fill")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
		half := r.W / 2 * k
		grown := ui.Rect{X: r.X + r.W/2 - half, Y: r.Y + r.H/2 - half, W: 2 * half, H: 2 * half}
		p.Clip(grown, lerp(half, 14, k), func() { p.FillGradient(r, surface, 14) })
	})
}

// loginReveal uncovers a code that just came, from its top left corner to
// its bottom right, drawn over it.
func (a *app) loginRevealOver(c *ui.Context, tile ui.Element) {
	t := c.Now().Sub(a.lm.sceneAt)
	if a.motion != motionFull || !strings.HasSuffix(a.lm.scene, ":code") || t >= loginReveal {
		return
	}
	k := part(t, 0, loginReveal, easeOutQuint)
	c.AnimationFrame()
	tile.DrawOver(func(p *ui.Painter, r ui.Rect) {
		// What is not yet uncovered: beyond the line x+y = d.
		d := (r.W + r.H) * k
		path := uncovered(r, d)
		if path != nil {
			p.FillPath(path, white)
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
func (a *app) loginDoneView(c *ui.Context) {
	d := &a.lm.done
	if d.at.IsZero() {
		return
	}
	now := c.Now()
	g := now.Sub(d.at)
	c.AnimationFrame()
	if d.out && g >= doneLeave && a.lm.fly.at.IsZero() && d.pic.W > 0 {
		a.lm.fly = accountFlight{at: now, from: d.pic, picture: d.picture, letter: firstLetter(d.name), color: d.color}
	}
	switch {
	case d.out && g >= doneLeave+doneGone:
		// Faded: the window closes as it is, not back into what opened it.
		a.growKeep("login").use = false
		a.lm.through = true
		a.login.open = false
		a.pluginUI.login.open = false
		a.lm.done = loginDone{}
		return
	case !d.out && g >= doneStays+doneGone:
		// The color gone, the window stays, on the account.
		a.pluginUI.login.open = false
		if d.id == music.NetEase {
			a.login.finished = false
		}
		a.lm.done = loginDone{}
		return
	}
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
	front := part(g, 0, doneFlood, easeInOutCubic)
	reach := float32(math.Hypot(float64(max(cx, pw-cx)), float64(max(cy, ph-cy)))) + 8
	start := a.lm.tile.W / 2 * d.from
	rad := lerp(start, reach, front)
	shown := float32(1)
	if !d.out {
		shown = 1 - part(g, doneStays, doneStays+doneGone, smoothstep01)
	}
	words := 1 - part(g, doneLeave, doneLeave+140*time.Millisecond, smoothstep01)
	light := 0.16 * part(g, 0, 110*time.Millisecond, smoothstep01) * (1 - part(g, 320*time.Millisecond, doneFlood, smoothstep01))

	// The round grows in the window's own corners, which hold it as it
	// reaches them: never a square corner for a frame.
	corners := ui.Box(c.Key("login-flood-in")).Absolute().Left(0).Top(0).Size(pw, ph).Radius(26).Clip().PassThrough().Opacity(shown)
	left, top := cx-rad, cy-rad
	if front >= 1 {
		left, top = 0, 0
	}
	corners.Children(func() {
		flood := ui.Box(c.Key("login-flood")).Absolute().PassThrough()
		if front >= 1 {
			flood.Left(0).Top(0).Size(pw, ph)
		} else {
			flood.Left(left).Top(top).Size(2*rad, 2*rad).Radius(rad).Clip()
		}
		flood.DrawOver(func(p *ui.Painter, r ui.Rect) {
			if light <= 0 || front >= 1 {
				return
			}
			in := max(rad-11, 0)
			p.Stroke(ui.Rect{X: r.X + r.W/2 - in, Y: r.Y + r.H/2 - in, W: 2 * in, H: 2 * in}, white.Alpha(light), in, 18)
		})
		flood.Children(func() {
			ui.Box(c).Absolute().Left(-left).Top(-top).Size(pw, ph).LinearGradient(colorSurface(d.color)).TextColor(white).Children(func() {
				a.loginDoneFace(c, g, words, cy, ph)
			})
		})
	})
}

// loginDoneFace is what the flood shows: the source's letter as a large
// quiet mark, the account landing, a tick, and two lines.
func (a *app) loginDoneFace(c *ui.Context, g time.Duration, words, tileY, ph float32) {
	d := &a.lm.done
	ms := time.Millisecond
	mark := part(g, 220*ms, 620*ms, smoothstep01) * words
	drift := 1 - part(g, 140*ms, 940*ms, easeOutQuint)
	ring := float32(340)
	ui.Box(c).Absolute().Right(-92-54).Top(ph/2-ring/2-54).Size(ring+108, ring+108).Radius((ring+108)/2).
		Border(1.5, white.Alpha(0.07)).Opacity(mark).Translate(30*drift, 0)
	ui.Box(c).Absolute().Right(-92).Top(ph/2-ring/2).Size(ring, ring).Radius(ring/2).Border(1.5, white.Alpha(0.13)).Center().
		Opacity(mark).Translate(30*drift, 0).Scale(lerp(1, 1.08, drift), lerp(1, 1.08, drift)).Children(func() {
		ui.Text(c, d.letter).FontSize(196).FontWeight(800).TextColor(white.Alpha(0.1))
	})

	landed := part(g, 200*ms, 640*ms, easeOutQuint)
	lift := 1 - part(g, 200*ms, 640*ms, easeInOutCubic)
	seen := part(g, 200*ms, 340*ms, smoothstep01)
	if !a.lm.fly.at.IsZero() {
		seen = 0 // it flies on its own now
	}
	ui.Row(c).Absolute().Left(280).Top(ph/2 - 47).Height(94).Gap(22).AlignItems(ui.Center).Children(func() {
		size := float32(94)
		pic := ui.Box(c.Key("login-done-pic")).Size(size, size).Radius(size/2).Background(white).Center().Shrink(0).
			Shadow(0, lerp(30, 14, landed), lerp(56, 30, landed), -8, ui.RGBA(0, 0, 0, lerp(0.2, 0.4, landed))).
			Opacity(seen).Translate(0, (tileY-ph/2)*lift).Scale(lerp(1.2, 1, landed), lerp(1.2, 1, landed))
		if b := pic.Bounds(); b.W > 0 {
			d.pic = ui.Rect{X: b.X + 3, Y: b.Y + 3, W: b.W - 6, H: b.H - 6}
		}
		pic.Children(func() {
			a.accountPicture(c, d.picture, d.letter, d.color, size-6)
			ping := part(g, 520*ms, 960*ms, linear)
			if ping > 0 && ping < 1 {
				s := lerp(1, 1.7, ping)
				ui.Box(c).Absolute().Size(size, size).Radius(size/2).Border(1.5, white.Alpha((1-ping)*0.5)).Scale(s, s)
			}
			tick := part(g, 560*ms, 740*ms, easeOutQuint) * words
			t := float32(32)
			ui.Box(c).Absolute().Right(-6).Bottom(-6).Size(t, t).Radius(t/2).Background(d.color).Center().
				Opacity(tick).Scale(lerp(0.5, 1, tick), lerp(0.5, 1, tick)).Children(func() {
				ui.Box(c).Size(t-6, t-6).Radius((t - 6) / 2).Background(white).Center().Children(func() {
					ui.Icon(c, iconCheck).Size(14, 14).TextColor(d.color.Mix(ui.RGB(0, 0, 0), 0.15))
				})
			})
		})
		one, two := part(g, 250*ms, 530*ms, easeOutQuint)*words, part(g, 290*ms, 610*ms, easeOutQuint)*words
		ui.Column(c).Gap(2).MinWidth(0).Children(func() {
			ui.Text(c, "登录成功！").FontSize(13).FontWeight(500).Opacity(one).Translate(0, 10*(1-one))
			ui.Text(c, d.name).FontSize(28).FontWeight(600).SingleLine().MaxWidth(280).Opacity(two).Translate(0, 12*(1-two))
		})
	})
}

// accountPicture is an account's picture, round, size across, or its
// source's letter on its color where it has none. It asks for one size of
// the picture, whatever size it shows at, as it shrinks on its way.
func (a *app) accountPicture(c *ui.Context, url, letter string, color ui.Color, size float32) {
	box := ui.Box(c).Size(size, size).Radius(size / 2).Shrink(0).Center()
	if url == "" {
		box.LinearGradient(colorSurface(color)).Children(func() {
			ui.Text(c, letter).FontSize(size * 0.4).FontWeight(700).TextColor(white)
		})
		return
	}
	bmp := bitmap(a.art.get(sizedImage(url, 264), false))
	in := artIn(box, bmp)
	if in < 1 {
		box.Background(color)
	}
	box.Children(func() { artImage(c, bmp, size/2, in) })
}

// accountFlightView draws the account on its way to the account row, over
// all else, and the ring there as it lands.
func (a *app) accountFlightView(c *ui.Context) {
	m := &a.lm
	now := c.Now()
	ringing := !m.landed.IsZero() && now.Sub(m.landed) < accountRing
	if m.fly.at.IsZero() && !ringing {
		return
	}
	c.AnimationFrame()
	ui.Overlay(c, func() {
		if f := &m.fly; !f.at.IsZero() {
			t := clamp01(float32(now.Sub(f.at)) / float32(accountFly))
			across, down := easeInOutCubic(t), smoothstep(0, 1, t)
			fx, fy := rectCenter(f.from)
			tx, ty := rectCenter(m.slot)
			size := lerp(f.from.W, m.slot.W, across)
			x, y := lerp(fx, tx, across), lerp(fy, ty, down)
			ui.Box(c.Key("account-flight")).Absolute().Left(x-size/2).Top(y-size/2).Size(size, size).Radius(size/2).PassThrough().
				Shadow(0, lerp(14, 4, across), lerp(30, 10, across), -8, ui.RGBA(0, 0, 0, 0.4*(1-across))).
				Border(3*(1-across), white.Alpha(1-across)).Children(func() {
				a.accountPicture(c, f.picture, f.letter, f.color, size)
			})
			if t >= 1 {
				m.landed, m.ringColor = now, f.color
				then := f.then
				*f = accountFlight{}
				if then != nil {
					then()
				}
			}
		}
		if !m.landed.IsZero() && now.Sub(m.landed) < accountRing {
			k := easeOutQuint(float32(now.Sub(m.landed)) / float32(accountRing))
			s := m.slot.W * lerp(1, 2.6, k)
			cx, cy := rectCenter(m.slot)
			ui.Box(c.Key("account-landed")).Absolute().Left(cx-s/2).Top(cy-s/2).Size(s, s).Radius(s/2).PassThrough().
				Border(2, m.ringColor.Alpha(0.9*(1-k)))
		}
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
func (a *app) makeMain(c *ui.Context, s loginSource, button ui.Element) {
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
func (a *app) mainLeaving(c *ui.Context) {
	m := &a.lm
	if m.mainLeft.IsZero() {
		return
	}
	if a.login.open && c.Now().Sub(m.mainLeft) < doneGone {
		c.AnimationFrame()
		return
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
}

// loginRowMoved slides a row of the login window's list to where it is
// now, from where it was, as the main source goes to the top.
func (a *app) loginRowMoved(row ui.Element, id string, at int, next map[string]int) {
	next[id] = at
	was, ok := a.lm.rows[id]
	if ok && was != at && a.motion == motionFull {
		row.Jump("dy", float32((was-at)*loginRowStep))
	}
	if dy := row.AnimateTo("dy", 0, lensSlide); dy != 0 {
		row.Translate(0, dy)
	}
}

// loginLens is the highlight under the row picked, which slides from one
// to the next, a bar of the source's color at its start.
func (a *app) loginLens(c *ui.Context, ink paneInk, at int, id string) {
	if at < 0 {
		return
	}
	lens := ui.Box(c.Key("login-lens")).Absolute().Left(0).Right(0).Height(52).Radius(14).PassThrough().Background(ink.press)
	y := float32(at * loginRowStep)
	if a.motion == motionFull {
		y = lens.AnimateTo("y", y, lensSlide)
	}
	color := a.sourceColor(id)
	if a.motion != motionOff {
		color = lens.AnimateColor("bar", color, motionPage)
	}
	bar := float32(3)
	lens.Top(y).Children(func() {
		ui.Box(c).Absolute().Left(0).Top(16).Size(bar, 20).Radius(bar / 2).Background(color)
	})
}

// accountSlot builds the picture of the account row, noting where it is for
// an account to fly to, and hides it while one is on its way.
func (a *app) accountSlot(c *ui.Context, picture func()) {
	slot := ui.Box(c).Size(26, 26).Shrink(0)
	if b := slot.Bounds(); b.W > 0 {
		a.lm.slot = b
	}
	if a.accountFlying() || a.lm.done.out {
		slot.Opacity(0)
	}
	slot.Children(picture)
}

// scannedFace stands on the code's tile once it is scanned: who scanned it,
// or a phone where the service doesn't say, white on the source's color,
// or dark on the paling code with no motion.
func (a *app) scannedFace(c *ui.Context, picture, name string) {
	ink := ui.Hex("#1d1d1f")
	if a.lm.filled {
		ink = white
	}
	if a.motion == motionFull {
		// It floats up as the color fills the tile, the code gathered.
		if !a.lm.filled {
			return
		}
		t := c.Now().Sub(a.lm.scanAt) - fillAfter
		k := part(t, 120*time.Millisecond, 520*time.Millisecond, easeOutQuint)
		if k < 1 {
			c.AnimationFrame()
			ui.Column(c).AlignItems(ui.Center).Gap(10).Opacity(k).Translate(0, 10*(1-k)).Children(func() {
				a.scannedFaceOf(c, ink, picture, name)
			})
			return
		}
	}
	a.scannedFaceOf(c, ink, picture, name)
}

func (a *app) scannedFaceOf(c *ui.Context, ink ui.Color, picture, name string) {
	if picture != "" {
		if bmp := bitmap(a.art.get(sizedImage(picture, 160), false)); bmp != nil {
			pic := ui.Box(c).Size(72, 72).Radius(36).Shadow(0, 6, 16, -4, ui.RGBA(0, 0, 0, 0.3))
			if a.lm.filled {
				pic.Border(2.5, white)
			}
			in := artIn(pic, bmp)
			pic.Children(func() { artImage(c, bmp, 36, in) })
		}
	} else {
		ui.Box(c).Size(64, 64).Radius(64 / 2).Center().Background(ink.Alpha(0.14)).Children(func() {
			ui.Icon(c, iconPhone).Size(28, 28).TextColor(ink)
		})
	}
	if name != "" {
		ui.Text(c, name).FontSize(14).FontWeight(600).TextColor(ink).SingleLine().MaxWidth(180)
	}
}

// loginTilePop brings the code's tile in from a little smaller, as it first
// shows for a sign-in.
func (a *app) loginTilePop(c *ui.Context, tile ui.Element) {
	t := c.Now().Sub(a.lm.sceneAt)
	if a.motion != motionFull || a.lm.stays || t >= loginRise || !strings.HasSuffix(a.lm.scene, ":code") && !strings.HasSuffix(a.lm.scene, ":waiting") {
		return
	}
	s := lerp(0.94, 1, part(t, 0, loginRise, easeOutQuint))
	tile.Scale(s, s)
}
