package app

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Tall, as a window on a screen turned on its side is, Now Playing puts the
// cover and the controls in a row over the lyrics, which take the width
// under them (#74). Beside the cover, the column, centered on the screen's
// height, left the lyrics a strip as narrow as the window less the cover,
// and started them level with the cover, a third of the way down: the room
// over them stayed empty.

const (
	// npPortraitEnter is how many times taller than wide the view must be
	// to go over to the tall layout, and npPortraitLeave how much it must
	// come back under to leave it: a window resized about the threshold
	// would go between the two at every step.
	npPortraitEnter = 1.2
	npPortraitLeave = 1.1
	npPortraitGap   = 40  // between the head and the lyrics under it
	npPortraitColW  = 520 // how wide the column by the cover goes
	// npPortraitFoot is kept under the lyrics, for their tools: some more
	// than beside the cover, where the tools have the column's foot too.
	npPortraitFoot = npRowFoot + 12
)

// npPortraitView reports whether Now Playing in a view w wide and h high is
// laid out tall.
func (a *app) npPortraitView(w, h float32) bool {
	k := float32(npPortraitEnter)
	if a.more.npPortrait {
		k = npPortraitLeave
	}
	a.more.npPortrait = h > w*k
	return a.more.npPortrait
}

// npPortraitCover is how large the cover is, laid out tall, in a view w
// wide and h high: under a third of the width, a quarter of the height.
func npPortraitCover(w, h float32) float32 {
	return max(npCardCover, min(w*0.3, h*0.24, npSideMax(w)))
}

// npPortrait lays Now Playing out tall: the cover and, beside it, what
// plays and the controls, then the pane chosen under them, the width of
// the view. Calm, the controls fold up beside the cover, which stays, as
// do the lyrics.
func (a *app) npPortrait(v *npView) {
	cs := &a.more.npCalm
	w, h := v.w, v.h
	padX := func() float32 { return npSideX(w()) }
	gap := func() float32 { return max(40, npGapX(w())*0.75) }
	cover := func() float32 { return npPortraitCover(w(), h()) }
	colW := func() float32 { return max(npSideLeast, min(npPortraitColW, w()-2*padX()-cover()-gap())) }
	ui.Watch(func() float32 { return w() - 2*padX() }, func(w, _ float32) { a.npPaneWide(w) })
	// As tall as the cover, or as what goes beside it awake if that is
	// taller: calming folds it up, and the lyrics under it would move.
	beside := ui.NewSignal(cs.headH)
	headH := func() float32 { return max(cover(), beside.Get()) }
	const top = npTabsHeight + npTabsGap
	page := ui.Column().Style(s.Grow(1), s.Basis(0), s.MinHeight(0), s.Padding(top, 0, npPortraitFoot, 0))
	page.Children(func() {
		ui.Row().Style(s.Height(headH), s.Shrink(0), s.PaddingX(padX), s.Gap(gap), s.Align(s.Center)).Children(func() {
			a.npCover(v, cover)
			col := ui.Column().Style(s.Width(colW), s.Shrink(0))
			col.Children(func() {
				ui.Column().Style(s.Gap(4), s.Shrink(0)).Children(func() { a.npInfo(v, just(float32(22))) })
				// The heart and the comments at the left, the menu at the
				// right, as under a song in a list. Calm, they fold up.
				a.npFold(v.calm, func() {
					ui.Row().Style(s.Padding(6, 0, 10, 0), s.MarginX(-6), s.Gap(14), s.Align(s.Center)).Children(func() {
						a.npActions(v, 20)
						ui.Spacer()
						a.songMenuOf(v.tr, false, 20, just(white.Alpha(0.7)), "更多", nil)
					})
				})
				a.npControls(v)
			})
			ui.Watch(func() float32 {
				if v.calm() > 0 {
					return 0
				}
				return col.Size().Get().Height
			}, func(h, _ float32) {
				if h > 0 {
					cs.headH = h
					beside.Set(h)
				}
			})
		})
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(0), s.MarginTop(npPortraitGap), s.MarginX(padX)).
			Children(func() { a.npPaneBody(v) })
		// The lyrics' tools go under the lyrics, in the room the view
		// leaves at its foot.
		a.npLyricTools(v, func() ui.Rect {
			return ui.Rect{X: padX(), Y: page.Size().Get().Height - npPortraitFoot + 8, W: w() - 2*padX()}
		})
	})
}

// The drum the perspective lyrics go round, laid out tall: the lines are
// laid out flat, down the pane, and each is drawn where it would be on a
// drum whose front is level with the line sung, npDrumFocus of the way down
// the pane, its axis across it. A line a distance s down from the front
// would be an angle s/r round: drawn r·sin of it from the front, turned
// as far away, smaller as far as it went back, fainter the further round
// it is, and gone over the top or under the foot. It turns away as a
// face of the drum seen square on does, squashed to the cosine of its
// angle: each line turned in 3D about its own axis drew elsewhere than
// it was hit.
const (
	npDrumFocus = 0.4  // how far down the pane the line sung is
	npDrumDepth = 1100 // the distance the drum is seen from
	npDrumMost  = 1.45 // the furthest round a line is drawn, in radians
)

// npDrumRadius is the drum's radius for lines size high, the tilt the
// listener set (0 to 2) and room, how far the pane runs over the line
// sung: at the usual tilt each line goes about a tenth of a right angle
// further round than the one before it, at the most about a fifth; at
// none, the drum is flat. A window taller than the drum at the usual tilt
// reaches makes it larger, as much at every tilt, for its lines to fill
// the pane rather than leave it bare over and under them.
func npDrumRadius(size, tilt, room float32) float32 {
	pitch := size*1.25 + 26 // a line and the room about it
	usual := pitch / 0.16
	// Lines are gone a little short of the drum's top (npDrumAt's light).
	grow := max(1, room/(usual*0.95))
	return grow * pitch / max(0.01, 0.16*tilt)
}

// npDrumPose is where a line goes on the drum: shift is how far to move
// it from where it was laid out, scale how much smaller it is for being
// further back, squash how much shorter for turning away, and light how
// much of it shows.
type npDrumPose struct {
	shift, scale, squash, light float32
}

// npDrumAt is the pose of a line laid out s below the drum's front (above
// it, negative), on a drum r in radius.
func npDrumAt(s, r float32) npDrumPose {
	th := max(-npDrumMost, min(npDrumMost, s/r))
	sin, cos := math.Sincos(float64(th))
	y := r * float32(sin)
	back := r * (1 - float32(cos))
	return npDrumPose{
		shift:  y - s,
		scale:  npDrumDepth / (npDrumDepth + back),
		squash: float32(cos),
		light:  clamp01(1 - abs32(th)/npDrumMost*1.15),
	}
}
