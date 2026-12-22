package app

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// A song dragged to another place in the listener's own playlist lifts off
// the list, on a pane washed in its cover's color, and the songs it passes
// make room for it, their numbers with them; let go, it settles into that
// room, and the pane with it. Of songs chosen, the one grabbed stands for
// all, the others' sheets under it.

const (
	songRowH = 54 // a song row's height
	// songLiftOut is how far the pane of a song lifted reaches out past its
	// row, on each side, and songLiftUp over and under it.
	songLiftOut, songLiftUp = 8, 1
	// songDragFrom is how far a press moves before it drags its song, and
	// songDragEdge how near the list's top or bottom it scrolls the list.
	songDragFrom, songDragEdge = 5, 56
)

// songDrag is the song being dragged, or settling where it was let go.
type songDrag struct {
	on       bool
	playlist music.Ref
	id       music.TrackKey   // the song grabbed
	ids      []music.TrackKey // all that move, in their order
	from     int              // where it was listed
	slot     int              // where it would be
	n        int              // counts drags, for each to have a card of its own
	y        float32          // the top of its card, in the window

	base        float32 // where the first song's row was, in the window, as the list was at scroll
	scroll      float32
	left, width float32 // where the rows are

	pressed     bool    // a press on a row may become a drag
	pressY      float32 // where it was, and how far down the row
	grabY       float32
	settling    bool
	settleAt    time.Time
	droppedAt   time.Time // when a press that dragged ended, which clicks nothing
	pointer     float32   // where the pointer is, for the list to scroll by
	top, bottom float32   // where the list shows, clear of the bars
}

// moving reports whether the song is in the pointer's hand.
func (d *songDrag) moving() bool { return d.on && !d.settling }

// dropped reports whether the press just ended dragged a song.
func (d *songDrag) dropped() bool { return d.moving() || time.Since(d.droppedAt) < 50*time.Millisecond }

// dragged has row, of the song at at, drag it where the list can be ordered.
func (l *trackList) dragged(row ui.Element, at func() int, tr func() *music.Track) {
	a, d := l.a, &l.a.songDrag
	row.OnPointer(func(e ui.PointerEvent) {
		switch e.Kind {
		case ui.PointerPress:
			d.pressed = e.Button == 0 && !d.moving() && a.orderable(l.tracks) != nil
			d.pressY, d.grabY = e.Window.Y, e.Y
		case ui.PointerMove:
			if d.pressed && abs32(e.Window.Y-d.pressY) >= songDragFrom {
				d.pressed = false
				l.grab(row, ui.Untrack(at), tr())
			}
			if d.moving() && d.id == ui.Untrack(tr).Key() {
				d.pointer = e.Window.Y
				l.drag()
			}
		case ui.PointerRelease, ui.PointerCancel:
			d.pressed = false
			if !d.moving() {
				return
			}
			d.droppedAt = time.Now()
			if e.Kind == ui.PointerCancel {
				d.settle()
			} else if pl := a.orderable(l.tracks); pl != nil {
				a.dropSongs(pl, l.tracks)
			} else {
				d.settle()
			}
			a.redraw()
		}
	})
}

// grab lifts the song at i off the list, by its row.
func (l *trackList) grab(row ui.Element, i int, tr *music.Track) {
	a, d := l.a, &l.a.songDrag
	r, list := row.LayoutBounds(), l.list.LayoutBounds()
	top, bottom := a.insets()
	id := tr.Key()
	*d = songDrag{on: true, playlist: a.route.ref, id: id, ids: []music.TrackKey{id}, from: i, slot: i, n: d.n + 1,
		base: r.Y - float32(i)*songRowH, scroll: a.pageScroll.Y(), left: r.X, width: r.W, grabY: d.grabY,
		top: list.Y + top, bottom: list.Y + list.H - bottom}
	if a.batchActive(a.route.ref) && a.batch.selected[id] {
		d.ids = nil
		for _, tr := range a.chosenOf(l.tracks) {
			d.ids = append(d.ids, tr.Key())
		}
	}
	l.edge.Start()
}

// drag has the song follow the pointer, along the list alone, and no
// further than it shows.
func (l *trackList) drag() {
	d := &l.a.songDrag
	d.y = min(max(d.pointer-d.grabY, d.top-songRowH/2), d.bottom-songRowH)
	d.slot = dropSlot(d.y-d.baseNow(l.a), len(l.tracks))
}

// baseNow is where the first song's row is, in the window, as the list has
// scrolled since the song was grabbed.
func (d *songDrag) baseNow(a *app) float32 { return d.base - (a.pageScroll.Y() - d.scroll) }

// scrollsAtEdge scrolls the list while a song is held near its top or bottom,
// faster the nearer.
func (l *trackList) scrollsAtEdge() {
	a, d := l.a, &l.a.songDrag
	l.edge = ui.OnFrame(func(f ui.Frame) bool {
		if !d.moving() {
			return false
		}
		by := float32(0)
		if over := d.top + songDragEdge - d.pointer; over > 0 {
			by = -min(over/songDragEdge, 1.5)
		} else if over := d.pointer - (d.bottom - songDragEdge); over > 0 {
			by = min(over/songDragEdge, 1.5)
		}
		if by != 0 && l.list.ScrollBy(by*900*float32(f.Delta.Seconds())) {
			l.drag()
			a.redraw()
		}
		return true
	})
}

// settle lets the song go where it is.
func (d *songDrag) settle() { d.settling, d.settleAt = true, time.Now() }

// dropSongs moves the songs dragged to where the one grabbed would be.
func (a *app) dropSongs(pl *music.Playlist, tracks []music.Track) {
	d := &a.songDrag
	if !d.moving() || d.playlist != a.route.ref || a.playlists[d.playlist] != pl {
		return
	}
	d.settle()
	if d.slot == d.from && len(d.ids) == 1 {
		return
	}
	// Before the first song from there on that stays.
	before, at := "", 0
	for _, tr := range tracks {
		if tr.Key() == d.id {
			continue
		}
		if at >= d.slot && !slices.Contains(d.ids, tr.Key()) {
			before = tr.ID
			break
		}
		at++
	}
	ids := make([]string, len(d.ids))
	for i, k := range d.ids {
		ids[i] = k.Ref.ID
	}
	a.moveSongs(d.playlist, ids, before)
}

// part is how many rows up or down the song listed at i moves to make room
// for the one dragged.
func (d *songDrag) part(i int) int {
	switch {
	case !d.moving() || i == d.from:
	case d.from < i && i <= d.slot:
		return -1
	case d.slot <= i && i < d.from:
		return 1
	}
	return 0
}

// goesAlong reports whether the song id moves with the one grabbed.
func (d *songDrag) goesAlong(id music.TrackKey) bool {
	return d.moving() && id != d.id && slices.Contains(d.ids, id)
}

// stepsAside is how many rows the song at at is off its place, on its way to
// make room for the one dragged. Moved in the list as it is let go, it goes on
// from where it was seen.
func (l *trackList) stepsAside(at func() int) *ui.Animated {
	a, d := l.a, &l.a.songDrag
	part, last := ui.NewAnimated(0, motionPane), ui.Untrack(at)
	follow(func() [2]int { i := at(); return [2]int{i, d.part(i)} }, func(v, _ [2]int) {
		if v[0] != last {
			off := float32(0)
			if d.on && d.settling && time.Since(d.settleAt) < time.Second && a.motion != motionOff {
				off = part.Peek() + float32(last-v[0])
			}
			part.Jump(off)
			last = v[0]
		}
		if a.motion == motionOff {
			part.Jump(float32(v[1]))
		} else {
			part.Set(float32(v[1]))
		}
	})
	return part
}

// songCard shows the song dragged over the list.
func (a *app) songCard(l *trackList) {
	d := &a.songDrag
	l.scrollsAtEdge()
	// Given up as another page or list shows.
	ui.OnCleanup(func() { d.on, d.pressed = false, false })
	by(func() int {
		if d.on {
			return d.n
		}
		return 0
	}, func(n int) {
		if n == 0 {
			return
		}
		c, last := ui.Current(), d.from
		at := func() int {
			if i := slices.IndexFunc(l.tracks, func(tr music.Track) bool { return tr.Key() == d.id }); i >= 0 {
				last = i
			}
			return last
		}
		song := new(music.Track)
		tr := now(func() *music.Track {
			if i := at(); i < len(l.tracks) {
				song = &l.tracks[i]
			}
			return song
		})
		// Where it is: in the hand, or on its way to its row, wherever the
		// list scrolls that meanwhile.
		off := ui.NewAnimated(0, motionLand)
		home := func() float32 { return d.baseNow(a) + float32(at())*songRowH }
		follow(func() bool { return d.settling }, func(settling, _ bool) {
			if !settling {
				return
			}
			end := func() {
				if d.n == n {
					d.on = false
					a.redraw()
				}
			}
			if a.motion != motionFull {
				end()
				return
			}
			off.Jump(d.y - ui.Untrack(home))
			off.Set(0)
			c.After(motionLand.Spring.Duration+60*time.Millisecond, end)
		})
		y := now(func() float32 {
			if d.settling {
				return min(max(home()+off.Get(), d.top-songRowH), d.bottom)
			}
			return d.y
		})
		// Settling, the pane stays until the song is nearly home, so that the
		// two end together.
		lifted := func() bool { return !d.settling || abs32(off.Get()) > 6 }
		lift := func() float32 { return b2f(now(lifted)()) }
		if a.motion != motionOff {
			k := ui.NewAnimated(0, motionFast)
			follow(lifted, func(up, _ bool) { k.Set(b2f(up)) })
			lift = func() float32 { return clamp01(k.Get()) }
		}
		reach := func() float32 {
			if a.motion != motionFull {
				return 0
			}
			return lift()
		}
		o := l.list.LayoutBounds()
		ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Height(songRowH), s.Width(d.width), s.Left(d.left-o.X), s.Top(func() float32 { return y() - o.Y })).Children(func() {
			// The sheets of those that go along, peeking out under it.
			for i := min(len(d.ids)-1, 2); i >= 1; i-- {
				in := func() float32 { return float32(i)*10 - songLiftOut*reach() }
				ui.Box().Style(s.Position(s.Absolute), s.Left(in), s.Right(in), s.Top(float32(i)*5), s.Height(songRowH), s.Radius(14),
					s.Background(pal.solid), s.BorderWidth(0.5), s.BorderColor(pal.hairline),
					s.Shadow(s.BoxShadow{Y: 4, Blur: 12, Spread: -4, Color: s.RGBA(0, 0, 0, 0.18)}), ui.LiveOpacity(lift))
			}
			// The pane reaches out from under the row.
			out, up := func() float32 { return -songLiftOut * reach() }, func() float32 { return -songLiftUp * reach() }
			pane := ui.Box().Style(s.Position(s.Absolute), s.Left(out), s.Right(out), s.Top(up), s.Bottom(up), ui.LiveOpacity(lift))
			a.paneSurface(pane, 14, false).Style(s.Shadow(s.BoxShadow{Y: 12, Blur: 30, Spread: -10, Color: s.RGBA(0, 0, 0, 0.36)}))
			pane.Children(func() {
				// Its words are read over the rows it passes.
				ui.Box().Style(fills, s.Radius(14), s.Background(now(func() s.Color {
					if tint, ok := a.rowTint(tr().Album.ImageURL); ok {
						return tint.Alpha(0.16).Over(a.pal.bg).Alpha(0.62)
					}
					return a.pal.bg.Alpha(0.55)
				})))
			})
			row := ui.Row().Style(fills, songRowBox)
			row.Children(func() {
				l.cells(row, tr, now(func() int {
					if d.settling {
						return at()
					}
					return d.slot
				}), just(true))
			})
		})
	})
}
