package app

import (
	"fmt"
	"math"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

var white = s.RGB(255, 255, 255)

// npTextStart is when the playback controls and lyrics begin to appear.
const npTextStart = 0.45

// npPageBackground fades out what the transparent view still shows through
// before the page is unmounted, and fades it back after it is built again.
func npPageBackground(progress float32) float32 {
	return 1 - easeRange(progress, 0.52, 1)
}

// How Now Playing opens and closes. They end at rest rather than settling as
// a spring does, for what flies to land with nothing left of its speed, and
// closing starts gently, or it would cross the handover in a couple of frames.
var (
	npOpening = ui.Animation{Duration: 580 * time.Millisecond, Ease: ui.CubicBezier(0.32, 0.72, 0, 1)}
	npClosing = ui.Animation{Duration: 500 * time.Millisecond, Ease: ui.CubicBezier(0.42, 0, 0.12, 1)}
)

// npShown reports whether Now Playing is open.
func (a *app) npShown() bool { return a.nowPlaying && a.pl.Current() != nil }

// npCovers reports whether Now Playing has come to rest over the whole
// window, the page under it out of sight.
func (a *app) npCovers() bool { return a.npAt() >= 1 }

// npStep has Now Playing open and close as the app says: how far it is, npK,
// is shared by the playback view and the page beneath it, so their handover
// stays in sync even if the animation reverses midway.
func (a *app) npStep() {
	a.npK = ui.NewAnimated(b2f(ui.Untrack(a.npShown)), npOpening)
	follow(a.npShown, func(open, was bool) {
		if a.win != nil && open != was {
			// The window buttons light over its dark backdrop, and as the
			// theme over the pages (Windows).
			buttons := mygo.ThemeSystem
			if open {
				buttons = mygo.ThemeDark
			}
			a.win.SetWindowButtonsTheme(buttons)
		}
		move := npClosing
		if open {
			move = npOpening
		}
		if a.motion == motionOff || a.pl.Current() == nil {
			a.npK.Jump(b2f(open))
			return
		}
		a.npK.Animate(b2f(open), move)
	})
	// The player measures the analysis only while its pane shows.
	follow(func() bool { return a.npShown() && a.npPane == paneAnalysis }, func(on, _ bool) {
		player.SetAnalyzing(on)
		if !on {
			// Shown again, its sleeve is there already, not coming in.
			a.an.sleeveTrack = music.TrackKey{}
		}
	})
}

// nowPlayingLayer holds Now Playing over the whole window, growing out of
// the player bar as it opens and folding back into it as it closes: the
// bar's shape opens up to the window, showing the view through it, the view
// staying put where it is at full size, so that nothing in it stretches.
func (a *app) nowPlayingLayer() {
	c, open := ui.Current(), now(a.npShown)
	ui.Show(func() bool { return open() || a.npAt() > 0 }, func() {
		ui.OnCleanup(func() {
			if a.backdropCache.canvas != nil || a.backdropCache.before != nil {
				a.releaseSoon()
			}
			a.backdropCache = backdropCache{}
			a.wallState.track, a.wallState.find = music.TrackKey{}, wallFind{}
			a.npPointer = false
		})
		ui.Box().PassThrough(true).Style(fills, s.Background(s.RGB(0, 0, 0)), ui.LiveOpacity(now(func() float32 {
			dim := 0.4 * a.npAt()
			if a.settings.GlobalGlass {
				dim *= npPageBackground(a.npAt())
			}
			return dim
		})))
		// On its way out, the window under it takes the clicks.
		full := ui.Box().Style(fills).IgnoreInput(func() bool { return !open() })
		reveal := &nowPlayingReveal{a: a, from: func() ui.Rect {
			from := a.barBox.LayoutBounds()
			if from.W <= 0 {
				size := ui.Untrack(c.Size().Get)
				from = ui.Rect{Y: size.Height - playerBarHeight, W: size.Width, H: playerBarHeight}
			}
			return from
		}}
		ui.Watch(func() bool { return a.npAt() < 1 }, func(moving, _ bool) {
			if moving {
				full.Effect(reveal)
			} else {
				full.Effect(nil)
			}
		})
		ui.Effect(func() {
			a.npAt()
			full.Repaint()
		})
		full.Children(func() {
			a.nowPlayingView()
			// Over the view, not in it: they don't fade with it, for what they
			// take over from in the bar has left.
			a.flights()
		})
	})
}

// Round the composite in one draw. Clipping the subtree itself makes each
// transformed child share a changing clip mask the size of the reveal.
// The composite has the window's fixed size throughout the transition.
type nowPlayingReveal struct {
	a    *app
	from func() ui.Rect // the player bar, which it grows from
}

func (*nowPlayingReveal) EffectMargin() ui.Point { return ui.Point{} }

func (r *nowPlayingReveal) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	k, from := ui.Untrack(r.a.npAt), r.from()
	scale := p.Scale()
	src := ui.Rect{X: inset.X, Y: inset.Y, W: box.W * scale, H: box.H * scale}
	p.Clip(lerpRect(from, box, k), from.H/2*(1-k), func() { p.ImageRegion(content, src, box, ui.ImageOptions{}) })
}

// npView is what the parts of Now Playing share while it shows.
type npView struct {
	tr     func() *music.Track // what plays, or as it goes, played last
	accent func() s.Color
	w, h   func() float32
	calm   func() float32 // how calm it is, 0 to 1
	// controls is whether the tabs and the buttons over the view show.
	controls func() bool
	pane     func() int
}

// art is the cover of what plays, nil while it loads.
func (v *npView) art(a *app) func() *artwork {
	return now(func() *artwork { return a.art.get(sizedImage(v.tr().Album.ImageURL, 600), true) })
}

// nowPlayingView fills the window with what plays: its cover over a slow
// drift of its own colors, the controls, and lyrics that follow the song.
func (a *app) nowPlayingView() {
	c := ui.Current()
	win := c.Size()
	tint := now(func() s.Color {
		if shown := a.npArt; shown != nil && !shown.failed {
			return shown.tint
		}
		return s.RGB(120, 120, 130)
	})
	v := &npView{
		tr:     lasting(a.pl.Current),
		accent: func() s.Color { return tint().Mix(white, 0.45) },
		w:      func() float32 { return win.Get().Width },
		h:      func() float32 { return win.Get().Height },
		// A menu open from it (律动效果, the song's menu) takes the pointer
		// out of the view, over it: the controls stay while it is open, the
		// one it came from among them.
		controls: now(func() bool { return (a.npPointer || a.menu.open) && !a.more.npCalm.calm }),
	}
	v.pane = now(func() int { return a.npPaneFor(v.tr()) })
	follow(tint, func(tint, _ s.Color) { a.glowColor = tint.Mix(white, 0.75) })
	follow(func() bool { return a.settings.NpLight }, func(on, _ bool) { a.npScrub.lamp = on })
	follow(func() bool { return commentable(v.tr()) }, func(can, _ bool) {
		if !can && a.npComments {
			a.npComments = false
			a.redraw()
		}
	})
	follow(func() music.TrackKey { return v.tr().Key() }, func(music.TrackKey, music.TrackKey) { a.commentsFor(v.tr()) })
	follow(func() int { return a.npPane }, func(raw, _ int) {
		// The comments are a drawer now, not a pane.
		if raw == paneComments && !a.npComments {
			a.npComments = true
			a.redraw()
		}
	})
	follow(v.pane, func(pane, _ int) { a.npPane = pane })
	a.npDrawer = easedOn(a.npCommentsOut, npDrawerMove)

	glassy := now(func() bool { return a.settings.GlobalGlass && c.Vibrancy().Get() })
	root := ui.Box().Style(fills, s.TextColor(white), s.Background(func() s.Color {
		if glassy() {
			return s.Transparent
		}
		return s.Hex("#0b0b0d")
	}),
		// The view comes in through the bar's glass, and what is on it later,
		// once there is room for it.
		ui.LiveOpacity(func() float32 { return easeRange(a.npAt(), 0, 0.3) }))
	v.calm = a.npCalmness(root)
	root.Children(func() {
		// 换景 draws a set of its own over the whole view.
		when(func() bool {
			lines, _ := a.shownLyrics()
			return a.sceneOn(lines)
		}, func() { a.sceneStage(v.tr, v.art(a), now(func() *artwork { return a.npArt }), v.accent) }, func() {
			a.backdrop(now(func() *artwork { return a.npArt }), tint, func() float32 {
				if glassy() {
					return 0.53
				}
				return 1
			})
		})
		// Over the backdrop, which is positioned too: positioned elements
		// paint over those in the flow.
		ui.Column().Style(fills, ui.LiveOpacity(func() float32 { return easeRange(a.npAt(), npTextStart, 0.95) })).
			Children(func() { a.nowPlayingBody(v) })
		a.commentDrawer(v.tr, v.w)
		a.npCalmCover(v)
	})
}

// npPaneFor is the pane that shows for tr: the one chosen, or what stands in
// its place. An episode has what it is about and its captions in place of
// lyrics; a song, lyrics in place of those.
func (a *app) npPaneFor(tr *music.Track) int {
	switch program := tr.IsEpisode(); {
	case program && (a.npPane == paneWall || a.npPane == paneWiki || a.npPane == paneAnalysis):
		return paneQueue
	case program && (a.npPane == paneLyrics || a.npPane == paneStage):
		if a.captionsOn() {
			return paneCaptions
		}
		return paneProgram
	case program && a.npPane == paneCaptions && !a.captionsShown():
		return paneProgram
	case !program && (a.npPane == paneProgram || a.npPane == paneCaptions), a.npPane == paneWiki && !wikiShown(tr):
		return a.lyricsPaneChosen()
	case a.npPane == paneComments:
		return paneLyrics
	}
	return a.npPane
}

// The ways Now Playing is laid out, by its pane and its shape.
const (
	npBeside = iota // the pane beside the cover
	npTall          // the pane under it (#74)
	npStage         // the pane takes the whole view
	npAnalysis
	npWall
)

func (a *app) nowPlayingBody(v *npView) {
	// The top strip drags the window; the chevron closes the view,
	// showing only while the pointer is in the window, as the pane tabs do.
	groupClose := runtime.GOOS == "linux"
	by(func() bool { return a.npFull }, func(full bool) {
		strip := ui.Row().Style(s.Height(topBar()), s.Shrink(0), centered)
		if !full {
			// In full screen there is no window to drag.
			strip.DragWindow()
		}
		if !groupClose {
			strip.Children(func() { a.npCloseButton(v.controls) })
		}
	})
	a.npTopButtons(v.controls, groupClose)
	by(func() int {
		switch v.pane() {
		case paneStage:
			return npStage
		case paneAnalysis:
			return npAnalysis
		case paneWall:
			return npWall
		}
		if a.npPortraitView(v.w(), v.h()) {
			return npTall
		}
		return npBeside
	}, func(lay int) {
		switch lay {
		case npStage:
			// The stage takes the whole view: the lyrics are the show, the
			// controls a slim bar at the foot.
			a.stage(v.tr, v.accent)
			a.stageBar(v)
		case npAnalysis:
			a.analysisPane(v.tr, v.accent, v.w, v.h, v.calm)
		case npWall:
			// The wall takes the whole view too, under the song playing.
			ui.OnCleanup(func() { a.wallState.track, a.wallState.find = music.TrackKey{}, wallFind{} })
			a.wallPane(v)
		case npTall:
			a.npPortrait(v)
		default:
			a.npBesides(v)
		}
	})
	// Keep one strip over every layout, so its selection can travel both
	// ways across the wall too, even when interrupted by another choice.
	a.npTabsRow(v)
}

// npHeights is how tall what is in the cover's column came out, awake: what
// plays, all that goes under it and the cover, and of that what folds up as
// Now Playing calms.
type npHeights struct{ info, under, folded float32 }

// npSides is how the cover's column is laid out at two moments, awake and
// calm: how large the cover is, and whether it goes beside the title.
type npSides struct {
	npHeights
	room           float32 // the height it has awake
	coverA, coverC float32
	cardS          float32 // the cover beside the title
	side           float32 // the column's width, which both need
	cardA, cardC   bool
	// stacked has the heart, the comments and the menu under the artist:
	// narrow, beside the title they left it a few letters.
	stacked bool
}

// sides lays the cover's column out in a view w wide and h high, for the
// lyrics beside it not to wrap anew as it goes from one moment to the other.
// Awake, the cover is as large as the room the tabs over it and what goes
// under it leave; calm, what folds up and the tabs are gone, and it grows
// into their room. Too short for a cover over the title (under npCardCover),
// it goes beside it, small, as the mini window's card has it, and from there
// grows over it as the view calms.
func (a *app) sides(w, h float32, m npHeights) npSides {
	if m.info <= 0 {
		m.info = 52
	}
	if m.under <= 0 {
		m.under = npRestGuess - 80
	}
	cs, bar := &a.more.npCalm, topBar()
	big := func(room, under float32) float32 {
		return min(npSideMax(w), room-npTitleGap-m.info-under)
	}
	d := npSides{npHeights: m, room: h - bar - npRowFoot, side: npSideLeast}
	d.coverA = big(d.room-2*(npTabsHeight+npTabsGap), m.under)
	d.coverC = d.coverA
	if a.settings.NpCalm {
		d.coverC = max(d.coverA, big(h-bar-npCalmFoot, m.under-m.folded))
	}
	// With some slack, for a window resized about the threshold not to
	// go between the two at every step.
	card := func(cover float32, was bool) bool {
		if was {
			return cover < npCardCover+npCardSlack
		}
		return cover < npCardCover
	}
	cs.cardA, cs.cardC = card(d.coverA, cs.cardA), card(d.coverC, cs.cardC)
	d.cardA, d.cardC = cs.cardA, cs.cardC
	d.cardS = max(72, min(112, (h-bar)*0.2))
	if !d.cardA {
		d.side = max(d.side, d.coverA)
	}
	if !d.cardC {
		d.side = max(d.side, d.coverC)
	}
	// By the column awake, which calming does not change.
	d.stacked = d.cardA || max(npSideLeast, d.coverA) < npStackWidth
	return d
}

// inner is how wide what is in the column is with it lay of the way to calm:
// as wide as the cover is then, for the progress and the controls to line up
// with it; the room the column keeps past it, for the calm cover, stays empty.
func (d npSides) inner(lay float32) float32 {
	switch {
	case d.cardA && !d.cardC:
		return max(npSideLeast, lerp(d.cardS, d.coverC, lay))
	case !d.cardA:
		return max(npSideLeast, lerp(d.coverA, d.coverC, lay))
	}
	return npSideLeast
}

// tall is how tall what is in the column is, awake.
func (d npSides) tall() float32 {
	if d.cardA {
		return max(d.cardS, d.info) + d.under
	}
	gap := float32(npTitleGap)
	if !d.stacked {
		gap += npBesideGap
	}
	return d.coverA + gap + d.info + d.under
}

// npBesideGap is how much further under the cover the title is with the
// heart and the menu beside it.
const npBesideGap = 8

// npBesides lays Now Playing out wide: the cover's column, and the pane
// chosen beside it. As the view calms, the controls first fade (npCalmFade),
// then the column closes up and the cover grows, on one curve (npCalmLay).
func (a *app) npBesides(v *npView) {
	cs := &a.more.npCalm
	heights := ui.NewSignal(cs.heights)
	sides := ui.NewMemo(now(func() npSides { return a.sides(v.w(), v.h(), heights.Get()) }))
	lay := func() float32 { return npCalmLay(v.calm()) }
	padX := func() float32 { return npSideX(v.w()) }
	gapX := func() float32 { return npGapX(v.w()) }
	ui.Watch(func() float32 { return v.w() - 2*padX() - sides.Get().side - gapX() }, func(w, _ float32) { a.npPaneWide(w) })

	row := ui.Row().Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.PaddingX(padX), s.Gap(gapX), s.Align(s.Stretch),
		// Calm, the room under the column for the lyrics' tools is gone.
		s.PaddingBottom(func() float32 { return lerp(npRowFoot, npCalmFoot, lay()) }))
	row.Children(func() {
		// The rest of the column's room is for the lyrics to stay put.
		ui.Row().Style(s.Width(func() float32 { return sides.Get().side }), s.Shrink(0), s.Align(s.Stretch)).Children(func() {
			ui.Column().Style(s.Width(func() float32 { return sides.Get().inner(lay()) }), s.Shrink(0), s.Justify(s.Center)).Children(func() {
				type shape struct{ cardA, cardC, stacked bool }
				by(func() shape { d := sides.Get(); return shape{d.cardA, d.cardC, d.stacked} }, func(shape) {
					a.npSide(v, sides.Get, lay, func(m npHeights) {
						cs.heights = m
						heights.Set(m)
					})
				})
			})
		})
		// The pane starts level with the cover beside it, but below the
		// tabs, which start level with the pane's top: they come and go
		// with the pointer, so they sit out of the flow, never over it.
		// It stays put as the view calms: the lyrics would slide. Eased:
		// going over to the card or back moves the cover's top, which the
		// lyrics would follow in one jump.
		coverTop := func() float32 { d := sides.Get(); return (d.room - d.tall()) / 2 }
		top := ui.AnimateTo(func() float32 { return max(coverTop(), npTabsHeight+8) }, ui.Animation{Duration: 300 * time.Millisecond, Ease: motionEase})
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.PaddingTop(top.Get)).Children(func() { a.npPaneBody(v) })
		// The lyrics' tools go under the volume, in the room the column
		// leaves at its foot: out of its flow, which moves nothing in it.
		a.npLyricTools(v, func() ui.Rect {
			d := sides.Get()
			return ui.Rect{X: padX(), Y: coverTop() + d.tall() + 12, W: d.inner(0)}
		})
	})
}

// npPaneWide has what the pane shows know how wide it is.
func (a *app) npPaneWide(w float32) {
	if a.more.npPaneW != w {
		a.more.npPaneW = w
		here().changed()
	}
}

// npLyricTools are the lyrics' tools, at in the row or the page of the pane,
// while its lyrics have use for them.
func (a *app) npLyricTools(v *npView, at func() ui.Rect) {
	set := now(func() lyricToolSet {
		if v.pane() != paneLyrics {
			return lyricToolsNone
		}
		return a.lyricToolsFor()
	})
	ui.Show(func() bool { return set() != lyricToolsNone && v.calm() < 0.5 }, func() {
		a.lyricTools(func() music.Ref { return v.tr().Ref() }, at, set)
	})
}

// npSide is what is in the cover's column, d how it is laid out and lay how
// far it is to calm: the cover, what plays and the controls. It tells
// measured how tall they came out, awake.
func (a *app) npSide(v *npView, d func() npSides, lay func() float32, measured func(npHeights)) {
	at := ui.Untrack(d)
	card, grows := at.cardA, at.cardA && !at.cardC
	// k is how far a card has gone over to a cover over the title.
	k := func() float32 {
		if !grows {
			return 0
		}
		return lay()
	}
	var info, foot ui.Element
	var folds []ui.Element
	infoFill := func() {
		a.npInfo(v, func() float32 {
			if card {
				return lerp(19, 22, k())
			}
			return 22
		})
	}
	if card {
		// The card, and on the way to a cover over the title: the
		// cover and what plays placed by hand, each between where
		// the card has it and where the cover over the title would.
		cover := func() float32 { d := d(); return lerp(d.cardS, d.coverC, k()) }
		cardH := func() float32 { d := d(); return max(d.cardS, d.info) }
		// Room for what plays under the cover is made by the time it
		// fades in there, halfway.
		ui.Box().Style(s.Shrink(0), s.Height(func() float32 { return max(cardH(), cover()+(npTitleGap+d().info)*clamp01(k()*2)) })).Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(func() float32 { return lerp((cardH()-d().cardS)/2, 0, k()) })).
				Children(func() { a.npCover(v, cover) })
			// What plays cannot slide across the cover growing under
			// it: it fades out beside the cover, and in under it.
			info = ui.Column().Style(s.Position(s.Absolute), s.Gap(4), s.Right(0), s.Left(func() float32 {
				if k() < 0.5 {
					return cover() + 16
				}
				return 0
			}), s.Top(func() float32 {
				if k() < 0.5 {
					return (max(cover(), d().info) - d().info) / 2
				}
				return cover() + npTitleGap
			}), ui.LiveOpacity(func() float32 { return abs32(1 - k()*2) })).Children(infoFill)
		})
	} else {
		a.npCover(v, func() float32 { d := d(); return lerp(d.coverA, d.coverC, lay()) })
		if at.stacked {
			info = ui.Column().Style(s.MarginTop(npTitleGap), s.Shrink(0), s.Gap(4)).Children(infoFill)
		}
	}
	more := func(size float32) ui.Element {
		return a.songMenuOf(v.tr, false, size, just(white.Alpha(0.7)), "更多", nil)
	}
	if !at.stacked {
		ui.Row().Style(s.MarginTop(npTitleGap+npBesideGap), s.Shrink(0), s.Gap(8), s.Align(s.Center)).Children(func() {
			info = ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(infoFill)
			a.npFade(ui.Row(), v.calm).Style(s.Gap(8), s.Align(s.Center), s.Shrink(0)).Children(func() {
				a.npActions(v, 22)
				more(22).Style(s.MarginRight(-8))
			})
		})
	}
	foot = ui.Column().Style(s.Shrink(0)).Children(func() {
		if at.stacked {
			// The heart and the comments at the left, the menu at the
			// right, as under a song in a list. Calm, they fold up.
			folds = append(folds, a.npFold(v.calm, func() {
				ui.Row().Style(s.PaddingBottom(10), s.MarginX(-6), s.Gap(14), s.Align(s.Center), s.PaddingTop(func() float32 {
					if card {
						return lerp(14, 6, k())
					}
					return 6
				})).Children(func() {
					a.npActions(v, 20)
					ui.Spacer()
					more(20)
				})
			}))
			// Folded, what plays keeps some room under it.
			ui.Box().Style(s.Height(func() float32 { return 10 * lay() }))
		} else {
			ui.Box().Style(s.Height(18))
		}
		folds = append(folds, a.npControls(v)...)
	})
	ui.Watch(func() npHeights {
		m := npHeights{info: info.Size().Get().Height, under: foot.Size().Get().Height}
		for _, f := range folds {
			m.folded += f.Size().Get().Height
		}
		if v.calm() > 0 || m.info == 0 || m.under == 0 {
			return npHeights{} // on its way, or not laid out yet
		}
		return m
	}, func(m, _ npHeights) {
		if m.under > 0 {
			measured(m)
		}
	})
}

// Now Playing grows with its window rather than keeping to a column in the
// middle of it: in a wide window the room beside the cover's column, the
// gap after it, the cover and the lyrics' type all grow, so that the
// lyrics, still set from the left, take the width rather than leaving its
// right empty. Past npMaxWidth the two keep together in the middle.

// npMaxWidth is how wide the cover's column and the pane beside it go, at
// most.
const npMaxWidth = 1680

// npSideX is how far in from the sides of a view w wide the cover's column
// and the pane are: a share of the width, at least 72.
func npSideX(w float32) float32 {
	return max(72, w*0.075, (w-npMaxWidth)/2)
}

// npGapX is the room between the cover's column and the pane.
func npGapX(w float32) float32 {
	return max(64, min(136, w*0.055))
}

// npSideMax is how large the cover goes in a view w wide, room allowing.
func npSideMax(w float32) float32 {
	return min(w*0.34, 540)
}

// npLyricGrow is how much larger than at its usual size the lyrics are set
// in a pane paneW wide: none up to 640, at most a quarter more.
func npLyricGrow(paneW float32) float32 {
	return max(1, min(1.25, 1+(paneW-640)/1600))
}

// npLyricEdge is how far from the lyrics pane's top and foot their lines
// fade out.
const npLyricEdge = 72

// npTabsHeight is how tall the row of Now Playing's tabs is, for what is
// under it to start below it.
const npTabsHeight = 28

const (
	npTabsGap = 16 // between the tabs and the cover under them, at least
	npRowFoot = 44 // under the cover's column, for the lyrics' tools
	// npCalmFoot is kept under the column calm: with none, a wide window
	// at its least height grew the cover until the progress touched its
	// foot, half out of sight (the user, 1.3.3-test.1).
	npCalmFoot   = 28
	npRestGuess  = 270 // what goes under the cover, before it is laid out
	npCoverLeast = 96  // the cover's least size, in the shortest window
	npSideLeast  = 280 // how narrow the cover's column goes
	// npStackWidth is the column's width under which the heart, comments
	// and menu go under the title rather than beside it.
	npStackWidth = 380
	// npCardCover is how large the cover must come out over the title;
	// smaller, it goes beside it (the card).
	npCardCover = 150
	npCardSlack = 16 // how much larger it must be to leave the card
	npTitleGap  = 28 // between the cover and the title under it
)

// npPaneBody fills Now Playing's pane with the one chosen.
func (a *app) npPaneBody(v *npView) {
	type shown struct {
		pane  int
		track music.TrackKey // for those of one song
	}
	by(func() shown {
		at := shown{pane: v.pane()}
		switch at.pane {
		case paneWiki, paneProgram, paneCaptions:
			at.track = v.tr().Key()
		}
		return at
	}, func(at shown) {
		switch at.pane {
		case paneLyrics:
			a.lyricsPane(v)
		case paneWiki:
			a.wikiPane(v.tr())
		case paneProgram:
			a.programPane(v.tr())
		case paneCaptions:
			a.captionsPane(v)
		default:
			a.queuePane()
		}
	})
}

// npInfo is what plays, under or beside the cover: the title, and the
// singers under it.
func (a *app) npInfo(v *npView, titleSize func() float32) {
	by(a.pl.Radio, func(radio string) {
		if radio != "" {
			a.radioChip(radio)
		}
	})
	line, title := a.marqueeLine("np-title", func() string { return v.tr().Name }, titleSize, 700, -0.3)
	// Match fly-title's grayscale glyph coverage so landing on Windows
	// does not snap from grayscale AA to ClearType RGB subpixel fringes
	// after the opening motion finishes.
	line.Style(ui.LivePose(s.Transform{X: -1e-4}))
	a.npSpot.title = title.Style(ui.LiveOpacity(func() float32 { return b2f(!a.npTitleFlying()) }))
	links := func() ui.Element {
		return a.artistLinks(v.tr, white.Alpha(0.6), white, true).Style(s.FontSize(15), s.SingleLine(true))
	}
	when(func() bool { return v.tr().Explicit }, func() {
		// Its E before the singers (#87), not by the title, which flies.
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
			explicitBadge(white.Alpha(0.6), s.RGB(28, 28, 32), 14)
			links().Style(s.Shrink(1), s.MinWidth(0))
		})
	}, func() { links() })
}

// npActions are the heart, the comments, in a room the two listening, and
// 添加到歌单, by what plays.
func (a *app) npActions(v *npView, size float32) {
	ink := just(white.Alpha(0.7))
	a.likeCountButton(v.tr, size, ink)
	a.commentCountButton(v.tr, size, ink)
	a.djToggleButton(ink, just(white), size, size+16)
	when(a.inTogether, func() {
		// In a room, the two: what opens it (the song menu's row
		// does too).
		a.togetherAvatars(size, white, s.RGB(40, 36, 46))
	})
	by(func() music.TrackKey { return v.tr().Key() }, func(music.TrackKey) { a.npAddButton(v.tr(), size, white.Alpha(0.7)) })
}

// npControls are the progress, the times by it, play and the volume, under
// what plays; calm, all but the progress fold up. It returns what folds.
func (a *app) npControls(v *npView) []ui.Element {
	pl := a.pl
	smoke := func() s.Color { return v.accent().Mix(white, 0.35) }
	sp := &a.npSpot
	sp.track, sp.fill, sp.smoke = just(white.Alpha(0.18)), just(white.Alpha(0.9)), smoke
	sp.scrub = a.flown(a.scrubber(&a.npScrub, sp.track, sp.fill, smoke, 16))
	digits := s.Of(s.FontSize(11), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
	// As tall with the quality's badge as without it: the badge goes
	// while the next song loads, and the column would move with it.
	times := a.npFold(v.calm, func() {
		// The times by the progress turn over on their own, not only as
		// the next line of the lyrics comes or the pointer moves (#602).
		ticks := a.nTicks(here(), true)
		// The times take a half each, so that the quality's badge between
		// them keeps the progress's middle as either time changes width:
		// as the seconds turned, it moved with them, and the glyphs of its
		// label hopped from one pixel grid to another (#639).
		ui.Row().Style(s.Height(16), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() {
				ui.Text(func() string { ticks(); return clock(pl.Position()) }).Style(digits)
			})
			// An episode's speed, where a song shows its quality.
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				when(a.aidjOverlayActive, a.djVoiceBadge)
				when(func() bool { return v.tr().IsEpisode() }, a.speedButton, func() { a.qualityBadge(v.accent) })
				a.listeningCountBadge(v.tr, v.accent)
			})
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Justify(s.End)).Children(func() {
				ui.Text(func() string {
					ticks()
					if pl.Loading() {
						return "正在缓冲…"
					}
					return "-" + clock(pl.Duration()-pl.Position())
				}).Style(digits)
			})
		})
	})
	// Calm, the controls fold up, play too: what plays is all
	// there is to see.
	controls := a.npFold(v.calm, func() {
		ui.Box().Style(s.Padding(14, 0, 18, 0)).Children(func() {
			_, play := a.transport(just(white), just(white.Alpha(0.45)), v.accent, 28)
			sp.play = a.flown(play)
		})
	})
	volume := a.npFold(v.calm, func() {
		ui.Row().Style(s.Justify(s.Center)).Children(func() {
			a.npVolume(28, white.Alpha(0.7), white.Alpha(0.18), white.Alpha(0.5))
		})
	})
	return []ui.Element{times, controls, volume}
}

// npTabsRow stays level with the cover's left. While searching the wall,
// the field and tabs stay even when the pointer leaves the window.
func (a *app) npTabsRow(v *npView) {
	wall := func() bool { return v.pane() == paneWall }
	in := easedOn(func() bool { return v.controls() || wall() && a.wallState.find.open }, npRevealing)
	gone := func() float32 { return npCalmFade(v.calm()) }
	row := ui.Row().Style(s.Position(s.Absolute), s.Top(topBar()), s.Left(func() float32 { return npSideX(v.w()) }),
		s.Height(npTabsHeight), s.Gap(6), s.Align(s.Center), ui.LiveOpacity(func() float32 { return in.Get() * (1 - gone()) })).
		IgnoreInput(func() bool { return a.npLetsThrough(v.calm()) })
	row.Children(func() {
		a.paneTabs(v, row)
		when(func() bool { return v.pane() == paneStage }, a.stageStyleButton)
		when(wall, a.wallFindField)
	})
}

// npRevealing is how the controls come with the pointer in the window, and go.
var npRevealing = ui.Animation{Duration: 200 * time.Millisecond, NonMotion: true}

// reveal fades e in while shown holds, as while the pointer is in the
// window, and out when it does not.
func reveal(e ui.Element, shown func() bool) ui.Element {
	return e.Style(ui.LiveOpacity(easedOn(shown, npRevealing)))
}

// lyricsPaneChosen is the pane of lyrics the listener chose last: what
// the app starts on, before the player is made. Now Playing shows an
// episode's in place of either.
func (a *app) lyricsPaneChosen() int {
	if a.settings.LyricsStage {
		return paneStage
	}
	return paneLyrics
}

// The panes of Now Playing.
const (
	paneLyrics = iota
	paneQueue
	paneStage
	paneComments
	paneProgram
	paneCaptions
	paneWall
	paneWiki
	paneAnalysis
)

// npTab is a tab of Now Playing: its pane, and what it says.
type npTab struct {
	pane  int
	label string
}

// npTabs returns the tabs of Now Playing, in order, for what plays: ⌘1
// chooses the first, ⌘2 the second, and on.
func (a *app) npTabs() []npTab {
	if tr := a.pl.Current(); tr != nil && tr.IsEpisode() {
		tabs := []npTab{{paneProgram, "简介"}}
		if a.captionsShown() {
			tabs = append(tabs, npTab{paneCaptions, "字幕"})
		}
		return append(tabs, npTab{paneQueue, "待播清单"})
	}
	// The comments have no tab: they come out from the right, in their
	// drawer, from the comments button (ui_comment_drawer.go).
	tabs := []npTab{{paneLyrics, "歌词"}, {paneStage, "律动"}, {paneAnalysis, "分析"}, {paneQueue, "待播清单"}, {paneWall, "选歌"}}
	if wikiShown(a.pl.Current()) {
		tabs = append(tabs, npTab{paneWiki, "百科"})
	}
	return tabs
}

// paneTabs fills row with the tabs of Now Playing, a pill sliding under them
// to the one chosen.
func (a *app) paneTabs(v *npView, row ui.Element) {
	move := growOpen
	if a.motion == motionLite {
		move = motionFast
	}
	x, w, h := ui.NewAnimated(0, move), ui.NewAnimated(0, move), float32(0)
	// Drawn on the row, under the tabs: over them, it would bend their words.
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		if w := w.Peek(); w > 0 {
			p.Fill(ui.Rect{X: r.X + x.Peek(), Y: r.Y + (r.H-h)/2, W: w, H: h}, white.Alpha(0.14), h/2)
		}
	})
	ui.Effect(func() {
		x.Get()
		w.Get()
		row.Repaint()
	})
	names := now(func() string { return fmt.Sprint(a.npTabs()) })
	tabs := map[int]ui.Element{}
	ui.DynamicOn(names, func(string) {
		clear(tabs)
		for _, t := range a.npTabs() {
			tabs[t.pane] = a.paneTab(v, t.pane, t.label)
		}
	})
	type chosen struct {
		pane  int
		names string
		size  ui.Size
	}
	ui.Watch(func() chosen {
		at := chosen{pane: v.pane(), names: names()}
		if tab, ok := tabs[at.pane]; ok {
			at.size = tab.Size().Get()
		}
		return at
	}, func(at, _ chosen) {
		if at.size.Width == 0 {
			return // not laid out yet
		}
		b, r := tabs[at.pane].LayoutBounds(), row.LayoutBounds()
		if h = b.H; w.Peek() == 0 || a.motion == motionOff {
			x.Jump(b.X - r.X)
			w.Jump(b.W)
			return
		}
		x.Set(b.X - r.X)
		w.Set(b.W)
	})
}

// choosePane shows pane i in Now Playing, remembering lyrics or the stage,
// whichever was chosen, for the next song.
func (a *app) choosePane(i int) {
	a.npPane = i
	if (i == paneLyrics || i == paneStage) && a.settings.LyricsStage != (i == paneStage) {
		a.settings.LyricsStage = i == paneStage
		a.settings.save()
	}
}

// radioChip says which radio plays, over the title: a click on it, or on
// its cross, leaves the radio, playing on the song.
func (a *app) radioChip(name string) {
	icon, exit := iconRadio, "退出私人 FM"
	switch {
	case name == heartRadio:
		icon, exit = iconHeartFill, "退出心动模式"
	case isRoam(name):
		exit = "退出风格漫游"
	}
	chip := ui.ButtonBase().FocusRing(false).Label(exit).Tooltip(exit).OnClick(a.exitRadio)
	over := hovering(chip)
	chip.Style(s.Gap(5), s.Padding(3, 6, 3, 8), s.Margin(0, 0, 4, -8), s.Radius(999), s.Align(s.Center), s.AlignSelf(s.Start),
		s.Background(white.Alpha(0)), s.TextColor(white.Alpha(0.6)), s.Hover(s.Background(white.Alpha(0.12)), s.TextColor(white.Alpha(0.85))), turnColors)
	chip.Children(func() {
		ui.Icon(icon).Style(square(12))
		ui.Text(radioLabel(name)).Style(s.FontSize(11.5), s.FontWeight(700), s.LetterSpacing(0.3))
		ui.Icon(iconX).Style(square(11), s.Opacity(func() float32 { return 0.5 + 0.5*b2f(over.Get()) }))
	})
}

// qualityTier is the quality a stream plays at, as the badge under the
// progress names it: "" for one under lossless, or a lossless one not yet
// decoded far enough to tell. NetEase serves a better file than its level says: asked for Hi-Res, it answered "lossless" for
// every song of a listener's cache, a third of them 24-bit or 96 kHz, where
// its own lossless goes to 48 kHz/16-bit at most; and a FLAC of the
// listener's own is "lossless" by its name. So the file decides too: past
// 48 kHz or 16 bits, Hi-Res. 超清母带 only NetEase can say (1.4.1-test.11).
func qualityTier(st *player.Stream, rate, bits int) string {
	switch {
	case st == nil:
		return ""
	case st.Level == "jymaster":
		return "超清母带"
	case st.Level == "jyeffect":
		return "高清臻音"
	case st.Level == "sky":
		return "沉浸环绕声"
	case st.Level == "hires" || bits == 1:
		return "Hi-Res"
	case !music.Lossless(st.Level) || rate <= 0:
		return ""
	case bits >= 24 || rate > 48000:
		return "Hi-Res"
	}
	return "无损"
}

// qualityBadge names a lossless stream, Hi-Res or 超清母带, as it plays: words
// alone, in the cover's color, the same for each. The row of times they sit in
// is as tall: a taller badge's top was cut off as the row folded open again
// after Now Playing calmed (1.4.1-test.10).
func (a *app) qualityBadge(accent func() s.Color) {
	by(func() string {
		st := a.pl.Stream()
		rate, bits := a.pl.SourceFormat()
		label := qualityTier(st, rate, bits)
		if st != nil && st.FallbackSource != "" {
			fb := sourceName(st.FallbackSource) + " 替代"
			if label != "" {
				return fb + " · " + label
			}
			return fb
		}
		return label
	}, func(label string) {
		if label == "" {
			return
		}
		ui.Box().Style(s.Height(16), centered).Label("音质：" + label).Children(func() {
			ui.Text(label).Style(s.FontSize(11), s.FontWeight(600), s.SingleLine(true),
				s.TextColor(func() s.Color { return accent().Mix(white, 0.5).Alpha(0.8) }))
		})
	})
}

// stageBar is the slim bar along the foot of the stage: what plays, where
// it is, and the controls.
func (a *app) stageBar(v *npView) {
	pl, ink := a.pl, just(white.Alpha(0.6))
	ui.Column().Style(s.Padding(0, 48, 28, 48), s.Shrink(0), s.Gap(10)).Children(func() {
		a.scrubber(&a.npScrub, just(white.Alpha(0.18)), just(white.Alpha(0.9)), func() s.Color { return v.accent().Mix(white, 0.35) }, 14)
		// Calm, what plays and the controls fade, the progress stays.
		a.npFade(ui.Row(), v.calm).Style(s.Gap(14), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(12), s.Align(s.Center)).Children(func() {
				by(func() music.TrackKey { return v.tr().Key() }, func(music.TrackKey) {
					tr := staying(v.tr)
					pic := a.picture(coverOf{url: func() string { return tr().Album.ImageURL }, px: just(600)})
					ui.Show(func() bool { return pic.Get() != nil }, func() {
						cover := ui.Box().Label("律动封面").Style(square(44), s.Shrink(0))
						a.coverContext(cover, tr)
						cover.Children(func() { artImage(pic.Get, 8, nArtIn(func() bool { return pic.Get() != nil })) })
					})
				})
				ui.Column().Style(s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(func() string { return v.tr().Name }).Style(s.FontSize(14), s.FontWeight(700), s.SingleLine(true))
					a.artistLinks(v.tr, white.Alpha(0.55), white).Style(s.FontSize(12), s.SingleLine(true))
				})
				a.likeCountButton(v.tr, 17, ink)
				a.commentCountButton(v.tr, 17, ink)
				by(func() music.TrackKey { return v.tr().Key() }, func(music.TrackKey) { a.npAddButton(v.tr(), 17, white.Alpha(0.6)) })
				a.songMenuOf(v.tr, false, 17, ink, "更多", nil).Style(s.MarginLeft(-10))
			})
			a.transport(just(white), just(white.Alpha(0.45)), just(white), 22)
			ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Justify(s.End)).Children(func() {
				ticks := a.nTicks(here(), false)
				ui.Text(func() string { ticks(); return clock(pl.Position()) + " / " + clock(pl.Duration()) }).
					Style(s.FontSize(11.5), s.FontFeatures("tnum"), s.TextColor(white.Alpha(0.5)))
			})
		})
	})
}

// paneTab is the tab of pane, called label.
func (a *app) paneTab(v *npView, pane int, label string) ui.Element {
	on := func() bool { return v.pane() == pane }
	return ui.ButtonBase().FocusRing(false).Label(label).OnClick(func() { a.choosePane(pane) }).
		Style(s.Padding(6, 14), s.Radius(999), s.Shrink(0), s.Background(white.Alpha(0)), s.TextColor(white.Alpha(0.55)), turnColors,
			s.When(on, s.TextColor(white)), s.When(func() bool { return !on() }, s.Hover(s.Background(white.Alpha(0.06))))).
		Children(func() { ui.Text(label).Style(s.FontSize(13), s.FontWeight(600)) })
}

// lyricToolsFor is which of the lyrics' tools go with those of what plays:
// none to size or time while they load, or with none.
func (a *app) lyricToolsFor() lyricToolSet {
	switch lines, _ := a.shownLyrics(); {
	case len(lines) == 0:
		return lyricToolsNone
	case lyrics.IsPlain(lines):
		return lyricToolsPlain
	}
	return lyricToolsAll
}

// lyricsPane shows the lyrics of what plays.
func (a *app) lyricsPane(v *npView) {
	type shown struct {
		track  music.TrackKey
		lines  listID
		loaded bool
		tall   bool
	}
	by(func() shown {
		lines, loaded := a.shownLyrics()
		return shown{v.tr().Key(), sliceID(lines), loaded, a.more.npPortrait}
	}, func(at shown) {
		lines, _ := a.shownLyrics()
		tr := v.tr()
		q := a.quietShown(tr, lines, at.loaded)
		if len(lines) == 0 {
			col := quietUnder(ui.Column(), q.dim).Style(s.Grow(1))
			if at.loaded {
				col.Style(centered)
			}
			col.Children(func() {
				if !at.loaded {
					lyricsSkeleton(npShimmer())
					return
				}
				ui.Text(now(a.noLyricsText)).Style(s.FontSize(24), s.FontWeight(700), s.TextColor(white.Alpha(0.4)))
			})
		} else if lyrics.IsPlain(lines) {
			// Tall, the lyrics have the width of the view: centered in it.
			npFadeBar(a.plainLyrics(lines, now(func() float32 { return 24 * a.lyricScale() }), at.tall), v.calm)
			return
		} else {
			pos := func() time.Duration { return a.pl.Position() + a.lyricShift(tr.Ref()) }
			scroll := a.timedLines(timedLines{
				lines: func() []lyrics.Line { return lines },
				pos:   pos,
				cur:   lyrics.Index,
				dots:  true,
				menu:  a.lyricLineMenu,
				seek:  func(to time.Duration) { a.pl.Seek(to - a.lyricShift(tr.Ref())) },
				style: func(pane ui.Rect) linesStyle {
					st := a.lyricStyle(pane, v.h(), at.tall)
					st.quiet = q.on()
					return st
				},
				// Under the hot comment, gone, not drawn faint.
				hidden: func() bool { return q.dim() > 0.98 },
				calm:   v.calm,
			})
			a.lyricFace(scroll)
		}
		a.quietCard(q, func() float32 { return v.h() * 0.18 })
	})
}

// lyricStyle is how Now Playing's lyrics are set in pane, where it was laid
// out in the view h high.
func (a *app) lyricStyle(pane ui.Rect, h float32, tall bool) linesStyle {
	set := &a.settings
	// The lines dissolve at the pane's edges rather than being cut there:
	// a blurred line cut in half showed as a hard seam. The perspective
	// lyrics fade the pane as a whole, through an image of it; the flat
	// ones fade each line by where it is (linesStyle.edges), which costs
	// nothing: redrawing the image each frame made resizing the window
	// stutter.
	// Tall, the drum fades its lines as they turn away, and by the pane's
	// edges as the flat ones do: through the pane's image, the lines it
	// scales were drawn about points as far below them as the pane is
	// from the window's top, and those before the one sung crowded onto it.
	drum := set.LyricPerspective && tall
	st := linesStyle{size: 30 * a.lyricScale() * npLyricGrow(a.more.npPaneW), weight: 800, lineHeight: 1.25,
		edges: !set.LyricPerspective || drum, veil: set.LyricPerspective && !drum,
		// Tall, the flat lyrics have the width of the view under the cover:
		// set from the left, they left its right half empty. The perspective
		// ones keep to their arc, which turns about their left ends.
		center: tall && !set.LyricPerspective, foot: h * 0.5, right: barLane}
	if set.LyricPerspective {
		st.tilt = 2 * clamp01(float32(set.LyricTilt))
		if a.motion != motionOff {
			st.bounce = clamp01(float32(set.LyricBounce))
		}
	}
	switch {
	case st.tilt > 0 && pane.H > 0 && drum:
		// Tall, the lyrics go round a drum: the line sung flat and centered
		// two fifths of the way down the pane, those before and after it
		// turning away over the top and under the foot (npDrum). The arc,
		// set beside the cover, turned the whole pane about its left edge
		// and put the line sung by the window's height, a little under the
		// head: across the width, the lines slid off down to the right.
		// By the room the pane shows, under the head and over its foot: the
		// scroll's own box runs past it.
		st.focusY = max(1, min(pane.H, h-npPortraitFoot-pane.Y)*npDrumFocus)
		st.drumR = npDrumRadius(st.size, st.tilt, st.focusY)
		st.center = true
		st.top, st.foot = st.focusY, max(h*0.5, pane.H-st.focusY)
	case st.tilt > 0 && pane.H > 0:
		// The sung line passes through the rightmost point of the arc.
		st.focusY = max(1, min(pane.H, h*0.53-pane.Y))
		st.arcInset, st.arcRadius = min(125, pane.W*0.17), pane.H*0.82
		st.top, st.right, st.foot = st.focusY, 8+st.arcInset*st.tilt, max(h*0.5, pane.H-st.focusY)
	default:
		// The glow round the line sung reaches further than the line's
		// own padding: the pane clipped it at its left and top, a hard
		// edge round a line set large or glowing bright (#596). The pane
		// reaches that much further, its lines kept where they were.
		st.room = lyricGlowRoom(st.size)
		st.top = st.room
	}
	// The perspective lyrics blur as they always did; the regular view
	// as the listener chose. Never to save power.
	st.blurLevel = clamp01(float32(set.LyricBlurLevel))
	st.blur = (st.focusY > 0 || set.LyricBlur) && !set.PowerSaver && st.blurLevel > 0
	return st
}

// linesStyle is how timedLines sets its lines: the size, weight and
// leading of their type; quiet nearly hides them, under a hot comment.
type linesStyle struct {
	size             float32
	weight           int
	lineHeight       float32
	top, right, foot float32 // the room over, right of and under the lines
	focusY           float32 // active line's anchor in the pane, or 0 in the regular view
	blur             bool    // the lines other than the one sung are blurred
	blurLevel        float32 // how much, 0 to 1, 0.5 as designed
	edges            bool    // lines fade as they near the pane's top and foot
	veil             bool    // the pane fades there as a whole
	arcInset         float32 // horizontal room reserved for the arc's rightmost point
	arcRadius        float32
	tilt             float32 // 1 preserves the original arc, 0 uses the flat layout
	center           bool    // the lines are centered in the pane, not set from the left
	drumR            float32 // the radius of the drum the lines go round, tall, or 0
	bounce           float32 // the strength of the automatic scroll's overshoot
	quiet            bool
	// room is how far the pane reaches left of and above where its lines
	// are, for the glow (lyricGlowRoom).
	room float32
	// view is how high the pane is, less that: where the lines show, which
	// they fade and are brought to by.
	view float32
}

// lyricGlowRoom is how much further than a line's padding the glow round
// it reaches, lines of size set: 3 sigma of its widest blur.
func lyricGlowRoom(size float32) float32 {
	return max(0, float32(math.Ceil(float64(3*lineGlowWide*size)))-10)
}

// scrollEdgeFade changes the alpha of the scrolled content itself. Narrow
// bands blend the layer on the GPU and CPU without drawing a colored veil.
type scrollEdgeFade struct {
	depth, bottom float32
	top           func() float32
}

func (scrollEdgeFade) EffectMargin() ui.Point { return ui.Point{} }

func (f scrollEdgeFade) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	scale := p.Scale()
	draw := func(from, to, alpha float32) {
		src := ui.Rect{X: inset.X, Y: inset.Y + from*scale, W: box.W * scale, H: (to - from) * scale}
		dst := ui.Rect{X: box.X, Y: box.Y + from, W: box.W, H: to - from}
		p.ImageRegion(content, src, dst, ui.ImageOptions{Tint: white.Alpha(alpha)})
	}
	edge := min(f.depth, box.H/4)
	top, bottom, fade := float32(0), box.H, f.top()
	if fade > 0 {
		top = edge
	}
	if f.bottom > 0 {
		bottom -= edge
	}
	draw(top, bottom, 1)
	const bands = 24
	for i := range bands {
		from, to := edge*float32(i)/bands, edge*float32(i+1)/bands
		alpha := easeRange((from+to)/2, 0, edge)
		if fade > 0 {
			draw(from, to, lerp(1, alpha, fade))
		}
		if f.bottom > 0 {
			draw(box.H-to, box.H-from, lerp(1, alpha, f.bottom))
		}
	}
}

// lineEdge is how much of a line shows by the top and foot of the lyrics'
// pane, view high, its middle at mid down it as it shows, scrolled and held
// back by the glide: faded by where it was laid out instead, the line gone
// out at the top showed for a frame as the glide went to the next, a flash at
// the lyrics' top (#202).
func lineEdge(mid, view float32) float32 {
	return min(easeRange(mid, 0, npLyricEdge), easeRange(view-mid, 0, npLyricEdge))
}

// place is where a line of the lyrics shows with its middle at mid down the
// pane, from where it is laid out, and how much of it does: faded by the
// pane's edges, and round the arc or the drum.
func (st *linesStyle) place(mid float32) (at s.Transform, light float32) {
	at, light = s.Transform{Scale: 1, OriginX: s.Frac(0), OriginY: s.Frac(0.5)}, 1
	if st.center {
		at.OriginX = s.Frac(0.5)
	}
	if st.edges && st.view > 0 {
		light = lineEdge(mid, st.view)
	}
	if r := st.arcRadius; r > 0 {
		// The left end follows a circle; the line turns gently
		// outward with its radius as the lyrics roll past.
		dy := max(-0.8*r, min(0.8*r, mid-st.focusY))
		dx := float32(math.Sqrt(float64(r*r - dy*dy)))
		angle := float32(math.Atan2(float64(dy), float64(dx))) * (0.45 * 180 / math.Pi)
		at.Rotate, at.X = angle*st.tilt, max(0, st.arcInset-(r-dx))*st.tilt
	}
	if st.drumR > 0 {
		d := npDrumAt(mid-st.focusY, st.drumR)
		at.Y, at.ScaleX, at.ScaleY = d.shift, d.scale, d.scale*d.squash
		light *= d.light
	}
	return at, light
}

// lyricLineMenu copies the line pressed with the secondary button, l, which
// it stays at though the song goes on, with its translation if it has one,
// shown or not (#995).
func (a *app) lyricLineMenu(el ui.Element, l lyrics.Line) {
	if strings.TrimSpace(l.Text) == "" {
		return
	}
	a.contextMenu(el, true, func() [][]menuAction {
		copies := func(label, text string) menuAction {
			return menuAction{label: label, icon: iconCopy, do: func() {
				if copyText(text) != nil {
					a.say("lyrics", "歌词复制失败，请稍后再试")
				}
			}}
		}
		items := []menuAction{copies("复制原文", l.Text)}
		if strings.TrimSpace(l.Translation) != "" {
			items = append(items, copies("复制原文和翻译", l.Text+"\n"+l.Translation))
		}
		groups := [][]menuAction{items}
		if a.canOpenLyricCard() {
			groups = append(groups, []menuAction{{label: "生成歌词卡片", icon: iconImage, do: a.openLyricCard}})
		}
		return groups
	}, nil)
}

// timedLines are lines that follow what plays.
type timedLines struct {
	lines  func() []lyrics.Line
	pos    func() time.Duration
	cur    func([]lyrics.Line, time.Duration) int // the line sung then, -1 before the first
	seek   func(time.Duration)                    // to a line clicked
	menu   func(ui.Element, lyrics.Line)          // a line's, if any
	style  func(pane ui.Rect) linesStyle
	hidden func() bool
	calm   func() float32 // Now Playing calmness, if shown there
	dots   bool           // three dots stand through a long break (#428)
	foot   func()         // what follows the lines
}

// sungAt is where the lyrics are: the line sung, -1 for none, and the line
// the dots stand before through a break, -1 for none.
type sungAt struct{ cur, dots int }

// linesLaid is how timed lines were laid out last.
type linesLaid struct {
	mid  []float32 // the middle of each, from the top of the first
	h    []float32
	rest []float32 // the top each has with no dots open before it
	all  float32   // how high they all are, and what follows them
}

// lineGap is the gap between the lines.
const lineGap = interludeGap

// timedLines shows lines that follow what plays: the line sung lit, and
// brought to a third of the way down, or to the style's focus, as it
// changes; a click on one seeks to it.
func (a *app) timedLines(t timedLines) ui.Element {
	pl := a.pl
	scroll := ui.ScrollView()
	size := scroll.Size()
	style := ui.NewMemo(now(func() linesStyle {
		size.Get()
		pane := scroll.LayoutBounds()
		st := t.style(pane)
		st.view = pane.H - st.room
		return st
	}))
	st := style.Get

	var tick func() int
	at := ui.NewMemo(now(func() sungAt {
		tick()
		lines, pos := t.lines(), t.pos()
		at := sungAt{t.cur(lines, pos), -1}
		if t.dots {
			if next, from, to := interludeAfterLine(lines, at.cur); next >= 0 && pos >= from && pos < to {
				at.dots = next
			}
		}
		return at
	}))
	// Looked at again as the next line begins, or the dots before it. Whether
	// one comes is told with when: the song plays on between two readings, and
	// the last line may begin there.
	due := func() (time.Duration, bool) {
		lines, pos := t.lines(), t.pos()
		cur := lyrics.Index(lines, pos)
		if cur+1 >= len(lines) || !pl.Playing() {
			return 0, false
		}
		next := lines[cur+1].At - pos
		if t.dots {
			if i, from, _ := interludeAfterLine(lines, cur); i >= 0 && pos < from {
				next = from - pos
			}
		}
		return next + 20*time.Millisecond, true
	}
	tick = ticking(func() time.Duration { d, _ := due(); return d }, func() bool { _, on := due(); return on })

	g := newLyricGlide()
	var column, content ui.Element
	rows := map[int]ui.Element{}
	// A menu closes as what it was opened for scrolls away: the lines stay
	// where they are while one of theirs shows.
	held := ui.NewMemo(now(func() bool {
		if a.menu.open {
			for _, row := range rows {
				if a.menuHeld(row) {
					return true
				}
			}
		}
		return false
	}))
	resized := ui.NewSignal(0)
	laid := ui.NewMemo(func() *linesLaid {
		resized.Get()
		l := &linesLaid{all: content.Size().Get().Height}
		if column.Size().Get().Height == 0 {
			return l
		}
		top, rest := column.LayoutBounds().Y, float32(0)
		for i := range ui.Untrack(t.lines) {
			b := rows[i].LayoutBounds()
			l.mid, l.h, l.rest = append(l.mid, b.Y-top+b.H/2), append(l.h, b.H), append(l.rest, rest)
			rest += b.H + lineGap
		}
		return l
	})
	// shows is where what is laid out with its middle at mid down the lines
	// shows, down the pane, and how much further than the lines as a whole it
	// is held back, going with line i (lyricStep).
	shows := func(i int, mid float32) (at, behind float32) {
		st := st()
		at = st.top - st.room + mid - g.at()
		if at < -st.view/2 || at > st.view*1.5 {
			return at, 0 // well out of the pane, nothing to see go
		}
		behind = g.behind(i)
		return at - behind, behind
	}

	hovered := hovering(scroll)
	wheeled := ui.NewSignal(false)
	c, stopWheel := ui.Current(), func() {}
	scroll.OnScroll(func(ui.ScrollEvent) bool {
		stopWheel()
		wheeled.Set(true)
		stopWheel = c.After(1100*time.Millisecond, func() { wheeled.Set(false) })
		return false
	})
	npFadeBarWhen(scroll, t.calm, func() bool {
		h, w := hovered.Get(), wheeled.Get()
		return h || w
	})
	placed := ui.NewSignal(false)
	// aim brings the lines to the one sung: one after another if the song went
	// on or was sought, not if they were laid out anew.
	aim := func(stagger bool) {
		at, st, l := at.Peek(), style.Peek(), laid.Peek()
		if len(l.mid) == 0 || st.view <= 0 {
			return // not laid out yet
		}
		if held.Peek() || g.holding(hovered.Peek()) {
			return
		}
		// Bring the line sung to the center of the arc, or a third of the way
		// down. The dots through a break are a place of their own to go to.
		i, target := at.cur, float32(0)
		if at.dots >= 0 {
			i = at.dots
		}
		goal := func(i int, h float32) float32 {
			if st.focusY > 0 {
				return l.rest[i] + h/2
			}
			return l.rest[i] - st.view*0.3
		}
		if i >= 0 && i < len(l.rest) {
			h := l.h[i]
			if at.dots >= 0 {
				h = interludeHeight(st)
			}
			target = goal(i, h)
		}
		most := st.top + l.all + st.foot - (st.view + st.room)
		target = max(0, min(target, most))
		// Opening: they are there, rather than scrolling as the view grows.
		atOnce := !placed.Peek() || ui.Untrack(a.npAt) < 0.5
		// Further than the pane shows, they come as one block.
		by := target - g.set.Peek()
		if stagger && !atOnce && a.settings.LyricStagger && a.motion == motionFull && abs32(by) <= st.view {
			was := 0 // the line where the one sung goes
			for k := range l.rest {
				if abs32(goal(k, l.h[k])-g.set.Peek()) < abs32(goal(was, l.h[was])-g.set.Peek()) {
					was = k
				}
			}
			g.follow(target, st.bounce, max(0, i), was, len(l.rest))
		} else {
			g.to(target, st.bounce, atOnce)
		}
		placed.Set(true)
	}
	g.again = func() { aim(false) }

	scroll.TrackScroll(g.scroll).Style(s.Grow(1), s.Basis(0), s.MinHeight(0),
		s.PaddingTop(func() float32 { return st().top }), s.PaddingRight(func() float32 { return st().right }),
		s.PaddingBottom(func() float32 { return st().foot }), s.PaddingLeft(func() float32 { return st().room }),
		s.MarginTop(func() float32 { return -st().room }), s.MarginLeft(func() float32 { return -st().room }),
		ui.LiveOpacity(now(func() float32 { return b2f(placed.Get() && (t.hidden == nil || !t.hidden())) })),
		s.Pose(func() s.Transform {
			st := st()
			if st.arcRadius == 0 {
				return s.Transform{}
			}
			pane := size.Get()
			return s.Transform{RotateY: -19 * st.tilt, Perspective: max(700, pane.Width*2.7), OriginX: s.Frac(0), OriginY: s.Frac(st.focusY / pane.Height)}
		}))
	ui.Watch(func() bool { return st().veil }, func(on, _ bool) {
		if !on {
			scroll.Effect(nil)
			return
		}
		scroll.Effect(scrollEdgeFade{depth: npLyricEdge, top: func() float32 { return easeRange(ui.Untrack(g.at), 0, 16) }, bottom: 1})
	})
	// It fades the top only once scrolled: the effect follows no signal.
	ui.Watch(func() float32 { return easeRange(g.at(), 0, 16) }, func(_, _ float32) { scroll.Repaint() })

	type row struct {
		i    int
		line lyrics.Line
		next time.Duration // when the one after begins, 0 for none
	}
	scroll.Children(func() {
		content = ui.Column().Style(s.Shrink(0), ui.LivePose(func() s.Transform { return s.Transform{Y: -g.lag.Get()} }))
		content.Children(func() {
			column = ui.Column().Style(s.Gap(lineGap), s.Shrink(0))
			column.Children(func() {
				whole := now(func() bool { return a.settings.NpWholeLines })
				made := ui.NewMemo(now(func() listID { return sliceID(t.lines()) }))
				ui.For(func() []row {
					made.Get()
					whole()
					lines := t.lines()
					rows := make([]row, len(lines))
					for i, l := range lines {
						rows[i] = row{i: i, line: a.npLine(l)}
						if i+1 < len(lines) {
							rows[i].next = lines[i+1].At
						}
					}
					return rows
				}, func(r row) int { return r.i }, func(r row) {
					if t.dots {
						if next, from, to := interludeAfterLine(t.lines(), r.i-1); next == r.i {
							a.interludeDots(func() bool { return at.Get().dots == r.i }, from, to, t.pos, st, func() (s.Transform, float32) {
								st, l := st(), laid.Get()
								if r.i >= len(l.mid) {
									return s.Transform{}, 0
								}
								top := l.mid[r.i] - l.h[r.i]/2
								if r.i > 0 {
									top = l.mid[r.i-1] + l.h[r.i-1]/2 + lineGap
								}
								// Through an intro they stand at the pane's top, which the lines fade
								// by: they are what the lyrics are on, and show whole, closing up too
								// (fading them by it then would dim them at a stroke).
								st.edges = false
								mid, behind := shows(r.i, top+interludeHeight(st)/2)
								at, light := st.place(mid)
								at.Y -= behind
								return at, light
							})
						}
					}
					line := a.timedLine(r.i, r.line, r.next, at.Get, st, func() (s.Transform, float32, float32) {
						st, l := st(), laid.Get()
						if r.i >= len(l.mid) {
							at, light := st.place(-1e4) // not laid out yet
							return at, light, 0
						}
						mid, behind := shows(r.i, l.mid[r.i])
						at, light := st.place(mid)
						return at, light, behind
					})
					line.OnClick(func() { t.seek(r.line.At) })
					if t.menu != nil {
						t.menu(line, r.line)
					}
					rows[r.i] = line
					ui.Watch(line.Size().Get, func(_, _ ui.Size) { resized.Set(resized.Peek() + 1) })
				})
			})
			if t.foot != nil {
				t.foot()
			}
		})
	})
	type place struct {
		at   sungAt
		st   linesStyle
		laid *linesLaid
		held bool
	}
	// The layout too: the comments drawer narrows and widens the pane, the
	// lines wrap again, and the offset kept would show lines not sung yet
	// until the next one came (#56).
	ui.Watch(func() place { return place{at.Get(), st(), laid.Get(), held.Get()} }, func(to, from place) {
		// The dots coming push the lines under them down: those that set off
		// up later went further down first, and then back up.
		dots := to.at.dots >= 0 || from.at.dots >= 0
		aim(to.at != from.at && !dots && to.st == from.st && to.laid == from.laid)
	})
	return scroll
}

// timedLine is line i of timed lines, l, the one after beginning at next, 0
// for none: at is where they are, and place where it shows, how much of it,
// and how far it is held back.
func (a *app) timedLine(i int, l lyrics.Line, next time.Duration, at func() sungAt, style func() linesStyle, place func() (s.Transform, float32, float32)) ui.Element {
	// Through a break the line before is sung: the dots stand
	// for the one to come.
	on := func() bool { at := at(); return at.cur == i && at.dots < 0 }
	aligned := func() s.Alignment {
		if style().center {
			return s.Center
		}
		return s.Start
	}
	line := ui.ButtonBase().FocusRing(false).Label(l.Text)
	over, held := hovering(line), ui.NewMemo(now(func() bool { return a.menuHeld(line) }))
	hovered := func() bool { return over.Get() || held.Get() }
	// The line sung stands up out of the rest (#354): they are
	// drawn smaller, it at its size, 1.25 times theirs,
	// so that it wraps where it is laid out. On the drum the
	// drum sizes them, and they keep near it.
	scale := ui.AnimateTo(func() float32 {
		switch {
		case on():
			return 1
		case style().drumR > 0:
			return 0.94
		}
		return npLineRest
	}, a.npLineMotion())
	line.Style(s.Direction(s.Vertical), s.Align(aligned), s.Shrink(0), s.Padding(10, 12), s.Radius(14), s.Gap(6), s.When(hovered, s.Background(white.Alpha(0.06))),
		ui.LiveOpacity(func() float32 { _, light, _ := place(); return light }),
		ui.LivePose(func() s.Transform {
			at, _, behind := place()
			// The pose scales how far it is moved along with it.
			k := scale.Get()
			at.Scale, at.X, at.Y = at.Scale*k, at.X*k, at.Y*k-behind
			return at
		}))
	// far is how many lines away it is from the one sung, for its blur and
	// how dim it is with that, or 0 for neither.
	far := func() float32 {
		if at := at(); style().blur && at.cur >= 0 && !on() && !hovered() && !line.FocusVisible() {
			return abs32(float32(i - at.cur))
		}
		return 0
	}
	alpha := ui.AnimateTo(func() float32 {
		alpha := float32(0.28)
		if on() {
			alpha = 1
		} else if hovered() {
			alpha = 0.55
		}
		alpha *= 1 - 0.5*clamp01((far()-1)/4)
		if style().quiet {
			// Nearly gone under a hot comment.
			alpha *= quietFaded
		}
		return alpha
	}, npLineFade)
	blur := ui.AnimateTo(func() float32 {
		k := 2 * style().blurLevel
		return min(4*k, 0.9*far()*k)
	}, ui.Animation{Duration: 300 * time.Millisecond, NonMotion: true})
	face := func() []s.Attr {
		return []s.Attr{s.FontSize(func() float32 { return style().size }), s.FontWeight(style().weight), s.LineHeight(style().lineHeight), s.LetterSpacing(npLyricSpacing), s.TextAlign(aligned)}
	}
	line.Children(func() {
		var sung ui.Element
		// The glow under the line sung, where it was laid out: over its
		// letters, it tinted them. It is outside the text: in it, the depth
		// blur clearing as the line came on cut the glow to the text's box, a
		// hard-edged block for the first 0.3 s of each line (test.41). It
		// comes in on the text's own curve: at once at its full light while
		// the text was still coming in faint, it was ahead of the line. It
		// waits for the text, made after it, whose size it goes by.
		made := ui.NewSignal(false)
		when(func() bool { return made.Get() && on() && a.settings.NpLight && !style().quiet }, func() {
			in := ui.NewAnimated(0, npLineFade)
			ui.Watch(func() bool { return true }, func(_, _ bool) { in.Set(1) })
			ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Top(10), s.Left(func() float32 {
				if style().center {
					return (line.Size().Get().Width - sung.Size().Get().Width) / 2
				}
				return 12
			}), s.Width(func() float32 { return sung.Size().Get().Width }), s.Height(func() float32 { return sung.Size().Get().Height }),
				ui.LiveOpacity(in.Get)).Children(func() { by(style, func(st linesStyle) { a.lineGlow(l, next, st) }) })
		})
		text := ui.Column().Style(s.Align(aligned), s.Gap(6), s.MaxWidth(s.Percent(100)), ui.LiveOpacity(alpha.Get), s.Blur(blur.Get))
		text.Children(func() {
			sung = ui.Box().Style(s.MaxWidth(s.Percent(100)))
			sung.Children(func() {
				if len(l.Words) == 0 {
					ui.Text(l.Text).Style(ui.Untrack(face)...).Style(s.TextColor(white))
					return
				}
				// The line sung keeps its words for their room, unseen,
				// and is painted over them lit as far as it is
				// sung, through and across them (跟唱高亮).
				ui.RichText(func() {
					for _, wd := range l.Words {
						ui.Text(wd.Text)
					}
				}).Style(ui.Untrack(face)...).Style(s.TextColor(white), s.Opacity(func() float32 { return b2f(!on()) }))
				sung.Draw(func(p *ui.Painter, r ui.Rect) {
					if ui.Untrack(on) {
						a.paintLineSung(p, r, l, next, ui.Untrack(style))
					}
				})
				redrawn(sung, func() { on(); style() })
			})
			// The translation, or how it reads in its place (1.4.0).
			by(func() string {
				switch {
				case l.Translation != "" && a.settings.LyricTrans:
					return l.Translation
				case l.Roman != "" && a.settings.LyricRoman:
					return l.Roman
				}
				return ""
			}, func(under string) {
				if under != "" {
					// As large beside its line at any 歌词字号 (#881).
					ui.Text(under).Style(s.FontSize(now(func() float32 { return npUnderSize * a.lyricScale() })), s.FontWeight(600), s.TextColor(white.Alpha(0.7)), s.TextAlign(aligned))
				}
			})
		})
		made.Set(true)
	})
	return line
}

// npUnderSize is the size of a line's translation, at a 歌词字号 of 100%.
const npUnderSize = 17

// npLineFade is how a line's ink comes in as it is sung, and goes after.
var npLineFade = ui.Animation{Duration: 380 * time.Millisecond, NonMotion: true}

// lyricGlide scrolls the lyrics to the line sung with a damped spring: the
// offset goes to the line at once, in one frame, and the lines are held back
// by what the glide has still to go, its lag, which settles to nothing within
// half a pixel, in frames that only move them. Scrolled there smoothly, the
// spring crept over the last pixel for half a second: with a line following
// another every second or two, most of a song.
type lyricGlide struct {
	c      *ui.Context
	scroll *ui.ScrollState
	set    *ui.Signal[float32] // the offset it set, or the listener scrolled to
	before float32             // the one before, which a frame may still tell of
	most   float32             // how far the lines scrolled last
	lag    *ui.Signal[float32]
	frames *ui.FrameLoop

	on     bool
	spring lyricSpring
	start  time.Time
	// The moves the lines follow one after another, as they are at stepsAt,
	// apart changing with them, and what the line sung has to go of them all;
	// closing is when the listener took hold of the lines on the way
	// (lyric_stagger.go).
	steps            []lyricStep
	sung             float64
	stepsAt, closing time.Time
	apart            *ui.Signal[int]
	// When the listener last scrolled the lines: they stay where they
	// were taken for a while (lyricHold), to pick a line from, and then
	// again brings them back.
	took  time.Time
	stop  func()
	again func()
}

// lyricHold is how long the lines stay where the listener scrolled them
// before following the song again; lyricHoldOver, while the pointer
// stays over them.
const (
	lyricHold     = 4 * time.Second
	lyricHoldOver = 10 * time.Second
)

func newLyricGlide() *lyricGlide {
	g := &lyricGlide{c: ui.Current(), scroll: ui.NewScrollState(), set: ui.NewSignal(float32(0)), lag: ui.NewSignal(float32(0)), apart: ui.NewSignal(0), stop: func() {}}
	g.frames = ui.OnFrame(g.step)
	ui.Watch(g.scroll.Y, func(y, _ float32) {
		most := g.scroll.MaxY()
		reflowed := most != g.most
		g.most = most
		if abs32(y-g.set.Peek()) < 0.5 || abs32(y-g.before) < 0.5 {
			return
		}
		if !reflowed {
			// The listener took over: the offset takes what showed. A new
			// layout moving it to keep it in range is no scroll of theirs.
			g.took = g.c.Now()
			if g.on || len(g.steps) > 0 && g.closing.IsZero() {
				y = max(0, min(y+g.lag.Peek(), most))
				g.scroll.ScrollTo(0, y)
				g.on = false
				g.lag.Set(0)
				g.closeUp()
			}
			g.holding(true)
		}
		g.goes(y)
	})
	return g
}

func (g *lyricGlide) goes(y float32) {
	g.before = g.set.Peek()
	g.set.Set(y)
}

// at is the offset the lines show at.
func (g *lyricGlide) at() float32 { return g.set.Get() + g.lag.Get() }

// holding reports whether the lines stay where the listener scrolled
// them, rather than following the song, the pointer over them or not.
func (g *lyricGlide) holding(over bool) bool {
	g.stop()
	if g.took.IsZero() {
		return false
	}
	hold := lyricHold
	if over {
		hold = lyricHoldOver
	}
	if left := hold - g.c.Now().Sub(g.took); left > 0 {
		g.stop = g.c.After(left+20*time.Millisecond, g.again)
		return true
	}
	g.took = time.Time{}
	return false
}

// lyricOmega is the spring's ω: a line or two away, it comes within half a
// pixel in about 800 ms.
const lyricOmega = 10

// lyricSpring is a damped spring settling to nothing.
type lyricSpring struct{ a, b, decay, frequency float64 }

// newLyricSpring is the spring with left to go, at speed v.
func newLyricSpring(left, v, omega float64, bounce float32) lyricSpring {
	// Long seeks should land gently as well. Limit the bounce of a jump
	// across many lines without changing the speed of ordinary line changes.
	strength := float64(bounce) * 220 / max(220, math.Abs(left))
	ratio := 1 - 0.45*strength
	sp := lyricSpring{a: left, decay: omega * ratio, frequency: omega * math.Sqrt(1-ratio*ratio)}
	sp.b = v + sp.decay*sp.a
	if sp.frequency > 0 {
		sp.b /= sp.frequency
	}
	return sp
}

// at returns what is left to go after t seconds, and how fast it changes, in
// DIPs a second.
func (sp *lyricSpring) at(t float64) (left, v float64) {
	e := math.Exp(-sp.decay * t)
	if sp.frequency == 0 {
		left := sp.a + sp.b*t
		return left * e, (sp.b - sp.decay*left) * e
	}
	sin, cos := math.Sincos(sp.frequency * t)
	left = sp.a*cos + sp.b*sin
	return left * e, (sp.frequency*(sp.b*cos-sp.a*sin) - sp.decay*left) * e
}

// value returns the lag of the lines as one block at now, and how fast it
// changes.
func (g *lyricGlide) value(now time.Time) (lag, v float64) {
	if !g.on {
		return 0, 0
	}
	return g.spring.at(now.Sub(g.start).Seconds())
}

// to scrolls the lines to target, gliding from where they show, at the speed
// they went if they were on their way, or at once.
func (g *lyricGlide) to(target, bounce float32, atOnce bool) {
	if abs32(target-g.set.Peek()) < 0.5 && !atOnce {
		return // there, or on the way
	}
	now := g.c.Now()
	lag, v := g.value(now)
	shown := float64(g.set.Peek()) + lag
	g.scroll.ScrollTo(0, target)
	g.goes(target)
	g.on = !atOnce && !ui.Untrack(g.c.Preferences).ReduceMotion
	if !g.on {
		g.noSteps()
		g.lag.Set(0)
		return
	}
	g.start, g.spring = now, newLyricSpring(shown-float64(target), v, lyricOmega, bounce)
	g.lag.Set(float32(g.spring.a + g.stagger(now)))
	g.frames.Start()
}

// follow scrolls the lines to target as to does, one after another: line i of
// n is the one sung, going where line was stood.
func (g *lyricGlide) follow(target, bounce float32, i, was, n int) {
	by := float64(target - g.set.Peek())
	if math.Abs(by) < 0.5 {
		return
	}
	if !g.closing.IsZero() {
		g.noSteps()
	}
	now := g.c.Now()
	g.scroll.ScrollTo(0, target)
	g.goes(target)
	g.steps = append(g.steps, newLyricStep(now, by, bounce, i, was, n))
	lag, _ := g.value(now)
	g.lag.Set(float32(lag + g.stagger(now)))
	g.frames.Start()
}

// step has the lines where the glide is in a frame, and reports whether it
// goes on.
func (g *lyricGlide) step(f ui.Frame) bool {
	lag, v := g.value(f.Now)
	if lyricSettled(lag, v) {
		g.on, lag = false, 0
	}
	g.lag.Set(float32(lag + g.stagger(f.Now)))
	return g.on || len(g.steps) > 0
}

// queuePane lists the whole queue in play order, the track playing marked
// among the others: a click plays one there, and the list stays as it is.
func (a *app) queuePane() {
	a.queueRows(queueLook{
		text: white, head: white.Alpha(0.5), artist: white.Alpha(0.55), time: white.Alpha(0.4),
		on: white.Alpha(0.12), hover: white.Alpha(0.08), pill: white.Alpha(0.1), dark: a.nowPlaying,
		bar: func(list ui.Element) { barBeside(list, barLane) },
	}, 58, 42)
}

// npLineRest is how large Now Playing's lines are drawn beside the line
// sung, which is at its size.
const npLineRest = 0.8

// npLineMotion is how a line grows as it is sung and shrinks back after: a
// spring with motion full, a short ease without one lite, at once off.
func (a *app) npLineMotion() ui.Animation {
	switch a.motion {
	case motionOff:
		return ui.Animation{Duration: time.Millisecond}
	case motionLite:
		return ui.Animation{Duration: 220 * time.Millisecond, Ease: motionEase}
	}
	return ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.1}}
}
