package app

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

// How things move across the app: three speeds, for one hand. What follows
// the pointer is on a spring, which keeps going as it is turned; the rest are
// on a curve that ends at rest, for nothing to land with speed left, overshoot
// what it lands on, or creep over its last pixels one at a time.
var (
	motionEase = ui.CubicBezier(0.22, 0.8, 0.24, 1)
	motionFast = ui.Animation{Spring: ui.SpringOptions{Duration: 200 * time.Millisecond}} // what follows the pointer
	motionPane = ui.Animation{Duration: 280 * time.Millisecond, Ease: motionEase}         // what comes over the app
	motionPage = ui.Animation{Duration: 340 * time.Millisecond, Ease: motionEase}         // what changes the view
)

// How much the app moves (settings.Motion).
const (
	motionOff = iota
	motionLite
	motionFull
)

// motionLevel is how much the app moves: not at all while the system asks
// for less motion.
func (a *app) motionLevel() int {
	still := a.wc != nil && ui.Untrack(func() bool { return a.wc.Preferences().ReduceMotion })
	switch {
	case still || a.settings.Motion == "off":
		return motionOff
	case a.settings.Motion == "lite":
		return motionLite
	}
	return motionFull
}

// A flightSpot is where what stays through Now Playing opening is, and how it
// looks there: in the bar it grows out of, and in the view it grows into.
type flightSpot struct {
	cover, title, scrub, play ui.Element
	radius                    float32         // of the cover
	pose                      func() discPose // how the cover stands now, if it moves
	track, fill, smoke        func() s.Color  // of the progress
}

// A discPose is how Now Playing's cover stands: tilted by the pointer, with a
// glare over it, and smaller while paused.
type discPose struct {
	tilt, glare  ui.Point
	shine, scale float32
}

func (sp *flightSpot) stands() discPose {
	if sp.pose == nil {
		return discPose{scale: 1}
	}
	return sp.pose()
}

// lerpRect is the rectangle k of the way from a to b.
func lerpRect(a, b ui.Rect, k float32) ui.Rect {
	return ui.Rect{X: lerp(a.X, b.X, k), Y: lerp(a.Y, b.Y, k), W: lerp(a.W, b.W, k), H: lerp(a.H, b.H, k)}
}

// easeRange is 0 up to from and 1 from to, smoothly between.
func easeRange(k, from, to float32) float32 {
	t := clamp01((k - from) / (to - from))
	return t * t * (3 - 2*t)
}

// What stays goes over to what flies, and back, within the last half a percent of
// the way at either end, where the two are a few pixels apart: any sooner, and
// both show, side by side. The last thousandth is where they are one.
const (
	flightEnd   = 0.005
	flightTouch = 0.001
)

// npAt is how far Now Playing has opened, from 0 to 1.
func (a *app) npAt() float32 {
	if a.npK == nil {
		return 0
	}
	return clamp01(a.npK.Get())
}

// npFlying reports whether what stays is on its way, drawn by flights.
func (a *app) npFlying() bool {
	k := a.npAt()
	return a.motion == motionFull && k > 0 && k < 1 && a.barSpot.cover.LayoutBounds().W > 0 && a.npSpot.cover.LayoutBounds().W > 0
}

// npTitleFlying reports whether flights owns the song title now.
// Antialiased glyphs thicken and flash if both the flying title and the
// resting title paint over each other during the handover, so ownership
// switches cleanly where the two coincide.
func (a *app) npTitleFlying() bool {
	k := a.npAt()
	return a.npFlying() && k > flightTouch && k < 1-flightTouch && a.barSpot.title.LayoutBounds().W > 0 && a.npSpot.title.LayoutBounds().W > 0
}

// at places an element over r, which moves.
func at(r func() ui.Rect) s.Attr {
	return s.Of(s.Position(s.Absolute), s.Left(func() float32 { return r().X }), s.Top(func() float32 { return r().Y }),
		s.Width(func() float32 { return max(r().W, 0) }), s.Height(func() float32 { return max(r().H, 0) }))
}

// coverShadow is the shadow under the cover of Now Playing.
var coverShadow = s.BoxShadow{Y: 30, Blur: 60, Spread: -12, Color: s.RGBA(0, 0, 0, 0.55)}

// flights draws what stays through Now Playing opening on its way from the
// bar, over the view: the cover, the title, the progress and the play
// button. They are the same things going somewhere else, which is what ties
// the view to the bar it grew from: as those of the bar leave it, and until
// those of the view are there, they are all there is of them. So they look
// at either end as what they take over from does.
func (a *app) flights() {
	from, to, c := &a.barSpot, &a.npSpot, ui.Current()
	when(a.npFlying, func() {
		k := a.npAt
		// Match Now Playing's dark backdrop fade-in (easeRange(k, 0, 0.3)) so the
		// title and play button reach white as soon as the backdrop is opaque,
		// instead of shifting from gray to white after arriving in the view.
		ink := func() s.Color { return a.pal.text.Mix(white, easeRange(k(), 0, 0.3)) }
		shown := func() float32 { return easeRange(k(), 0, flightTouch) * (1 - easeRange(k(), 1-flightTouch, 1)) }
		turn := func() float32 {
			if !a.spins() {
				return 0
			}
			// Unwinding the short way, from however the record stood.
			return float32(math.Remainder(float64(a.spin.at(c.Now())), 360)) * (1 - k())
		}
		// The cover stands smaller while paused, and larger under the pointer.
		cover := func() ui.Rect {
			land, sc := to.cover.LayoutBounds(), to.stands().scale
			land = ui.Rect{X: land.X + land.W*(1-sc)/2, Y: land.Y + land.H*(1-sc)/2, W: land.W * sc, H: land.H * sc}
			return lerpRect(from.cover.LayoutBounds(), land, k())
		}
		radius := func() float32 { return lerp(from.radius, to.radius, k()) }
		tilted := func() s.Transform {
			t := s.Transform{Rotate: turn()}
			if p := to.stands(); abs32(p.tilt.X)+abs32(p.tilt.Y) > 0.05 {
				t.RotateX, t.RotateY, t.Perspective = p.tilt.X*k(), p.tilt.Y*k(), 900*max(p.scale, 0.1)
			}
			return t
		}
		// One shadow for the whole flight, apart from the two images fading
		// into one another: cast by the cover before it is scaled, it meets
		// that of the cover at rest exactly.
		size := func() float32 { return max(to.stands().scale, 0.1) }
		caster := func() ui.Rect {
			r, sc := from.cover.LayoutBounds(), size()
			r = ui.Rect{X: r.X + r.W*(1-1/sc)/2, Y: r.Y + r.H*(1-1/sc)/2, W: r.W / sc, H: r.H / sc}
			return lerpRect(r, to.cover.LayoutBounds(), k())
		}
		ui.Box().PassThrough(true).Style(at(caster), s.Radius(func() float32 { return lerp(from.radius/size(), to.radius, k()) }),
			s.Shadow(coverShadow), ui.LivePose(func() s.Transform {
				t := tilted()
				t.Scale = size()
				if t.Perspective != 0 {
					t.Perspective = 900
				}
				return t
			}))
		ui.Box().PassThrough(true).Style(at(cover), s.Radius(radius), ui.LivePose(tilted), ui.LiveOpacity(shown)).Children(func() {
			tr := func() *music.Track { return a.pl.Current() }
			pic := a.picture(coverOf{px: just(600), small: 120, url: func() string {
				if t := tr(); t != nil {
					return t.Album.ImageURL
				}
				return ""
			}})
			ui.Show(func() bool { return pic.Get() == nil }, func() {
				ui.Box().Style(fills, s.Radius(radius), s.Background(white.Alpha(0.08)))
			})
			ui.Image(func() ui.ImageSource { return pic.Get() }).Fit(ui.Cover).Style(fills, s.Radius(radius))
			coverGlare(func() (at ui.Point, radius, shine float32) {
				p, r, full := to.stands(), cover(), to.cover.LayoutBounds()
				if full.W <= 0 || full.H <= 0 {
					return
				}
				return ui.Point{X: p.glare.X * r.W / full.W, Y: p.glare.Y * r.H / full.H}, lerp(from.radius, to.radius, k()), p.shine * k()
			})
		})
		ui.Show(a.npTitleFlying, func() {
			// As wide as it is where it is, for it to break off as it does there.
			t := func() ui.Rect { return lerpRect(from.title.LayoutBounds(), to.title.LayoutBounds(), k()) }
			sc := func() float32 { return lerp(13.5/22, 1, k()) }
			ui.Text(now(func() string {
				if tr := a.pl.Current(); tr != nil {
					return tr.Name
				}
				return ""
			})).PassThrough(true).Style(s.Position(s.Absolute), s.Left(func() float32 { return t().X }), s.Top(func() float32 { return t().Y }),
				s.Width(func() float32 { return t().W / sc() }), s.FontSize(22), s.LetterSpacing(func() float32 { return lerp(0, -0.3, k()) }),
				s.SingleLine(true), s.TextColor(ink), s.Origin(0, 0), ui.LivePose(func() s.Transform { return s.Transform{Scale: sc()} }),
				s.FontWeight(func() s.Weight {
					if k() < 0.3 {
						return 600
					}
					return 700
				}))
		})
		ui.Show(func() bool { return to.scrub.LayoutBounds().W > 0 && from.scrub.LayoutBounds().W > 0 }, func() {
			// The gray track keeps the playback view's color throughout its flight.
			a.flyScrub(from, to, k, shown)
		})
		ui.Show(func() bool { return to.play.LayoutBounds().W > 0 && from.play.LayoutBounds().W > 0 }, func() {
			r := func() ui.Rect {
				// A round button has its icon 8 DIPs in, whatever its size.
				r := lerpRect(from.play.LayoutBounds(), to.play.LayoutBounds(), k())
				return ui.Rect{X: r.X + 8, Y: r.Y + 8, W: r.W - 16, H: r.H - 16}
			}
			ui.Icon(now(func() *ui.SVG {
				if a.pl.Playing() {
					return iconPause
				}
				return iconPlay
			})).PassThrough(true).Style(at(r), s.TextColor(ink), ui.LiveOpacity(shown))
		})
	})
}

// flyScrub draws the progress on its way from one spot to the other, as a
// scrubber draws it, choruses and all: they go with it from the player bar to
// Now Playing and back, stretching as it does, rather than leave with the bar
// and show up on Now Playing once it is there (#94).
func (a *app) flyScrub(from, to *flightSpot, k, shown func() float32) {
	box := ui.Box().PassThrough(true).Style(at(func() ui.Rect { return lerpRect(from.scrub.LayoutBounds(), to.scrub.LayoutBounds(), k()) }), ui.LiveOpacity(shown))
	box.Draw(drawn(func(p painter, b ui.Rect) {
		k := ui.Untrack(k)
		track, fill, smoke := flyScrubTrack(to.track(), k), from.fill().Mix(to.fill(), k), from.smoke().Mix(to.smoke(), k)
		pl, st := a.pl, &a.npScrub
		dur := pl.Duration().Seconds()
		choruses, chorusSince := a.choruses(p.Now())
		at := float32(0)
		if dur > 0 {
			at = float32(pl.Position().Seconds() / dur)
		}
		smoking := b2f(a.settings.Smoke && pl.Playing() && !pl.Loading())
		const thick = 4
		y := b.Y + (b.H-thick)/2
		head, cy := b.X+b.W*at, b.Y+b.H/2
		p.Fill(ui.Rect{X: b.X, Y: y, W: b.W, H: thick}, track, thick/2)
		if got, ok := pl.Downloaded(); ok && float32(got) < 1 {
			p.Fill(ui.Rect{X: b.X, Y: y, W: b.W * float32(got), H: thick}, track, thick/2)
		}
		st.flownChoruses = 0
		if len(choruses) > 0 {
			in := a.chorusAlpha(chorusSince, p.Now())
			if in < 1 {
				p.AnimationFrame()
			}
			in *= flyChorusIn(k, 0.34*in) // drawChorus washes at 0.34 of in
			for _, ch := range choruses {
				if x0, x1, ok := chorusSpan(ch, b.X, b.W, dur); ok {
					drawChorus(p, x0, x1, y, thick, chorusColor(fill, smoke), in, 0)
					st.flownChoruses++
				}
			}
		}
		played := ui.Rect{X: b.X, Y: y, W: max(thick, head-b.X), H: thick}
		if st.lamp {
			drawBarGlow(p, played, cy, a.glowColor, a.glowGain()*k)
		}
		if smoking > 0 {
			lv, live := pl.Levels()
			st.level.step(p.Now(), lv, live)
			drawStreak(p, played, head, cy, thick, st.level.group(0, 6), fill, smoke, smoking)
		} else {
			p.Fill(played, fill, thick/2)
		}
	}))
	redrawn(box, func() { k() })
}

// flyScrubTrack hands the gray track to the real scrubber before the flight
// fades. Alpha-over must stay at a, not rise to a+a*(1-a) as both tracks show:
// a*land + flight*(1-a*land) = a. The played fill keeps its original fade.
func flyScrubTrack(track s.Color, k float32) s.Color {
	land := easeRange(k, 1-flightEnd, 1-flightTouch)
	if land == 1 {
		return track.Alpha(0)
	}
	return track.Alpha((1 - land) / (1 - float32(track.A)/255*land))
}

// flyChorusIn keeps the choruses of the flight, a faint, as faint as they
// are while the scrubber at either end, which draws them too, takes over:
// the two together make a, not more, as flyScrubTrack keeps the track.
func flyChorusIn(k, a float32) float32 {
	land := max(easeRange(k, 1-flightEnd, 1-flightTouch), 1-easeRange(k, flightTouch, flightEnd))
	if land >= 1 {
		return 0
	}
	return (1 - land) / (1 - a*land)
}

// flown hides e, what stays in the view, until the flight that draws it is
// about to land on it.
func (a *app) flown(e ui.Element) ui.Element {
	return e.Style(ui.LiveOpacity(func() float32 {
		if !a.npFlying() {
			return 1
		}
		return easeRange(a.npAt(), 1-flightEnd, 1-flightTouch)
	}))
}

// lifted hides e, what stays in the bar, once the flight that draws it has
// lifted off it, and until it is about to land on it again.
func (a *app) lifted(e ui.Element) ui.Element {
	return e.Style(ui.LiveOpacity(func() float32 {
		if !a.npFlying() {
			return 1
		}
		return 1 - easeRange(a.npAt(), flightTouch, flightEnd)
	}))
}

// pageLevel is how deep a page is: those of the sidebar, and what opens from
// them.
func pageLevel(r route) int {
	switch r.page {
	case pagePlaylist, pageArtist, pageAlbum, pageUser, pagePodcast, pageStyle, pageHistoryDaily:
		return 1
	}
	return 0
}

// pageMotion moves a page as it comes: in further or back out the way it
// went, a little, and across with a small rise, which is all a change made
// many times over should take. With no exit: two pages showing through each
// other read as neither.
func (a *app) pageMotion(page ui.Element) {
	from := came{fade: true}
	// Under a cover flying to it, the page stays where the cover lands.
	if a.flight.url == "" {
		switch {
		case a.pageDir > 0:
			from.x = 34
		case a.pageDir < 0:
			from.x = -24
		default:
			from.y = 10
		}
	}
	a.enters(page, from, motionPage)
}

// A dialogCome is how a dialog showing comes and goes.
type dialogCome struct {
	*grown
	flies bool // out of what opened it
}

// at is how far it has come, from 0 to 1.
func (d *dialogCome) at() float32 { return clamp01(d.k.Get()) }

// dialog shows what fn puts in panel over the window, dimmed by dim behind,
// while *open is set, and until it has gone. A press outside the panel or
// Escape clears it. A dialog opened from a control (growFrom with its key)
// flies out of it, its glass growing as it goes, and back into it as it
// closes; any other comes in a little smaller, fading. fn runs each time the
// dialog opens.
func (a *app) dialog(key string, dim float32, open *bool, fn func(panel ui.Element)) {
	a.dialogOf(key, dim, open, func(panel ui.Element, _ *dialogCome) { fn(panel) })
}

// dialogOf is dialog, for a panel that follows how it comes and goes.
func (a *app) dialogOf(key string, dim float32, open *bool, fn func(panel ui.Element, d *dialogCome)) {
	a.growing(key, func() bool { return *open }, growOpen, func(g *grown) {
		d := &dialogCome{grown: g, flies: g.use && a.motion == motionFull}
		a.dialogsUp++
		ui.OnCleanup(func() { a.dialogsUp-- })
		shown := ui.NewSignal(true)
		// Dismissed, it stays until it has gone back.
		ui.Watch(shown.Get, func(is, _ bool) {
			if !is {
				*open = false
				shown.Set(true)
				a.redraw()
			}
		})
		ui.DialogBase(shown, func(backdrop, panel ui.Element) {
			// The backdrop fades by its color, dim at most, not its opacity:
			// that would take the panel with it, whose glass would see
			// nothing through it until the last frame.
			backdrop.Style(s.Background(func() s.Color { return s.RGBA(0, 0, 0, dim*d.at()) }))
			fn(panel, d)
			if d.flies {
				flyPanel(panel, d)
				return
			}
			panel.Style(ui.LiveOpacity(d.at))
			if a.motion == motionFull {
				panel.Style(ui.LivePose(func() s.Transform { return s.Transform{Scale: lerp(0.92, 1, d.at())} }))
			}
		})
	})
}

// dialogBody holds what is in a dialog's panel. Flying out of what opened
// it, the content shows once the glass has come some way.
func dialogBody(d *dialogCome, fn func()) ui.Element {
	body := ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch)).Children(fn)
	if d.flies {
		body.Style(ui.LiveOpacity(func() float32 { return smoothstep(0.15, 0.6, d.k.Get()) }))
	}
	return body
}

// flyPanel moves panel out of what opened it: scaled from the size that
// covers it to its own, its middle from there to its place, its corners as
// round as there at the start, its glass coming in first.
func flyPanel(panel ui.Element, d *dialogCome) {
	const own = 26
	small := func() (full ui.Rect, scale float32) {
		full = panel.LayoutBounds()
		if full.W <= 0 || full.H <= 0 {
			return full, 1
		}
		return full, lerp(min(max(d.from.W/full.W, d.from.H/full.H, 0.06), 1), 1, d.k.Get())
	}
	panel.Style(
		ui.LivePose(func() s.Transform {
			full, sc := small()
			t := 1 - d.k.Get()
			return s.Transform{Scale: sc, X: (d.from.X + d.from.W/2 - full.X - full.W/2) * t, Y: (d.from.Y + d.from.H/2 - full.Y - full.H/2) * t}
		}),
		// The corners as round, on screen, as those of what opened it, then
		// the panel's own.
		s.Radius(func() float32 {
			full, sc := small()
			if sc >= 1 {
				return own
			}
			return min(lerp(d.radius, own, d.at())/sc, min(full.W, full.H)/2)
		}),
		// Opening, it shows at once, a chip of glass over what opened it, for
		// the click to be answered as the panel's first frame is drawn; going,
		// it fades out of sight as it reaches it.
		ui.LiveOpacity(func() float32 {
			f := smoothstep(0, 0.2, d.k.Get())
			if d.open() {
				f = 0.35 + 0.65*f
			}
			return f
		}),
	)
}

// A coverFlight is a cover on its way from a card to the page it opens, or
// back. It is drawn over the window, for a Match doesn't fly to an element of a
// new page.
type coverFlight struct {
	n          int // which flight it is, 0 none
	url        string
	from       ui.Rect
	to         ui.Element // where it lands, once the page has it
	rFrom, rTo float32    // its corners there, 14 if unset
	back       bool       // it is going back to its card
}

// A cardOrigin is the card a page was opened from, for going back to it.
type cardOrigin struct {
	route  route
	url    string
	radius float32
}

// flyFrom sends a cover from its card, at from, to the page about to open.
func (a *app) flyFrom(url string, from ui.Rect, radius float32) {
	a.cameFrom = cardOrigin{route: a.route, url: url, radius: radius}
	if a.motion == motionFull {
		a.flights0++
		a.flight = coverFlight{n: a.flights0, url: url, from: from, rFrom: radius}
	}
}

// flyBack sends the cover of the page left to the card that opened it, on r,
// if the header it is in shows.
func (a *app) flyBack(r route) {
	o := a.cameFrom
	if o.route != r || o.url == "" {
		return
	}
	a.cameFrom = cardOrigin{}
	if head := a.headAt.Bounds(); a.motion == motionFull && head.W > 0 && a.headGone() < 160 {
		a.flights0++
		a.flight = coverFlight{n: a.flights0, url: o.url, from: head, rTo: o.radius, back: true}
	}
}

// landBack gives a cover going back its card, e, the card of url.
func (a *app) landBack(e ui.Element, url string) {
	if a.flight.back && a.flight.url == url {
		a.landCover(e)
	}
}

// How long a cover takes, and how long it waits for a place to land: a page
// without one, as a podcast's, leaves its cover where it is.
const (
	coverFlightTime = 460 * time.Millisecond
	coverFlightWait = 300 * time.Millisecond
)

// heldCover is the cover of the page opening, known from its card before the
// rest of it has loaded.
func (a *app) heldCover() string {
	if url := a.flight.url; url != "" {
		a.heldRoute, a.heldURL = a.route, url
		return url
	}
	if a.heldRoute == a.route {
		return a.heldURL
	}
	return ""
}

// landCover gives the flight of a cover, if there is one, where it lands: e,
// which it hides until it has.
func (a *app) landCover(e ui.Element) {
	n := a.flight.n
	if n == 0 || a.flight.url == "" {
		return
	}
	a.flight.to = e
	hidden := now(func() bool { return a.flight.n == n })
	e.Style(ui.LiveOpacity(func() float32 { return b2f(!hidden()) }))
}

// coverFlightView draws the cover on its way, while one is.
func (a *app) coverFlightView() {
	c := ui.Current()
	by(func() int { return a.flight.n }, func(n int) {
		if n == 0 {
			return
		}
		f := &a.flight
		land := func() {
			if f.n == n {
				*f = coverFlight{}
				a.redraw()
			}
		}
		k := ui.NewAnimated(0, ui.Animation{Duration: coverFlightTime, Ease: nOutCubic})
		shown := ui.NewAnimated(1, ui.Animation{Duration: coverFlightWait, Ease: ui.Linear})
		// Nowhere to land yet: it fades where it was, if that stays so.
		shown.Set(0)
		set := false
		ui.OnFrame(func(ui.Frame) bool {
			if f.n != n {
				return false
			}
			if f.to.LayoutBounds().W > 0 {
				set = true
				shown.Jump(1)
				k.Set(1)
				return false
			}
			if shown.Get() <= 0 {
				land()
				return false
			}
			return true
		})
		ui.Watch(func() bool { return k.Get() >= 1 }, func(there, _ bool) {
			if there {
				// The frame it lands on is drawn too, which still hides what it lands on.
				c.After(0, land)
			}
		})
		rFrom, rTo := or14(f.rFrom), or14(f.rTo)
		corner := func() float32 { return lerp(rFrom, rTo, k.Get()) }
		from := f.from
		last := from
		ui.Box().PassThrough(true).Style(at(func() ui.Rect {
			v := k.Get()
			if to := f.to.LayoutBounds(); set && to.W > 0 {
				last = lerpRect(from, to, v)
			}
			return last
		}), s.Radius(corner), ui.LiveOpacity(shown), s.Shadow(func() []s.BoxShadow {
			k := k.Get()
			return []s.BoxShadow{{Y: lerp(12, 18, k), Blur: lerp(28, 40, k), Spread: lerp(-6, -10, k), Color: pal.cardShade}}
		})).Children(func() {
			pic := a.picture(coverOf{url: just(f.url), px: just(600), small: 400})
			ui.Image(func() ui.ImageSource { return pic.Get() }).Fit(ui.Cover).Style(fills, s.Radius(corner))
		})
	})
}

func or14(r float32) float32 {
	if r == 0 {
		return 14
	}
	return r
}

// A discState is how far the bar's cover has turned. The cover turns as it is
// painted, at the rate of discFrame, and the view isn't built for it: this
// says how far, for that and for the flight out of the bar to start from it.
type discState struct {
	on    bool
	angle float32
	since time.Time
}

// How the cover turns: slowly, in degrees a second, far below a record's 200,
// for what shows on it to stay readable, which a few frames a second keep
// smooth; and how long it takes to stop, in seconds, as music pauses.
const (
	discRate   = 30
	discCoast  = 0.35
	discFrame  = time.Second / 15
	discSmooth = time.Second / 40 // where it is large enough to be looked at
)

// withDisc is d from now, or a little longer: until the bar's cover turns,
// for what moves slowly beside it to be drawn in the same frame rather than
// ask for one of its own. What moves faster than the cover does not wait.
func withDisc(now time.Time, d time.Duration) time.Duration {
	if d < discFrame {
		return d
	}
	due := now.Add(d)
	turn := due.Truncate(discFrame)
	if due.Sub(turn) > 4*time.Millisecond { // a timer a little late is on time
		turn = turn.Add(discFrame)
	}
	return turn.Sub(now)
}

// at is how far it has turned by now.
func (s *discState) at(now time.Time) float32 {
	t := now.Sub(s.since).Seconds()
	if s.on {
		return s.angle + discRate*float32(t)
	}
	return s.angle + discRate*discCoast*float32(1-math.Exp(-t/discCoast))
}

// spins reports whether the bar's cover turns.
func (a *app) spins() bool { return a.settings.BarSpin && a.motion == motionFull }

// barDisc is the cover in the bar as a record, which turns as music plays and
// coasts to a stop as it pauses. It is drawn alone, a few times a second, for
// nothing else to be painted for it.
func (a *app) barDisc(url func() string, size float32, frame time.Duration) ui.Element {
	pic := a.picture(coverOf{url: url, px: just(120)})
	in := nArtIn(func() bool { return pic.Get() != nil })
	disc := ui.Box().Style(square(size), s.Radius(999), s.Background(func() s.Color {
		if in.Get() < 1 {
			return pal.hover
		}
		return s.Transparent
	}))
	// Leaving for another song's, it turns on with what it last showed.
	var shown *ui.Bitmap
	k := float32(0)
	disc.Draw(drawn(func(p painter, r ui.Rect) { a.drawDisc(p, r, shown, k, frame) }))
	redrawn(disc, func() {
		shown, k = pic.Get(), in.Get()
		a.pl.Playing()
	})
	return disc
}

// drawDisc draws pic in r as a record, in so far, turned as far as it has
// and to be drawn again a frame later while it turns.
func (a *app) drawDisc(p painter, r ui.Rect, pic *ui.Bitmap, in float32, frame time.Duration) {
	d, now, playing := &a.spin, p.Now(), a.pl.Playing()
	if playing != d.on {
		d.angle, d.since, d.on = d.at(now), now, playing
	}
	if d.on || now.Sub(d.since) < time.Duration(4*discCoast*float64(time.Second)) {
		p.After(withDisc(now, frame))
	}
	p.Clip(r, r.W/2, func() {
		p.Transform(ui.Rotation(d.at(now)).Around(r.X+r.W/2, r.Y+r.H/2), func() { drawPic(p, pic, r, in) })
	})
}

// pageCover fills a page's header with its cover: the card's, which a cover
// flying here shows, holds its place until the larger one comes in over it.
func (a *app) pageCover(url func() string) {
	ui.Box().Style(fills, s.Radius(14)).Children(func() {
		a.coverIn(coverOf{url: url, px: just(400)}, 14, nil)
		pic := a.picture(coverOf{url: url, px: just(600)})
		artImage(pic.Get, 14, nArtIn(func() bool { return pic.Get() != nil }))
	})
}

// navRowContent keeps row content above the flat selection tint.
func (a *app) navRowContent(button ui.Element, selected func() bool, padding float32, content func()) {
	button.Style(s.AlignSelf(s.Stretch)).Children(func() {
		ui.Show(selected, a.navPill)
		ui.Row().PassThrough(true).Style(fills, s.PaddingX(padding), s.Gap(10), s.Align(s.Center)).Children(content)
	})
}

// navMotion is how the pill goes, and the colors of the rows it goes
// between with it.
func navMotion(level int) ui.Animation {
	if level == motionFull {
		return motionPane
	}
	return motionHover
}

// navPillMatch is the pill behind the page chosen in the sidebar.
type navPillMatch struct{}

// navPillInk is its tint: the accent, thin.
var navPillInk = s.LightDark(pal.accent.Alpha(0.12), pal.accent.Alpha(0.16))

// navPill is that pill, which slides from the page chosen before.
func (a *app) navPill() {
	pill := ui.Box().PassThrough(true).Style(fills, s.Radius(8), s.Background(navPillInk))
	if a.motion == motionFull {
		pill.Style(ui.Animate(&ui.Transition{Animation: navMotion(a.motion), Position: true, Size: true, Match: navPillMatch{}}))
	}
}

// coverAccent is the accent the cover playing gives, if it gives one: a
// color of its hue, as rich as an accent needs to be.
func (a *app) coverAccent() (s.Color, bool) {
	art := a.npArt
	if art == nil || art.failed {
		return s.Color{}, false
	}
	h, sat, _ := hsv(float64(art.tint.R)/255, float64(art.tint.G)/255, float64(art.tint.B)/255)
	if sat < 0.12 {
		return s.Color{}, false
	}
	return hsvColor(h, min(max(sat, 0.5), 0.8), 0.8), true
}

// followCover takes the cover playing, which the colors that follow it read
// whether Now Playing shows or not. They stay the last song's while its cover
// loads, rather than going gray between the two.
func (a *app) followCover() {
	tr := a.pl.Current()
	if tr == nil {
		a.npArt = nil
		return
	}
	if art := a.art.get(sizedImage(tr.Album.ImageURL, 600), true); art != nil || tr.Album.ImageURL == "" {
		a.npArt = art
	}
}

// sidebarColor is the color of the sidebar: the theme's own. It used to take
// a little of the cover playing, which tinted the sidebar with whatever was
// on, so that it changed color with every song.
func (a *app) sidebarColor() s.Color {
	return a.pal.sidebar
}

// rowGlow lights the row of the song playing from the bars at its start, a
// little more on the beat, as the progress is lit.
func (a *app) rowGlow() {
	when(func() bool { return a.settings.NpLight }, func() {
		glow := ui.Box().PassThrough(true).Style(fills)
		glow.Draw(func(p *ui.Painter, r ui.Rect) {
			bass, gain, accent := a.rowBars.group(0, 6), a.glowGain(), a.pal.accent
			p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: min(r.W, 280), H: r.H}, ui.LinearGradient{Angle: 90, Oklab: true,
				From: accent.Alpha(min((0.1+0.14*bass)*gain, 1)), To: accent.Alpha(0)}, 14)
			if _, live := a.pl.Levels(); live || a.rowBars.group(0, player.Bands) > 0.01 {
				p.AnimationFrame() // as the bars move
			}
		})
		redrawn(glow, func() { a.pl.Playing() })
	})
}
