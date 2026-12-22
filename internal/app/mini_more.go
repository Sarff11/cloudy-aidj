package app

import (
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/legacy/ui"
	s "github.com/egoist/mygo/style"
	nui "github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The mini window's panel: a window of its own beside it, as the desktop
// lyrics' more panel is, opened by the gear at its top right (or a right
// click on it). It holds what the mini window is (kept on the desktop,
// its record turning) and the queue, to play another song of it (#204,
// #205): the mini window itself has no room for them.

const (
	miniMoreW, miniMoreH = 300, 452
	miniMoreGap          = 10 // between it and the mini window
)

// miniMore is the panel's own state.
type miniMore struct {
	win  *mygo.Window
	shut time.Time // when it last closed
	live *live
}

// toggleMiniMore opens the panel, or closes it.
func (a *app) toggleMiniMore() {
	m := &a.more.miniMore
	if m.win != nil {
		a.closeMiniMore()
		return
	}
	// The press on the gear closed it, as one outside it: not opened
	// again by the click it ends in.
	if time.Since(m.shut) < 400*time.Millisecond {
		return
	}
	a.openMiniMore()
}

// openMiniMore opens the panel beside the mini window: a flyout of the
// tray's icon where there is one, which closes as a menu does, on a press
// outside it or Escape.
func (a *app) openMiniMore() {
	if a.miniWin == nil {
		return
	}
	w, h := miniMoreW+2*deskMoreEdge, miniMoreH+2*deskMoreEdge
	var win *mygo.Window
	if a.tray != nil {
		win = mygo.NewFlyout(mygo.FlyoutOptions{Tray: a.tray, Hidden: true, Focusable: true, Width: w, Height: h, Content: nui.View(a.miniMoreView)})
	} else {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title: mygo.App.Name() + " 迷你窗口设置", Panel: true, Hidden: true, Frameless: true, Transparent: true,
			DisableShadow: true, DisableResize: true, AlwaysOnTop: true, SkipTaskbar: true,
			Width: w, Height: h, Content: nui.View(a.miniMoreView),
		})
	}
	win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			a.closeMiniMore()
		}
	})
	m := &a.more.miniMore
	m.win = win
	// A flyout goes back by its anchor as the app's windows move: put
	// back beside the mini window then.
	win.OnMove(func() {
		if m.win == win {
			a.post(a.placeMiniMore)
		}
	})
	showPanel(win)
	a.placeMiniMore()
	win.SetAlwaysOnTop(true)
}

// placeMiniMore puts the panel beside the mini window: under it, over it,
// to its right or its left, the first where it is on the screen whole.
func (a *app) placeMiniMore() {
	win := a.more.miniMore.win
	if win == nil || a.miniWin == nil {
		return
	}
	b := a.miniWin.Bounds()
	w, h := miniMoreW+2*deskMoreEdge, miniMoreH+2*deskMoreEdge
	wa := mygo.Screen.DisplayNearestPoint(mygo.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}).WorkArea
	x, y := miniMoreSpot(b, wa, w, h)
	if cur := win.Bounds(); cur.X != x || cur.Y != y {
		win.SetPosition(x, y)
	}
}

// miniMoreSpot is where a panel w by h goes beside the mini window b, on a
// screen whose work area is wa: its own edge, for its shadow, overlapping.
func miniMoreSpot(b, wa mygo.Rectangle, w, h int) (int, int) {
	e, gap := deskMoreEdge, miniMoreGap
	// Lined up with the window's right edge, under it or over it; beside
	// it, with its top.
	alignX := b.X + b.Width - w + e
	spots := [][2]int{
		{alignX, b.Y + b.Height + gap - e},
		{alignX, b.Y - gap - h + e},
		{b.X + b.Width + gap - e, b.Y - e},
		{b.X - gap - w + e, b.Y - e},
	}
	clampX := func(x int) int { return max(wa.X, min(x, wa.X+wa.Width-w)) }
	clampY := func(y int) int { return max(wa.Y, min(y, wa.Y+wa.Height-h)) }
	best, bestIn := spots[0], -1
	for _, at := range spots {
		in := max(0, min(at[0]+w, wa.X+wa.Width)-max(at[0], wa.X)) * max(0, min(at[1]+h, wa.Y+wa.Height)-max(at[1], wa.Y))
		if in == w*h {
			return at[0], at[1]
		}
		if in > bestIn {
			best, bestIn = at, in
		}
	}
	return clampX(best[0]), clampY(best[1])
}

// closeMiniMore closes the panel, if open.
func (a *app) closeMiniMore() {
	m := &a.more.miniMore
	if m.win == nil {
		return
	}
	m.shut = time.Now()
	a.dropFloat(&m.win)
	if a.miniWin != nil {
		a.miniWin.Invalidate()
	}
}

// miniMoreSet saves a change from the panel and shows it on the mini window.
func (a *app) miniMoreSet() {
	a.settings.save()
	a.applyMiniLayer()
	if a.miniWin != nil {
		a.miniWin.Invalidate()
	}
	a.more.miniMore.live.changed()
}

// miniMoreView is the panel: its head, what the mini window is, and the
// queue under it, which takes the room left.
func (a *app) miniMoreView() {
	l := newLive()
	a.more.miniMore.live = l
	st := &a.settings
	lamp := func() ui.Color { return a.pal.accent }
	a.nFloatTheme(l, true)
	a.nPane(l, deskMoreEdge, func() {
		nPaneHead("迷你窗口", func() { a.post(a.closeMiniMore) })
		nui.Column().Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 14, 14, 14)).Children(func() {
			nGroup("窗口", func() {
				nToggle(l, "固定在桌面", nil, func() bool { return st.MiniDesk }, lamp, func() {
					st.MiniDesk = !st.MiniDesk
					a.miniMoreSet()
				})
				nRule()
				nToggle(l, "唱片转动", nil, func() bool { return !st.MiniStill }, lamp, func() {
					st.MiniStill = !st.MiniStill
					a.miniMoreSet()
				})
			})
			a.miniQueue(l)
		})
	})
}

// miniMoreRowH is how tall a song of the panel's queue is.
const miniMoreRowH = 48

// miniQueueSong is a song of the panel's queue, as its row shows it.
type miniQueueSong struct {
	key      music.TrackKey
	name, by string
	cover    string
	grey     bool
	at       int // which of the queue's songs it is
}

// miniQueueSongs is the queue in the order it plays, and which of it plays
// now, -1 for none.
func (a *app) miniQueueSongs() ([]miniQueueSong, int) {
	order, cur := a.pl.PlayOrder()
	queue := a.pl.Queue()
	songs := make([]miniQueueSong, len(order))
	for r, i := range order {
		tr := &queue[i]
		songs[r] = miniQueueSong{key: tr.Key(), name: tr.Name, by: tr.ArtistNames(), cover: tr.Album.ImageURL, grey: tr.Unavailable, at: i}
	}
	return songs, cur
}

// miniQueue is the queue, in the order it plays, the song playing lit and
// in view as it opens: a click plays another.
func (a *app) miniQueue(l *live) {
	songs := nui.NewMemoFunc(from(l, func() []miniQueueSong {
		songs, _ := a.miniQueueSongs()
		return songs
	}), slices.Equal)
	cur := nui.NewMemo(from(l, func() int {
		_, cur := a.pl.PlayOrder()
		return cur
	}))
	some := func() bool { return len(songs.Get()) > 0 }
	nui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(7), s.Margin(14, 0, 0, 0)).Children(func() {
		nui.Text(func() string {
			if n := len(songs.Get()); n > 0 {
				return fmt.Sprintf("待播清单 · %d 首", n)
			}
			return "待播清单"
		}).Style(nHeading)
		nui.Column().Style(nGroupCard, s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
			nui.Show(some, func() {
				list := nui.List(songs, func(t miniQueueSong) int { return t.at }, func(t miniQueueSong, r nui.ListRow) {
					a.miniQueueRow(l, t, func() bool { return r.Index() == cur.Get() })
				})
				list.RowHeight(miniMoreRowH+2).Style(s.Grow(1), s.Padding(4))
				seen := false
				nui.Watch(cur.Get, func(at, _ int) {
					if at < 0 {
						return
					}
					if !seen {
						list.ScrollTo(max(at-1, 0), s.Start)
					} else if first, last := list.Visible(); at <= first || at >= last {
						list.ScrollTo(at, s.Center, nui.Smooth)
					}
					seen = true
				})
			}, func() {
				nui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					nui.Text("待播清单是空的").Style(s.FontSize(12.5), s.TextColor(nWhite(0.45)))
				})
			})
		})
	})
}

// miniQueueRow is a song of the panel's queue.
func (a *app) miniQueueRow(l *live, t miniQueueSong, playing func() bool) {
	row := nui.ButtonBase().Label(t.name).Checked(playing).OnClick(func() { a.miniQueuePlay(t, playing()) })
	row.Style(
		s.Width(s.Fill), s.Height(miniMoreRowH), s.MarginBottom(2), s.PaddingX(8), s.Gap(10), s.Radius(14),
		s.Align(s.Center), s.Justify(s.Start), s.Background(nWhite(0)), nui.Animate(nCard),
		s.Hover(s.Background(nWhite(0.05))), s.Checked(s.Background(nWhite(0.1))), a.nPress(0.99),
	)
	if t.grey {
		row.Style(s.Opacity(0.4))
	}
	row.Children(func() {
		a.nCover(l, t.cover, 96, 32, 8, nWhite(0.08), nWhite(0.3))
		nui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			nui.Text(t.name).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true), s.TextColor(nWhite(0.86)),
				s.When(playing, s.TextColor(nWhite(1))))
			nui.Text(t.by).Style(s.FontSize(11.5), s.SingleLine(true), s.TextColor(nWhite(0.5)))
		})
		nui.Show(playing, func() { a.nPlayingBars(l) })
	})
}

// miniQueuePlay plays t, a song of the queue clicked on, unless it plays.
func (a *app) miniQueuePlay(t miniQueueSong, playing bool) {
	queue := a.pl.Queue()
	if playing || t.at >= len(queue) || queue[t.at].Key() != t.key {
		return
	}
	if !t.grey {
		a.pl.Jump(t.at)
	} else {
		a.playGrey([]music.Track{queue[t.at]}, 0, func(music.Track) { a.pl.Jump(t.at) })
	}
	a.redraw()
}
