package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// albumTitle heads an album's songs in a list sorted by album: its cover,
// its name, which opens it when NetEase knows it, and what it holds.
func (a *app) albumTitle(g albumGroup, first bool) {
	top := float32(22)
	if first {
		top = 8
	}
	ui.Row().Style(s.Padding(top, 12, 8, 12), s.Gap(12), s.Align(s.Center)).Children(func() {
		a.cover(g.cover, 96, 40, 8)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.RichText(func() {
				switch {
				case !g.album.IsZero():
					a.link(g.name, pal.text, pal.accent, route{page: pageAlbum, ref: g.album})
				case !g.artistRef.IsZero():
					a.link(g.name, pal.text, pal.accent, route{page: pageArtist, ref: g.artistRef})
				default:
					ui.Text(g.name)
				}
			}).Style(s.FontSize(15), s.FontWeight(700), s.TextColor(pal.text), s.SingleLine(true))
			ui.Text(fmt.Sprintf("%s · %d 首 · %s", g.artist, g.n, albumLength(g.length))).Style(s.FontSize(12), s.TextColor(pal.muted), s.SingleLine(true))
		})
	})
}

// albumLength says how long an album's songs in a list are, as its title
// does: minutes, or hours and minutes.
func albumLength(d time.Duration) string {
	m := int(d.Round(time.Minute) / time.Minute)
	if m < 60 {
		return fmt.Sprintf("%d 分钟", max(m, 1))
	}
	return fmt.Sprintf("%d 小时 %d 分钟", m/60, m%60)
}

// albumIndexButton opens the albums of a list sorted by album, which a
// search narrows: the one chosen is all the list shows, until 全部专辑.
func (a *app) albumIndexButton(v *plView) {
	// An album chosen opens as a page of its own (albumHead), whose head
	// says which and goes back: the chip stays the index, not a filter.
	b := ui.ButtonBase().FocusRing(false).Label(now(func() string { return indexName(v) })).
		Style(s.Height(32), s.PaddingX(12), s.Gap(6), s.Radius(999), s.Align(s.Center), s.MaxWidth(240), s.Background(pal.hover), s.Hover(s.Background(pal.press)), turnColors)
	b.Children(func() {
		ui.Icon(iconAlbum).Style(square(13), s.TextColor(pal.muted), s.Shrink(0))
		ui.Text(now(func() string { return fmt.Sprintf("%s %d", indexName(v), len(v.all)) })).Style(s.FontSize(12.5), s.SingleLine(true))
	})
	b.OnClick(func() {
		if a.growJustShut("album-index") {
			return
		}
		v.indexOpen, v.indexQuery = !v.indexOpen, ""
		a.growFrom("album-index", b, 16)
	})
	// It grows down out of its chip, and goes back into it.
	win := ui.Current().Size()
	ink := a.inkOn(false)
	a.pop(popSpec{key: "album-index", open: now(func() bool { return v.indexOpen }), shut: func() { v.indexOpen = false }, anchor: b, anchorR: 16, align: s.End, gap: 6, width: 320, radius: 20, guess: 300, easeH: true}, func(body ui.Element, _ *grown) {
		body.Label(indexName(v)).Style(s.Padding(6), s.Gap(4), s.TextColor(ink.text))
		body.Children(func() {
			query := a.typed(func() *string { return &v.indexQuery })
			ui.Row().Style(s.Height(32), s.PaddingX(10), s.Gap(7), s.Radius(14), s.Align(s.Center), s.Background(ink.hover)).Children(func() {
				ui.Icon(iconSearch).Style(square(13), s.TextColor(ink.muted))
				ui.TextInputBase(query).AutoFocus().Placeholder(indexSearch(v)).Label(indexSearch(v)).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5))
				ui.Show(func() bool { return query.Get() != "" }, func() {
					iconButton(iconX, 11, ink.muted, "清除搜索").Style(square(20)).OnClick(func() { query.Set("") })
				})
			})
			q := func() string { return strings.ToLower(strings.TrimSpace(query.Get())) }
			slimBar(ui.ScrollView().Style(s.MaxHeight(func() float32 { return max(min(menuTallest, win.Get().Height-200), 150) }), s.Gap(1), s.Padding(0)), 6, 0, 6).Children(func() {
				ui.Show(func() bool { return q() == "" }, func() {
					all, unit := "全部专辑", "张"
					if v.sort == sortArtist {
						all, unit = "全部歌手", "位"
					}
					a.albumRow(ink, all, fmt.Sprintf("%d %s", len(v.all), unit), "", v.album == "", true).OnClick(func() { a.chooseAlbum(v, "") })
				})
				found := ui.NewMemoFunc(func() []albumGroup {
					q := q()
					return slices.DeleteFunc(slices.Clone(v.all), func(g albumGroup) bool {
						return q != "" && !strings.Contains(strings.ToLower(g.name+" "+g.artist), q)
					})
				}, slices.Equal[[]albumGroup])
				ui.For(found, func(g albumGroup) string { return g.key }, func(g albumGroup) {
					a.albumRow(ink, g.name, fmt.Sprintf("%s · %d 首", g.artist, g.n), g.cover, g.key == v.album, false).OnClick(func() { a.chooseAlbum(v, g.key) })
				})
				ui.Show(func() bool { return len(found.Get()) == 0 }, func() {
					ui.Text("没有找到").Style(s.FontSize(12.5), s.TextColor(ink.muted), s.Padding(14, 10))
				})
			})
		})
	})
}

// indexName names the index of a list's groups: of its albums or artists.
func indexName(v *plView) string {
	if v.sort == sortArtist {
		return "歌手目录"
	}
	return "专辑目录"
}

// indexSearch is what the search of the index finds.
func indexSearch(v *plView) string {
	if v.sort == sortArtist {
		return "搜索歌手"
	}
	return "搜索专辑或歌手"
}

// albumRow is an album in the album index: its cover, name and what it
// holds, checked when it is the one shown.
func (a *app) albumRow(ink paneInk, name, note, cover string, checked, all bool) ui.Element {
	return ui.ButtonBase().FocusRing(false).Label(name).Style(s.Height(46), s.Shrink(0), s.PaddingX(8), s.Gap(10), s.Radius(14), s.Align(s.Center), s.Justify(s.Start),
		s.Hover(s.Background(ink.hover)), s.FocusVisible(s.Background(ink.hover)), s.Pressed(s.Background(ink.press))).Children(func() {
		if all {
			ui.Box().Style(square(32), s.Radius(8), s.Background(ink.hover), centered).Children(func() {
				ui.Icon(iconAlbum).Style(square(15), s.TextColor(ink.muted))
			})
		} else {
			a.cover(cover, 64, 32, 8)
		}
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(name).Style(s.FontSize(13.5), s.FontWeight(500), s.SingleLine(true))
			ui.Text(note).Style(s.FontSize(11.5), s.TextColor(ink.muted), s.SingleLine(true))
		})
		if checked {
			ui.Icon(iconCheck).Style(square(15), s.Shrink(0), s.TextColor(pal.accent))
		}
	})
}

// chooseAlbum opens the album of key, or with "" goes back to all of them
// (ui_album_open.go).
func (a *app) chooseAlbum(v *plView, key string) {
	if key == "" {
		a.closeAlbum()
		return
	}
	a.openAlbum(key, "", ui.Rect{})
}

// winHeight is how tall the window is.
func (a *app) winHeight() float32 { return a.wc.Size().Get().Height }
