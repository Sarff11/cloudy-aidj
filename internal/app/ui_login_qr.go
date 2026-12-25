package app

import (
	"math"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"rsc.io/qr"
)

// The code's tile in the login window (#667): its modules are particles.
// While the code is on its way they turn as a cloud in the tile; as it comes
// each flies to its module, from the middle out, and becomes the square
// drawQR draws there, so that what waits to be scanned is the code as ever.
// Waiting, a wave leaves the source's mark in its middle, each module it
// passes swelling a little and taking a little of the source's color. Once
// scanned the modules gather to the middle and fade, as the color fills the
// tile; a code gone stale falls away as dust, the bottom row first.
//
// With 精简 motion the code waits as a shimmer and stands still once it
// comes; with none, nothing moves. A code a plugin answers as a picture has
// no modules, and comes as before.

const (
	cloudDots = 520              // the cloud's particles before a code comes
	cloudTurn = 18 * time.Second // its turn
	cloudTilt = 0.35             // its axis leaning towards the listener, in radians
	cloudSize = 0.36             // its radius, of the tile's side

	settleEach   = 640 * time.Millisecond // a particle's way to its module
	settleSpread = 560 * time.Millisecond // the last to leave after the first, the middle first
	settleJitter = 120 * time.Millisecond
	settleFade   = 120 * time.Millisecond // particles from no cloud showing, or those left over going
	settleEnd    = settleSpread + settleJitter + settleEach

	gatherEach   = 900 * time.Millisecond // a module's way to the middle, scanned
	gatherJitter = 150 * time.Millisecond
	gatherEnd    = gatherEach + gatherJitter
	fillAfter    = 700 * time.Millisecond // the color filling the tile, once gathered half way

	dustEach   = 900 * time.Millisecond // a module falling, the code stale
	dustSpread = 500 * time.Millisecond // the top row after the bottom one
	dustJitter = 200 * time.Millisecond
	dustEnd    = dustSpread + dustJitter + dustEach
	blowEnd    = dustEnd / 2 // a code blown away as another comes

	rippleSpeed = 5    // modules a second
	rippleWidth = 3    // modules
	ripplePause = 14   // modules from one wave to the next
	rippleGrow  = 0.15 // a module the wave passes, at most this much larger
	rippleTint  = 0.6  // and at most this much of the source's color

	qrPad   = 14 // the code's quiet zone in the tile
	qrFrame = 30 // frames a second for what turns slowly: the cloud, the wave
)

var qrInk = style.Hex("#141416")

// cloudDot is a particle's place in the cloud: round its axis, from its
// pole, out from its middle, and what tells it from the others.
type cloudDot struct{ theta, phi, r, k float32 }

// cloudDotOf is the ith particle, the same in every frame and every code.
func cloudDotOf(i int) cloudDot {
	h := uint64(i)*0x9e3779b97f4a7c15 + 0x6a09e667f3bcc909
	next := func() float32 {
		h += 0x9e3779b97f4a7c15
		z := h
		z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
		z = (z ^ z>>27) * 0x94d049bb133111eb
		z ^= z >> 31
		return float32(z>>40) / float32(1<<24)
	}
	u, v, w, k := next(), next(), next(), next()
	return cloudDot{
		theta: 2 * math.Pi * u,
		phi:   float32(math.Acos(float64(1 - 2*v))),
		r:     0.55 + 0.45*float32(math.Cbrt(float64(w))),
		k:     k,
	}
}

// qrGrid is where a code's modules fall in a tile.
type qrGrid struct {
	n              int
	x0, y0, cell   float32
	cx, cy, radius float32 // the tile's middle, and the cloud's radius
}

func gridIn(r ui.Rect, n int, pad float32) qrGrid {
	cell := (min(r.W, r.H) - 2*pad) / float32(n)
	return qrGrid{
		n: n, cell: cell,
		x0: r.X + (r.W-cell*float32(n))/2, y0: r.Y + (r.H-cell*float32(n))/2,
		cx: r.X + r.W/2, cy: r.Y + r.H/2, radius: cloudSize * min(r.W, r.H),
	}
}

// module is the square drawQR draws for the module at x, y.
func (g qrGrid) module(x, y int) ui.Rect {
	return ui.Rect{X: g.x0 + float32(x)*g.cell, Y: g.y0 + float32(y)*g.cell, W: g.cell + 0.3, H: g.cell + 0.3}
}

// qrModule is a dark module of a code, and the particle that becomes it.
type qrModule struct {
	x, y int
	d    float32 // from the code's middle, in modules
	dot  cloudDot
}

// qrLayout is a code's modules, the middle ones left to the source's mark
// (hole across, none if 0).
type qrLayout struct {
	code *qr.Code
	mods []qrModule
	hole int
	far  float32 // the farthest module from the middle
}

func layoutQR(code *qr.Code) *qrLayout {
	l := &qrLayout{code: code, hole: qrHole(code)}
	n := code.Size
	mid := float32(n-1) / 2
	lo, hi := (n-l.hole)/2, (n+l.hole)/2
	for y := range n {
		for x := range n {
			if !code.Black(x, y) || l.hole > 0 && x >= lo && x < hi && y >= lo && y < hi {
				continue
			}
			d := float32(math.Hypot(float64(float32(x)-mid), float64(float32(y)-mid)))
			l.mods = append(l.mods, qrModule{x: x, y: y, d: d, dot: cloudDotOf(len(l.mods))})
			l.far = max(l.far, d)
		}
	}
	return l
}

// qrHole is how many modules across the source's mark covers in the middle
// of code: about a fifth of its side, odd so that it sits in the middle, no
// more than 6% of its modules, which the code's error correction (qr.Q)
// makes up for. It is 0 where that would cover a part the code is found
// by: a finder, a timing line, an alignment pattern.
func qrHole(code *qr.Code) int {
	n := code.Size
	h := int(math.Round(float64(n)*0.2)) | 1
	for h > 1 && float32(h*h) > 0.06*float32(n*n) {
		h -= 2
	}
	if h < 3 || (n-17)%4 != 0 {
		return 0
	}
	lo, hi := (n-h)/2, (n+h)/2-1 // the modules covered, both ends in
	if lo <= 8 || hi >= n-9 {
		return 0 // the finders, the timing lines, the format
	}
	for _, a := range qrAlignment((n - 17) / 4) {
		for _, b := range qrAlignment((n - 17) / 4) {
			// Each pattern is 5 across about its middle.
			if a-2 <= hi && a+2 >= lo && b-2 <= hi && b+2 >= lo {
				return 0
			}
		}
	}
	return h
}

// qrAlignment is where a code of version v has its alignment patterns,
// along each side (the ones in the finders' corners included).
func qrAlignment(v int) []int {
	if v < 2 {
		return nil
	}
	n := v/7 + 2
	step := 26
	if v != 32 {
		step = (v*4 + n*2 + 1) / (n*2 - 2) * 2
	}
	out := make([]int, n)
	out[0] = 6
	for i, at := n-1, v*4+10; i > 0; i, at = i-1, at-step {
		out[i] = at
	}
	return out
}

// qrDot is how a module is drawn in a frame.
type qrDot struct {
	r      ui.Rect
	radius float32
	color  style.Color
}

// cloudAt is where the particle dot is in the cloud turned by spin, and how
// near the listener, from -1 to 1.
func cloudAt(dot cloudDot, spin float64, g qrGrid) (x, y, z float32) {
	az := float64(dot.theta) + spin
	sp, cp := math.Sincos(float64(dot.phi))
	sa, ca := math.Sincos(az)
	x0, y0, z0 := sp*ca, cp, sp*sa
	st, ct := math.Sincos(cloudTilt)
	y1, z1 := y0*ct-z0*st, y0*st+z0*ct
	r := float64(dot.r)
	return g.cx + float32(x0*r)*g.radius, g.cy + float32(y1*r)*g.radius, float32(z1)
}

// cloudDotAt is the particle dot as the cloud draws it: larger, brighter
// and nearer the source's color the nearer it is.
func cloudDotAt(dot cloudDot, spin float64, g qrGrid, color style.Color) qrDot {
	x, y, z := cloudAt(dot, spin, g)
	near := (z + 1) / 2
	size := lerp(1.5, 2.8, near)
	ink := qrInk.Mix(color, lerp(0.2, 0.75, dot.k)).Alpha(lerp(0.3, 0.95, near))
	return qrDot{r: ui.Rect{X: x - size/2, Y: y - size/2, W: size, H: size}, radius: size / 2, color: ink}
}

func spinAt(now time.Time) float64 {
	return 2 * math.Pi * float64(now.UnixMilli()%cloudTurn.Milliseconds()) / float64(cloudTurn.Milliseconds())
}

// settleAt is the module m t after its code came, its particle leaving the
// cloud turned by spin: at its place in the cloud at 0, the square drawQR
// draws once there (done). far is the farthest module from the middle.
func settleAt(m qrModule, g qrGrid, spin float64, t time.Duration, far float32, color style.Color) (qrDot, bool) {
	wait := settleJitter * time.Duration(m.dot.k*1000) / 1000
	if far > 0 {
		wait += time.Duration(float32(settleSpread) * m.d / far)
	}
	k := part(t, wait, wait+settleEach, linear)
	to := g.module(m.x, m.y)
	if k >= 1 {
		return qrDot{r: to, color: qrInk}, true
	}
	from := cloudDotAt(m.dot, spin, g, color)
	e := easeInOutCubic(k)
	r := lerpRect(from.r, to, e)
	square := smoothstep(0.7, 1, k)
	return qrDot{r: r, radius: lerp(r.W/2, 0, square), color: from.color.Mix(qrInk, e)}, false
}

// gatherAt is the module m t after its code was scanned: floating to the
// middle, smaller and fading.
func gatherAt(m qrModule, g qrGrid, t time.Duration) (qrDot, bool) {
	wait := gatherJitter * time.Duration(m.dot.k*1000) / 1000
	k := part(t, wait, wait+gatherEach, linear)
	if k >= 1 {
		return qrDot{}, false
	}
	at := g.module(m.x, m.y)
	e := k * k * k
	x, y := rectCenter(at)
	x, y = lerp(x, g.cx, e), lerp(y, g.cy, e)-8*float32(math.Sin(math.Pi*float64(k)))
	size := at.W * lerp(1, 0.25, e)
	return qrDot{r: ui.Rect{X: x - size/2, Y: y - size/2, W: size, H: size}, radius: size / 2 * smoothstep(0, 0.4, k),
		color: qrInk.Alpha(1 - smoothstep(0.35, 1, k))}, true
}

// dustAt is the module m t after its code went stale, falling as dust, the
// bottom row first; fast blows it away twice as fast, for a new code.
func dustAt(m qrModule, g qrGrid, t time.Duration, fast bool) (qrDot, bool) {
	if fast {
		t *= 2
	}
	up := float32(g.n-1-m.y) / float32(max(g.n-1, 1))
	wait := time.Duration(float32(dustSpread)*up) + dustJitter*time.Duration(m.dot.k*1000)/1000
	k := part(t, wait, wait+dustEach, linear)
	if k >= 1 {
		return qrDot{}, false
	}
	at := g.module(m.x, m.y)
	x, y := rectCenter(at)
	x += (m.dot.k - 0.5) * 14 * k
	y += 46 * k * k
	size := at.W * lerp(1, 0.45, k)
	return qrDot{r: ui.Rect{X: x - size/2, Y: y - size/2, W: size, H: size}, radius: size / 2 * smoothstep(0, 0.3, k),
		color: qrInk.Alpha(1 - smoothstep(0.2, 1, k))}, true
}

// rippleAt is how much the wave swells a module d from the middle, t into
// the waiting: 0 where no wave is, up to 1 at a wave's crest.
func rippleAt(d float32, t time.Duration) float32 {
	ph := float32(math.Mod(t.Seconds()*rippleSpeed-float64(d), ripplePause))
	if ph < 0 {
		ph += ripplePause
	}
	if ph <= 0 || ph >= rippleWidth {
		return 0
	}
	return float32(math.Sin(float64(ph) / rippleWidth * math.Pi))
}

// rippledAt is the module m as the wave of w leaves it: drawQR's square,
// as it is where w is 0.
func rippledAt(m qrModule, g qrGrid, w float32, color style.Color) qrDot {
	at := g.module(m.x, m.y)
	if w <= 0 {
		return qrDot{r: at, color: qrInk}
	}
	s := 1 + rippleGrow*w
	x, y := rectCenter(at)
	return qrDot{r: ui.Rect{X: x - at.W*s/2, Y: y - at.H*s/2, W: at.W * s, H: at.H * s}, radius: at.W * 0.2 * w,
		color: qrInk.Mix(color, rippleTint*w)}
}

// qrTileState is what the tile keeps from frame to frame: the code shown,
// since when, and what became of it.
type qrTileState struct {
	lay       *qrLayout
	at        time.Time // the code came, its particles leaving the cloud
	fromCloud bool      // from the cloud, seen turning
	state     string    // waiting, code, scanned or stale
	stateAt   time.Time
	old       *qrLayout // a code blown away, as this one came or another way to sign in was picked
	oldAt     time.Time // since when
}

// qrTile draws the code of the source id on its tile, whatever stands on
// it: the cloud while it comes (or a shimmer), the code as it settles and
// waits with the source's mark in its middle, and what becomes of it,
// scanned or stale. A code that never came draws nothing, failed.
func (a *app) qrTile(id, name string, code *qr.Code, scanned, failed bool) {
	q := &a.lm.qr
	now := ui.Current().Now()
	state := "code"
	switch {
	case scanned:
		state = "scanned"
	case failed:
		state = "stale"
	case code == nil:
		state = "waiting"
	}
	full := a.motion == motionFull
	blowing := q.old != nil && now.Before(q.oldAt.Add(blowEnd))
	if code == nil {
		if q.lay != nil && q.state == "code" && full && a.lm.within {
			// Another way to sign in was picked.
			q.old, q.oldAt = q.lay, now
		} else if !blowing || !a.lm.within {
			q.old = nil
		}
		q.lay = nil
	} else if q.lay == nil || q.lay.code != code {
		switch {
		case q.lay != nil && full && state == "code":
			q.old, q.oldAt, q.at, q.fromCloud = q.lay, now, now.Add(blowEnd), false
		case q.lay == nil && full && blowing:
			q.at, q.fromCloud = q.oldAt.Add(blowEnd), true
		default:
			q.old, q.at, q.fromCloud = nil, now, q.state == "waiting" && full
		}
		q.lay = layoutQR(code)
	}
	if state != q.state {
		q.state, q.stateAt = state, now
	}
	if code == nil && state != "waiting" {
		return // none came: signed in at once, or failed
	}
	layer := ui.Box().Key("login-qr").Style(fills)
	if !full {
		switch {
		case code == nil:
			// On white whatever the appearance, as the code is.
			s := shimmer{base: style.RGBA(0, 0, 0, 0.08), sheen: style.RGBA(0, 0, 0, 0.03)}.in()
			qrSkeleton(s, qrPad).Style(fills)
		default:
			lay := q.lay
			if state != "code" {
				layer.Style(style.Opacity(0.12))
			}
			if a.lm.filled {
				layer.Style(style.Opacity(0))
			}
			layer.Draw(func(p *ui.Painter, r ui.Rect) { drawLayout(p, r, lay) })
			if state == "code" {
				a.qrMark(id, name, lay, just(float32(1)))
			}
		}
		return
	}
	color := a.sourceColor(id)
	lay, old, oldAt, at, fromCloud, stateAt := q.lay, q.old, q.oldAt, q.at, q.fromCloud, q.stateAt
	layer.Draw(func(p *ui.Painter, r ui.Rect) {
		now := p.Now()
		spin := spinAt(now)
		fill := func(d qrDot) { p.Fill(d.r, d.color, d.radius) }
		// The code before, blown away.
		blown := time.Duration(blowEnd)
		if old != nil {
			blown = now.Sub(oldAt)
		}
		blow := func() {
			og := gridIn(r, old.code.Size, qrPad)
			for _, m := range old.mods {
				if d, ok := dustAt(m, og, blown, true); ok {
					fill(d)
				}
			}
			p.AnimationFrame()
		}
		cloud := func() {
			g := gridIn(r, 25, qrPad)
			seen := part(blown, 0, blowEnd, linear)
			for i := range cloudDots {
				d := cloudDotAt(cloudDotOf(i), spin, g, color)
				d.color = d.color.Alpha(seen)
				fill(d)
			}
		}
		if lay == nil {
			cloud()
			if blown < blowEnd {
				blow()
				return
			}
			p.AnimationFrameRate(qrFrame)
			return
		}
		g := gridIn(r, lay.code.Size, qrPad)
		switch state {
		case "scanned", "stale":
			t, moving := now.Sub(stateAt), false
			for _, m := range lay.mods {
				var d qrDot
				var ok bool
				if state == "scanned" {
					d, ok = gatherAt(m, g, t)
				} else {
					d, ok = dustAt(m, g, t, false)
				}
				if ok {
					fill(d)
					moving = true
				}
			}
			if moving {
				p.AnimationFrame()
			}
			return
		}
		if now.Before(at) {
			if fromCloud {
				cloud()
			}
			if old != nil {
				blow()
			} else {
				// No code before this one: it came by the window's clock,
				// a little after the time of the frame drawn.
				p.AnimationFrame()
			}
			return
		}
		t := now.Sub(at)
		if t < settleEnd {
			seen := float32(1)
			if !fromCloud {
				seen = part(t, 0, settleFade, linear)
			}
			for i, m := range lay.mods {
				d, done := settleAt(m, g, spin, t, lay.far, color)
				if !done && (i >= cloudDots || !fromCloud) {
					d.color = d.color.Alpha(seen)
				}
				fill(d)
			}
			if gone := 1 - part(t, 0, settleFade*2, linear); fromCloud && gone > 0 {
				for i := len(lay.mods); i < cloudDots; i++ {
					d := cloudDotAt(cloudDotOf(i), spin, g, color)
					d.color = d.color.Alpha(gone)
					fill(d)
				}
			}
			p.AnimationFrame()
			return
		}
		if a.win != nil && !a.win.IsFocused() {
			drawLayout(p, r, lay)
			return
		}
		wave := t - settleEnd
		for _, m := range lay.mods {
			fill(rippledAt(m, g, rippleAt(m.d, wave), color))
		}
		p.AnimationFrameRate(qrFrame)
	})
	if old != nil && state != "scanned" && state != "stale" {
		elapsed := loginElapsed(oldAt, 200*time.Millisecond)
		a.qrMark(id, name, old, func() float32 { return 1 - part(elapsed(), 0, 200*time.Millisecond, linear) })
	}
	if state == "code" {
		elapsed := loginElapsed(at, settleEnd+200*time.Millisecond)
		a.qrMark(id, name, lay, func() float32 {
			return part(elapsed(), settleEnd-200*time.Millisecond, settleEnd+200*time.Millisecond, easeOutQuint)
		})
	}

}

// drawLayout draws a code as drawQR does, its middle left to the source's
// mark.
func drawLayout(p *ui.Painter, r ui.Rect, lay *qrLayout) {
	g := gridIn(r, lay.code.Size, qrPad)
	for _, m := range lay.mods {
		p.Fill(g.module(m.x, m.y), qrInk, 0)
	}
}

// qrMark is the source's mark in the middle of its code, shown by k.
func (a *app) qrMark(id, name string, lay *qrLayout, k func() float32) {
	if lay == nil || lay.hole == 0 {
		return
	}
	g := gridIn(ui.Rect{W: 212, H: 212}, lay.code.Size, qrPad)
	size := float32(lay.hole) * g.cell * .86
	ui.Box().PassThrough(true).Style(fills, centered).Children(func() {
		ui.Box().Style(ui.LiveOpacity(k), ui.LivePose(func() style.Transform { return style.Transform{Scale: lerp(.6, 1, k())} })).Children(func() { a.sourceMark(id, name, size) })
	})
}
