package app

import (
	"fmt"
	"math"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The home page leads with a desk calendar: the daily card and the style
// songs' page are its pages, bound at the top through a row of holes, the
// front one whole and the one under it showing a strip at its foot, named,
// over a board under them all. A page flips up and out, toward the
// listener, around its holes, till it is a line, and is gone; it comes
// back at the foot of the stack, fading in, and the next one rises into
// its place. A click on the strip flips, as does pulling the front page
// up, which follows the pointer, or the down key while it has the focus.
// Hovering the strip lifts the front page's foot, as a finger under it
// would; the first few times the calendar shows, it lifts by itself once,
// with a word on how to flip.

// deckPage is one of the calendar's pages.
type deckPage int8

const (
	deckDaily deckPage = iota
	deckStyle
	deckFM
	deckRadar
	deckWeek
	deckPageCount
)

// deckState is which page of the calendar is in front, the page flipping
// away and the one coming back at the foot, and the front page pulled up.
type deckState struct {
	front  deckPage
	chosen bool // front was picked, as the pages came

	leaving  deckPage
	flipping bool // leaving flips away
	arriving deckPage
	arrives  bool // arriving fades in at the foot, from the frame it starts
	arrived  bool // and it has started

	pulling bool
	lift    float32 // how far the front page is pulled up, 0 to 1
	// How far each page is lifted as it shows, and whether the strip is
	// hovered.
	lifts      [deckPageCount]*ui.Animated
	stripHover bool
	// The strip lifts the front page only once the pointer has left it
	// since the last flip.
	stripCool bool

	// The press on the front page: where the pointer was down the window
	// and how far the page was lifted then, when the pointer last moved the
	// page, and how fast the page lifts.
	pressed           bool
	pressY, pressLift float32
	pullAt            time.Time
	pullSpeed         float32
	// The front page was let go of, pulled: the release is no click.
	let bool

	// The lift by itself that shows the calendar flips, and the word with
	// it: asked for this launch, lifting, and the word showing.
	nudgeAsked, nudging, hint bool

	// The page a bookmark asked for, the pages before it flipping by in
	// turn; and the bookmarks the keyboard is on.
	target    deckPage
	targeting bool
	keyed     [deckPageCount]bool

	// Whether the calendar is spread, as the pointer is over it or its
	// pages move, and how far it has, 0 at rest to 1 (deckSpread).
	open   func() bool
	spread func() float32
}

// The calendar's measures.
const (
	deckSmallMin   = 400  // pages this wide, too narrow for what they show at the right, show a cover there
	deckSmallCover = 110  // this large
	deckPeek       = 16   // how much of the page under shows at the foot
	deckBoard      = 8    // and of the board under all the pages
	deckHoleY      = 12   // how far down the pages their holes are
	deckHoleR      = 3    // how big they are
	deckHoleGap    = 18   // and how far apart
	deckHover      = 0.16 // how far the front page lifts, the strip hovered
	deckNudge      = 0.26 // and by itself, to show it flips
	deckDepth      = 3200
	deckHints      = 3                     // how many times it shows it flips
	deckTabW       = 48                    // how far the bookmarks stand out at the right
	deckGive       = 22                    // how much of it the pages make room for, the rest being the page's margin
	deckTabTop     = 14                    // how far down the first is
	deckTabH       = 28                    // how tall each is
	deckTabGap     = 4                     // and how far apart
	deckTabOut     = 3                     // how much farther out the front page's is
	deckTabLag     = 25 * time.Millisecond // how much slower each comes out than the one over it
)

// deckSpring moves a page: it takes over from a pull at the pull's speed.
var deckSpring = ui.Animation{Spring: ui.SpringOptions{Duration: 680 * time.Millisecond}}

// deckRiffle moves a page flipping by on the way to a bookmark's.
var deckRiffle = ui.Animation{Spring: ui.SpringOptions{Duration: 300 * time.Millisecond}}

// deckLift is a page lifted p of the way to edge on: the angle its foot
// turns up and out by, in degrees. The foot rises evenly with p, as the
// eye sees it, where the angle would rise slow, then all at once.
func deckLift(p float32) float32 {
	p = clamp01(p)
	return float32(math.Acos(float64(1-p)) * 180 / math.Pi)
}

// deckPages is the calendar's pages, those the listener keeps in it that
// have what they show, in their order; the first time there are some,
// the one in front is what plays, the style songs or the FM, the first
// page otherwise.
func (a *app) deckPages() []deckPage {
	var pages []deckPage
	for _, pg := range a.settings.deckOrder() {
		if a.settings.deckOn(pg) && a.deckHas(pg) {
			pages = append(pages, pg)
		}
	}
	d := &a.deck
	if len(pages) > 0 && !d.chosen {
		d.chosen = true
		d.front = pages[0]
		switch {
		case slices.Contains(pages, deckStyle) && a.queueIs(a.style.songs.Tracks):
			d.front = deckStyle
		case slices.Contains(pages, deckFM) && a.fmPlaying() != nil:
			d.front = deckFM
		}
	}
	return pages
}

// deckOrder is the pages from the one in front back.
func (a *app) deckOrder(pages []deckPage) []deckPage {
	at := 0
	for i, pg := range pages {
		if pg == a.deck.front {
			at = i
		}
	}
	order := make([]deckPage, 0, len(pages))
	for i := range pages {
		order = append(order, pages[(at+i)%len(pages)])
	}
	a.deck.front = order[0]
	return order
}

// deckNext flips the front page away, on from as far as it was pulled.
func (a *app) deckNext(order []deckPage) {
	d := &a.deck
	if len(order) < 2 || d.flipping {
		return
	}
	d.leaving, d.flipping = order[0], true
	d.stripCool = true
	d.front, d.lift, d.pulling = order[1], 0, false
	a.deckLearned()
}

// deckBack brings the page under all the others to the front, as the up
// key does: it rises into place without flipping.
func (a *app) deckBack(order []deckPage) {
	d := &a.deck
	if len(order) < 2 || d.flipping {
		return
	}
	d.front, d.lift, d.pulling = order[len(order)-1], 0, false
	a.deckLearned()
}

// deckLearned notes that the listener flipped a page, who needs showing
// no more.
func (a *app) deckLearned() {
	a.deck.hint = false
	if a.settings.DeckHints < deckHints {
		a.settings.DeckHints = deckHints
		a.settings.save()
	}
}

// deckGrip lets the front page, pg, be pulled up by its card, its foot
// under the pointer: let go past two fifths of the way, or flung up, it
// flips away; short of that it falls back. The down key flips it and the
// up key brings the last page back.
func (a *app) deckGrip(card ui.Element, pg deckPage) {
	d := &a.deck
	front := func() bool { return pg == d.front && !(d.flipping && d.leaving == pg) }
	// The foot follows the pointer as the window has it: in the card's own
	// axes, which turn with it, the pointer runs off to nowhere once the
	// foot passes it.
	reach := float32(dailyHeight - deckHoleY)
	card.OnPointer(func(e ui.PointerEvent) {
		switch e.Kind {
		case ui.PointerPress:
			d.let = false
			if e.Button == 0 && front() {
				d.pressed, d.pressY, d.pressLift = true, e.Window.Y, 0
				if l := d.lifts[pg]; l != nil {
					d.pressLift = l.Peek()
				}
			}
		case ui.PointerMove:
			if !d.pressed || !front() {
				return
			}
			now, moved := time.Now(), d.pressY-e.Window.Y
			if d.pulling || moved > 4 {
				l := clamp01(d.pressLift + moved/reach)
				if dt := float32(now.Sub(d.pullAt).Seconds()); d.pulling && dt > 0 && dt < 0.2 {
					d.pullSpeed = d.pullSpeed*0.4 + (l-d.lift)/dt*0.6
				}
				d.pulling, d.lift, d.pullAt = true, l, now
			}
		case ui.PointerRelease, ui.PointerCancel:
			if !d.pressed {
				return
			}
			if d.pulling {
				d.let = true
				if e.Kind == ui.PointerRelease && (d.lift > 0.4 || (d.pullSpeed > 1.5 && d.lift > 0.04)) {
					a.deckNext(a.deckOrder(a.deckPages()))
				}
			}
			d.pressed, d.pulling, d.pullSpeed = false, false, 0
		}
	})
	// A click by the keyboard after a pull is a click.
	card.OnKey(func(ui.KeyEvent) bool {
		d.let = false
		return false
	})
	card.OnShortcut(0, ui.KeyDown, func() {
		if front() {
			a.deckNext(a.deckOrder(a.deckPages()))
		}
	})
	card.OnShortcut(0, ui.KeyUp, func() {
		if front() {
			a.deckBack(a.deckOrder(a.deckPages()))
		}
	})
}

// deckFlat reports whether the page pg lies flat, as its card's shadow
// does only then.
func (a *app) deckFlat(pg deckPage) bool {
	d := &a.deck
	if d.flipping && d.leaving == pg {
		return false
	}
	return pg != d.front || d.lifts[pg] == nil || d.lifts[pg].Get() < 0.01
}

// deckList is the pages the calendar holds, to tell one set from another.
type deckList struct {
	pages [deckPageCount]deckPage
	n     int
}

// homeDeck is the calendar at the head of the home page.
func (a *app) homeDeck() {
	by(func() (l deckList) {
		l.n = copy(l.pages[:], a.deckPages())
		return l
	}, func(l deckList) {
		if l.n > 0 {
			a.deckCalendar(slices.Clone(l.pages[:l.n]))
		}
	})
}

// deckLifts is what moves the pages' lifts: which page is in front and
// which flips away, how far the front one is pulled, and where it rests.
type deckLifts struct {
	front, leaving            deckPage
	flipping, pulling, riffle bool
	lift, rest                float32
}

// deckCalendar builds the calendar of pages. Each page is one element
// wherever it is in the pile: the front one, under it, or flipping away.
func (a *app) deckCalendar(pages []deckPage) {
	d := &a.deck
	if d.flipping && !slices.Contains(pages, d.leaving) {
		d.flipping = false
	}
	// A page pulled as the pages changed is let go of: the card that would
	// have heard so is gone, and the page stood half turned.
	d.pressed, d.pulling, d.pullSpeed = false, false, 0
	n := len(pages)
	// Two pages show under the front one at most; the bookmarks show them all.
	peeks := min(n-1, 2)
	tall := float32(dailyHeight)
	if n > 1 {
		tall += float32(peeks)*deckPeek + deckBoard
	}
	c := ui.Current()
	still := ui.Untrack(func() bool { return c.Preferences().ReduceMotion })
	settle := ui.Animation{Spring: ui.SpringOptions{Duration: 460 * time.Millisecond}}
	origin := float32(deckHoleY) / dailyHeight
	reach := float32(dailyHeight - deckHoleY)
	// The first few times, once a launch, the front page lifts by itself
	// a moment after the calendar shows, with a word on how to flip.
	if n > 1 && !d.nudgeAsked && a.settings.DeckHints < deckHints && !still && a.win != nil {
		d.nudgeAsked = true
		go func() {
			time.Sleep(1400 * time.Millisecond)
			a.post(func() {
				if d.flipping || d.pulling || a.route.page != pageHome {
					return
				}
				d.nudging, d.hint = true, true
				a.settings.DeckHints++
				a.settings.save()
				a.redraw()
			})
			time.Sleep(700 * time.Millisecond)
			a.post(func() { d.nudging = false; a.redraw() })
			time.Sleep(4 * time.Second)
			a.post(func() { d.hint = false; a.redraw() })
		}()
	}

	depth := func(pg deckPage) int { return slices.Index(a.deckOrder(pages), pg) }
	leaving := func(pg deckPage) bool { return d.flipping && d.leaving == pg }
	// Each page's lift, its fading in at the foot once it has flipped, and
	// its rise to meet the front one as that is pulled up.
	var shows, ups [deckPageCount]*ui.Animated
	d.lifts = [deckPageCount]*ui.Animated{}
	for _, pg := range pages {
		d.lifts[pg] = ui.NewAnimated(0, settle)
		shows[pg] = ui.NewAnimated(1, ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseOut})
		ups[pg] = eased(func() float32 {
			if d.pulling && depth(pg) == 1 {
				return d.lift
			}
			return 0
		}, ui.Animation{Duration: 120 * time.Millisecond})
	}

	// The bookmarks come out over the page's margin, the pages giving way a
	// little: at rest they are as wide as what is under the calendar.
	beside := float32(0)
	if n > 1 {
		beside = deckTabW - deckGive
	}
	deck := ui.Box().Style(s.Height(tall), s.MarginRight(-beside))
	d.keyed = [deckPageCount]bool{}
	spread, fan := a.deckSpread(deck)
	d.spread = spread
	peek := now(func() float32 { return lerp(deckPeekRest, deckPeek, fan()) })
	edge := now(func() float32 {
		if n < 2 {
			return 0
		}
		return beside + deckGive*fan()
	})
	holes := now(func() float32 { return lerp(deckHoleRest, deckHoleOpen, spread()) })
	tone := inkTo(a.pageTone, ui.Animation{Duration: 600 * time.Millisecond})
	// How far the page pg is lifted, in front or flipping away.
	lifted := func(pg deckPage) float32 {
		if leaving(pg) || depth(pg) == 0 {
			return min(1, d.lifts[pg].Get())
		}
		return 0
	}
	// The front page rises as the page over it goes.
	rise := func() float32 {
		if !d.flipping || d.lifts[d.leaving] == nil {
			return 0
		}
		return peek() * (1 - clamp01(d.lifts[d.leaving].Get()))
	}

	follow(func() deckLifts {
		g := deckLifts{front: a.deckOrder(pages)[0], leaving: d.leaving, flipping: d.flipping, pulling: d.pulling, riffle: d.targeting, lift: d.lift}
		switch {
		// Lifted while the strip at the foot is hovered.
		case d.stripHover && !d.stripCool && n > 1 && !d.flipping:
			g.rest = deckHover
		case d.nudging:
			g.rest = deckNudge
		}
		return g
	}, func(g, _ deckLifts) {
		for _, pg := range pages {
			v := d.lifts[pg]
			switch {
			case g.flipping && pg == g.leaving:
				// Aimed past edge on, so that it goes as fast to the end as on
				// the way, not slowing to a line that lingers.
				spring := deckSpring
				if g.riffle {
					spring = deckRiffle
				}
				if v.Target() != 1.25 {
					v.Animate(1.25, spring)
				}
			case pg != g.front:
				v.Jump(0)
			case g.pulling:
				v.Jump(g.lift)
			case v.Target() != g.rest:
				v.Animate(g.rest, settle)
			}
		}
	})
	// Gone, a page comes back at the foot.
	follow(func() bool {
		return d.flipping && d.lifts[d.leaving] != nil && d.lifts[d.leaving].Get() >= 0.97
	}, func(gone, _ bool) {
		if !gone {
			return
		}
		pg := d.leaving
		d.flipping = false
		if !d.stripHover {
			d.stripCool = false
		}
		shows[pg].Jump(0)
		shows[pg].Set(1)
		d.lifts[pg].Jump(0)
		a.redraw()
	})
	// On to a bookmark's page, a page at a time.
	follow(func() bool { return d.targeting && !d.flipping }, func(on, _ bool) {
		if !on {
			return
		}
		if !slices.Contains(pages, d.target) || d.front == d.target {
			d.targeting = false
		} else {
			a.deckNext(a.deckOrder(pages))
		}
		a.redraw()
	})

	deck.Children(func() {
		// The board under the pages and the bookmarks, as the calendar spreads.
		if n > 1 {
			ui.Box().Style(s.Position(s.Absolute), s.Top(now(func() float32 { return float32(peeks)*peek() + deckBoard*fan() })), s.Left(0), s.Right(edge), s.Height(dailyHeight),
				s.Radius(dailyRadius), s.Background(pal.faint.Alpha(0.5)), s.Shadow(s.BoxShadow{Y: 8, Blur: 20, Spread: -10, Color: pal.cardShade}),
				ui.LiveOpacity(now(func() float32 { return clamp01(spread()) }))).PassThrough(true)
			a.deckTabs(pages)
		}

		// The pages, the front one over those under it, each of those lower
		// and darker; the page flipping away over them all, up and out
		// around its holes, its foot rising evenly, till it is a line, and
		// gone.
		for _, pg := range pages {
			when(func() bool { return depth(pg) <= peeks || leaving(pg) }, func() {
				sheet := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(edge), s.Height(dailyHeight), s.Origin(0.5, origin),
					s.ZIndex(now(func() int {
						if leaving(pg) {
							return 7
						}
						return 4 - depth(pg)
					})),
					ui.LivePose(now(func() s.Transform {
						var t s.Transform
						switch at := depth(pg); {
						case leaving(pg):
						case at == 0:
							t.Y = rise()
						default:
							t.Y = float32(at)*peek() - peek()*ups[pg].Get() + 10*(1-shows[pg].Get())
						}
						if l := lifted(pg); l > 0.0005 {
							t.RotateX, t.Perspective = deckLift(l), deckDepth
						}
						return t
					})),
					ui.LiveOpacity(now(func() float32 {
						switch {
						case leaving(pg):
							return clamp01((0.97 - lifted(pg)) / 0.12)
						case depth(pg) > 0:
							return clamp01(shows[pg].Get())
						}
						return 1
					}))).IgnoreInput(now(func() bool { return leaving(pg) })).
					// Each page's gradients, rings and shadows are a bitmap, drawn
					// again only as that page changes: the pages under the front
					// one were painted whole for the sliver they show, in every
					// frame of anything over the home page, which an M1 driving a
					// large display could not keep up with (#787). A page of its
					// own each, so that the record turning redraws the front one
					// alone.
					Cache()
				sheet.Children(func() {
					a.deckCard(pg, func() bool { return depth(pg) != 0 || leaving(pg) })
					deckHoles(holes, func() float32 { return a.deckInner() + deckGive })
					// The front one as the page under it, till it has risen.
					deckPaper(tone.Get, now(func() float32 {
						switch at := depth(pg); {
						case leaving(pg):
							return 0
						case at > 0:
							return deckPaperAt(float32(at)-ups[pg].Get(), spread())
						}
						if p := peek(); p > 0 {
							return deckPaperAt(rise()/p, spread())
						}
						return 0
					}))
					// Its face turns from the light as it lifts.
					deckShade(now(func() float32 { return 0.3 * lifted(pg) }))
					deckEdge()
				})
			})
		}

		// The shadow the lifted page casts on the one under it.
		casts := func() (front, gone float32) {
			front = lifted(a.deckOrder(pages)[0])
			if d.flipping && d.lifts[d.leaving] != nil {
				gone = lifted(d.leaving)
			}
			return front, gone
		}
		cast := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(edge), s.Height(tall), s.ZIndex(5)).PassThrough(true)
		cast.Draw(func(p *ui.Painter, r ui.Rect) {
			front, gone := casts()
			for _, l := range []float32{front, gone} {
				if l < 0.005 || l > 0.995 {
					continue
				}
				foot := r.Y + deckHoleY + reach*(1-l)
				deep := 0.34 * float32(math.Sin(float64(l)*math.Pi))
				band := 10 + 50*l
				p.Clip(ui.Rect{X: r.X, Y: foot, W: r.W, H: r.H - (foot - r.Y)}, 0, func() {
					p.FillGradient(ui.Rect{X: r.X, Y: foot, W: r.W, H: band}, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
						{Color: s.RGBA(0, 0, 0, deep), At: 0}, {Color: s.RGBA(0, 0, 0, 0), At: 1},
					}}, 0)
				})
			}
		})
		redrawn(cast, func() { casts() })

		// The strip at the foot, which flips.
		d.stripHover = false
		if n > 1 {
			next := func() deckPage { return a.deckOrder(pages)[1] }
			strip := ui.ButtonBase().Style(s.Position(s.Absolute), s.Left(0), s.Right(edge), s.Top(dailyHeight-6), s.Height(deckPeek+deckBoard+6), s.ZIndex(6)).
				FocusRing(false).Label(now(func() string { return "翻到" + deckName(next()) }))
			strip.OnHover(func(in bool) {
				d.stripHover = in
				if !in && !d.flipping {
					d.stripCool = false
				}
			})
			strip.OnClick(func() { a.deckNext(a.deckOrder(pages)) })
			lit := eased(func() float32 { return 0.62 + 0.38*b2f(d.stripHover) }, ui.Animation{Duration: 140 * time.Millisecond})
			// Its words are on the page under the front one, shown once
			// that shows far enough.
			ink := now(func() float32 {
				if d.flipping {
					return 0
				}
				return lit.Get() * clamp01((peek()-deckPeek/2)/(deckPeek/2))
			})
			strip.Children(func() {
				deckStrip(next, func() int { return slices.Index(pages, a.deckOrder(pages)[0]) + 1 }, n, ink)
			})
		}

		// The word on how to flip, under the calendar.
		told := func() bool { return d.hint && n > 1 }
		shown := easedOn(told, ui.Animation{Duration: 260 * time.Millisecond, Ease: ui.EaseOut})
		when(func() bool { return told() || shown.Get() > 0.005 }, func() {
			hint := ui.Box().Style(s.Position(s.Absolute), s.Top(tall+10), s.Left(0), s.Right(edge), s.Align(s.Center), s.ZIndex(8),
				ui.LiveOpacity(shown), ui.LivePose(func() s.Transform { return s.Transform{Y: -6 * (1 - shown.Get())} })).PassThrough(true)
			hint.Children(func() {
				ui.Row().Style(s.Height(30), s.PaddingX(14), s.Gap(6), s.Radius(999), s.Align(s.Center), s.Background(s.RGBA(24, 24, 28, 0.9)),
					s.TextColor(white), s.Shadow(s.BoxShadow{Y: 8, Blur: 20, Spread: -8, Color: s.RGBA(0, 0, 0, 0.4)})).Children(func() {
					ui.Icon(iconUp).Style(square(13))
					ui.Text("点下面这条、右边的书签，或把卡片往上拉，就能翻页").Style(s.FontSize(12), s.FontWeight(600), s.SingleLine(true))
				})
			})
		})
	})
}

// deckCard builds the card of the page pg, which lies under another while
// back holds.
func (a *app) deckCard(pg deckPage, back func() bool) {
	switch pg {
	case deckDaily:
		a.dailyCard(back)
	case deckStyle:
		a.styleCard(back)
	case deckFM:
		a.fmSheet(back)
	case deckRadar:
		a.radarSheet(back)
	case deckWeek:
		a.weekSheet(back)
	}
}

// deckStrip is what shows on the strip of the page under the front one,
// in white as strong as ink: its name, next's, and which page of the n is
// in front.
func deckStrip(next func() deckPage, at func() int, n int, ink func() float32) {
	ui.Row().Style(s.Position(s.Absolute), s.Left(dailyPadX), s.Right(dailyPadX), s.Top(6), s.Height(deckPeek), s.Align(s.Center),
		s.TextColor(func() s.Color { return white.Alpha(ink()) })).Children(func() {
		ui.Box().Style(s.Grow(1), s.Basis(0))
		ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
			ui.Icon(iconUp).Style(square(11))
			ui.Text(now(func() string { return deckName(next()) })).Style(s.FontSize(11), s.FontWeight(650), s.SingleLine(true))
		})
		ui.Row().Style(s.Grow(1), s.Basis(0), s.Justify(s.End)).Children(func() {
			ui.Text(now(func() string { return fmt.Sprintf("%d / %d", at(), n) })).Style(s.FontSize(11), s.FontFeatures("tnum"), s.SingleLine(true))
		})
	})
}

// deckShade darkens the page it is put on by alpha, from black.
func deckShade(alpha func() float32) {
	ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Radius(dailyRadius),
		s.Background(func() s.Color { return s.RGBA(0, 0, 0, min(alpha(), 0.9)) })).PassThrough(true)
}

// deckEdge is a page's cut edge at its foot, catching the light, which
// tells it from the page under it of the same colors.
func deckEdge() {
	ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Clip(ui.Rect{X: r.X, Y: r.Y + r.H - dailyRadius, W: r.W, H: dailyRadius}, 0, func() {
			p.Border(ui.Rect{X: r.X + 0.5, Y: r.Y + 0.5, W: r.W - 1, H: r.H - 1}, white.Alpha(0.22), 1, dailyRadius)
		})
	})
}

// deckHoles is the row of holes along the top of a page, through which
// the pages are bound: as dark as dark, the paper's cut edge catching the
// light under each, faint at rest and plain as the calendar spreads. There
// are as many as fit a page wide, however far the page gives way.
func deckHoles(dark, wide func() float32) {
	holes := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(2*deckHoleY)).PassThrough(true)
	holes.Draw(func(p *ui.Painter, r ui.Rect) {
		dark := dark()
		lip := 0.28 * dark / deckHoleOpen
		from := r.X + dailyRadius + 12
		span := r.W - 2*(dailyRadius+12)
		count := max(1, int((wide()-2*(dailyRadius+12))/deckHoleGap)+1)
		gap := span / float32(max(1, count-1))
		y := r.Y + deckHoleY
		for i := range count {
			x := from + float32(i)*gap
			hole := ui.Rect{X: x - deckHoleR, Y: y - deckHoleR, W: 2 * deckHoleR, H: 2 * deckHoleR}
			p.Fill(hole, s.RGBA(0, 0, 0, dark), deckHoleR)
			p.Clip(ui.Rect{X: hole.X - 1, Y: y, W: hole.W + 2, H: deckHoleR + 2}, 0, func() {
				p.Border(ui.Rect{X: hole.X - 0.5, Y: hole.Y - 0.5, W: hole.W + 1, H: hole.H + 1}, white.Alpha(lip), 1, deckHoleR+0.5)
			})
		}
	})
	redrawnAs(holes, func() [2]float32 { return [2]float32{dark(), wide()} })
}

// deckClicked reports whether the card of a page of the calendar was
// clicked, and not let go of after a pull.
func (a *app) deckClicked(clicked bool) bool {
	return clicked && !a.deck.let
}
