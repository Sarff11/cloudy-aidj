package app

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

const sidePlaylistGap = 4

type mineSidebar struct {
	expanded   *bool  // nil follows the sidebar setting
	revealMore bool   // keep the footer in view when it moves up on collapse
	drag       string // playlist ID, "" when idle
	// moved is how far the pointer moved the dragged one down since it
	// took hold of it, at pointer now, scroll0 where the sidebar was
	// scrolled then.
	moved   float32
	pointer ui.Point
	scroll0 float32
	// drop lets the one dragged go where it would go, and edge scrolls the
	// sidebar while the pointer stays against an edge of it.
	drop func()
	edge *ui.FrameLoop
	// newest is the playlist made last, at newestAt, for the order of those
	// played last (recentMine).
	newest   music.Ref
	newestAt int64
	view     ui.Element // the sidebar's scroll, which ui_main.go builds
}

// orderedMine keeps the sidebar's local order independent of the main page.
func (a *app) orderedMine(lists []music.Playlist) []music.Playlist {
	if a.profile == nil {
		return lists
	}
	if a.settings.SidebarRecent {
		return a.recentMine(lists)
	}
	order := a.settings.SidebarPlaylistOrder[a.uid()]
	if len(order) == 0 {
		return lists
	}
	// The settings keep the order by NetEase's numbers, as they did
	// before there were other sources.
	byID := make(map[string]music.Playlist, len(lists))
	out := make([]music.Playlist, 0, len(lists))
	for _, pl := range lists {
		if pl.Fixed {
			out = append(out, pl)
		} else {
			byID[pl.ID] = pl
		}
	}
	for _, n := range order {
		id := strconv.FormatInt(n, 10)
		if pl, ok := byID[id]; ok {
			out = append(out, pl)
			delete(byID, id)
		}
	}
	for _, pl := range lists {
		if _, ok := byID[pl.ID]; ok {
			out = append(out, pl)
		}
	}
	return out
}

// mineFixedRows are the rows of the playlists fixed at the top of lists, the
// liked songs.
func (a *app) mineFixedRows(lists []music.Playlist) {
	fixed := ui.NewMemoFunc(now(func() []music.Playlist {
		l := a.orderedMine(lists)
		return l[:movableFrom(l)]
	}), nil)
	ui.For(fixed, func(pl music.Playlist) string { return pl.ID }, func(pl music.Playlist) { a.minePlaylistRow(&pl, fixed.Get) })
}

// minePlaylistRows are the rows of the others, and what is under them.
func (a *app) minePlaylistRows(rows ui.Element, lists []music.Playlist) {
	d := &a.mineSidebar
	expanded := func() bool {
		if d.expanded != nil {
			return *d.expanded
		}
		return a.settings.SidebarAll
	}
	shown := ui.NewMemoFunc(now(func() []music.Playlist {
		l := a.orderedMine(lists)
		if !expanded() {
			l = l[:min(len(l), sidebarShown)]
		}
		return l
	}), nil)
	// Gone, as the group closes, it drags no more.
	ui.OnCleanup(func() { d.drag = "" })
	movable := ui.NewMemoFunc(func() []music.Playlist { l := shown.Get(); return l[movableFrom(l):] }, nil)
	ui.For(movable, func(pl music.Playlist) string { return pl.ID }, func(pl music.Playlist) {
		a.minePlaylistRow(&pl, shown.Get)
	})
	if len(lists) > sidebarShown {
		by(expanded, func(expanded bool) { a.minePlaylistFooter(len(lists), expanded) })
	}
	a.finishMinePlaylistDrag(rows, shown.Get)
}

// movableFrom is the first of lists that may be dragged: those fixed at the
// top stay there.
func movableFrom(lists []music.Playlist) int {
	first := 0
	for first < len(lists) && lists[first].Fixed {
		first++
	}
	return first
}

// draggedFrom is where the playlist dragged is listed among lists, or -1.
func (a *app) draggedFrom(lists []music.Playlist) int {
	d, first := &a.mineSidebar, movableFrom(lists)
	if d.drag == "" || a.profile == nil || len(lists)-first < 2 {
		return -1
	}
	from := slices.IndexFunc(lists, func(pl music.Playlist) bool { return pl.ID == d.drag })
	if from < first {
		return -1
	}
	return from
}

// sideStep is how far apart the rows of the sidebar's playlists are.
func (a *app) sideStep() float32 { return a.side().row + sidePlaylistGap }

// mineDragAt says where the playlist dragged, listed at from, would go
// among first to shown, rows step apart, and how far it is off its place:
// as far as the pointer moved since it took hold of it, along the list, no
// further than its ends.
func (a *app) mineDragAt(from, first, shown int, step float32) (dy float32, to int) {
	d := &a.mineSidebar
	// The sidebar scrolling under the pointer moves it along the list too.
	y := float32(from)*step + d.moved + a.navScroll.Y() - d.scroll0
	top := min(max(y, float32(first)*step), float32(shown-1)*step)
	to = min(max(int(math.Round(float64(top/step))), first), shown-1)
	return top - float32(from)*step, to
}

// minePlaylistRow is a row of the listener's own playlists in the sidebar,
// listed among those list gives. The one dragged lifts off the list and
// follows the pointer, on a pane over the rows it passes; they make room for
// it, as songs do in a playlist; let go, it settles into that room
// (ui_song_drag.go). After the order changed, a row glides from where it
// showed to its new place.
func (a *app) minePlaylistRow(pl *music.Playlist, list func() []music.Playlist) {
	d := &a.mineSidebar
	at := func() int {
		return slices.IndexFunc(list(), func(x music.Playlist) bool { return x.ID == pl.ID })
	}
	type place struct {
		at   int
		off  float32 // where it goes, off its place
		held bool    // in the pointer's hand
	}
	placed := func() place {
		lists, i := list(), at()
		from := a.draggedFrom(lists)
		if from < 0 {
			return place{at: i}
		}
		dy, to := a.mineDragAt(from, movableFrom(lists), len(lists), a.sideStep())
		switch {
		case i == from:
			return place{i, dy, true}
		case from < i && i <= to:
			return place{at: i, off: -a.sideStep()}
		case to <= i && i < from:
			return place{at: i, off: a.sideStep()}
		}
		return place{at: i}
	}
	shift, lift := ui.NewAnimated(0, motionLand), ui.NewAnimated(0, motionFast)
	last := ui.Untrack(at)
	follow(placed, func(v, prev place) {
		moved := v.at != last
		if moved {
			off := float32(0)
			if !v.held {
				off = shift.Peek() + float32(last-v.at)*a.sideStep()
			}
			shift.Jump(off)
			last = v.at
		}
		if v.held || a.motion != motionFull {
			shift.Jump(v.off)
		} else {
			anim := ui.Animation{Duration: 280 * time.Millisecond, Ease: ui.CubicBezier(0.22, 0.8, 0.25, 1)}
			// A spring would carry the velocity of the last drag past the slot.
			if !prev.held && (d.drag != "" || moved) {
				anim = motionLand
			}
			shift.Animate(v.off, anim)
		}
		if a.motion == motionOff {
			lift.Jump(b2f(v.held))
		} else {
			lift.Set(b2f(v.held))
		}
	})
	held := now(func() bool { return placed().held })
	row := ui.Box().Style(s.Height(now(func() float32 { return a.side().row })), s.When(func() bool { return lift.Get() > 0.01 }, s.ZIndex(1)),
		ui.LivePose(func() s.Transform { return s.Transform{Y: shift.Get()} }))
	// A solid sheet under it, not glass, which is laid over what is in it:
	// in the hand it hides the rows it passes; it fades only as it settles,
	// where none is under it.
	row.Draw(func(p *ui.Painter, r ui.Rect) {
		k := clamp01(lift.Peek())
		if k <= 0.01 {
			return
		}
		sheet := k
		if ui.Untrack(held) {
			sheet = 1
		}
		fill, edge := a.pal.hover.Over(a.pal.bg), a.pal.hairline
		reach := k * 4
		box := ui.Rect{X: r.X - reach, Y: r.Y - k, W: r.W + 2*reach, H: r.H + 2*k}
		p.Shadow(box, 10, 0, 8*k, 22*k, -8, s.RGBA(0, 0, 0, 0.3*k*sheet))
		p.Fill(box, fill.Alpha(float32(fill.A)/255*sheet), 10)
		p.Border(box, edge.Alpha(float32(edge.A)/255*sheet), 0.5, 10)
	})
	redrawn(row, func() { lift.Get(); held() })
	row.Children(func() {
		type as struct{ sortable, renaming bool }
		by(func() as {
			lists := list()
			return as{a.profile != nil && len(lists)-movableFrom(lists) > 1 && !pl.Fixed && !a.settings.SidebarRecent,
				a.naming.inSide && a.naming.rename == listRef(pl)}
		}, func(is as) {
			if is.renaming {
				a.nameRow(just(false))
				return
			}
			b := a.playlistButton(pl, true, is.sortable)
			if is.sortable {
				a.minePlaylistGrip(pl, b, func() { shift.Jump(placed().off) })
			}
		})
	})
}

func (a *app) minePlaylistFooter(total int, expanded bool) {
	d := &a.mineSidebar
	width := func() float32 { return a.sideWidth(ui.Current().Size().Get().Width) }
	// Narrow, the words close up, and then the icons go.
	type fit struct{ close, bare bool }
	by(func() fit { w := width(); return fit{w < 216, w < 244} }, func(f fit) {
		all := fmt.Sprintf("查看全部 %d 个", total)
		more := fmt.Sprintf("向下展开 %d 个", total)
		allWords, moreWords := all, more
		if f.close {
			allWords, moreWords = fmt.Sprintf("查看全部%d个", total), fmt.Sprintf("向下展开%d个", total)
		}
		forward, arrow := iconForward, iconDown
		if expanded {
			more, moreWords, arrow = "收起", "收起", iconUp
		}
		if f.bare {
			forward, arrow = nil, nil
		}
		half := s.Of(s.Width(s.Percent(50)), s.PaddingX(6), s.Gap(4))
		actions := ui.Row().Children(func() {
			a.sideMoreButton("more", all, allWords, forward).Style(half).Tooltip(all).OnClick(func() { a.openMine(mineMade) })
			a.sideMoreButton("expand", more, moreWords, arrow).Style(half).Role(ui.RoleDisclosure).Expanded(expanded).Tooltip(more).OnClick(func() {
				d.expanded = new(!expanded)
				d.revealMore = expanded
				d.drag = ""
			})
			ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(s.Percent(50)), s.Top(8), s.Bottom(8), s.Width(1), s.Background(pal.hairline))
		})
		if d.revealMore {
			actions.ScrollIntoView(ui.ScrollIntoViewOptions{})
			d.revealMore = false
		}
	})
}

func (a *app) minePlaylistGrip(pl *music.Playlist, button ui.Element, land func()) {
	d := &a.mineSidebar
	grip := ui.Box().Style(s.Position(s.Absolute), s.Right(2), s.Top(0), s.Bottom(0), s.Width(24), s.Cursor(s.CursorGrab)).Label("拖动排序 " + pl.Name)
	over, near := hovering(grip), hovering(button)
	active := now(func() bool { return d.drag == pl.ID })
	grip.Style(s.When(active, s.Cursor(s.CursorGrabbing)))
	pressY, pressed := float32(0), false
	grip.OnPointer(func(e ui.PointerEvent) {
		switch e.Kind {
		case ui.PointerPress:
			pressed, pressY = e.Button == 0, e.Window.Y
		case ui.PointerMove:
			if !pressed || d.drag != pl.ID && e.Window.Y == pressY {
				return
			}
			if d.drag != pl.ID {
				d.drag, d.scroll0 = pl.ID, a.navScroll.Y()
				if d.edge != nil {
					d.edge.Start()
				}
			}
			d.moved, d.pointer = e.Window.Y-pressY, e.Window
		case ui.PointerRelease:
			pressed = false
			if d.drag == pl.ID && d.drop != nil {
				d.moved, d.pointer = e.Window.Y-pressY, e.Window
				if land != nil {
					land()
				}
				d.drop()
			}
		case ui.PointerCancel:
			pressed, d.drag = false, ""
		}
	})
	shows := func() bool { return active() || near.Get() || over.Get() }
	grip.Draw(func(p *ui.Painter, r ui.Rect) {
		if !ui.Untrack(shows) {
			return
		}
		for x := range 2 {
			for y := range 3 {
				p.Fill(ui.Rect{X: r.X + r.W/2 - 4 + float32(x)*5, Y: r.Y + r.H/2 - 6 + float32(y)*5, W: 2.5, H: 2.5}, a.pal.muted, 1.25)
			}
		}
	})
	redrawn(grip, func() { shows() })
}

func (a *app) finishMinePlaylistDrag(rows ui.Element, list func() []music.Playlist) {
	d := &a.mineSidebar
	inside := func(x, y float32, view ui.Rect) bool {
		return x >= view.X && x < view.X+view.W && y >= view.Y && y < view.Y+view.H
	}
	d.drop = func() {
		lists := list()
		from := a.draggedFrom(lists)
		d.drag = ""
		if from < 0 || !inside(d.pointer.X, d.pointer.Y, d.view.Bounds()) {
			return
		}
		// Where it would go, now that the drag is over.
		d.drag = lists[from].ID
		_, to := a.mineDragAt(from, movableFrom(lists), len(lists), a.sideStep())
		d.drag = ""
		if from != to {
			a.keepMinePlaylistOrder(lists, from, to)
		}
	}
	// Scroll on while the pointer stays against an edge, stopping once the
	// start or end of this playlist group can be reached.
	d.edge = ui.OnFrame(func(f ui.Frame) bool {
		lists := list()
		if a.draggedFrom(lists) < 0 {
			return false
		}
		const edge = 32
		view, box := d.view.Bounds(), rows.Bounds()
		x, y := d.pointer.X, d.pointer.Y
		if view.H <= 2*edge || x < view.X || x >= view.X+view.W {
			return true
		}
		at, frames := a.navScroll.Y(), float32(f.Delta.Seconds()/0.016)
		lo := min(at, max(0, at+box.Y-view.Y-edge))
		hi := max(at, min(a.navScroll.MaxY(), at+box.Y+float32(len(lists))*a.sideStep()-view.Y-view.H+edge))
		to := at
		switch {
		case y < view.Y+edge:
			to = max(lo, at-min(16, (view.Y+edge-y)/2)*frames)
		case y > view.Y+view.H-edge:
			to = min(hi, at+min(16, (y-(view.Y+view.H-edge))/2)*frames)
		}
		if to != at {
			a.navScroll.ScrollTo(a.navScroll.X(), to)
			a.redraw()
		}
		return true
	})
}

// keepMinePlaylistOrder keeps the order of the sidebar's playlists with that
// at from dragged to to. lists are those it shows, the first of them all:
// the others keep their order.
func (a *app) keepMinePlaylistOrder(lists []music.Playlist, from, to int) {
	if all := a.orderedMine(a.mine); len(all) > len(lists) {
		lists = all
	}
	order := make([]int64, len(lists))
	for i, pl := range lists {
		order[i] = neteaseNum(pl.ID)
	}
	id := order[from]
	order = slices.Insert(slices.Delete(order, from, from+1), to, id)
	if a.settings.SidebarPlaylistOrder == nil {
		a.settings.SidebarPlaylistOrder = make(map[int64][]int64)
	}
	a.settings.SidebarPlaylistOrder[a.uid()] = order
	if a.settings.save() != nil {
		a.say("sidebar-playlist-order", "未能保存侧栏歌单顺序")
	}
}

// newestFirst puts the playlist ref, just made, where the sidebar asked for
// its name: first of those that move, whichever order they are in.
func (a *app) newestFirst(ref music.Ref) {
	a.mineSidebar.newest, a.mineSidebar.newestAt = ref, time.Now().Unix()
	order := a.settings.SidebarPlaylistOrder[a.uid()]
	if len(order) == 0 {
		return
	}
	id := neteaseNum(ref.ID)
	order = slices.DeleteFunc(slices.Clone(order), func(n int64) bool { return n == id })
	a.settings.SidebarPlaylistOrder[a.uid()] = slices.Insert(order, 0, id)
	a.settings.save()
}

// recentMine is lists by when each was last played on this computer, the
// latest first (#195): the one the queue plays now, then those left, as
// where each was left says (resume.go); those never played after, in their
// own order. 我喜欢的音乐 stays at the top.
func (a *app) recentMine(lists []music.Playlist) []music.Playlist {
	a.loadResume()
	r := &a.resume
	when := func(pl music.Playlist) int64 {
		id := listRef(&pl)
		if id == r.from && !r.from.IsZero() {
			return math.MaxInt64
		}
		if id == a.mineSidebar.newest {
			return max(r.spots[id].When, a.mineSidebar.newestAt)
		}
		return r.spots[id].When
	}
	out := slices.Clone(lists)
	slices.SortStableFunc(out, func(x, y music.Playlist) int {
		if lx, ly := x.Fixed, y.Fixed; lx != ly {
			if lx {
				return -1
			}
			return 1
		}
		return cmp.Compare(when(y), when(x))
	})
	return out
}
