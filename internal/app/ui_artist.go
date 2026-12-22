package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// artistLinks shows a track's artists as its credits read, each a link to
// their page in color, brightening to hover under the pointer, and then,
// with album, a link to its album. An artist NetEase has no page for,
// credited by name alone, is plain text. An episode's host and podcast,
// in its artists' and album's place, link to the podcast's page.
func (a *app) artistLinks(c *ui.Context, tr *music.Track, color, hover ui.Color, album ...bool) ui.Element {
	var show music.Ref
	if tr.ShowID != "" {
		show = music.Ref{Source: tr.Source, ID: tr.ShowID}
	}
	return a.creditLinks(c, color, hover, len(tr.Artists), func(i int) (string, music.Ref) {
		ar := tr.Artists[i]
		if ar.ID == "" {
			return ar.Name, music.Ref{}
		}
		return ar.Name, music.Ref{Source: tr.Source, ID: ar.ID}
	}, show, tr.Album.Name, albumRef(tr), len(album) > 0 && album[0])
}

func (a *app) creditLinks(c *ui.Context, color, hover ui.Color, n int, artist func(int) (string, music.Ref), show music.Ref, title string, record music.Ref, album bool) ui.Element {
	podcast := route{page: pagePodcast, ref: show}
	return ui.RichText(c).TextColor(color).Children(func() {
		for i := range n {
			name, ref := artist(i)
			if i > 0 {
				ui.Text(c, ", ")
			}
			switch {
			case !show.IsZero():
				a.link(c.Key(i), name, color, hover, podcast)
			case !ref.IsZero():
				a.link(c.Key(i), name, color, hover, route{page: pageArtist, ref: ref})
			default:
				ui.Text(c, name)
			}
		}
		if album && title != "" {
			ui.Text(c, " — ")
			switch {
			case !show.IsZero():
				a.link(c.Key("album"), title, color, hover, podcast)
			case !record.IsZero():
				a.link(c.Key("album"), title, color, hover, route{page: pageAlbum, ref: record})
			default:
				ui.Text(c, title)
			}
		}
	})
}

// link is text in a RichText that opens a page.
func (a *app) link(c *ui.Context, text string, color, hover ui.Color, r route) {
	link := ui.Link(c, text, "").TextColor(color)
	if link.Hovered() {
		link.TextColor(hover)
	}
	// Once built: a song's row is in a list, which a new page resets.
	link.OnClick(func() { a.openPage(r) })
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
func (a *app) artistPage(c *ui.Context) {
	r := a.route
	d := a.artists[r.ref]
	if d == nil {
		return
	}
	if d.page == nil {
		if !d.loading {
			a.centered(c, d.err, func() { a.load(r) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, true, func(c *ui.Context) { a.artistHeaderSkeleton(c, s) })
		return
	}
	header := func(c *ui.Context) { a.artistHeader(c, d) }
	tab := a.artistTabOf(r.ref)
	switch tab {
	case artistAlbums:
		a.scrollPage(c, func() {
			header(c)
			a.albumGrid(c, r.ref.Source, d.albums)
			a.pageFoot(c, &d.albumsPage, func() { a.loadAlbums(r.ref) })
			if d.albumsPage.loaded && len(d.albums) == 0 {
				a.empty(c, "暂无专辑")
			}
		})
		return
	case artistEvents:
		a.scrollPage(c, func() {
			header(c)
			a.artistEvents(c, r.ref, d)
		})
		return
	}
	songs := d.page.Tracks
	if tab == artistLatest {
		switch {
		case d.latest != nil:
			songs = d.latest
		case d.latestLoading:
			a.trackSkeleton(c, a.pageShimmer(c), true, header)
			return
		default:
			songs = nil
			header = func(c *ui.Context) {
				a.artistHeader(c, d)
				ui.Column(c).Padding(40, 0).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Text(c, d.latestErr).TextColor(a.pal.muted).FontSize(13)
					if ui.Button(c.Key("retry"), "重试").Clicked() {
						a.loadLatest(r.ref)
					}
				})
			}
		}
	}
	if tab == artistLatest && d.latest != nil {
		a.toolRows(c, songs, true, header, func(c *ui.Context) {
			a.pageFoot(c, &d.latestPage, func() { a.loadLatest(r.ref) })
		})
		return
	}
	a.toolRows(c, songs, true, header)
}

// scrollPage scrolls a page of cards and rows, inset as one of tracks is:
// a tab of a page that lists tracks puts its header in the same place.
func (a *app) scrollPage(c *ui.Context, content func()) {
	top, bottom := a.insets(c)
	ui.Scroll(c.Key(a.route)).TrackScroll(&a.pageScroll).Grow(1).Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		content()
	})
}

// empty says a list has nothing in it.
func (a *app) empty(c *ui.Context, msg string) {
	ui.Column(c).Padding(40, 0).Gap(12).AlignItems(ui.Center).AlignSelf(ui.Center).Children(func() {
		markView(c, 72, a.pal.muted.Alpha(.5))
		ui.Text(c, msg).FontSize(13).TextColor(a.pal.muted)
	})
}

// artistPhotoSize is the width of an artist's round photo on their page.
const artistPhotoSize = 212

func (a *app) artistHeader(c *ui.Context, d *artistData) {
	p := a.pal
	ref := a.route.ref
	ar := &d.page.Artist
	tab := a.artistTabOf(ref)
	// What the buttons play: the songs listed, or else the most popular.
	songs := d.page.Tracks
	if tab == artistLatest && d.latest != nil {
		songs = d.latest
	}
	ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 8, 0).Children(func() {
		ui.Box(c).Size(artistPhotoSize, artistPhotoSize).Radius(artistPhotoSize/2).Shadow(0, 18, 40, -10, p.cardShade).Children(func() {
			a.coverFill(c, ar.ImageURL, 600, artistPhotoSize/2)
		})
		info := ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8)
		a.loadedIn(info, 0)
		info.Children(func() {
			ui.Text(c, "歌手").FontSize(12).FontWeight(600).TextColor(p.accent)
			ui.Text(c, ar.Name).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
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
			ui.Text(c, strings.Join(meta, " · ")).FontSize(13).TextColor(p.muted)
			a.introLine(c, ar.Name+" 的介绍", ar.Brief, ref)
			ui.Row(c).Gap(10).Margin(10, 0, 0, 0).Children(func() {
				if pillButton(c.Key("play"), iconPlay, "播放", p.accent, p.onAccent).Clicked() {
					a.playList(songs, false)
				}
				if pillButton(c.Key("shuffle"), iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).Clicked() {
					a.playList(songs, true)
				}
				icon, label := iconPlus, "关注"
				if ar.Following {
					icon, label = iconCheck, "已关注"
				}
				if pillButton(c.Key("follow"), icon, label, p.hover.Over(p.bg), p.text).Clicked() {
					a.toggleFollow(ref)
				}
			})
		})
	})
	tabs := artistTabs(ref)
	ui.Row(c).AlignItems(ui.Center).Margin(34, 0, 14, 0).Children(func() {
		ui.Text(c, artistTabTitles[tab]).FontSize(19).FontWeight(700).LetterSpacing(-0.3)
		ui.Spacer(c)
		labels := make([]string, len(tabs))
		for i, t := range tabs {
			labels[i] = artistTabLabels[t]
		}
		sel := slices.Index(tabs, tab)
		if a.segmented(c.Key("tab"), &sel, labels...) {
			a.artistTab = tabs[sel]
			a.loadArtist(ref)
		}
	})
}

var (
	artistTabTitles = [...]string{"歌曲", "歌曲", "专辑", "动态"}
	artistTabLabels = [...]string{"热门", "最新", "专辑", "动态"}
)

func (a *app) artistHeaderSkeleton(c *ui.Context, s shimmer) {
	ui.Row(c).Gap(28).AlignItems(ui.End).Padding(0, 0, 8, 0).Children(func() {
		s.bone(c, artistPhotoSize/2).Size(artistPhotoSize, artistPhotoSize)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			s.text(c, 12, 1.3).Width(24)
			s.text(c, 30, 1.2).WidthPercent(32)
			s.text(c, 13, 1.3).Width(160)
			ui.Column(c).Margin(2, 0, 0, 0).Children(func() {
				s.text(c, 12.5, 1.45).WidthPercent(78)
				s.text(c, 12.5, 1.45).WidthPercent(52)
			})
			ui.Row(c).Gap(10).Margin(10, 0, 0, 0).Children(func() {
				s.bone(c, 18).Size(92, 36)
				s.bone(c, 18).Size(120, 36)
			})
		})
	})
	a.section(c, "歌曲")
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
