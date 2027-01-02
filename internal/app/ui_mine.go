package app

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The listener's own page is where they keep what they keep: the playlists
// they made and saved, the albums they saved, the artists they follow and
// the podcasts they subscribe to. Each kind shows a row, and the rest as
// it is opened, for there may be hundreds; a search over the page finds in
// all of them at once, the albums by their artists too. The sidebar lists
// the first few of its groups, and opens the page for the rest.

// mineView is the search on the listener's page and the kinds opened on
// it, kept while it is away.
type mineView struct {
	query       string
	box         ui.Element
	open        map[string]bool // by the key of the kind
	locateSaved bool            // reveal the saved playlist section once
	// only is the kind the page is narrowed to, of mineFilters: 0 for all.
	only int
}

// mineFilters are the kinds the page may be narrowed to, the podcasts
// showing only among all.
var mineFilters = []string{"全部", "歌单", "专辑", "歌手"}

const (
	onlyAll = iota
	onlyPlaylists
	onlyAlbums
	onlyArtists
)

// shown reports whether the page shows kind, as it is narrowed.
func (v *mineView) shown(kind string) bool {
	switch v.only {
	case onlyPlaylists:
		return kind == mineMade || kind == mineSaved
	case onlyAlbums:
		return kind == mineAlbums
	case onlyArtists:
		return kind == mineArtists
	}
	return true
}

// The kinds the page lists, by the keys their opening is kept under.
const (
	mineMade     = "made"
	mineSaved    = "saved"
	mineAlbums   = "albums"
	minePodcasts = "podcasts"
	mineArtists  = "artists"
)

// playlistSorts are the orders the page may list playlists in.
var playlistSorts = []struct{ id, label string }{
	{"", "默认顺序"},
	{"name", "按名称"},
	{"songs", "按歌曲数"},
}

// sidebarShown is how many of each group the sidebar lists, unless it is
// set to list all of them.
const sidebarShown = 8

// mineOnly is the filter that narrows the listener's page to kind, or
// onlyAll for a kind that shows only among all.
func mineOnly(kind string) int {
	switch kind {
	case mineMade, mineSaved:
		return onlyPlaylists
	case mineAlbums:
		return onlyAlbums
	case mineArtists:
		return onlyArtists
	}
	return onlyAll
}

// openMine opens the listener's page narrowed to kind, as from the sidebar
// for the rest of a group. It also marks kind open so switching the filter
// back to all keeps it expanded.
func (a *app) openMine(kind string) {
	if a.profile == nil {
		return
	}
	v := &a.mineView
	if v.open == nil {
		v.open = map[string]bool{}
	}
	v.open[kind], v.query, v.only = true, "", mineOnly(kind)
	v.locateSaved = kind == mineSaved
	r := route{page: pageUser, ref: a.ownRef()}
	if a.route == r && !v.locateSaved {
		a.pageScroll.ScrollTo(a.pageScroll.X(), 0)
	}
	a.open(r)
}

// sideShown is how many of n rows the sidebar lists.
func (a *app) sideShown(n int) int {
	if a.settings.SidebarAll {
		return n
	}
	return min(n, sidebarShown)
}

// sideMore is the sidebar's row under a group it lists only the first few
// of, to the listener's page with them all.
func (a *app) sideMore(n int, kind string) {
	label := fmt.Sprintf("查看全部 %d 个", n)
	if kind == mineAlbums {
		label = fmt.Sprintf("查看全部 %d 张", n)
	}
	a.sideMoreButton("more", label, label, iconForward).OnClick(func() {
		a.openMine(kind)
	})
}

func (a *app) sideMoreButton(key, label, words string, icon *ui.SVG) ui.Element {
	b := ui.ButtonBase().Key(key).Style(s.Height(30), s.PaddingX(10), s.Gap(6), s.Radius(8), s.Align(s.Center),
		s.Background(s.Transparent), s.TextColor(pal.muted), s.Hover(s.Background(pal.hover), s.TextColor(pal.text)), turnColors).FocusRing(false).Label(label)
	return b.Children(func() {
		ui.Text(words).Style(s.FontSize(12), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		if icon != nil {
			ui.Icon(icon).Style(square(11), s.Shrink(0))
		}
	})
}

// mineQuery is what a search matches, in lower case.
func mineQuery(q string) string {
	return strings.ToLower(strings.TrimSpace(q))
}

// filterPlaylists returns the playlists whose name or creator has q in it.
func filterPlaylists(lists []music.Playlist, q string) []music.Playlist {
	if q == "" {
		return lists
	}
	var out []music.Playlist
	for _, pl := range lists {
		if strings.Contains(strings.ToLower(pl.Name), q) || strings.Contains(strings.ToLower(pl.Owner), q) {
			out = append(out, pl)
		}
	}
	return out
}

// sortPlaylists returns the playlists in the order by, the liked songs
// first whatever it is, as NetEase lists them.
func sortPlaylists(lists []music.Playlist, by string) []music.Playlist {
	if by == "" {
		return lists
	}
	out := slices.Clone(lists)
	slices.SortStableFunc(out, func(x, y music.Playlist) int {
		if lx, ly := x.Fixed, y.Fixed; lx != ly {
			if lx {
				return -1
			}
			return 1
		}
		if by == "songs" {
			return y.TrackCount - x.TrackCount
		}
		return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
	})
	return out
}

// filterAlbums returns the albums q is in: those of an artist it is in
// first, as one searching an artist looks for theirs, then those by their
// own name, each in the order they come.
func filterAlbums(albums []music.Album, q string) []music.Album {
	if q == "" {
		return albums
	}
	var byArtist, byName []music.Album
	for _, al := range albums {
		switch {
		case slices.ContainsFunc(al.Artists, func(ar music.Artist) bool { return strings.Contains(strings.ToLower(ar.Name), q) }):
			byArtist = append(byArtist, al)
		case strings.Contains(strings.ToLower(al.Name), q):
			byName = append(byName, al)
		}
	}
	return append(byArtist, byName...)
}

// filterArtists returns the artists whose name, or a name they go by, has
// q in it.
func filterArtists(artists []music.Artist, q string) []music.Artist {
	if q == "" {
		return artists
	}
	var out []music.Artist
	for _, ar := range artists {
		names := append([]string{ar.Name, ar.Trans}, ar.Alias...)
		if slices.ContainsFunc(names, func(n string) bool { return n != "" && strings.Contains(strings.ToLower(n), q) }) {
			out = append(out, ar)
		}
	}
	return out
}

// filterPodcasts returns the podcasts whose name or host has q in it.
func filterPodcasts(pods []music.Show, q string) []music.Show {
	if q == "" {
		return pods
	}
	var out []music.Show
	for _, pod := range pods {
		if strings.Contains(strings.ToLower(pod.Name), q) || strings.Contains(strings.ToLower(pod.Publisher), q) {
			out = append(out, pod)
		}
	}
	return out
}

// mineSearch is the search over the listener's page, under who they are.
func (a *app) mineSearch() {
	v := &a.mineView
	ui.Row().Style(s.Align(s.Center), s.Gap(14), s.Margin(28, 0, 0, 0)).Children(func() {
		a.mineField()
		a.segmented(func() int { return v.only }, func(i int) {
			v.only = i
			v.box.Focus()
		}, mineFilters...)
	})
}

// mineField is the search field over the listener's page, saying what it
// finds in the kind the page is narrowed to.
func (a *app) mineField() {
	v := &a.mineView
	hint := now(func() string {
		return [...]string{"搜索歌单、专辑、歌手和播客", "搜索歌单名或创建者", "搜索专辑名或歌手名", "搜索歌手名"}[v.only]
	})
	field := ui.Row().Style(s.Width(300), s.Height(34), s.PaddingX(12), s.Gap(7), s.Radius(999), s.Align(s.Center), s.Background(pal.hover), s.BorderWidth(1), s.BorderColor(pal.hairline),
		s.FocusWithin(s.Background(pal.bg), s.Shadow(s.BoxShadow{Spread: 3, Color: pal.accent.Alpha(0.25)}), s.BorderColor(pal.accent.Alpha(0.6))))
	field.Children(func() {
		ui.Icon(iconSearch).Style(square(13), s.TextColor(pal.muted))
		query := a.typed(func() *string { return &v.query })
		v.box = ui.TextInputBase(query).Placeholder(hint).Label(hint).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5))
		ui.Show(func() bool { return query.Get() != "" }, func() {
			iconButton(iconX, 11, pal.muted, "清除搜索").Style(square(20)).OnClick(func() { query.Set("") })
		})
	})
}

// foldHead is the title of a kind on the page, with how many there are, a
// control of their order if order is set, and the button that shows those
// past the first row, or hides them again. It reports whether they show:
// all do while the page is searched.
func (a *app) foldHead(kind, title string, n, perRow func() int, order func()) func() bool {
	v := &a.mineView
	// Searched or narrowed to it, a kind shows all it has.
	searching := now(func() bool { return mineQuery(v.query) != "" || v.only != onlyAll })
	open := func() bool { return searching() || v.open[kind] }
	ui.Row().Key("head-"+kind).Style(s.Align(s.Center), s.Gap(10), s.Margin(34, 0, 14, 0)).Children(func() {
		ui.Text(title).Style(s.FontSize(19), s.FontWeight(700), s.LetterSpacing(-0.3))
		ui.Text(now(func() string { return fmt.Sprint(n()) })).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(pal.faint), s.Margin(3, 0, 0, 0))
		ui.Box().Style(s.Grow(1))
		if order != nil {
			when(func() bool { return n() > 1 }, order)
		}
		when(func() bool { return !searching() && n() > perRow() }, func() {
			a.foldButton(open, n, func() {
				if v.open == nil {
					v.open = map[string]bool{}
				}
				v.open[kind] = !open()
			})
		})
	})
	return open
}

// foldGrid lays list out as grid does, the first row of it, and the rest
// under it while open, opening and closing as the sidebar's groups do. name,
// if set, is what a card says in cardName under its cover, which may take two
// lines: nil for cards all as tall, or few.
func foldGrid[T any](a *app, open func() bool, list func() []T, perRow func() int, gapY float32, grid func() ui.Element, key, name func(T) string, card func(T)) {
	first := func() int { return min(len(list()), perRow()) }
	top := grid().Children(func() {
		ui.For(now(func() []T { return list()[:first()] }), key, card)
	})
	when(func() bool { return open() && len(list()) > first() }, func() {
		rest := ui.Column().Style(s.Margin(gapY, 0, 0, 0), s.Gap(gapY))
		if a.motion > motionOff {
			rest.Style(ui.Animate(&ui.Transition{Size: true, Animation: motionPane}), s.Enter(s.Collapse(true)), s.Exit(s.Collapse(true)))
		}
		rest.Children(func() { gridLines(a, top, list, perRow, grid, key, name, card) })
	})
}

// cardName is the name of a playlist or an album under its cover.
var cardName = s.Of(s.FontSize(13), s.FontWeight(500), s.MaxLines(2), s.LineHeight(1.35))

// cardGapX is how far apart the cards of a grid are, side by side.
const cardGapX = 20

// A gridKey is a grid by its first card and how many go across.
type gridKey struct {
	first string
	cols  int
}

// A gridSeen is a grid as it last showed, for a page gone back to to be as
// long as it was left, and to show the same cards at once.
type gridSeen struct {
	top  ui.Size      // of its first row
	near map[int]bool // the lines within a screen of what showed
}

// gridLines are the lines of list after the first, which is top. Only those
// that show and those within a screen of them are made, the others leaving
// their room: hundreds of cards made at once, all asking for their covers,
// held the window for as long as the covers came, for each that came had
// every card look again (#816).
func gridLines[T any](a *app, top ui.Element, list func() []T, perRow func() int, grid func() ui.Element, key, name func(T) string, card func(T)) {
	c := ui.Current()
	screen, topSize := c.Size().Peek().Height, top.Size()
	cells := func(line int) []T {
		all, cols := list(), perRow()
		from := min(line*cols, len(all))
		return all[from:min(from+cols, len(all))]
	}
	seen := func() *gridSeen {
		k := gridKey{cols: perRow()}
		if all := list(); len(all) > 0 {
			k.first = key(all[0])
		}
		if a.grids[k] == nil {
			if a.grids == nil {
				a.grids = map[gridKey]*gridSeen{}
			}
			a.grids[k] = &gridSeen{near: map[int]bool{}}
		}
		return a.grids[k]
	}
	ui.Watch(topSize.Get, func(size, _ ui.Size) {
		if size.Height > 0 {
			seen().top = size
		}
	})
	// names is how tall the names of a line are, the tallest of them, those
	// laid out in cards as wide kept.
	var cardW float32
	var tall map[string]float32
	names := func(line int, width float32) (h float32) {
		if name == nil {
			return 0
		}
		if w := (width - cardGapX*float32(perRow()-1)) / float32(perRow()); w != cardW || tall == nil {
			cardW, tall = w, map[string]float32{}
		}
		for _, it := range cells(line) {
			n := name(it)
			if _, ok := tall[n]; !ok {
				tall[n] = c.ShapeText(n, cardName, cardW).Height
			}
			h = max(h, tall[n])
		}
		return h
	}
	// room is how tall a line not made is: as the first row, but for the names.
	// Before that was ever laid out it is a screen, so that the lines down the
	// page don't count as near.
	room := func(line int) float32 {
		size := topSize.Get()
		if size.Height == 0 {
			size = seen().top
		}
		if size.Height == 0 {
			return screen
		}
		return size.Height + names(line, size.Width) - names(0, size.Width)
	}
	// Which lines show is known once a frame has laid them out: until then,
	// those that did, or the first few.
	laid := ui.NewSignal(false)
	ui.AfterFrame(func() { laid.Set(true) })
	was := maps.Clone(ui.Untrack(seen).near)
	ui.For(now(func() []int {
		var out []int
		for line := 1; line*perRow() < len(list()); line++ {
			out = append(out, line)
		}
		return out
	}), func(line int) int { return line }, func(line int) {
		row := ui.Column().Style(s.Align(s.Stretch))
		shows := row.InView(ui.InViewOptions{Margin: s.Pad(screen)})
		near := ui.NewMemo(func() bool {
			if laid.Get() {
				return shows.Get()
			}
			return was[line] || len(was) == 0 && line < 5
		})
		ui.Watch(near.Get, func(is, _ bool) {
			if is {
				seen().near[line] = true
			} else {
				delete(seen().near, line)
			}
		})
		row.Children(func() {
			ui.Show(near.Get, func() {
				grid().Children(func() { ui.For(now(func() []T { return cells(line) }), key, card) })
			}, func() {
				ui.Box().Style(s.Height(now(func() float32 { return room(line) })))
			})
		})
	})
}

// playlistOrder is the control of how the page lists playlists.
func (a *app) playlistOrder() {
	a.orderChip(func() string {
		for _, o := range playlistSorts {
			if o.id == a.settings.PlaylistSort {
				return o.label
			}
		}
		return playlistSorts[0].label
	}, func() [][]menuAction {
		var acts []menuAction
		for _, o := range playlistSorts {
			id := o.id
			acts = append(acts, menuAction{label: o.label, checked: id == a.settings.PlaylistSort, do: func() {
				a.settings.PlaylistSort = id
				a.changed()
			}})
		}
		return [][]menuAction{acts}
	})
}

// albumOrder is the control of how the page lists albums, which the
// sidebar keeps to too.
func (a *app) albumOrder() {
	a.orderChip(func() string {
		for _, o := range albumSorts {
			if o.id == a.albumSort() {
				return o.label
			}
		}
		return albumSorts[0].label
	}, a.albumSortMenu)
}

// orderChip is the button of an order, which opens the menu of the others.
func (a *app) orderChip(label func() string, menu func() [][]menuAction) {
	label = now(label)
	b := ui.ButtonBase().Style(s.Height(28), s.PaddingX(10), s.Gap(5), s.Radius(999), s.Align(s.Center), s.TextColor(pal.muted),
		s.Hover(s.Background(pal.hover), s.TextColor(pal.text))).FocusRing(false).Label(now(func() string { return "排序：" + label() }))
	b.Children(func() {
		ui.Icon(iconUpDown).Style(square(12))
		ui.Text(label).Style(s.FontSize(12.5), s.SingleLine(true))
	})
	b.OnClick(func() { a.menuBelow(b, false, menu(), nil) })
}

// minePage is the part of the listener's own page under who they are.
func (a *app) minePage(d *userData) {
	v := &a.mineView
	q := func() string { return mineQuery(v.query) }
	a.mineSearch()
	cardCols := a.columns(168)
	cardGrid := func() ui.Element { return grid(cardCols).Style(s.GapX(cardGapX), s.GapY(28)) }
	// Searched, a kind with nothing found is left out.
	shows := func(kind string, n int) bool { return v.shown(kind) && (q() == "" || n > 0) }

	// The playlists come a moment after the page; had the sidebar's not
	// come, those the page loaded show.
	lists := func(kind string) []music.Playlist {
		made, saved := a.mine, a.saved
		if made == nil && saved == nil && d.loading == 0 {
			made = d.playlists
		}
		if kind == mineMade {
			return made
		}
		return saved
	}
	found := func(kind string) []music.Playlist {
		return sortPlaylists(filterPlaylists(lists(kind), q()), a.settings.PlaylistSort)
	}
	waiting := func() bool {
		return a.mine == nil && a.saved == nil && d.loading > 0 && v.shown(mineMade)
	}
	albums := ui.NewMemoFunc(now(func() []music.Album { return filterAlbums(a.sortedAlbums(), q()) }), nil)
	artists := ui.NewMemoFunc(now(func() []music.Artist { return filterArtists(d.artists, q()) }), nil)
	pods := ui.NewMemoFunc(now(func() []music.Show { return filterPodcasts(d.podcasts, q()) }), nil)

	when(waiting, func() {
		a.section("创建的歌单")
		a.playlistCardsSkeleton(a.pageShimmer(), 1, 168, false)
	}, func() {
		for _, kind := range []string{mineMade, mineSaved} {
			mine := kind == mineMade
			title := "创建的歌单"
			if !mine {
				title = "收藏的歌单"
			}
			of := ui.NewMemoFunc(now(func() []music.Playlist { return found(kind) }), nil)
			when(func() bool { return shows(kind, len(of.Get())) && (mine || len(lists(kind)) > 0) }, func() {
				group := ui.Column().Key(kind)
				if kind == mineSaved {
					follow(func() bool { return v.locateSaved }, func(locate, _ bool) {
						if locate {
							v.locateSaved = false
							group.ScrollIntoView(ui.ScrollIntoViewOptions{})
						}
					})
				}
				group.Children(func() {
					n := func() int { return len(of.Get()) }
					open := a.foldHead(kind, title, n, cardCols, a.playlistOrder)
					when(func() bool { return len(lists(kind)) == 0 }, func() { a.empty("还没有创建歌单") }, func() {
						foldGrid(a, open, of.Get, cardCols, 28, cardGrid, func(pl music.Playlist) string { return pl.ID }, func(pl music.Playlist) string { return pl.Name }, func(pl music.Playlist) {
							a.minePlaylistCard(&pl, mine)
						})
					})
				})
			})
		}
	})

	// Without their albums, the page says why, for them not to look lost
	// (#823): that there are none, only where it is asked for them alone.
	when(func() bool {
		return len(a.myAlbums) == 0 && shows(mineAlbums, 0) && (a.myAlbumsBusy || a.myAlbumsErr != "" || v.only == onlyAlbums)
	}, func() {
		a.section("收藏的专辑")
		by(func() int { return int(b2f(a.myAlbumsBusy)) + 2*int(b2f(a.myAlbumsErr != "")) }, func(state int) {
			switch state {
			case 0:
				a.empty("还没有收藏专辑")
			case 1:
				a.playlistCardsSkeleton(a.pageShimmer(), 1, 168, false)
			default:
				ui.Column().Style(s.Padding(40, 0), s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Text(now(func() string { return a.myAlbumsErr })).Style(s.FontSize(13), s.TextColor(pal.muted))
					a.retryButton("重试", a.loadMyAlbums)
				})
			}
		})
	})
	when(func() bool { return len(a.myAlbums) > 0 && shows(mineAlbums, len(albums.Get())) }, func() {
		open := a.foldHead(mineAlbums, "收藏的专辑", func() int { return len(albums.Get()) }, cardCols, a.albumOrder)
		foldGrid(a, open, albums.Get, cardCols, 28, cardGrid, func(al music.Album) string { return al.ID }, func(al music.Album) string { return al.Name }, func(al music.Album) {
			card := a.albumCard(&al)
			a.contextMenu(card, false, func() [][]menuAction {
				return [][]menuAction{{{label: "取消收藏", icon: iconX, do: func() { a.toggleAlbum(al) }}}}
			}, nil)
		})
	})

	when(func() bool { return d.artistsShown && shows(mineArtists, len(artists.Get())) }, func() {
		cols := a.columns(132)
		open := a.foldHead(mineArtists, "关注的歌手", func() int { return len(artists.Get()) }, cols, nil)
		when(func() bool { return len(d.artists) == 0 }, func() { a.empty("还没有关注歌手") })
		foldGrid(a, open, artists.Get, cols, 28, func() ui.Element { return grid(cols).Style(s.GapX(20), s.GapY(28)) },
			func(ar music.Artist) string { return ar.ID }, nil, func(ar music.Artist) { a.artistCard(&ar) })
	})

	when(func() bool { return d.podcastsShown && shows(minePodcasts, len(pods.Get())) }, func() {
		cols := a.columns(340)
		open := a.foldHead(minePodcasts, "订阅的播客", func() int { return len(pods.Get()) }, cols, nil)
		when(func() bool { return len(d.podcasts) == 0 }, func() { a.empty("还没有订阅播客") })
		foldGrid(a, open, pods.Get, cols, 4, func() ui.Element { return grid(cols).Style(s.GapX(8), s.GapY(4), s.Margin(0, -12)) },
			func(p music.Show) string { return p.ID }, nil, func(p music.Show) { a.podcastRow(&p) })
	})

	nothing := func() bool {
		if q() == "" {
			return false
		}
		n := 0
		if !waiting() {
			for _, kind := range []string{mineMade, mineSaved} {
				if v.shown(kind) {
					n += len(found(kind))
				}
			}
		}
		if v.shown(mineAlbums) && len(a.myAlbums) > 0 {
			n += len(albums.Get())
		}
		if d.artistsShown && v.shown(mineArtists) {
			n += len(artists.Get())
		}
		if d.podcastsShown && v.shown(minePodcasts) {
			n += len(pods.Get())
		}
		return n == 0
	}
	when(nothing, func() {
		a.emptySaying(now(func() string {
			what := [...]string{"歌单、专辑、歌手或播客", "歌单", "专辑", "歌手"}[v.only]
			return fmt.Sprintf("没有找到包含「%s」的%s", strings.TrimSpace(v.query), what)
		}))
	})
}

// minePlaylistCard is a playlist on the listener's page, with the menu the
// sidebar has for it.
func (a *app) minePlaylistCard(pl *music.Playlist, mine bool) {
	sub := fmt.Sprintf("%d 首", pl.TrackCount)
	if !mine && pl.Owner != "" {
		sub = pl.Owner + " · " + sub
	}
	ref := listRef(pl)
	card := a.coverCard(coverCard{
		name: pl.Name, cover: func() string { return a.playlistCover(ref, pl) }, plays: pl.PlayCount, sub: just(sub),
		play: func() { a.loadPlaylist(ref, true) },
		open: func() { a.open(route{page: pagePlaylist, ref: ref}) },
	})
	switch {
	case mine && !pl.Fixed:
		a.contextMenu(card, false, func() [][]menuAction { return a.playlistMenu(pl, false) }, a.playlistDetailsHead(ref, pl))
	case !mine:
		a.contextMenu(card, false, func() [][]menuAction {
			return [][]menuAction{{{label: "取消收藏", icon: iconX, do: func() { a.toggleSaved(ref, *pl) }}, a.shareAction(pl)}}
		}, a.playlistDetailsHead(ref, pl))
	}
}

// artistCard is an artist's round photo over their name, opening their page.
// ar is of the account's source, as those the listener follows are.
func (a *app) artistCard(ar *music.Artist) {
	a.artistTile(accountRef(ar.ID), ar.Name, ar.ImageURL)
}
