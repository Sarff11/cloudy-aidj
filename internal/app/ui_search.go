package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/legacy/ui"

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

// search searches for q, of the kind last searched for.
func (a *app) search(q string) {
	q = strings.TrimSpace(q)
	if q == "" {
		return
	}
	kind := a.searched.kind
	if kind == "" {
		kind = music.SearchTracks
	}
	ref := a.searched.ref
	if ref.Source == "" || !installedSource(ref.Source) {
		ref = music.Ref{}
		if id := publicSource("search"); id != accountSource() {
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
	for _, s := range a.settings.SearchHistory {
		if s != q && len(history) < searchHistoryLimit {
			history = append(history, s)
		}
	}
	a.settings.SearchHistory = history
	a.settings.save()
}

func (a *app) clearSearchHistory() {
	a.settings.SearchHistory = nil
	a.settings.save()
}

func (a *app) searchPage(c *ui.Context) {
	r := a.route
	d := a.searches[r]
	header := func(c *ui.Context) { a.searchHeader(c, d) }
	more := func() { a.moreResults(r, d) }
	if r.kind == music.SearchTracks {
		if !d.page.loaded && d.page.loading {
			a.trackSkeleton(c, a.pageShimmer(c), true, header)
			return
		}
		a.trackRows(c, d.res.Tracks, true, header, func(c *ui.Context) {
			a.pageFoot(c, &d.page, more)
			a.searchEmpty(c, d)
		})
		return
	}
	a.scrollPage(c, func() {
		header(c)
		res := &d.res
		ref := func(id string) music.Ref { return music.Ref{Source: r.searchSource(), ID: id} }
		switch r.kind {
		case music.SearchArtists:
			ui.Grid(c).Columns(a.columns(c, 132)).GapX(20).GapY(28).Children(func() {
				for i := range res.Artists {
					ar := &res.Artists[i]
					a.artistTile(c.Key(ar.ID), ref(ar.ID), ar.Name, ar.ImageURL)
				}
			})
		case music.SearchAlbums:
			ui.Grid(c).Columns(a.columns(c, 156)).GapX(20).GapY(28).Children(func() {
				for i := range res.Albums {
					al := &res.Albums[i]
					a.albumTile(c.Key(al.ID), ref(al.ID), al.Name, al.ImageURL, music.Track{Artists: al.Artists}.ArtistNames(), al.ReleasedAt, al.Explicit)
				}
			})
		case music.SearchPlaylists:
			ui.Grid(c).Columns(a.columns(c, 156)).GapX(20).GapY(28).Children(func() {
				for i := range res.Playlists {
					a.foundPlaylistCard(c.Key(res.Playlists[i].ID), ref(res.Playlists[i].ID), &res.Playlists[i])
				}
			})
		case music.SearchUsers:
			for i := range res.Users {
				u := &res.Users[i]
				a.userTile(c.Key(u.ID), ref(u.ID), u.Name, u.ImageURL, u.Signature)
			}
		case music.SearchShows:
			for i := range res.Shows {
				p := &res.Shows[i]
				a.showTile(c.Key(p.ID), ref(p.ID), p.Name, p.ImageURL, p.Publisher, p.Description, p.EpisodeCount)
			}
		}
		if !d.page.loaded && d.page.loading {
			a.playlistCardsSkeleton(c, a.pageShimmer(c), a.columns(c, 156), 156, false)
			return
		}
		a.pageFoot(c, &d.page, more)
		a.searchEmpty(c, d)
	})
}

func (a *app) searchEmpty(c *ui.Context, d *searchData) {
	if d.page.loaded && d.res.Len() == 0 {
		a.empty(c, "没有找到相关结果")
	}
}

// searchHeader is what was searched for, how many it found, and the tabs
// of what it may look for instead.
func (a *app) searchHeader(c *ui.Context, d *searchData) {
	r := a.route
	sub := "搜索"
	at := 0
	for i, k := range searchKinds {
		if k.kind == r.kind {
			at = i
			if d.page.loaded {
				sub = fmt.Sprintf("搜索 · 找到 %d %s", d.res.Total, k.unit)
			}
		}
	}
	a.heading(c, "“"+r.query+"”", sub)
	ui.Row(c).Margin(0, 0, 18, 0).AlignItems(ui.Center).Children(func() {
		labels := make([]string, len(searchKinds))
		for i, k := range searchKinds {
			labels[i] = k.label
		}
		if a.segmented(c.Key("kind"), &at, labels...) {
			r.kind = searchKinds[at].kind
			a.show(r)
		}
		if r.kind == music.SearchTracks && len(d.res.Tracks) > 0 {
			ui.Spacer(c)
			a.batchEntry(c)
		}
	})
}

func (a *app) artistTile(c *ui.Context, ref music.Ref, name, photo string) {
	p := a.pal
	card := ui.ButtonBase(c).Column().Gap(10).AlignItems(ui.Stretch).FocusRing(false).Label(name)
	hovered := card.Hovered()
	card.Children(func() {
		art := ui.Box(c).AspectRatio(1).Radius(999)
		if hovered {
			art.Shadow(0, 12, 28, -6, p.cardShade)
		} else {
			art.Shadow(0, 2, 8, -2, p.cardShade)
		}
		art.Children(func() { a.coverFill(c, photo, 400, 999) })
		ui.Text(c, name).FontSize(13).FontWeight(500).SingleLine().AlignSelf(ui.Center)
	})
	if card.Clicked() {
		a.open(route{page: pageArtist, ref: ref})
	}
}

// foundPlaylistCard is a playlist a search found: its card, with how many
// songs it has and who made it under its name, as strangers' playlists
// are told apart by their makers.
func (a *app) foundPlaylistCard(c *ui.Context, ref music.Ref, pl *music.Playlist) {
	sub := fmt.Sprintf("%d 首", pl.TrackCount)
	if pl.Owner != "" {
		sub += " · " + pl.Owner
	}
	if a.coverCard(c, pl.Name, a.playlistCover(ref, pl), pl.PlayCount, sub, func() { a.loadPlaylist(ref, true) }) {
		a.open(route{page: pagePlaylist, ref: ref})
	}
}
