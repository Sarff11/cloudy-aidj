package app

import (
	"fmt"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The albums of a list of songs sorted by album, a playlist's, the local
// music's, the downloads', those played lately…, can show as a grid of
// their covers, as the albums of the listener's own page do, rather than
// as one long list (settings.AlbumGrid). A cover opens its album's songs,
// the list kept to it, and the chip of the album index goes back to the
// grid. Switching keeps the albums in view where they were, and the new
// view comes in over a moment rather than at once.

// albumGridShown reports whether the songs of this page show as a grid of
// their albums now: sorted by album, no album chosen, and the listener
// asked for it.
func (a *app) albumGridShown() bool {
	v := &a.plView
	return a.settings.AlbumGrid && a.albumGridPage() && v.sort == sortAlbum && v.album == "" && len(v.all) > 1 && !a.rowsBatchActive()
}

// albumGridPage reports whether this page can show its albums as a grid:
// any list of songs but an album's own.
func (a *app) albumGridPage() bool {
	return a.route.page != pageAlbum
}

// switchView shows the albums as a grid, or their songs as a list, keeping
// the album at the top of the view at the top of the other.
func (a *app) switchView(grid bool) {
	v := &a.plView
	first, _ := a.trackList.Visible()
	row := 0
	cols := max(1, a.more.gridCols)
	if grid {
		// From the list: the album of the row at the top, as a line of cards.
		if first >= 1 {
			g := 0
			for k, r := range a.groupRow {
				if r <= first {
					g = k
				}
			}
			row = 1 + g/cols
		}
	} else if first >= 1 && len(v.groups) > 0 {
		// From the grid: the first album of the line at the top, by its title.
		g := min((first-1)*cols, len(v.groups)-1)
		row = 1 + v.groups[g].start + g
	}
	a.settings.AlbumGrid = grid
	a.changed()
	a.more.switchedAt, a.more.slideX = time.Now(), 0
	if row > 0 {
		a.trackList.ScrollTo(row, s.Start)
	}
	a.redraw()
}

// slideIn slides in a row of the list just switched to, as a page of a
// switch does: the grid from the right, where its button is, and the songs
// from the left, fading in as they come.
func (a *app) slideIn(e ui.Element, grid bool) {
	if a.motion == motionOff || time.Since(a.more.switchedAt) > 600*time.Millisecond {
		return
	}
	dx := float32(56)
	if !grid {
		dx = -56
	}
	if a.more.slideX != 0 {
		// An album opening, or closing (albumSlide).
		dx = a.more.slideX
	}
	a.enters(e, came{x: dx, fade: true}, viewSlide)
}

// viewSlide is how the rows slide in as the view switches.
var viewSlide = ui.Animation{Spring: ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0.08}}

// albumViewSwitch switches the albums of a list sorted by album between the
// list and the grid: two icons in a track, the one chosen raised on a
// capsule that slides to the other as it changes, as the segmented
// controls of the settings do.
func (a *app) albumViewSwitch() {
	a.segmentedIcons(func() int { return int(b2f(a.settings.AlbumGrid)) }, []*ui.SVG{iconViewList, iconViewGrid}, []string{"列表视图", "网格视图"}, func(i int) {
		if grid := i == 1; grid != a.settings.AlbumGrid {
			a.switchView(grid)
		}
	})
}

// albumGridLine is a line of the grid of albums of l: the cards of the
// groups from line×cols on.
func (a *app) albumGridLine(l *trackList, line int) {
	cols := l.cols
	grid(just(cols)).Style(s.GapX(20), s.Padding(0, 12, 28, 12)).Children(func() {
		groups := func() []albumGroup {
			from := min(line*cols, len(l.groups))
			return l.groups[from:min(len(l.groups), from+cols)]
		}
		ui.For(ui.NewMemoFunc(now(groups), slices.Equal[[]albumGroup]), func(g albumGroup) string { return g.key }, func(g albumGroup) {
			a.albumGroupCard(g, func() []music.Track { return l.tracks })
		})
	})
}

// albumGroupCard is an album of the listener's songs as a card: its cover,
// lifting under the pointer, a button over it playing the album, and its
// name and what it holds. A click shows its songs.
func (a *app) albumGroupCard(g albumGroup, tracks func() []music.Track) ui.Element {
	card := ui.ButtonBase().FocusRing(false).Label(g.name).Style(s.Direction(s.Vertical), s.Gap(10), s.Align(s.Stretch), s.Justify(s.Start), s.MinWidth(0))
	hovered := hovering(card).Get
	var art ui.Element
	card.Children(func() {
		art = a.cardArt(card, hovered, -3, func() {
			if g.cover != "" {
				a.coverFill(just(g.cover), 400, 14)
			} else {
				ui.Box().Style(fills, s.Radius(14), s.Background(pal.hover), centered).Children(func() {
					ui.Icon(iconAlbum).Style(square(40), s.TextColor(pal.muted))
				})
			}
			a.coverPlayButton(hovered, func() {
				if t := tracks(); g.start+g.n <= len(t) {
					a.playList(t[g.start:g.start+g.n], false)
				}
			})
		})
		// Its cover flies back here as its album closes.
		a.landBack(art, g.cover)
		ui.Text(g.name).Style(s.FontSize(13), s.FontWeight(500), s.MaxLines(2), s.LineHeight(1.35))
		ui.Text(fmt.Sprintf("%s · %d 首", g.artist, g.n)).Style(s.FontSize(12), s.TextColor(pal.muted), s.SingleLine(true), s.Margin(-6, 0, 0, 0))
	})
	return card.OnClick(func() { a.openAlbum(g.key, g.cover, art.Bounds()) })
}

var (
	iconViewList = strokeIcon(`<path d="M8 6h13"/><path d="M8 12h13"/><path d="M8 18h13"/><path d="M3.5 6h.01"/><path d="M3.5 12h.01"/><path d="M3.5 18h.01"/>`)
	iconViewGrid = strokeIcon(`<rect x="3.5" y="3.5" width="7" height="7" rx="1.8"/><rect x="13.5" y="3.5" width="7" height="7" rx="1.8"/><rect x="3.5" y="13.5" width="7" height="7" rx="1.8"/><rect x="13.5" y="13.5" width="7" height="7" rx="1.8"/>`)
)

// capsuleGlide is how long the capsule of the list/grid switch glides.
const capsuleGlide = 300 * time.Millisecond
