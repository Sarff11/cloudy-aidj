package app

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

// plView is how a list of songs is looked at: what it is searched for and how
// it is sorted, for as long as its page stays open.
type plView struct {
	route route
	query string
	sort  int
	// What these gave last, sorting and searching a thousand songs being more
	// than a frame should do each time.
	of      *music.Track
	n       int
	asked   string
	sorted  int
	tracks  []music.Track
	matched bool
	whole   []music.Track // the list searched, whose songs tracks are
	album   string        // the album chosen in the album index, by albumKey: only its songs show
	only    string        // the album the songs shown were kept to
	// groups are the albums the songs shown fall in, sorted by album; all,
	// those of every song matched, for the album index.
	groups, all []albumGroup
	// The album index: whether it is open, and what it is searched for.
	indexOpen  bool
	indexQuery string
	// backRow is the row the albums showed at the top as one opened, to go
	// back to (ui_album_open.go).
	backRow int
}

// albumGroup is an album's songs, together in a list sorted by album: from
// start, n of them.
type albumGroup struct {
	key                 string // albumKey of its songs
	name, artist, cover string
	album               music.Ref // the album, when its source knows it
	artistRef           music.Ref // the artist, for a group of an artist's songs
	start, n            int
	length              time.Duration
}

// Where 按歌手 and 按专辑 are among plSorts: those whose songs show under
// a title for each artist or album.
const (
	sortArtist = 2
	sortAlbum  = 4
)

// artistGroups finds the artists of tracks, sorted by their first artist.
func artistGroups(tracks []music.Track) []albumGroup {
	var groups []albumGroup
	albums := map[string]bool{}
	for i := range tracks {
		t := &tracks[i]
		name := firstArtist(t)
		if n := len(groups); n > 0 && groups[n-1].name == name {
			g := &groups[n-1]
			g.n++
			g.length += t.Length()
			if g.cover == "" {
				g.cover = t.Album.ImageURL
			}
			albums[albumKey(t)] = true
			g.artist = fmt.Sprintf("%d 张专辑", len(albums))
			continue
		}
		clear(albums)
		albums[albumKey(t)] = true
		var ar music.Ref
		if len(t.Artists) > 0 && t.Artists[0].ID != "" {
			ar = music.Ref{Source: t.Source, ID: t.Artists[0].ID}
		}
		if name == "" {
			name = "未知歌手"
		}
		groups = append(groups, albumGroup{key: "artist\x1f" + name, name: name, artist: "1 张专辑", cover: t.Album.ImageURL,
			artistRef: ar, start: i, n: 1, length: t.Length()})
	}
	return groups
}

// How a list of songs can be sorted.
var plSorts = []string{"默认排序", "按歌名", "按歌手", "按时长", "按专辑"}

// albumArtist tells apart albums of one name that NetEase does not know,
// as files of the listener's: by their artist, as albumLead names it, in
// any case. NetEase's own albums are told apart by their ID, and keep
// their songs of several artists together.
func albumArtist(t *music.Track) string {
	if t.Album.ID != "" {
		return ""
	}
	return strings.ToLower(albumLead(t))
}

// albumLead is the artist of t's album: its file's album artist, or else
// the first of the artists its song names. A file names them all in one,
// "Lil Tjay / Polo G" or "Lil Tjay feat. Polo G": the songs of one album
// with guests were albums of their own (#347).
func albumLead(t *music.Track) string {
	if a := strings.TrimSpace(t.Album.TagArtist); a != "" {
		return a
	}
	if t.LocalPath != "" && len(t.Artists) > 0 && t.Artists[0].ID == "" {
		// Named by its tags, not by NetEase, whose artists come apart.
		return leadArtist(firstArtist(t))
	}
	return firstArtist(t)
}

// artistSeparators part the artists a file names in one: the first of them
// leads.
var artistSeparators = []string{" feat. ", " feat ", " ft. ", " ft ", " Feat. ", " Ft. ", " FEAT. ", "(feat.", "(ft.", "/", ";", "；", "、", ",", "，"}

// leadArtist is the first of the artists names says in one.
func leadArtist(names string) string {
	lead := names
	for _, sep := range artistSeparators {
		if i := strings.Index(lead, sep); i > 0 {
			lead = lead[:i]
		}
	}
	if lead = strings.TrimSpace(lead); lead != "" {
		return lead
	}
	return strings.TrimSpace(names)
}

// joinKnownAlbums gives the files of tracks that NetEase knows no album of
// the album of songs of tracks it does know, of their name and artist: one
// album's songs found on NetEase and those not were two albums (#347).
func joinKnownAlbums(tracks []music.Track) {
	joinFolderAlbums(tracks)
	type known struct {
		id      string
		pic     string
		artists map[string]bool
	}
	albums := map[string][]*known{}
	for i := range tracks {
		t := &tracks[i]
		if t.Album.ID == "" || t.Album.Name == "" {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(t.Album.Name))
		var k *known
		for _, c := range albums[name] {
			if c.id == t.Album.ID {
				k = c
			}
		}
		if k == nil {
			k = &known{id: t.Album.ID, pic: t.Album.ImageURL, artists: map[string]bool{}}
			albums[name] = append(albums[name], k)
		}
		k.artists[strings.ToLower(albumLead(t))] = true
		for _, ar := range t.Artists {
			k.artists[strings.ToLower(ar.Name)] = true
		}
	}
	if len(albums) == 0 {
		return
	}
	for i := range tracks {
		t := &tracks[i]
		if t.Album.ID != "" || t.Album.Name == "" {
			continue
		}
		cands := albums[strings.ToLower(strings.TrimSpace(t.Album.Name))]
		lead := strings.ToLower(albumLead(t))
		var to *known
		for _, c := range cands {
			if c.artists[lead] {
				to = c
				break
			}
		}
		if to == nil && len(cands) == 1 && (lead == "" || lead == "未知歌手") {
			to = cands[0]
		}
		if to != nil {
			t.Album.ID = to.id
			if t.Album.ImageURL == "" {
				t.Album.ImageURL = to.pic
			}
		}
	}
}

// byAlbum orders songs so that each album's keep together: by the album's
// name, then which album of that name it is, and within it as the album
// numbers them (albumOrder). Songs of no album come last.
func byAlbum(x, y music.Track) int {
	if (x.Album.Name == "") != (y.Album.Name == "") {
		if x.Album.Name == "" {
			return 1
		}
		return -1
	}
	if c := strings.Compare(x.Album.Name, y.Album.Name); c != 0 {
		return c
	}
	if xr, yr := albumRef(&x), albumRef(&y); xr != yr {
		if xr.Source != yr.Source {
			return strings.Compare(xr.Source, yr.Source)
		}
		return cmpID(xr.ID, yr.ID)
	}
	if c := strings.Compare(albumArtist(&x), albumArtist(&y)); c != 0 {
		return c
	}
	return albumOrder(&x, &y)
}

// albumGroups finds the albums of tracks, sorted by byAlbum.
func albumGroups(tracks []music.Track) []albumGroup {
	var groups []albumGroup
	for i := range tracks {
		t := &tracks[i]
		if n := len(groups); n > 0 && byAlbumOnly(&tracks[groups[n-1].start], t) {
			g := &groups[n-1]
			g.n++
			g.length += t.Length()
			if g.cover == "" {
				g.cover = t.Album.ImageURL
			}
			if g.artist != albumLead(t) {
				g.artist = "多位歌手"
			}
			continue
		}
		name := t.Album.Name
		if name == "" {
			name = "未知专辑"
		}
		groups = append(groups, albumGroup{key: albumKey(t), name: name, artist: albumLead(t), cover: t.Album.ImageURL, album: albumRef(t),
			start: i, n: 1, length: t.Length()})
	}
	return groups
}

// byAlbumOnly reports whether x and y are of one album.
func byAlbumOnly(x, y *music.Track) bool {
	return albumKey(x) == albumKey(y)
}

// albumKey names the album of t, as byAlbum tells albums apart.
func albumKey(t *music.Track) string {
	at := ""
	if r := albumRef(t); !r.IsZero() {
		at = r.Source + ":" + r.ID
	}
	return t.Album.Name + "\x1f" + at + "\x1f" + albumArtist(t)
}

// listShown returns the songs of tracks that show, in the order they show.
func (a *app) listShown(tracks []music.Track) []music.Track {
	v := &a.plView
	if v.route != a.route {
		*v = plView{route: a.route}
	}
	q := strings.ToLower(strings.TrimSpace(v.query))
	if len(tracks) == 0 || q == "" && v.sort == 0 {
		// What was sorted before goes with its groups: sorted by album
		// again, it was found here without them, and the switch and the
		// album index were gone (the user, 1.3.2-test.4).
		v.groups, v.all, v.matched = nil, nil, false
		return tracks
	}
	if v.matched && v.of == &tracks[0] && v.n == len(tracks) && v.asked == q && v.sorted == v.sort && v.only == v.album {
		return v.tracks
	}
	var out []music.Track
	for _, tr := range tracks {
		if q == "" || strings.Contains(trackWords(&tr), q) {
			out = append(out, tr)
		}
	}
	a.sortShown(out)
	v.groups, v.all = nil, nil
	switch {
	case v.sort == sortAlbum && a.route.page != pageAlbum:
		v.all = albumGroups(out)
	case v.sort == sortArtist && a.route.page != pageArtist:
		v.all = artistGroups(out)
	}
	if v.all != nil {
		v.groups = v.all
		// Kept to the album chosen in the index, if the songs matched have it.
		if v.album != "" {
			if k := slices.IndexFunc(v.all, func(g albumGroup) bool { return g.key == v.album }); k >= 0 {
				g := v.all[k]
				out = out[g.start : g.start+g.n]
				g.start = 0
				v.groups = []albumGroup{g}
			}
		}
	}
	v.of, v.n, v.asked, v.sorted, v.tracks, v.matched, v.only = &tracks[0], len(tracks), q, v.sort, out, true, v.album
	v.whole = tracks
	return out
}

// sortShown sorts tracks as the list is sorted.
func (a *app) sortShown(tracks []music.Track) {
	switch a.plView.sort {
	case 1:
		slices.SortStableFunc(tracks, func(x, y music.Track) int { return strings.Compare(x.Name, y.Name) })
	case 2:
		slices.SortStableFunc(tracks, func(x, y music.Track) int { return strings.Compare(firstArtist(&x), firstArtist(&y)) })
	case 3:
		slices.SortStableFunc(tracks, func(x, y music.Track) int { return int(y.Length() - x.Length()) })
	case sortAlbum:
		a.numberTracks(tracks)
		joinKnownAlbums(tracks) // tracks are the list's copies
		slices.SortStableFunc(tracks, byAlbum)
	}
}

// toolRows lists tracks as trackRows does, with listTools under the header,
// and footer, if any, after them.
func (a *app) toolRows(tracks func() []music.Track, covers bool, header func(), footer ...func()) {
	shown := func() []music.Track { return a.listShown(tracks()) }
	foot := append([]func(){func() {
		when(func() bool { return len(shown()) == 0 && len(tracks()) > 0 }, func() { a.empty("没有匹配的歌曲") })
	}}, footer...)
	groups := func() []albumGroup {
		shown()
		if _, open := a.albumOpen(); open {
			// The album's own head says which it is: no title over its songs.
			return nil
		}
		return a.plView.groups
	}
	a.trackRowsGrouped(shown, groups, covers, func() {
		// Made anew as an album opens and closes (trackRowKey.of).
		shown()
		if g, open := a.albumOpen(); open {
			a.albumHead(g, shown)
		} else {
			header()
		}
		a.listTools(tracks, shown)
	}, foot...)
}

// pageArt is the picture a page opens under, if it has one: a cover held from
// the card that opened it, until the page has loaded.
func (a *app) pageArt() string {
	ref := a.route.ref
	switch a.route.page {
	case pagePlaylist:
		if pl := a.playlists[ref]; pl != nil {
			return a.playlistCover(ref, pl)
		}
	case pageAlbum:
		if d := a.albums[ref]; d != nil && d.album != nil {
			return d.album.Album.ImageURL
		}
	case pagePodcast:
		if d := a.podcasts[ref]; d != nil && d.show != nil {
			return d.show.ImageURL
		}
	case pageArtist:
		if d := a.artists[ref]; d != nil && d.page != nil {
			return d.page.Artist.ImageURL
		}
	case pageDownloads:
		return a.downloadArtURL()
	case pageLocal:
		if covers := listCovers(a.lib.tracks); len(covers) > 0 {
			return covers[0]
		}
	case pageCloud:
		if d := a.cloud.drive; d != nil {
			if covers := listCovers(d.Tracks); len(covers) > 0 {
				return covers[0]
			}
		}
	case pageStyle:
		if url := styleCover(a.style.songs.Tracks); url != "" {
			return url
		}
	default:
		return ""
	}
	return a.heldCover()
}

// headCover is the cover in a page's header, which a flight lands on and
// leaves from. From the top: the words beside it grow down, or a long name
// would push it from where its skeleton and the flight to it put it.
func (a *app) headCover(url func() string) {
	cover := ui.Box().Style(square(212), s.Shrink(0), s.Radius(14), s.Shadow(s.BoxShadow{Y: 18, Blur: 40, Spread: -10, Color: pal.cardShade}), s.AlignSelf(s.Start))
	a.headAt = cover
	a.landCover(cover)
	cover.Children(func() { a.pageCover(now(url)) })
}

// trackWords is what a song can be found by, in lower case.
func trackWords(t *music.Track) string {
	words := []string{t.Name, t.Album.Name}
	words = append(words, t.Aliases...)
	for _, ar := range t.Artists {
		words = append(words, ar.Name)
	}
	return strings.ToLower(strings.Join(words, "\n"))
}

func firstArtist(tr *music.Track) string {
	if len(tr.Artists) == 0 {
		return ""
	}
	return tr.Artists[0].Name
}

// longTime says how long a list plays.
func longTime(d time.Duration) string {
	m := int(d.Round(time.Minute) / time.Minute)
	if m < 60 {
		return fmt.Sprintf("%d 分钟", m)
	}
	return fmt.Sprintf("%d 小时 %d 分钟", m/60, m%60)
}

// playPicked plays the song at i of a list it was clicked in: the list as
// the queue, or, as the settings choose, the song alone after the one
// playing, as a song searched for always does.
func (a *app) playPicked(tracks []music.Track, i int) {
	if a.settings.ClickAdds {
		a.pl.PlayNow(tracks[i])
		return
	}
	if a.heartPick(&tracks[i]) {
		a.heartFrom(tracks[i])
		return
	}
	a.pl.PlayQueue(tracks, i)
}

// queueShown is what plays as the song at i of the songs the page lists is
// chosen, and where that song is in it: the songs listed, or, found by a
// search of the list, all of the list, sorted as it is, rather than the
// songs found replacing the queue (#213). An album the list is kept to
// stays that album.
func (a *app) queueShown(tracks []music.Track, i int) ([]music.Track, int) {
	v := &a.plView
	searched := v.matched && v.route == a.route && v.asked != "" &&
		len(v.tracks) == len(tracks) && &v.tracks[0] == &tracks[0]
	kept := v.album != "" && len(v.groups) == 1 && v.groups[0].key == v.album
	if !searched || kept {
		return tracks, i
	}
	// Which of the same songs it is: a list may have one twice.
	nth := 0
	for j := range i {
		if sameSong(&tracks[j], &tracks[i]) {
			nth++
		}
	}
	whole := slices.Clone(v.whole)
	a.sortShown(whole)
	for at := range whole {
		if !sameSong(&whole[at], &tracks[i]) {
			continue
		}
		if nth == 0 {
			return whole, at
		}
		nth--
	}
	return tracks, i
}

// sameSong reports whether x and y are one song, of the same source, or
// the same file.
func sameSong(x, y *music.Track) bool {
	return x.Key() == y.Key() && x.LocalPath == y.LocalPath
}

// playList plays tracks from the first that can, shuffled or not.
func (a *app) playList(tracks []music.Track, shuffled bool) {
	hasFallback := len(tracks) > 0 && a.canFallback(&tracks[0])
	if shuffled {
		// Shuffled, from any song that plays: not always the first.
		a.pl.SetMode(player.ModeShuffle)
		if hasFallback {
			a.pl.PlayQueue(tracks, rand.IntN(len(tracks)))
			return
		}
		a.pl.PlayQueue(tracks, randomPlayable(tracks))
		return
	}
	if a.pl.Shuffle() {
		a.pl.ToggleShuffle()
	}
	if hasFallback {
		a.pl.PlayQueue(tracks, 0)
		return
	}
	a.pl.PlayQueue(tracks, firstPlayable(tracks))
}

// randomPlayable returns where a song that plays is in tracks, picked at
// random, or 0 when none does.
func randomPlayable(tracks []music.Track) int {
	var ok []int
	for i := range tracks {
		if !tracks[i].Unavailable {
			ok = append(ok, i)
		}
	}
	if len(ok) == 0 {
		return 0
	}
	return ok[rand.IntN(len(ok))]
}

// pageAura fills the top of a page with its cover, blurred, fading
// into the page: it stays as the header scrolls away, fainter, for the songs
// to read over. It lies under all of the page, and goes on behind the drawer
// of comments, past the room the page makes for it on its right (#736).
func (a *app) pageAura(room func() float32) {
	pic := ui.NewMemo(now(func() *ui.Bitmap { return backdrop(a.art.get(sizedImage(a.pageArt(), 600), true)) }))
	in := ui.AnimateTo(nArtIn(func() bool { return pic.Get() != nil }).Get, ui.Animation{Duration: time.Nanosecond})
	box := ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Bottom(0), s.Right(now(func() float32 { return -room() })))
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		bmp, bg := pic.Peek(), a.pal.bg
		if bmp == nil {
			return
		}
		strength := float32(0.42)
		if a.pal.dark {
			strength = 0.6
		}
		gone := clamp01(a.headGone() / 420)
		area := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: min(r.H, 620)}
		p.ImageRegion(bmp, ui.Rect{}, area, ui.ImageOptions{Tint: white.Alpha(strength * in.Peek() * (1 - 0.6*gone))})
		p.FillGradient(area, ui.LinearGradient{Angle: 180, Oklab: true, From: bg.Alpha(0.08), To: bg}, 0)
	})
	redrawn(box, func() { pic.Get(); in.Get(); a.headGone() })
}

type stackCover struct {
	key any
	url string
}

// coverStack piles the covers of the first songs beside what a playlist says,
// and fans them out under the pointer, as the daily card's. A narrow window
// has no room for it, nor a list of a single album.
func (a *app) coverStack(tracks func() []music.Track) {
	fits := a.stackFits()
	a.coverStackItems(fits, func() []stackCover {
		var items []stackCover
		tracks := tracks()
		for i := range tracks {
			url := tracks[i].Album.ImageURL
			if url == "" || slices.ContainsFunc(items, func(it stackCover) bool { return it.url == url }) {
				continue
			}
			items = append(items, stackCover{key: a.trackCoverKey(&tracks[i]), url: url})
			if len(items) == 3 {
				break
			}
		}
		return items
	})
}

// coverStackURLs piles the covers of a page's first songs, where there is
// room for three.
func (a *app) coverStackURLs(urls func() []string) {
	a.coverStackItems(just(true), func() []stackCover {
		urls := urls()
		items := make([]stackCover, len(urls))
		for i, url := range urls {
			items[i] = stackCover{url: url}
		}
		return items
	})
}

func (a *app) coverStackItems(fits func() bool, items func() []stackCover) {
	list := ui.NewMemoFunc(now(items), slices.Equal[[]stackCover])
	wide := now(func() bool { return a.pageWidth() >= 860 })
	ui.Show(func() bool { return len(list.Get()) >= 3 && wide() && fits() }, func() {
		stack := ui.Box().Style(s.Width(204), s.Height(164), s.Shrink(0), s.AlignSelf(s.Center)).Label("页面中的封面")
		if a.motion != motionOff {
			stack.Style(s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Animation: motionFade}))
		}
		fanned := hovering(stack)
		spring := ui.Animation{Spring: ui.SpringOptions{Duration: 460 * time.Millisecond, Bounce: 0.18}}
		stack.Children(func() {
			for i := 2; i >= 0; i-- {
				k := float32(i)
				item := func() stackCover {
					if l := list.Get(); i < len(l) {
						return l[i]
					}
					return stackCover{}
				}
				ui.Box().Style(s.Position(s.Absolute), s.Right(0), s.Top(16), square(132), s.Radius(14), s.Opacity(1-0.14*k),
					s.Shadow(s.BoxShadow{Y: 10, Blur: 22, Spread: -6, Color: s.RGBA(0, 0, 0, 0.4)}),
					s.Rotate(-6*k), s.X(-20*k), s.When(fanned, s.Rotate(-11*k), s.X(-36*k), s.Y(-4*k)),
					ui.Animate(&ui.Transition{Pose: true, Animation: spring})).Children(func() {
					a.coverIn(coverOf{url: func() string { return item().url }, px: just(240), small: 96, same: func() any {
						if it := item(); it.key != nil {
							return it.key
						}
						return item().url
					}}, 14, nil)
				})
			}
		})
	})
}

// listTools are over a list of songs: how many there are and how long they
// play, a search among them, and how they are sorted.
func (a *app) listTools(tracks, shown func() []music.Track) {
	v := &a.plView
	// An album open counts its own songs (ui_album_open.go).
	_, open := a.albumOpen()
	when(func() bool { return len(tracks()) > 0 }, func() {
		ui.Row().Style(s.MinHeight(32), s.Gap(10), s.Align(s.Center), s.Margin(0, 12, 10, 12)).Children(func() {
			counted := tracks
			if open {
				counted = shown
			}
			total := ui.NewMemo(now(func() [2]time.Duration {
				var t time.Duration
				list := counted()
				for i := range list {
					t += list[i].Length()
				}
				return [2]time.Duration{t, time.Duration(len(list))}
			}))
			count := ui.Text(now(func() string {
				if strings.TrimSpace(v.query) != "" {
					return fmt.Sprintf("找到 %d 首", len(shown()))
				}
				if all, ok := a.artistSongsInAll(tracks()); ok && !open {
					// How long they play is known once all are loaded.
					return fmt.Sprintf("共 %d 首 · 已加载 %d 首", all, len(tracks()))
				}
				t := total.Get()
				return fmt.Sprintf("共 %d 首 · %s", t[1], longTime(t[0]))
			})).Style(s.FontSize(12.5), s.TextColor(pal.muted), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
			count.Tooltip(now(func() string {
				if a.orderable(tracks()) != nil {
					return "拖动歌曲可调整顺序"
				}
				return ""
			}))
			// In its own order, all of it, there is nothing to search or sort.
			when(func() bool { return a.route.page != pagePlaylist || !a.ordering(a.openPlaylist()) }, func() { a.listSorting(open) })
		})
	})
}

// listSorting is the search among the songs of a list, and how they are
// sorted.
func (a *app) listSorting(open bool) {
	v := &a.plView
	// Back to the song playing is a button floating over the list
	// (listFloats), as it scrolls out of view.
	// A playlist's and the downloads' own menus start theirs.
	if pg := a.route.page; pg != pagePlaylist && pg != pageDownloads && pg != pageLocal {
		a.batchEntry()
	}
	field := ui.Row().Style(s.Width(210), s.Height(32), s.PaddingX(12), s.Gap(7), s.Radius(999), s.Align(s.Center), s.Background(pal.hover), s.BorderWidth(1), s.BorderColor(pal.hairline),
		s.FocusWithin(s.Background(pal.bg), s.Shadow(s.BoxShadow{Spread: 3, Color: pal.accent.Alpha(0.25)}), s.BorderColor(pal.accent.Alpha(0.6))))
	field.Children(func() {
		ui.Icon(iconSearch).Style(square(13), s.TextColor(pal.muted))
		query := a.typed(func() *string { return &v.query })
		a.filterBox = ui.TextInputBase(query).Placeholder("在列表内搜索").Label("在列表内搜索").Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5))
		ui.Show(func() bool { return query.Get() != "" }, func() {
			iconButton(iconX, 11, pal.muted, "清除搜索").Style(square(20)).OnClick(func() { query.Set("") })
		})
	})
	when(func() bool { return len(v.all) > 1 }, func() {
		a.albumIndexButton(v)
		when(func() bool { return v.sort == sortAlbum && a.albumGridPage() && !open }, a.albumViewSwitch)
	})
	sort := ui.ButtonBase().FocusRing(false).Label("排序").Style(s.Height(32), s.PaddingX(12), s.Gap(6), s.Radius(999), s.Align(s.Center),
		s.Background(pal.hover), s.Hover(s.Background(pal.press)), turnColors)
	sort.Children(func() {
		ui.Text(now(func() string { return plSorts[v.sort] })).Style(s.FontSize(12.5), s.SingleLine(true))
		ui.Icon(iconDown).Style(square(12), s.TextColor(pal.muted))
	})
	sort.OnClick(func() {
		acts := make([]menuAction, len(plSorts))
		for i, label := range plSorts {
			acts[i] = menuAction{label: label, checked: i == v.sort, do: func() { v.sort = i }}
		}
		a.menuBelow(sort, false, [][]menuAction{acts}, nil)
	})
}

// playlistTop is a playlist over the page once its header has scrolled away,
// in the strip along the window's top, by the back button: a click goes back
// to the header, and the button plays it.
func (a *app) playlistTop() {
	list := func() *music.Playlist {
		if a.route.page != pagePlaylist || a.batchActive(a.route.ref) {
			return nil
		}
		return a.playlists[a.route.ref]
	}
	by(func() music.Ref {
		if list() == nil {
			return music.Ref{}
		}
		return a.route.ref
	}, func(ref music.Ref) {
		if ref.IsZero() {
			return
		}
		held := list()
		pl := func() *music.Playlist {
			if got := a.playlists[ref]; got != nil {
				held = got
			}
			return held
		}
		on := func() bool { return a.headGone() > 250 }
		k := func() float32 { return b2f(now(on)()) }
		if a.motion != motionOff {
			k = easedOn(on, motionPane).Get
		}
		ui.Show(func() bool { return k() > 0 }, func() {
			// As tall as its cover and button with their padding, whatever the
			// font: Pango's taller line stretched it and the button sat low in
			// it (#108). On a pane of its own: the songs scroll under it.
			bar := ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Margin(0, 0, 0, 8), s.Padding(4), s.Height(36), ui.LiveOpacity(k))
			a.pane(bar, 20, false)
			size, beside := bar.Size(), a.perfOf().beside
			ui.Watch(func() float32 { return size.Get().Width }, func(w, _ float32) { beside.Set(w) })
			ui.OnCleanup(func() { beside.Set(0) })
			if a.motion == motionFull {
				bar.Style(ui.LivePose(func() s.Transform { return s.Transform{Y: 6 * (1 - k())} }))
			}
			bar.Children(func() {
				ui.ButtonBase().FocusRing(false).Label("回到歌单开头").Style(s.Height(28), s.Gap(10), s.Align(s.Center)).Children(func() {
					a.cover(now(func() string { return a.playlistCover(ref, pl()) }), 96, 28, 8)
					ui.Text(now(func() string { return pl().Name })).Style(s.FontSize(13.5), s.FontWeight(700), s.SingleLine(true), s.MaxWidth(320))
				}).OnClick(func() { a.trackList.ScrollTo(0, s.Start) })
				iconButton(iconPlay, 13, pal.onAccent, "播放").Style(square(28), s.Background(pal.accent), s.Hover(s.Background(pal.accent)), s.AlignSelf(s.Center)).
					OnClick(func() { a.playList(pl().Tracks, false) })
			})
		})
	})
}

// rowTint is the color of a song's cover for its row under the pointer, if
// the cover is here and has one.
func (a *app) rowTint(url string) (mygostyle.Color, bool) {
	art := a.art.peek(sizedImage(url, 96))
	if art == nil || art.failed {
		return mygostyle.Color{}, false
	}
	h, s, _ := hsv(float64(art.tint.R)/255, float64(art.tint.G)/255, float64(art.tint.B)/255)
	if s < 0.15 {
		return mygostyle.Color{}, false
	}
	v := 0.55
	if a.pal.dark {
		v = 0.8
	}
	return hsvColor(h, min(s, 0.65), v), true
}

// openPlaylist is the playlist the page shows, loaded; none on another
// page.
func (a *app) openPlaylist() music.Ref {
	if a.route.page == pagePlaylist && a.playlists[a.route.ref] != nil {
		return a.route.ref
	}
	return music.Ref{}
}
