package app

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A row taken out of a list leaves quietly: it stops taking room at once,
// drawn where it was for a moment as it fades, a little smaller and
// softer, while the rows after it slide up into its place, together, on
// the curve the songs of a list move on as they close a gap (#304). The item
// is gone at once: what is drawn is only its picture going. In Lite it
// fades as the rows slide, shorter; with motion off it is simply gone.

// The times of a row leaving, and in Lite.
const (
	rowLeaveFade      = 180 * time.Millisecond
	rowLeaveClose     = 280 * time.Millisecond
	rowLeaveLiteFade  = 150 * time.Millisecond
	rowLeaveLiteClose = 150 * time.Millisecond
)

// rowClose is the curve the rows after one leaving close up on, and rowStill
// has a list's rows go to their places at once, as it is sorted.
var (
	rowClose = ui.CubicBezier(0.22, 0.8, 0.25, 1)
	rowStill = ui.Animation{Duration: time.Nanosecond}
)

// A leaveRow is a row of a list: the item of key, or, gone, one on its way
// out, which of them gone counts.
type leaveRow[K comparable] struct {
	key  K
	gone int
}

// A leaving is what a ui.List shows whose rows leave quietly: rows are its
// items, those gone among them for as long as they are seen going.
type leaving[K comparable] struct {
	a      *app
	c      *ui.Context
	rows   *ui.Signal[[]leaveRow[K]]
	most   int // the most rows seen going at once: more simply go
	n      int
	ghosts map[int]rowGhost
	move   func(ui.Animation)
	moves  ui.Animation
}

// A rowGhost is a row on its way out: how tall it was, and what draws it as
// it was.
type rowGhost struct {
	h    float32
	draw func()
}

func newLeaving[K comparable](a *app, most int) *leaving[K] {
	return &leaving[K]{a: a, c: ui.Current(), rows: ui.NewSignalFunc([]leaveRow[K](nil), slices.Equal[[]leaveRow[K]]), most: most, ghosts: map[int]rowGhost{}, moves: rowStill}
}

// moving gives l the list its rows show in, by what sets how they move.
func (l *leaving[K]) moving(move func(ui.Animation)) {
	l.move = move
	move(l.moves)
}

func (l *leaving[K]) moveBy(anim ui.Animation) {
	l.moves = anim
	if l.move != nil {
		l.move(anim)
	}
}

// set has the list show keys. The rows gone since, the rest there in their
// order and nothing new among them, leave as ghost says of each, if it gives
// what draws it; same says the list is the one before, sorted and searched as
// it was.
func (l *leaving[K]) set(keys []K, same bool, ghost func(K) (h float32, draw func())) {
	plain := make([]leaveRow[K], len(keys))
	for i, k := range keys {
		plain[i] = leaveRow[K]{key: k}
	}
	was := l.rows.Peek()
	fade, shut := rowLeaveTimes(l.a.motion)
	var rows []leaveRow[K]
	gone, j := []int{}, 0
	if same && l.a.motion != motionOff {
		for _, r := range was {
			switch {
			case r.gone != 0:
				rows = append(rows, r)
			case j < len(keys) && r.key == keys[j]:
				rows = append(rows, r)
				j++
			default:
				if h, draw := ghost(r.key); draw != nil {
					l.n++
					l.ghosts[l.n] = rowGhost{h, draw}
					gone = append(gone, l.n)
					rows = append(rows, leaveRow[K]{r.key, l.n})
				}
			}
		}
	}
	if j < len(keys) || len(gone) > l.most || len(rows) == 0 {
		// Something came, or the list is another.
		clear(l.ghosts)
		l.moveBy(rowStill)
		l.rows.Set(plain)
		return
	}
	if len(gone) > 0 {
		ease := rowClose
		if l.a.motion == motionLite {
			ease = nOutCubic
		}
		l.moveBy(ui.Animation{Duration: shut, Ease: ease})
		l.c.After(max(fade, shut), func() {
			l.rows.Set(slices.DeleteFunc(slices.Clone(l.rows.Peek()), func(r leaveRow[K]) bool { return slices.Contains(gone, r.gone) }))
			for _, n := range gone {
				delete(l.ghosts, n)
			}
		})
	}
	l.rows.Set(rows)
}

// index is which item row i of the list is, those leaving not counted.
func (l *leaving[K]) index(i int) int {
	rows := l.rows.Get()
	if len(l.ghosts) == 0 {
		return i
	}
	n := i
	for _, r := range rows[:min(i, len(rows))] {
		if r.gone != 0 {
			n--
		}
	}
	return n
}

// ghost shows r, if it is a row leaving: taking no room, the rows after it
// rising over it, it fades where it was, a little smaller and softer, and
// takes neither the pointer nor the focus.
func (l *leaving[K]) ghost(r leaveRow[K]) bool {
	if r.gone == 0 {
		return false
	}
	g, ok := l.ghosts[r.gone]
	if !ok {
		return true
	}
	fade, _ := rowLeaveTimes(l.a.motion)
	k := ui.NewAnimated(0, ui.Animation{Duration: fade, Ease: nOutCubic, NonMotion: true})
	k.Set(1)
	ui.Box().Style(s.Height(0)).IgnoreInput(true).AccessHidden(true).Children(func() {
		el := ui.Column().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(g.h), s.Align(s.Stretch),
			ui.LiveOpacity(func() float32 { return 1 - clamp01(k.Get()) }))
		if l.a.motion == motionFull {
			el.Style(ui.LivePose(func() s.Transform { return s.Transform{Scale: 1 - 0.03*k.Get()} })).
				Blur(func() float64 { return float64(3 * k.Get()) })
		}
		el.Children(g.draw)
	})
	return true
}

// rowLeaveTimes are how long a row takes to fade, and the rows after it to
// close up, in the motion a.
func rowLeaveTimes(m int) (fade, close time.Duration) {
	if m == motionLite {
		return rowLeaveLiteFade, rowLeaveLiteClose
	}
	return rowLeaveFade, rowLeaveClose
}
