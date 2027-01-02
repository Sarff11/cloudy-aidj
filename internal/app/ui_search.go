package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// Tests replace the search request.
var searchResults = sourceSearch

func (r route) searchSource() string {
	if r.ref.Source != "" {
		return r.ref.Source
	}
	return accountSource()
}

func sourceSearch(r route, limit, offset int) (music.SearchResult, error) {
	id := r.searchSource()
	src, err := sources.Of(music.Ref{Source: id})
	if err != nil {
		return music.SearchResult{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := src.Search(ctx, r.query, r.kind, limit, offset)
	if err != nil {
		return music.SearchResult{}, err
	}
	music.FromSource(id, res.Tracks)
	return *res, nil
}

// searchLimit is how many results load at a time.
const searchLimit = 60

// searchKinds are the kinds of search, as their tabs show them.
var searchKinds = []struct {
	kind        music.SearchKind
	label, unit string
}{
	{music.SearchTracks, "单曲", "首单曲"},
	{music.SearchArtists, "歌手", "位歌手"},
	{music.SearchAlbums, "专辑", "张专辑"},
	{music.SearchPlaylists, "歌单", "个歌单"},
	{music.SearchUsers, "用户", "位用户"},
	{music.SearchShows, "播客", "个播客"},
}

// searchData is what a search found, as far as its pages have loaded.
type searchData struct {
	res  music.SearchResult
	page paged
	// extra is how many more results res holds than the search's pages
	// brought, which the next page starts after: the original, added,
	// is one more, and left out of a later page as already shown, one fewer.
	extra int
	// original is the song most of a song search's covers are of, put
	// first and marked 原唱.
	original music.Ref
}

// searchSources returns all enabled sources that support search, with the
// account's main source first.
func searchSources() []music.Info {
	var out []music.Info
	mainID := accountSource()
	if src, err := sources.Of(music.Ref{Source: mainID}); err == nil && src.Can("search") {
		out = append(out, src.Info())
	}
	for _, src := range sources.All() {
		if info := src.Info(); info.ID != mainID && src.Can("search") {
			out = append(out, info)
		}
	}
	return out
}

func searchSourcesKey() string {
	srcs := searchSources()
	if len(srcs) <= 1 {
		return ""
	}
	var b strings.Builder
	for _, info := range srcs {
		b.WriteString(info.ID)
		b.WriteByte(':')
		b.WriteString(info.Name)
		b.WriteByte(';')
	}
	return b.String()
}

func searchSourceReady(id string) bool {
	src, err := sources.Of(music.Ref{Source: id})
	return err == nil && src.Can("search")
}

// search searches for q, of the kind last searched for.
func (a *app) search(q string) {
	q = strings.TrimSpace(q)
	if q == "" {
		return
	}
	if a.tryOpenShareLink(q) {
		return
	}
	kind := a.searched.kind
	if kind == "" {
		kind = music.SearchTracks
	}
	ref := a.searched.ref
	if ref.Source == accountSource() {
		ref = music.Ref{}
	}
	if ref.Source != "" && !searchSourceReady(ref.Source) {
		ref = music.Ref{}
	}
	if ref.Source == "" {
		if id := publicSource("search"); id != "" && id != accountSource() {
			ref.Source = id
		}
	}
	a.searchFor(route{page: pageSearch, ref: ref, query: q, kind: kind})
}

// searchFor opens the page of a search, remembering its query. Searched
// for again, it loads anew.
func (a *app) searchFor(r route) {
	a.rememberSearch(r.query)
	a.dismissSuggestions()
	if r == a.route {
		a.nowPlaying = false
		a.loadSearch(r, true)
		return
	}
	a.open(r)
}

// loadSearch loads the first page of a search, unless it has, or again.
func (a *app) loadSearch(r route, again bool) {
	if a.searches[r] != nil && !again {
		return
	}
	d := &searchData{}
	a.searches[r] = d
	a.moreResults(r, d)
}

// moreResults loads the next page of a search. A search done again has
// new data, so the last one's pages land where nothing shows them.
func (a *app) moreResults(r route, d *searchData) {
	if d.page.loading {
		return
	}
	d.page.loading, d.page.err = true, ""
	offset := d.res.Len() - d.extra
	go func() {
		res, err := searchResults(r, searchLimit, offset)
		n := res.Len()
		var original music.Ref
		if err == nil && offset == 0 && r.kind == music.SearchTracks {
			res.Tracks, original = originalFirst(res.Tracks)
		}
		a.post(func() {
			d.page.loading = false
			if err != nil {
				d.page.err = "搜索失败，请稍后再试"
				return
			}
			if offset == 0 {
				d.original = original
			} else if !d.original.IsZero() {
				res.Tracks = slices.DeleteFunc(res.Tracks, func(t music.Track) bool { return t.Ref() == d.original })
			}
			d.extra += res.Len() - n
			if offset == 0 {
				d.res = res
			} else {
				d.res.Tracks = append(d.res.Tracks, res.Tracks...)
				d.res.Artists = append(d.res.Artists, res.Artists...)
				d.res.Albums = append(d.res.Albums, res.Albums...)
				d.res.Playlists = append(d.res.Playlists, res.Playlists...)
				d.res.Users = append(d.res.Users, res.Users...)
				d.res.Shows = append(d.res.Shows, res.Shows...)
				d.res.Total = res.Total
			}
			// A server can claim more while sending none.
			d.page.loaded, d.page.more = true, n > 0 && res.More
		})
	}()
}

// originalFirst puts first among a search's songs the one most of the
// covers found are of, as NetEase says each is, the first named where
// as many are of two (#484): Jay Chou's 「晴天」 rather than the covers
// that fill the search. Not among those found, as his isn't to the signed
// out, it is added, unless it can't be had. It says which song it put
// first, if any.
func originalFirst(songs []music.Track) (_ []music.Track, original music.Ref) {
	covers := map[music.Ref]int{}
	for _, tr := range songs {
		if tr.CoverOf == nil || tr.CoverOf.IsZero() || tr.CoverOf.Source != tr.Source {
			continue
		}
		id := *tr.CoverOf
		covers[id]++
		if covers[id] > covers[original] {
			original = id
		}
	}
	if original.IsZero() {
		return songs, music.Ref{}
	}
	if i := slices.IndexFunc(songs, func(t music.Track) bool { return t.Ref() == original }); i >= 0 {
		tr := songs[i]
		copy(songs[1:i+1], songs[:i])
		songs[0] = tr
		return songs, original
	}
	lib := sourceExtensions(original).Library
	if lib != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		found, err := lib.Details(ctx, []string{original.ID})
		if err == nil && len(found) > 0 && found[0].ID == original.ID {
			music.FromSource(original.Source, found)
			return append(found[:1], songs...), original
		}
	}
	return songs, music.Ref{}
}

// isSearchOriginal reports whether tr is the original a song search put
// first.
func (a *app) isSearchOriginal(tr *music.Track) bool {
	d := a.searches[a.route]
	return d != nil && !d.original.IsZero() && tr.Ref() == d.original
}

// searchHistoryLimit is how many searches the history keeps.
const searchHistoryLimit = 20

// rememberSearch puts q first in the history of searches, once.
func (a *app) rememberSearch(q string) {
	history := []string{q}
	for _, h := range a.settings.SearchHistory {
		if h != q && len(history) < searchHistoryLimit {
			history = append(history, h)
		}
	}
	a.settings.SearchHistory = history
	a.settings.save()
}

func (a *app) clearSearchHistory() {
	a.settings.SearchHistory = nil
	a.settings.save()
}

func (a *app) searchPage() {
	r := a.route
	// Anew as the search is done again, and as its first results take the
	// skeleton's place among the songs.
	type shown struct {
		d       *searchData
		waiting bool
	}
	by(func() shown {
		d := a.searches[r]
		return shown{d, r.kind == music.SearchTracks && !d.page.loaded && d.page.loading}
	}, func(now shown) {
		d := now.d
		header := func() { a.searchHeader(d) }
		more := func() { a.moreResults(r, d) }
		pg := func() *paged { return &d.page }
		if now.waiting {
			a.trackSkeleton(a.pageShimmer(), true, header)
			return
		}
		if r.kind == music.SearchTracks {
			a.trackRows(func() []music.Track { return d.res.Tracks }, true, header, func() {
				a.pageFoot(pg, more)
				a.searchEmpty(d)
			})
			return
		}
		a.scrollPage(func() {
			header()
			a.searchFound(r, d)
			when(func() bool { return !d.page.loaded && d.page.loading }, func() {
				a.playlistCardsSkeleton(a.pageShimmer(), 1, 156, false)
			}, func() {
				a.pageFoot(pg, more)
				a.searchEmpty(d)
			})
		})
	})
}

// searchFound lists what a search for other than songs found.
func (a *app) searchFound(r route, d *searchData) {
	ref := func(id string) music.Ref { return music.Ref{Source: r.searchSource(), ID: id} }
	cards := func(min float32, items func()) {
		grid(a.columns(min)).Style(s.GapX(20), s.GapY(28)).Children(items)
	}
	switch r.kind {
	case music.SearchArtists:
		cards(132, func() {
			ui.For(now(func() []music.Artist { return d.res.Artists }), func(ar music.Artist) string { return ar.ID }, func(ar music.Artist) {
				a.artistTile(ref(ar.ID), ar.Name, ar.ImageURL)
			})
		})
	case music.SearchAlbums:
		cards(156, func() {
			ui.For(now(func() []music.Album { return d.res.Albums }), func(al music.Album) string { return al.ID }, func(al music.Album) {
				a.albumTile(ref(al.ID), al.Name, al.ImageURL, albumArtists(&al), al.ReleasedAt, al.Explicit)
			})
		})
	case music.SearchPlaylists:
		cards(156, func() {
			ui.For(now(func() []music.Playlist { return d.res.Playlists }), func(pl music.Playlist) string { return pl.ID }, func(pl music.Playlist) {
				a.foundPlaylistCard(ref(pl.ID), &pl)
			})
		})
	case music.SearchUsers:
		ui.For(now(func() []music.User { return d.res.Users }), func(u music.User) string { return u.ID }, func(u music.User) {
			a.userTile(ref(u.ID), u.Name, u.ImageURL, u.Signature)
		})
	case music.SearchShows:
		ui.For(now(func() []music.Show { return d.res.Shows }), func(p music.Show) string { return p.ID }, func(p music.Show) {
			a.showTile(ref(p.ID), p.Name, p.ImageURL, p.Publisher, p.Description, p.EpisodeCount)
		})
	}
}

func (a *app) searchEmpty(d *searchData) {
	when(func() bool { return d.page.loaded && d.res.Len() == 0 }, func() { a.empty("没有找到相关结果") })
}

// searchHeader is what was searched for, how many it found, and the tabs
// of what it may look for instead.
func (a *app) searchHeader(d *searchData) {
	r := a.route
	at := 0
	labels := make([]string, len(searchKinds))
	for i, k := range searchKinds {
		labels[i] = k.label
		if k.kind == r.kind {
			at = i
		}
	}
	a.heading(just("“"+r.query+"”"), func() string {
		prefix := "搜索"
		if srcID := r.searchSource(); len(searchSources()) > 1 && srcID != accountSource() {
			prefix += " · " + sourceName(srcID)
		}
		if !d.page.loaded || searchKinds[at].kind != r.kind {
			return prefix
		}
		return fmt.Sprintf("%s · 找到 %d %s", prefix, d.res.Total, searchKinds[at].unit)
	})
	by(searchSourcesKey, func(string) {
		srcs := searchSources()
		if len(srcs) <= 1 {
			return
		}
		cur := r.searchSource()
		srcAt := 0
		srcLabels := make([]string, len(srcs))
		for i, info := range srcs {
			srcLabels[i] = clampText(pluginName(info), 18)
			if info.ID == cur {
				srcAt = i
			}
		}
		ui.Row().Style(s.Margin(0, 0, 10, 0), s.Align(s.Center)).Children(func() {
			a.segmented(just(srcAt), func(i int) {
				next := r
				if srcs[i].ID == accountSource() {
					next.ref = music.Ref{}
				} else {
					next.ref = music.Ref{Source: srcs[i].ID}
				}
				a.show(next)
			}, srcLabels...).Label("搜索音源")
		})
	})
	ui.Row().Style(s.Margin(0, 0, 18, 0), s.Align(s.Center)).Children(func() {
		a.segmented(just(at), func(i int) {
			r := r
			r.kind = searchKinds[i].kind
			a.show(r)
		}, labels...)
		when(func() bool { return r.kind == music.SearchTracks && len(d.res.Tracks) > 0 }, func() {
			ui.Spacer()
			a.batchEntry()
		})
	})
}

func (a *app) artistTile(ref music.Ref, name, photo string) {
	card := ui.ButtonBase().Style(s.Direction(s.Vertical), s.Gap(10), s.Align(s.Stretch), s.Justify(s.Start)).FocusRing(false).Label(name)
	hovered := hovering(card)
	card.Children(func() {
		ui.Box().Style(s.AspectRatio(1), s.Radius(999), s.Shadow(s.BoxShadow{Y: 2, Blur: 8, Spread: -2, Color: pal.cardShade}),
			s.When(hovered.Get, s.Shadow(s.BoxShadow{Y: 12, Blur: 28, Spread: -6, Color: pal.cardShade}))).Children(func() {
			a.coverFill(func() string { return photo }, 400, 999)
		})
		ui.Text(name).Style(s.FontSize(13), s.FontWeight(500), s.SingleLine(true), s.AlignSelf(s.Center))
	})
	card.OnClick(func() { a.open(route{page: pageArtist, ref: ref}) })
}

// foundPlaylistCard is a playlist a search found: its card, with how many
// songs it has and who made it under its name, as strangers' playlists
// are told apart by their makers.
func (a *app) foundPlaylistCard(ref music.Ref, pl *music.Playlist) {
	sub := fmt.Sprintf("%d 首", pl.TrackCount)
	if pl.Owner != "" {
		sub += " · " + pl.Owner
	}
	a.coverCard(coverCard{
		name: pl.Name, cover: func() string { return a.playlistCover(ref, pl) }, plays: pl.PlayCount, sub: just(sub),
		play: func() { a.loadPlaylist(ref, true) },
		open: func() { a.open(route{page: pagePlaylist, ref: ref}) },
	})
}
