package app

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// artistLinks shows a track's artists as its credits read, each a link to
// their page in color, brightening to hover under the pointer, and then,
// with album, a link to its album. An artist NetEase has no page for,
// credited by name alone, is plain text. An episode's host and podcast,
// in its artists' and album's place, link to the podcast's page.
func (a *app) artistLinks(tr func() *music.Track, color, hover s.Color, album ...bool) ui.Element {
	return ui.RichText(func() {
		by(func() creditsKey { return creditsOf(tr()) }, func(creditsKey) {
			tr := ui.Untrack(tr)
			if tr == nil {
				return
			}
			var show music.Ref
			if tr.ShowID != "" {
				show = music.Ref{Source: tr.Source, ID: tr.ShowID}
			}
			a.creditLinks(color, hover, len(tr.Artists), func(i int) (string, music.Ref) {
				ar := tr.Artists[i]
				if ar.ID == "" {
					return ar.Name, music.Ref{}
				}
				return ar.Name, music.Ref{Source: tr.Source, ID: ar.ID}
			}, show, tr.Album.Name, albumRef(tr), len(album) > 0 && album[0])
		})
	}).Style(s.TextColor(color))
}

// creditsKey is what the credits of a track are made from: another of it,
// and they are made anew.
type creditsKey struct {
	track music.TrackKey
	names string
	album string
	show  string
	ids   string
}

func creditsOf(tr *music.Track) creditsKey {
	if tr == nil {
		return creditsKey{}
	}
	k := creditsKey{track: tr.Key(), names: tr.ArtistNames(), album: tr.Album.ID + "|" + tr.Album.Name, show: tr.ShowID}
	for _, ar := range tr.Artists {
		k.ids += ar.ID + "|"
	}
	return k
}

// creditLinks are the runs of artistLinks, inside a RichText.
func (a *app) creditLinks(color, hover s.Color, n int, artist func(int) (string, music.Ref), show music.Ref, title string, record music.Ref, album bool) {
	podcast := route{page: pagePodcast, ref: show}
	for i := range n {
		name, ref := artist(i)
		if i > 0 {
			ui.Text(", ")
		}
		switch {
		case !show.IsZero():
			a.link(name, color, hover, podcast)
		case !ref.IsZero():
			a.link(name, color, hover, route{page: pageArtist, ref: ref})
		default:
			ui.Text(name)
		}
	}
	if album && title != "" {
		ui.Text(" — ")
		switch {
		case !show.IsZero():
			a.link(title, color, hover, podcast)
		case !record.IsZero():
			a.link(title, color, hover, route{page: pageAlbum, ref: record})
		default:
			ui.Text(title)
		}
	}
}

// link is text in a RichText that opens a page.
func (a *app) link(text string, color, hover s.Color, r route) ui.Element {
	return ui.Link(text, "").Style(s.TextColor(color), s.Underline(false), s.Hover(s.TextColor(hover))).OnClick(func() { a.openPage(r) })
}

// openPage opens a page in the main window, from wherever a link to it
// shows: over Now Playing, which closes, or the notch.
func (a *app) openPage(r route) {
	a.open(r)
	a.showMain()
	a.redraw()
}

// openArtist opens an artist's page in the main window.
func (a *app) openArtist(ref music.Ref) { a.openPage(route{page: pageArtist, ref: ref}) }

// These load an artist, their songs, albums and events from the artist's
// source, and follow them; tests replace them.
var (
	artistDetail      = sourceArtist
	artistLatestSongs = sourceArtistSongs
	albumsBy          = sourceArtistAlbums
	accountEvents     = sourceEvents
	followArtist      = sourceFollowArtist
)

// artistData is what the app has of an artist: who they are, with their
// most popular songs, and their newest songs, albums and events once
// asked for.
type artistData struct {
	page          *music.ArtistPage
	loading       bool
	err           string
	latest        []music.Track
	latestLoading bool
	latestErr     string
	latestPage    paged // the pages of the newest songs after the first
	latestTotal   int   // how many songs the source says they have, 0 unknown
	albums        []music.Album
	albumsPage    paged
	events        []music.Event
	eventsPage    paged
	eventsBefore  int64 // the time of the last event loaded, the next page's start
	following     bool  // a follow or unfollow is on its way
}

// What an artist's page lists: their songs, the most popular or the
// newest, their albums, or their events.
const (
	artistHot = iota
	artistLatest
	artistAlbums
	artistEvents
)

// latestCount, albumsPage and eventsPage are how many of an artist's
// newest songs, albums and events load at a time.
const (
	latestCount = 100
	albumsPage  = 30
	eventsPage  = 20
)

// artistTabs are the tabs an artist's page has at their source: the
// newest songs and the albums a page at a time need its library, the
// events its listeners. Without a library, the albums are those the
// artist's page came with.
func artistTabs(ref music.Ref) []int {
	ext := sourceExtensions(ref)
	tabs := []int{artistHot}
	if ext.Library != nil {
		tabs = append(tabs, artistLatest)
	}
	tabs = append(tabs, artistAlbums)
	if ext.Social != nil {
		tabs = append(tabs, artistEvents)
	}
	return tabs
}

// artistTabOf is the tab chosen, where ref's page has it, or else the
// most popular songs.
func (a *app) artistTabOf(ref music.Ref) int {
	if slices.Contains(artistTabs(ref), a.artistTab) {
		return a.artistTab
	}
	return artistHot
}

func (a *app) artist(ref music.Ref) *artistData {
	d := a.artists[ref]
	if d == nil {
		d = &artistData{}
		a.artists[ref] = d
	}
	return d
}

// loadArtist loads an artist's page, and what it lists.
func (a *app) loadArtist(ref music.Ref) {
	d := a.artist(ref)
	tab := a.artistTabOf(ref)
	switch tab {
	case artistLatest:
		a.loadLatest(ref)
	case artistAlbums:
		if !d.albumsPage.loaded {
			a.loadAlbums(ref)
		}
	}
	if d.page != nil || d.loading {
		if tab == artistEvents && !d.eventsPage.loaded {
			a.loadEvents(ref)
		}
		return
	}
	d.loading, d.err = true, ""
	go func() {
		page, err := artistDetail(ref)
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err = "歌手加载失败"
				return
			}
			d.page = page
			if sourceExtensions(ref).Library == nil {
				d.albums, d.albumsPage = page.Albums, paged{loaded: true}
			}
			// Their events are their account's, which their page names.
			if a.artistTabOf(ref) == artistEvents && a.route == (route{page: pageArtist, ref: ref}) {
				a.loadEvents(ref)
			}
		})
	}()
}

// loadLatest loads the first page of an artist's newest songs, and once
// they are listed, the next (#268: all of them, not the first 100 only).
func (a *app) loadLatest(ref music.Ref) {
	d := a.artist(ref)
	if d.latestLoading || d.latestPage.loading {
		return
	}
	first := d.latest == nil
	if !first && !d.latestPage.more {
		return
	}
	if first {
		d.latestLoading, d.latestErr = true, ""
	} else {
		d.latestPage.loading, d.latestPage.err = true, ""
	}
	offset := len(d.latest)
	go func() {
		page, err := artistLatestSongs(ref, latestCount, offset)
		a.post(func() {
			if first {
				d.latestLoading = false
				if err != nil {
					d.latestErr = "歌曲加载失败"
					return
				}
				d.latest, d.latestTotal = page.Tracks, page.Total
				if d.latest == nil {
					d.latest = []music.Track{}
				}
				d.latestPage = paged{loaded: true, more: page.More}
				return
			}
			d.latestPage.loading = false
			if err != nil {
				d.latestPage.err = "歌曲加载失败"
				return
			}
			if page.Total > 0 {
				d.latestTotal = page.Total
			}
			// A song out since the last page shifts the rest by one: what
			// came again is listed once.
			seen := make(map[music.TrackKey]bool, len(d.latest))
			for _, t := range d.latest {
				seen[t.Key()] = true
			}
			added := 0
			for _, t := range page.Tracks {
				if !seen[t.Key()] {
					seen[t.Key()] = true
					d.latest = append(d.latest, t)
					added++
				}
			}
			d.latestPage.more = page.More && added > 0
		})
	}()
}

// artistSongsInAll returns how many songs the artist whose newest songs
// tracks are has in all, while only some of them are loaded (#307): the
// count of those listed alone would tell 100, then 200, as pages come.
func (a *app) artistSongsInAll(tracks []music.Track) (int, bool) {
	if a.route.page != pageArtist || a.artistTabOf(a.route.ref) != artistLatest {
		return 0, false
	}
	d := a.artists[a.route.ref]
	if d == nil || !d.latestPage.more || len(tracks) != len(d.latest) || d.latestTotal <= len(d.latest) {
		return 0, false
	}
	return d.latestTotal, true
}

// loadAlbums loads the next page of an artist's albums, from a source
// that has them a page at a time.
func (a *app) loadAlbums(ref music.Ref) {
	d := a.artist(ref)
	if d.albumsPage.loading || sourceExtensions(ref).Library == nil {
		return
	}
	d.albumsPage.loading, d.albumsPage.err = true, ""
	offset := len(d.albums)
	go func() {
		list, err := albumsBy(ref, albumsPage, offset)
		a.post(func() {
			d.albumsPage.loading = false
			if err != nil {
				d.albumsPage.err = "专辑加载失败"
				return
			}
			d.albums = append(d.albums, list.Albums...)
			d.albumsPage.loaded, d.albumsPage.more = true, list.More && len(list.Albums) > 0
		})
	}()
}

// loadEvents loads the next page of an artist's events, once their page
// says whose they are.
func (a *app) loadEvents(ref music.Ref) {
	d := a.artist(ref)
	if d.page == nil || d.page.Artist.UserID == "" || d.eventsPage.loading {
		return
	}
	d.eventsPage.loading, d.eventsPage.err = true, ""
	user, before := music.Ref{Source: ref.Source, ID: d.page.Artist.UserID}, d.eventsBefore
	if !d.eventsPage.loaded {
		before = 0
	}
	go func() {
		page, err := accountEvents(user, eventsPage, before)
		a.post(func() {
			d.eventsPage.loading = false
			if err != nil {
				d.eventsPage.err = "动态加载失败"
				return
			}
			d.events = append(d.events, page.Events...)
			d.eventsPage.loaded = true
			// A page that starts no earlier would load forever.
			d.eventsPage.more = page.More && len(page.Events) > 0 && (before == 0 || page.Last < before)
			d.eventsBefore = page.Last
		})
	}()
}

// toggleFollow follows an artist, or unfollows them, at once, going back if
// their source refuses. Signed out, it asks the listener to sign in.
func (a *app) toggleFollow(ref music.Ref) {
	d := a.artist(ref)
	if d.page == nil || d.following {
		return
	}
	if a.profile == nil {
		a.openLogin()
		return
	}
	ar := &d.page.Artist
	follow := !ar.Following
	ar.Following, d.following = follow, true
	go func() {
		err := followArtist(ref, follow)
		a.post(func() {
			d.following = false
			switch {
			case err != nil:
				ar.Following = !follow
				a.toast = "操作失败，请稍后再试"
			case follow:
				a.say("follow", "已关注")
			default:
				a.say("follow", "已取消关注")
			}
		})
	}()
}

// artistPage shows who an artist is over their songs, the most popular or
// the newest, their albums or their events.
func (a *app) artistPage() {
	r := a.route
	// What the page shows of what there is.
	const (
		nothing = iota
		failed
		loading
		albums
		events
		latest
		latestLoading
		latestFailed
		hot
	)
	by(func() int {
		d := a.artists[r.ref]
		switch {
		case d == nil:
			return nothing
		case d.page == nil && !d.loading:
			return failed
		case d.page == nil:
			return loading
		}
		switch a.artistTabOf(r.ref) {
		case artistAlbums:
			return albums
		case artistEvents:
			return events
		case artistLatest:
			switch {
			case d.latest != nil:
				return latest
			case d.latestLoading:
				return latestLoading
			}
			return latestFailed
		}
		return hot
	}, func(kind int) {
		d := a.artists[r.ref]
		header := func() { a.artistHeader(d) }
		switch kind {
		case failed:
			a.centered(func() string { return d.err }, func() { a.load(r) })
		case loading:
			m := a.pageShimmer()
			a.trackSkeleton(m, true, func() { a.artistHeaderSkeleton(m) })
		case albums:
			a.scrollPage(func() {
				header()
				a.albumGrid(r.ref.Source, func() []music.Album { return d.albums })
				a.pageFoot(func() *paged { return &d.albumsPage }, func() { a.loadAlbums(r.ref) })
				when(func() bool { return d.albumsPage.loaded && len(d.albums) == 0 }, func() { a.empty("暂无专辑") })
			})
		case events:
			a.scrollPage(func() {
				header()
				a.artistEvents(r.ref, d)
			})
		case latest:
			a.toolRows(func() []music.Track { return d.latest }, true, header, func() {
				a.pageFoot(func() *paged { return &d.latestPage }, func() { a.loadLatest(r.ref) })
			})
		case latestLoading:
			a.trackSkeleton(a.pageShimmer(), true, header)
		case latestFailed:
			a.toolRows(func() []music.Track { return nil }, true, func() {
				a.artistHeader(d)
				ui.Column().Style(s.Padding(40, 0), s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Text(now(func() string { return d.latestErr })).Style(s.TextColor(pal.muted), s.FontSize(13))
					ui.Button("重试").OnClick(func() { a.loadLatest(r.ref) })
				})
			})
		case hot:
			a.toolRows(func() []music.Track { return d.page.Tracks }, true, header)
		}
	})
}

// scrollPage scrolls a page of cards and rows, inset as one of tracks is:
// a tab of a page that lists tracks puts its header in the same place.
func (a *app) scrollPage(content func()) { a.pageScroller(pagePad-12, 32, content) }

// empty says a list has nothing in it.
func (a *app) empty(msg string) { a.emptySaying(just(msg)) }

// emptySaying is empty of words that change.
func (a *app) emptySaying(msg func() string) {
	ui.Column().Style(s.Padding(40, 0), s.Gap(12), s.Align(s.Center), s.AlignSelf(s.Center)).Children(func() {
		markView(72, pal.muted.Alpha(.5))
		ui.Text(msg).Style(s.FontSize(13), s.TextColor(pal.muted))
	})
}

// artistPhotoSize is the width of an artist's round photo on their page.
const artistPhotoSize = 212

func (a *app) artistHeader(d *artistData) {
	ref := a.route.ref
	ar := &d.page.Artist
	// What the buttons play: the songs listed, or else the most popular.
	songs := func() []music.Track {
		if a.artistTabOf(ref) == artistLatest && d.latest != nil {
			return d.latest
		}
		return d.page.Tracks
	}
	ui.Row().Style(s.Gap(28), s.Align(s.End), s.Padding(0, 0, 8, 0)).Children(func() {
		ui.Box().Style(square(artistPhotoSize), s.Shrink(0), s.Radius(artistPhotoSize/2), s.Shadow(s.BoxShadow{Y: 18, Blur: 40, Spread: -10, Color: pal.cardShade})).Children(func() {
			a.coverFill(func() string { return ar.ImageURL }, 600, artistPhotoSize/2)
		})
		info := ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8))
		a.loadedIn(info, 0)
		info.Children(func() {
			ui.Text("歌手").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.accent))
			ui.Text(ar.Name).Style(s.FontSize(30), s.FontWeight(800), s.LetterSpacing(-0.6), s.MaxLines(2), s.LineHeight(1.2))
			var meta []string
			if aka := distinct(append([]string{ar.Trans}, ar.Alias...)); len(aka) > 0 {
				meta = append(meta, strings.Join(aka, " / "))
			}
			if ar.TrackCount > 0 {
				meta = append(meta, fmt.Sprintf("%d 首歌曲", ar.TrackCount))
			}
			if ar.AlbumCount > 0 {
				meta = append(meta, fmt.Sprintf("%d 张专辑", ar.AlbumCount))
			}
			ui.Text(strings.Join(meta, " · ")).Style(s.FontSize(13), s.TextColor(pal.muted))
			a.introLine(ar.Name+" 的介绍", func() string { return ar.Brief }, ref)
			ui.Row().Style(s.Gap(10), s.Margin(10, 0, 0, 0)).Children(func() {
				pillButton(iconPlay, "播放", pal.accent, pal.onAccent).OnClick(func() { a.playList(songs(), false) })
				pillButton(iconShuffle, "随机播放", pal.solid, pal.text).OnClick(func() { a.playList(songs(), true) })
				by(func() bool { return ar.Following }, func(following bool) {
					icon, label := iconPlus, "关注"
					if following {
						icon, label = iconCheck, "已关注"
					}
					pillButton(icon, label, pal.solid, pal.text).OnClick(func() { a.toggleFollow(ref) })
				})
			})
		})
	})
	tabs := artistTabs(ref)
	ui.Row().Style(s.Align(s.Center), s.Margin(34, 0, 14, 0)).Children(func() {
		ui.Text(now(func() string { return artistTabTitles[a.artistTabOf(ref)] })).Style(s.FontSize(19), s.FontWeight(700), s.LetterSpacing(-0.3))
		ui.Spacer()
		labels := make([]string, len(tabs))
		for i, t := range tabs {
			labels[i] = artistTabLabels[t]
		}
		a.segmented(func() int { return slices.Index(tabs, a.artistTabOf(ref)) }, func(i int) {
			a.artistTab = tabs[i]
			a.loadArtist(ref)
		}, labels...)
	})
}

var (
	artistTabTitles = [...]string{"歌曲", "歌曲", "专辑", "动态"}
	artistTabLabels = [...]string{"热门", "最新", "专辑", "动态"}
)

func (a *app) artistHeaderSkeleton(m shimmer) {
	ui.Row().Style(s.Gap(28), s.Align(s.End), s.Padding(0, 0, 8, 0)).Children(func() {
		m.bone(artistPhotoSize / 2).Style(square(artistPhotoSize))
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8)).Children(func() {
			m.text(12, 1.3).Style(s.Width(24))
			m.text(30, 1.2).Style(s.Width(s.Percent(32)))
			m.text(13, 1.3).Style(s.Width(160))
			ui.Column().Style(s.Margin(2, 0, 0, 0)).Children(func() {
				m.text(12.5, 1.45).Style(s.Width(s.Percent(78)))
				m.text(12.5, 1.45).Style(s.Width(s.Percent(52)))
			})
			ui.Row().Style(s.Gap(10), s.Margin(10, 0, 0, 0)).Children(func() {
				m.bone(18).Style(s.Width(92), s.Height(36))
				m.bone(18).Style(s.Width(120), s.Height(36))
			})
		})
	})
	a.section("歌曲")
}

// distinct returns ss without empty strings, nor any after its first: an
// artist's translated name is often among their aliases too.
func distinct(ss []string) []string {
	var out []string
	for _, s := range ss {
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
