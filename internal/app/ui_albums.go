package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/diag"
	"github.com/nya-owo/cloudy/internal/music"
)

// The albums the listener saved at the account's source, which the
// sidebar lists under their playlists, and which the album's page saves
// and unsaves. Tests replace the two calls.

var (
	subscribedAlbums = accountSavedAlbums
	subscribeAlbum   = func(ref music.Ref, on bool) error {
		return sourceCall(ref, func(ctx context.Context, src music.Source) error { return src.SaveAlbum(ctx, ref.ID, on) })
	}
)

// albumsWait is how long a source has for a page of the albums saved. NetEase's
// gives them all as one, of a request for every hundred: 1483 did not always
// come in the half minute other calls have (#823).
const albumsWait = 2 * time.Minute

// albumsAgain is how long after a page of them failed it is asked for again,
// the last time it is given up.
var albumsAgain = []time.Duration{2 * time.Second, 8 * time.Second}

// accountSavedAlbums are all the albums the listener saved, a page after
// another as the source gives them.
func accountSavedAlbums() ([]music.Album, error) {
	src, err := sources.Of(accountRef(""))
	if err != nil {
		return nil, err
	}
	var all []music.Album
	for {
		page, err := savedAlbumsPage(src, len(all))
		if err != nil {
			return nil, err
		}
		all = append(all, page.Albums...)
		if !page.More || len(page.Albums) == 0 {
			return all, nil
		}
	}
}

// savedAlbumsPage is the page of the albums saved from offset on, asked for
// again where it fails but for a reason that stays. A plugin that starts
// anew says ErrNoSource, which does not.
func savedAlbumsPage(src music.Source, offset int) (*music.AlbumList, error) {
	for try := 0; ; try++ {
		ctx, cancel := context.WithTimeout(context.Background(), albumsWait)
		page, err := src.SavedAlbums(ctx, offset)
		cancel()
		if err == nil {
			return page, nil
		}
		diag.Note("saved albums from %d, try %d: %v", offset, try+1, err)
		if try == len(albumsAgain) || errors.Is(err, music.ErrSignIn) || errors.Is(err, music.ErrUnsupported) {
			return nil, err
		}
		time.Sleep(albumsAgain[try])
	}
}

// loadMyAlbums loads the albums the listener saved, unless they are on their
// way.
func (a *app) loadMyAlbums() {
	if a.myAlbumsBusy {
		return
	}
	gen := a.accountGen
	a.myAlbumsBusy, a.myAlbumsErr = true, ""
	go func() {
		albums, err := subscribedAlbums()
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			a.myAlbumsLoaded(albums, err)
		})
	}()
}

// myAlbumsLoaded shows the albums saved as the source gave them. Those shown
// stay where it failed; a source that saves none has none.
func (a *app) myAlbumsLoaded(albums []music.Album, err error) {
	a.myAlbumsBusy = false
	if err != nil && !errors.Is(err, music.ErrUnsupported) {
		a.myAlbumsErr = "专辑加载失败"
		return
	}
	a.myAlbums, a.myAlbumsErr = albums, ""
}

// albumSorts are the orders the saved albums may be listed in.
var albumSorts = []struct{ id, label string }{
	{"time", "按收藏时间"},
	{"name", "按专辑名"},
	{"artist", "按艺人"},
}

// albumSort returns the order chosen, the time for the settings kept before
// there was one.
func (a *app) albumSort() string {
	switch a.settings.AlbumSort {
	case "name", "artist":
		return a.settings.AlbumSort
	}
	return "time"
}

// sortedAlbums returns the saved albums in the order chosen.
func (a *app) sortedAlbums() []music.Album {
	albums := slices.Clone(a.myAlbums)
	switch a.albumSort() {
	case "name":
		slices.SortStableFunc(albums, func(x, y music.Album) int {
			return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
		})
	case "artist":
		slices.SortStableFunc(albums, func(x, y music.Album) int {
			return strings.Compare(strings.ToLower(albumArtists(&x)), strings.ToLower(albumArtists(&y)))
		})
	default:
		slices.SortStableFunc(albums, func(x, y music.Album) int {
			switch {
			case x.SavedAt == y.SavedAt:
				return 0
			case x.SavedAt > y.SavedAt:
				return -1
			}
			return 1
		})
	}
	return albums
}

// albumArtists are the names of al's artists, as a song's are said.
func albumArtists(al *music.Album) string {
	return music.Track{Artists: al.Artists}.ArtistNames()
}

// albumSaved reports whether the listener saved the album ref.
func (a *app) albumSaved(ref music.Ref) bool {
	return ref.Source == accountSource() && slices.ContainsFunc(a.myAlbums, func(al music.Album) bool { return al.ID == ref.ID })
}

// toggleAlbum saves the album of the account's source for the listener,
// or unsaves it.
func (a *app) toggleAlbum(al music.Album) {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	ref := accountRef(al.ID)
	saved := a.albumSaved(ref)
	gen := a.accountGen
	go func() {
		err := subscribeAlbum(ref, !saved)
		a.post(func() { a.albumToggled(gen, al, saved, err) })
	}()
}

// albumToggled applies what NetEase said of saving al, or of unsaving it.
func (a *app) albumToggled(gen int, al music.Album, saved bool, err error) {
	if gen != a.accountGen {
		return
	}
	if err != nil {
		a.toast = "操作失败，请稍后再试"
		a.redraw()
		return
	}
	a.setAlbumSaved(al, !saved)
}

// setAlbumSaved adds the album to those saved, at their head, or takes it
// out of them.
func (a *app) setAlbumSaved(al music.Album, saved bool) {
	ref := accountRef(al.ID)
	if saved {
		if a.albumSaved(ref) {
			return
		}
		al.Tracks = nil
		al.Saved, al.SavedAt = true, time.Now().UnixMilli()
		a.myAlbums = slices.Insert(a.myAlbums, 0, al)
	} else {
		if !a.albumSaved(ref) {
			return
		}
		a.myAlbums = slices.DeleteFunc(a.myAlbums, func(x music.Album) bool { return x.ID == al.ID })
	}
	if d := a.albums[ref]; d != nil {
		d.savedCounted(saved)
	}
	a.redraw()
}

// myAlbumsSection lists the albums the listener saved, a row each as their
// playlists, with a menu of how to order them.
func (a *app) myAlbumsSection() {
	when(func() bool { return a.profile != nil && (len(a.myAlbums) > 0 || a.myAlbumsBusy || a.myAlbumsErr != "") }, func() {
		const title = "我的专辑"
		folded := func() bool { return a.albumsCollapsed }
		ui.Row().Key(title).Style(s.Align(s.Center), s.Margin(18, 0, 6, 0)).Children(func() {
			b := ui.ButtonBase().Style(s.Grow(1), s.Height(28), s.PaddingX(10), s.Gap(6), s.Radius(8), s.Align(s.Center), s.Justify(s.Start),
				s.Hover(s.Background(pal.hover))).Role(ui.RoleDisclosure).Label(title).Expanded(now(func() bool { return !folded() }))
			b.OnClick(func() { a.albumsCollapsed = !a.albumsCollapsed })
			a.contextMenu(b, false, func() [][]menuAction { return a.sideMenu(title) }, nil)
			b.Children(func() {
				ui.Text(title).Style(s.FontSize(now(func() float32 { return a.side().title })), s.FontWeight(600), s.TextColor(pal.faint), s.Grow(1))
				turn := eased(func() float32 { return -90 * b2f(folded()) }, motionFast)
				ui.Icon(iconDown).Style(square(12), s.TextColor(pal.faint), ui.LivePose(func() s.Transform { return s.Transform{Rotate: turn.Get()} }))
			})
			more := iconButton(iconMore, 13, pal.faint, "专辑排序").Style(square(26), s.Radius(8))
			more.OnClick(func() { a.menuBelow(more, false, a.albumSortMenu(), nil) })
		})
		when(func() bool { return !folded() }, func() {
			rows := ui.Column().Key(title + "-rows").Style(s.Gap(4))
			if a.motion > motionOff {
				rows.Style(ui.Animate(&ui.Transition{Size: true, Animation: motionPane}), s.Enter(s.Collapse(true)), s.Exit(s.Collapse(true)))
			}
			rows.Children(func() {
				albums := ui.NewMemoFunc(now(a.sortedAlbums), nil)
				shown := func() []music.Album { return albums.Get()[:a.sideShown(len(albums.Get()))] }
				a.albumRows(shown)
				by(func() int {
					if n := len(albums.Get()); n > a.sideShown(n) {
						return n
					}
					return 0
				}, func(n int) {
					if n > 0 {
						a.sideMore(n, mineAlbums)
					}
				})
			})
		})
	})
}

// albumSortMenu is the menu of the orders, and of loading the albums again.
func (a *app) albumSortMenu() [][]menuAction {
	var orders []menuAction
	for _, s := range albumSorts {
		id := s.id
		orders = append(orders, menuAction{
			label:   s.label,
			checked: a.albumSort() == id,
			do: func() {
				a.settings.AlbumSort = id
				a.changed()
			},
		})
	}
	return [][]menuAction{orders, {{label: "重新同步", do: a.loadMyAlbums}}}
}

// albumRows lists saved albums in the sidebar.
func (a *app) albumRows(albums func() []music.Album) {
	when(func() bool { return len(albums()) == 0 }, func() {
		ui.Text(now(func() string {
			if a.myAlbumsErr != "" {
				return a.myAlbumsErr
			}
			if a.myAlbumsBusy {
				return "正在加载…"
			}
			return "还没有收藏专辑"
		})).Style(s.FontSize(12), s.TextColor(pal.faint), s.Padding(6, 10, 6, 10))
	})
	ui.For(now(albums), func(al music.Album) string { return al.ID }, func(al music.Album) {
		selected := now(func() bool { return a.route.page == pageAlbum && a.route.ref == accountRef(al.ID) && !a.nowPlaying })
		size := now(a.side)
		b := ui.ButtonBase().Style(s.Height(func() float32 { return size().row }), s.Radius(8), s.Background(s.Transparent), turnColors).FocusRing(false).Label(al.Name)
		hovered := a.hoverOr(b)
		b.Style(s.When(func() bool { return hovered() && !selected() }, s.Background(pal.hover)))
		a.navRowContent(b, selected, 8, func() {
			by(func() sideDims { return size() }, func(d sideDims) { a.cover(al.ImageURL, 96, d.cover, d.coverRadius) })
			ui.Text(al.Name).Style(s.FontSize(func() float32 { return size().text }), s.TextColor(pal.text), s.SingleLine(true), s.Shrink(1), s.MinWidth(0),
				s.When(selected, s.FontWeight(600)))
		})
		a.contextMenu(b, false, func() [][]menuAction {
			return [][]menuAction{{{label: "取消收藏", icon: iconX, do: func() { a.toggleAlbum(al) }}}}
		}, nil)
		b.OnClick(func() { a.open(route{page: pageAlbum, ref: accountRef(al.ID)}) })
	})
}
