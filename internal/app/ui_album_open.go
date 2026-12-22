package app

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// An album of a list sorted by album — the local music's, the downloads',
// a playlist's — opens as a page of its own within the list, as the
// albums of the listener's own page open theirs: its cover flies from its
// card to the head of the page, its songs come in from the right, and
// going back (the button, the mouse's back button) shows the albums as
// they were, scrolled where they were, the cover flying back to its card.
// Before 1.3.2 the list was kept to the album in place, at once, the
// album index's chip turned into its name, and leaving it went to the top
// (a viewer, 1.3.1).

// albumOpen is the album the list is opened to, if one is.
func (a *app) albumOpen() (albumGroup, bool) {
	v := &a.plView
	if v.sort != sortAlbum || v.album == "" || !a.albumGridPage() || len(v.groups) != 1 || v.groups[0].key != v.album {
		return albumGroup{}, false
	}
	return v.groups[0], true
}

// openAlbum opens the album of key from the albums of the list, its cover
// flying from from, where its card shows it, if it is.
//
// The list stays the same, its rows keyed by the album (trackRowKey.of), so
// that the new come in over the old as a transition does, as the list and the
// grid switch; the albums come back scrolled to the row they showed at the
// top.
func (a *app) openAlbum(key, cover string, from ui.Rect) {
	v := &a.plView
	v.indexOpen = false
	if key == v.album {
		return
	}
	if v.album == "" {
		// The albums as they show, to come back to: the first row the
		// list counts is under the bar over it, the next at its top.
		v.backRow = 0
		if first, _ := a.trackList.Visible(); first > 0 {
			v.backRow = first + 1
		}
	}
	v.album = key
	a.trackList.ScrollTo(0, s.Start)
	a.albumSlide(48)
	if cover != "" && from.W > 0 && a.motion == motionFull {
		a.flights0++
		a.flight = coverFlight{n: a.flights0, url: cover, from: from, rFrom: 14}
	}
	a.redraw()
}

// closeAlbum goes back from the album open to the albums, as they were.
func (a *app) closeAlbum() {
	v := &a.plView
	if v.album == "" {
		return
	}
	v.indexOpen = false
	g, open := a.albumOpen()
	from := a.headAt.Bounds()
	v.album = ""
	a.trackList.ScrollTo(max(0, v.backRow), s.Start)
	v.backRow = 0
	a.albumSlide(-48)
	if open && g.cover != "" && a.motion == motionFull && from.W > 0 {
		a.flights0++
		a.flight = coverFlight{n: a.flights0, url: g.cover, from: from, rTo: 14, back: true}
	}
	a.redraw()
}

// albumSlide has the rows coming in slide from dx, as an album opens or
// closes.
func (a *app) albumSlide(dx float32) {
	a.more.switchedAt, a.more.slideX = time.Now(), dx
}

// albumHeadIn has e, the head of the list, come in as the rows do while an
// album opens or closes.
func (a *app) albumHeadIn(e ui.Element) {
	if a.motion != motionOff && a.more.slideX != 0 && time.Since(a.more.switchedAt) < 600*time.Millisecond {
		a.enters(e, came{x: a.more.slideX, fade: true}, viewSlide)
	}
}

// albumHead heads the album open: back to the albums, its cover, name and
// what it holds, and what plays it.
func (a *app) albumHead(g albumGroup, tracks func() []music.Track) {
	// It slides in with the rows under it (the list's head, albumSlideIn).
	ui.Column().Style(s.Gap(14), s.Padding(0, 0, 26, 0)).Children(func() {
		ui.ButtonBase().FocusRing(false).Label("返回全部专辑").OnClick(a.closeAlbum).
			Style(s.Height(30), s.PaddingX(10), s.Gap(4), s.Radius(999), s.Align(s.Center), s.AlignSelf(s.Start), s.Margin(0, 0, 0, -10), s.Hover(s.Background(pal.hover))).
			Children(func() {
				ui.Icon(iconDown).Style(square(14), s.Rotate(90), s.TextColor(pal.muted))
				ui.Text("全部专辑").Style(s.FontSize(12.5), s.TextColor(pal.muted))
			})
		ui.Row().Style(s.Gap(28), s.Align(s.End)).Children(func() {
			if g.cover != "" {
				a.headCover(just(g.cover))
			} else {
				ui.Box().Style(square(212), s.Shrink(0), s.Radius(14), s.Background(pal.hover), centered, s.AlignSelf(s.Start)).Children(func() {
					ui.Icon(iconAlbum).Style(square(64), s.TextColor(pal.muted))
				})
			}
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8)).Children(func() {
				ui.Text("专辑").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.accent))
				ui.Text(g.name).Style(s.FontSize(30), s.FontWeight(800), s.LetterSpacing(-0.6), s.MaxLines(2), s.LineHeight(1.2))
				ui.Text(fmt.Sprintf("%s · %d 首 · %s", g.artist, g.n, albumLength(g.length))).Style(s.FontSize(13), s.TextColor(pal.muted), s.SingleLine(true))
				ui.Row().Style(s.Gap(10), s.Margin(10, 0, 0, 0)).Children(func() {
					pillButton(iconPlay, "播放", pal.accent, pal.onAccent).OnClick(func() { a.playList(tracks(), false) })
					pillButton(iconShuffle, "随机播放", pal.solid, pal.text).OnClick(func() { a.playList(tracks(), true) })
					if !g.album.IsZero() {
						pillButton(iconAlbum, albumPageLabel(g.album), pal.solid, pal.text).OnClick(func() { a.open(route{page: pageAlbum, ref: g.album}) })
					}
				})
			})
		})
	})
}

// albumPageLabel names the button opening the album page of ref.
func albumPageLabel(ref music.Ref) string {
	if ref.Source != "" {
		return sourceName(ref.Source) + "专辑页"
	}
	return "专辑页"
}
