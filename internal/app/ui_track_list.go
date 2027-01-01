package app

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

// The songs a page lists, under its header, which scrolls with them.

// What a row of a list of songs is.
const (
	rowHead  = iota // the page's header, and the tools under it
	rowSong         // a song
	rowTitle        // the title of an album, over its songs
	rowCards        // a line of the grid of albums
	rowFoot         // what comes after them
)

// A trackRowKey is a row of a list of songs: which kind, and which one. It
// is all a row is made from: what it shows it reads from the list, so that a
// row stays, moved, as the songs around it come and go.
type trackRowKey struct {
	kind int
	song music.TrackKey
	n    int    // which of the same song it is; which line, or foot
	of   string // the album of a title; the album open, of all others
	cols int    // of a line of cards
}

// A trackList is the list of songs a page shows.
type trackList struct {
	a      *app
	tracks []music.Track
	groups []albumGroup
	items  []int // what each row after the head is: a song's index, or -1 - a group's
	grid   bool
	cols   int
	covers bool
	list   *ui.ListElement[leaveRow[trackRowKey], leaveRow[trackRowKey]]
	head   ui.Element
	edge   *ui.FrameLoop // scrolls while a song is held at an edge
	rows   *leaving[trackRowKey]

	view   string    // which list it is, as sorted and filtered
	opened time.Time // when its songs first showed, for them to come in one after another
	built  map[music.TrackKey]trackGhost
}

// trackRows lists tracks under a header, which scrolls with them; a click
// plays the list from the track clicked.
func (a *app) trackRows(tracks func() []music.Track, covers bool, header func(), footer ...func()) {
	a.trackRowsGrouped(tracks, func() []albumGroup { return nil }, covers, header, footer...)
}

// trackRowsGrouped lists tracks as trackRows does, each of groups, the
// albums of a list sorted by album, under a title of its own.
func (a *app) trackRowsGrouped(tracks func() []music.Track, groups func() []albumGroup, covers bool, header func(), footer ...func()) {
	r := a.route
	l := &trackList{a: a, covers: covers, rows: newLeaving[trackRowKey](a, trackLeaveMost), built: map[music.TrackKey]trackGhost{}}
	cols := a.columns(156)
	type state struct {
		songs         listID
		groups        listID
		grid          bool
		cols          int
		album         string
		view          string
		liked, orders int
	}
	set := func() {
		l.tracks, l.groups = tracks(), groups()
		// Sorted by album, the albums may show as a grid of covers in place of
		// the songs, under the same header (ui_album_grid.go).
		l.grid = a.albumGridShown() && len(l.groups) > 1
		l.cols = 1
		if l.grid {
			l.cols = cols()
			a.more.gridCols = l.cols
		}
		l.set(len(footer))
	}
	ui.Watch(now(func() state {
		st := state{songs: sliceID(tracks()), groups: sliceID(groups()), grid: a.albumGridShown(), album: a.plView.album, liked: a.likeRevision, orders: a.orderRevision}
		if st.grid {
			st.cols = cols()
		}
		st.view = fmt.Sprint(a.plView.asked, "|", a.plView.sort, "|", st.album, "|", st.grid)
		return st
	}), func(_, _ state) { set() })

	top, bottom := a.insets()
	foot := now(func() float32 {
		if a.rowsBatchActive() {
			return bottom + 64
		}
		return bottom
	})
	l.list = ui.List(l.rows.rows, func(r leaveRow[trackRowKey]) leaveRow[trackRowKey] { return r }, func(r leaveRow[trackRowKey], at ui.ListRow) {
		if l.rows.ghost(r) {
			return
		}
		switch k := r.key; k.kind {
		case rowHead:
			// An album opening or closing: the head comes in with the rows.
			head := ui.Column().Style(s.Align(s.Stretch))
			a.albumHeadIn(head)
			l.head = head
			head.Children(header)
		case rowFoot:
			footer[k.n]()
		default:
			view := ui.Column().Style(s.Align(s.Stretch))
			a.slideIn(view, l.grid)
			view.Children(func() {
				switch k.kind {
				case rowCards:
					a.albumGridLine(l, k.n)
				case rowTitle:
					if g := slices.IndexFunc(l.groups, func(g albumGroup) bool { return g.key == k.of }); g >= 0 {
						a.albumTitle(l.groups[g], g == 0)
					}
				default:
					l.songRow(func() int { return l.rows.index(at.Index()) }, k)
				}
			})
		}
	})
	l.list.TrackScroll(a.pageScroll).Style(fills, s.Padding(func() s.Edges { return s.Pad(top+pageGap, pagePad-12, foot()+32, pagePad-12) }), s.Gap(0)).
		ScrollbarInsets(s.Pad(top, 0, bottom, 0))
	l.list.AssumedRowHeight(songRowH)
	l.list.KeepOffset(now(func() bool {
		// A song dragged away must not take what shows along.
		d := &a.songDrag
		return r.page == pagePlaylist && a.isLikedPlaylist(r.ref) && !d.on && time.Since(d.settleAt) > time.Second || a.orderable(l.tracks) != nil
	}))
	l.rows.moving(func(anim ui.Animation) { l.list.MoveAnimation(anim) })
	listsTracks(a, l.list)
	a.listFloats(l, foot)
	l.orderGlides(top)
	a.songCard(l)
}

// set has the list show its songs as they are now, those gone since leaving
// where they were.
func (l *trackList) set(foots int) {
	a := l.a
	album := a.plView.album
	l.items = l.items[:0]
	a.trackRow, a.groupRow = a.trackRow[:0], a.groupRow[:0]
	keys := []trackRowKey{{kind: rowHead, of: album}}
	if l.grid {
		for i := range (len(l.groups) + l.cols - 1) / l.cols {
			keys = append(keys, trackRowKey{kind: rowCards, n: i, cols: l.cols})
		}
	} else {
		seen := make(map[music.TrackKey]int, len(l.tracks))
		for g, i := 0, 0; i < len(l.tracks); i++ {
			if g < len(l.groups) && l.groups[g].start == i {
				a.groupRow = append(a.groupRow, len(keys))
				l.items = append(l.items, -1-g)
				keys = append(keys, trackRowKey{kind: rowTitle, of: l.groups[g].key})
				g++
			}
			a.trackRow = append(a.trackRow, len(keys))
			l.items = append(l.items, i)
			id := l.tracks[i].Key()
			keys = append(keys, trackRowKey{kind: rowSong, song: id, n: seen[id], of: album})
			seen[id]++
		}
	}
	for i := range foots {
		keys = append(keys, trackRowKey{kind: rowFoot, n: i})
	}
	if l.opened.IsZero() && len(l.items) > 0 {
		l.opened = time.Now()
		if l.grid || a.pageDir < 0 {
			l.opened = l.opened.Add(-time.Hour)
		} else if a.flight.url != "" {
			// A cover on its way gets a head start.
			l.opened = l.opened.Add(180 * time.Millisecond)
		}
	}
	a.shownTracks = l.tracks
	view := fmt.Sprint(a.plView.asked, "|", a.plView.sort, "|", album, "|", l.grid)
	same := l.view == view && !l.grid
	l.view = view
	l.rows.set(keys, same, func(k trackRowKey) (float32, func()) {
		g, built := l.built[k.song]
		if k.kind != rowSong || !built {
			return 0, nil // out of view: nothing to see go
		}
		return songRowH, func() { l.ghostRow(g) }
	})
}

// song is the index of the song row of the list shows, -1 for none.
func (l *trackList) song(row int) int {
	if row < 1 || row > len(l.items) {
		return -1
	}
	return l.items[row-1]
}

// trackGhost is a song as its row showed it, for it to leave a list so: held,
// under the pointer or its menu open, or not.
type trackGhost struct {
	track music.Track
	held  bool
	at    int // where it was among the songs
}

// ghostRow is the row of a song leaving the list, as it was.
func (l *trackList) ghostRow(g trackGhost) {
	row := ui.Row().Style(songRowBox)
	if g.held {
		row.Style(s.Background(pal.hover))
	}
	row.Children(func() {
		l.cells(row, func() *music.Track { return &g.track }, just(g.at), just(g.held))
	})
}

// songRowBox is the shape of a song's row.
var songRowBox = s.Of(s.Height(songRowH), s.PaddingX(12), s.Gap(14), s.Radius(14), s.Align(s.Center), s.Justify(s.Start))

// playing reports whether tr is the song playing.
func (a *app) isPlaying(tr *music.Track) bool {
	cur := a.pl.Current()
	return cur != nil && cur.Ref() == tr.Ref()
}

// chosen reports whether tr is among the songs chosen in the list.
func (a *app) rowChosen(tr *music.Track) bool {
	return a.rowsBatchActive() && a.batch.selected[tr.Key()]
}

// songRow is the row of the song k, at row index of the list.
func (l *trackList) songRow(index func() int, k trackRowKey) {
	a, d := l.a, &l.a.songDrag
	// What it shows is read as it is now: the song may have moved in the
	// list, or come again with more known of it.
	last, song := 0, new(music.Track)
	at := now(func() int {
		if i := l.song(index()); i >= 0 && i < len(l.tracks) && l.tracks[i].Key() == k.song {
			last, song = i, &l.tracks[i]
		}
		return last
	})
	ui.Untrack(at)
	tr := func() *music.Track { at(); return song }
	pid := func() music.Ref { return a.openPlaylist() }

	outer := ui.Column().Style(s.Align(s.Stretch))
	l.comesIn(outer, ui.Untrack(at))
	// Its card shows a song dragged; those that go along dim.
	along := easedOn(func() bool { return d.goesAlong(k.song) }, motionHover)
	part := l.stepsAside(at)
	outer.Children(func() {
		row := ui.ButtonBase().FocusRing(false).Label(now(func() string { return tr().Name }))
		hovered := hovering(row)
		looked := now(func() bool { return hovered.Get() && !d.on })
		// Its menu open, the row keeps its hover, as on macOS.
		held := now(func() bool {
			h := looked() || a.menuHeld(row) || a.rowActsHeld(tr())
			l.built[k.song] = trackGhost{track: *tr(), held: h, at: last}
			return h
		})
		row.Style(songRowBox, s.Background(now(func() s.Color {
			tr := tr()
			h := held()
			switch {
			case a.rowChosen(tr):
				return pal.accent.Alpha(0.14)
			case a.isPlaying(tr):
				return pal.accent.Alpha(0.09)
			case h:
				if tint, ok := a.rowTint(tr.Album.ImageURL); ok {
					return tint.Alpha(0.16)
				}
				return pal.hover
			}
			return s.Transparent
		})), turnColors, a.pressTo(0.99), s.Cursor(now(func() s.CursorShape {
			switch {
			case d.moving():
				return s.CursorGrabbing
			case a.ordering(a.route.ref):
				return s.CursorGrab
			}
			return s.CursorDefault
		})),
			ui.LiveOpacity(now(func() float32 {
				switch {
				case d.on && k.song == d.id:
					return 0
				case tr().Unavailable && a.canFallback(tr()):
					return 0.78 * (1 - 0.65*along.Get())
				case tr().Unavailable:
					return 0.42 * (1 - 0.65*along.Get())
				}
				return 1 - 0.65*along.Get()
			})),
			ui.LivePose(func() s.Transform { return s.Transform{Y: part.Get() * songRowH} }))
		a.contextMenu(row, false, func() [][]menuAction {
			if a.rowsBatchActive() {
				return nil
			}
			return a.songActions(tr(), pid())
		}, func(ink paneInk) { a.songHead(ui.Untrack(tr))(ink) })
		l.dragged(row, at, tr)
		row.Children(func() {
			when(func() bool { return a.isPlaying(tr()) && !a.rowsBatchActive() }, a.rowGlow)
			l.cells(row, tr, func() int { return at() + d.part(at()) }, looked)
		})
		row.OnClick(func() { l.clicked(ui.Untrack(at)) })
	})
}

// clicked plays the song at i, or chooses it.
func (l *trackList) clicked(i int) {
	a := l.a
	if a.songDrag.dropped() || i < 0 || i >= len(l.tracks) {
		return
	}
	tr := &l.tracks[i]
	search := a.route.page == pageSearch
	switch {
	case a.rowsBatchActive():
		a.clickBatch(l.tracks, i, ui.Current().Modifiers())
	case !tr.Unavailable && search:
		// A song searched for joins what plays, after the one
		// playing, rather than the results replacing the queue.
		a.pl.PlayNow(*tr)
	case !tr.Unavailable:
		a.playPicked(a.queueShown(l.tracks, i))
	default:
		// Grey, as it came: it may play now, a membership renewed.
		queue, at := a.queueShown(l.tracks, i)
		a.playGrey(l.tracks, i, func(now music.Track) {
			if search {
				a.pl.PlayNow(now)
			} else {
				queue[at] = now
				a.playPicked(queue, at)
			}
		})
	}
}

// cells are the columns of a song's row, tr's, the at-th of its list, which
// its card shows too as it is dragged.
func (l *trackList) cells(row ui.Element, tr func() *music.Track, at func() int, hovered func() bool) {
	a, d := l.a, &l.a.songDrag
	batch := now(a.rowsBatchActive)
	ordering := now(func() bool { return a.orderable(l.tracks) != nil && a.ordering(a.route.ref) })
	mine := func() bool { return d.moving() && tr().Key() == d.id }
	// What stands at its start: its place, that it is chosen, that it plays.
	ui.Box().Style(s.Width(26), s.Shrink(0), centered).Children(func() {
		by(func() int {
			switch {
			case ordering() && !a.rowChosen(tr()) && !hovered():
				return 0
			case batch():
				return 1
			case a.isPlaying(tr()):
				return 2
			}
			return 3
		}, func(kind int) {
			n := now(func() string { return strconv.Itoa(at() + 1) })
			switch kind {
			case 0:
				ui.Text(n).Style(s.FontSize(13), s.FontFeatures("tnum"), s.TextColor(pal.faint))
			case 1:
				a.batchCheck(func() bool { return a.batch.selected[tr().Key()] })
			case 2:
				a.nowPlayingBars()
			default:
				a.indexOrPlay(n, func() bool { return hovered() && (!tr().Unavailable || a.canFallback(tr())) }, pal.text, pal.faint)
			}
		})
	})
	if l.covers {
		a.trackCover(tr, 96, 38, 8).Style(s.When(hovered, s.Scale(1.08)), ui.Animate(&ui.Transition{Pose: true, Animation: ui.Snappy}))
	}
	ui.Column().Style(s.Grow(3), s.Basis(0), s.MinWidth(0), s.Gap(3)).Children(func() {
		ui.RichText(func() {
			ui.Text(now(func() string { return tr().Name })).Style(s.FontWeight(600), s.TextColor(now(func() s.Color {
				if a.isPlaying(tr()) {
					return pal.accent
				}
				return pal.text
			})))
			when(func() bool { return len(tr().Aliases) > 0 }, func() {
				ui.Text(now(func() string {
					if al := tr().Aliases; len(al) > 0 {
						return "（" + al[0] + "）"
					}
					return ""
				})).Style(s.TextColor(pal.faint))
			})
		}).Style(s.FontSize(14), s.SingleLine(true))
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			when(func() bool { return tr().Explicit }, func() { explicitBadge(pal.muted, pal.bg, 13) })
			when(func() bool { return a.route.page == pageSearch && a.isSearchOriginal(tr()) }, func() { originalBadge(pal.muted) })
			when(func() bool { return tr().Unavailable && (!tr().TakenDown || !a.canFallback(tr())) }, func() {
				ui.Text("VIP").Style(s.FontSize(9), s.FontWeight(800), s.TextColor(pal.accent), s.Padding(0, 4), s.Radius(3), s.BorderWidth(1), s.BorderColor(pal.accent.Alpha(0.6)))
			})
			when(func() bool { return tr().Unavailable && a.canFallback(tr()) }, func() {
				ui.Text("换源").Style(s.FontSize(9), s.FontWeight(700), s.TextColor(pal.accent), s.Padding(0, 4), s.Radius(3), s.Background(pal.accent.Alpha(0.12)), s.BorderWidth(1), s.BorderColor(pal.accent.Alpha(0.35)))
			})
			names := s.Of(s.FontSize(12.5), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
			when(batch, func() {
				ui.Text(now(func() string { return tr().ArtistNames() })).Style(names, s.TextColor(pal.muted))
			}, func() { a.artistLinks(tr, pal.muted, pal.text).Style(names) })
			when(func() bool { return tr().Reason != "" }, func() {
				ui.Text(now(func() string { return tr().Reason })).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.accent),
					s.Padding(1, 6), s.Radius(999), s.Background(pal.accent.Alpha(0.1)), s.SingleLine(true))
			})
		})
	})
	// What can be done with a song, in its row as it is looked at (#245).
	when(func() bool { return !batch() && !ordering() && rowActsFit(a.pageWidth()) }, func() {
		a.rowActs(tr, func() bool { return hovered() || a.rowActsHeld(tr()) })
	})
	// An album's page has no column of the album its songs are on.
	when(func() bool { return a.pageWidth() > 820 && a.route.page != pageAlbum }, func() { l.albumCell(tr, batch, hovered) })
	// A liked song's heart shows; the others' as the pointer is on them.
	// A downloaded song, NetEase's still, has one too (1.3.10); a
	// file NetEase knows nothing of keeps the room, its row in line.
	when(func() bool { return !batch() }, func() {
		ui.Box().Style(square(32), s.Shrink(0), centered).Children(func() {
			when(func() bool { return !heartless(tr()) && (a.isLiked(tr()) || hovered()) }, func() { a.likeButton(tr, 15, pal.muted) })
		})
	})
	ui.Text(now(func() string {
		if mine() && len(d.ids) > 1 {
			// How many its card stands for.
			return fmt.Sprintf("%d 首", len(d.ids))
		}
		return clock(tr().Length())
	})).Style(s.FontSize(12.5), s.FontFeatures("tnum"), s.Width(44), s.Shrink(0), s.TextAlign(s.End), s.TextColor(now(func() s.Color {
		if mine() && len(d.ids) > 1 {
			return pal.accent
		}
		return pal.faint
	})))
	when(ordering, func() { songGrip(func() bool { return hovered() || mine() }) })
}

// albumCell is the column of a song's album: as quiet as the artists under
// the title, a column of the list rather than a word floating in it;
// brighter as the row is looked at.
func (l *trackList) albumCell(tr func() *music.Track, batch, hovered func() bool) {
	a := l.a
	cell := ui.RichText(func() {
		by(func() [3]string {
			tr := tr()
			id := tr.Album.ID
			if batch() {
				id = ""
			}
			return [3]string{tr.Album.Name, id, tr.Source}
		}, func(al [3]string) {
			shade := s.Of(s.TextColor(pal.muted.Alpha(0.85)), s.When(hovered, s.TextColor(pal.text.Alpha(0.85))))
			if al[1] == "" {
				ui.Text(al[0]).Style(shade)
				return
			}
			a.link(al[0], pal.muted, pal.text, route{page: pageAlbum, ref: music.Ref{Source: al[2], ID: al[1]}}).Style(shade)
		})
	}).Style(s.Grow(2), s.Basis(0), s.MinWidth(0), s.FontSize(12.5), s.SingleLine(true))
	if a.motion != motionOff {
		// Coming and going as the drawer takes its room.
		cell.Style(s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Animation: motionFade}))
	}
}

// How the visible rows of a list come in, one after another, once it opens.
const (
	rowStep   = 24 * time.Millisecond
	rowTime   = 280 * time.Millisecond
	rowSpread = 360 * time.Millisecond
)

// rowsFresh is how long after a list opened its rows still come in; tests,
// on a machine that takes longer to draw them, change it.
var rowsFresh = 100 * time.Millisecond

// comesIn has row, of the i-th song, come in as the list opens, after those
// over it: back to a list, it is there already.
func (l *trackList) comesIn(row ui.Element, i int) {
	a := l.a
	if a.motion != motionFull || time.Since(l.opened) > rowsFresh {
		return
	}
	shown := max(int(ui.Current().Size().Peek().Height/songRowH), 2)
	first := 0
	if ui.Untrack(a.pageScroll.Y) > 0 {
		first = ui.Untrack(func() int { at, _ := l.list.Visible(); return at })
	}
	n := i - first
	if n < 0 || n > shown {
		return
	}
	step := min(rowStep, rowSpread/time.Duration(shown-1))
	a.enters(row, came{y: 10, fade: true}, ui.Animation{Duration: rowTime, Ease: nOutCubic,
		Delay: max(time.Until(l.opened), 0) + time.Duration(n)*step})
}

// nowPlayingBars dance in the row of the track playing.
func (a *app) nowPlayingBars() {
	bars := ui.Box().Style(s.Width(16), s.Height(14))
	bars.Draw(drawn(func(p painter, r ui.Rect) {
		lv, live := a.pl.Levels()
		a.rowBars.step(p.Now(), lv, live)
		drawBars(p, r, &a.rowBars, 4, a.pal.accent, 2.5)
		if live || a.rowBars.group(0, player.Bands) > 0.01 {
			p.AnimationFrame()
		}
	}))
	redrawn(bars, func() { a.pl.Playing() })
}

// drop is where the song dragged from from would be, its card's top y DIPs
// under the first song's row, of n songs.
func dropSlot(y float32, n int) int {
	return min(max(int(math.Round(float64(y/songRowH))), 0), n-1)
}
