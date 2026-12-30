package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// searchSuggest asks the source searches go to what a query may be after;
// tests replace it.
var searchSuggest = sourceSuggestions

// sourceSuggestions are the suggestions of the account's source, none
// where it suggests nothing.
func sourceSuggestions(q string) (music.Suggestions, error) {
	d := accountExtensions().Discover
	if d == nil {
		return music.Suggestions{}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := d.Suggestions(ctx, q)
	if err != nil || res == nil {
		return music.Suggestions{}, err
	}
	return *res, nil
}

// suggestDelay is how long typing pauses before suggestions are asked for.
const suggestDelay = 220 * time.Millisecond

// suggestState is what a search may be after, as its query is typed.
type suggestState struct {
	gen     uint64 // changes even when the same query is typed again
	query   string // what they are for
	items   []suggestion
	loading bool
	failed  bool
	timer   *time.Timer // waiting for typing to pause
}

// suggestion is a page a query may be after: a song's search, or an
// artist's, album's or playlist's page.
type suggestion struct {
	key          string // its option in the popup
	name, detail string
	kind         string
	route        route
}

// suggest asks for suggestions for q, once typing pauses.
func (a *app) suggest(q string) {
	s := &a.suggestions
	if q == s.query {
		return
	}
	a.dismissSuggestions()
	s.query, s.loading = q, true
	gen, fetch := s.gen, searchSuggest
	s.timer = time.AfterFunc(suggestDelay, func() {
		res, err := fetch(q)
		a.post(func() { s.receive(gen, res, err) })
	})
}

func (s *suggestState) receive(gen uint64, res music.Suggestions, err error) {
	if gen != s.gen {
		return
	}
	s.timer, s.loading, s.failed = nil, false, err != nil
	s.items = suggestionList(res)
}

func (a *app) dismissSuggestions() {
	s := &a.suggestions
	if s.timer != nil {
		s.timer.Stop()
	}
	*s = suggestState{gen: s.gen + 1}
}

// suggestionList is the first ten suggestions, the kinds in the order
// chosen for them. They are of the account's source, where searches go.
func suggestionList(res music.Suggestions) []suggestion {
	byKind := map[string][]suggestion{}
	for _, t := range res.Tracks {
		byKind["tracks"] = append(byKind["tracks"], suggestion{fmt.Sprint("song:", t.ID), t.Name, t.ArtistNames(), "单曲",
			route{page: pageSearch, query: t.Name, kind: music.SearchTracks}})
	}
	for _, ar := range res.Artists {
		byKind["artists"] = append(byKind["artists"], suggestion{fmt.Sprint("artist:", ar.ID), ar.Name, "", "歌手",
			route{page: pageArtist, ref: accountRef(ar.ID)}})
	}
	for _, al := range res.Albums {
		byKind["albums"] = append(byKind["albums"], suggestion{fmt.Sprint("album:", al.ID), al.Name, music.Track{Artists: al.Artists}.ArtistNames(), "专辑",
			route{page: pageAlbum, ref: accountRef(al.ID)}})
	}
	for _, pl := range res.Playlists {
		byKind["playlists"] = append(byKind["playlists"], suggestion{fmt.Sprint("playlist:", pl.ID), pl.Name, pl.Owner, "歌单",
			route{page: pagePlaylist, ref: accountRef(pl.ID)}})
	}
	var out []suggestion
	for _, kind := range append(res.Order, "tracks", "artists", "albums", "playlists") {
		out = append(out, byKind[kind]...)
		delete(byKind, kind) // listed once, if also in the order
	}
	return out[:min(len(out), 10)]
}

// searchButton is the magnifier of the search field, which searches as Enter
// does. Tab passes it by, for Enter is there in the field already; and with
// nothing to search for it is the plain icon of the field.
func searchButton(color s.Color, on func() bool) ui.Element {
	b := ui.Row().Style(s.Width(24), s.Height(28), centered, s.Radius(999), s.TextColor(color),
		s.When(on, s.Hover(s.Background(s.RGBA(128, 128, 128, 0.14))), s.Pressed(s.Scale(0.88))),
		ui.Animate(&ui.Transition{Colors: true, Pose: true, Animation: motionHover})).
		Role(ui.RoleButton).Label("提交搜索").KeepFocus()
	return b.Children(func() { ui.Icon(iconSearch).Style(square(14)) })
}

// searchField is the search field atop the sidebar, beside the logo, which
// leaves it the rest of their row. It suggests what its query may be after as
// it is typed, and, empty, lists the searches before.
func (a *app) searchField() {
	field := ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Height(searchHeight), s.Padding(0, 12, 0, 0), s.Gap(7), s.Radius(17), s.Align(s.Center), s.Margin(0, 0, 14, 0),
		s.Background(pal.hover), s.BorderWidth(1), s.BorderColor(pal.hairline),
		s.FocusWithin(s.Background(pal.bg), s.Shadow(s.BoxShadow{Spread: 3, Color: pal.accent.Alpha(0.25)}), s.BorderColor(pal.accent.Alpha(0.6))))
	field.Children(func() {
		text := a.typed(func() *string { return &a.query })
		typed := func() string { return strings.TrimSpace(a.query) }
		cb := ui.ComboboxBase(text)
		// The input reaches the field's left end, under the magnifier, so
		// that the popup, placed by it, starts where the field does.
		search := func() {
			if q := typed(); q != "" {
				cb.Close()
				a.search(q)
			}
		}
		cb.Input.OnSubmit(search)
		in := cb.Input.Style(s.Grow(1), s.MinWidth(0), s.Height(32), s.Padding(0, 0, 0, 33), s.FontSize(13)).
			Placeholder("搜索").Label("搜索")
		a.searchBox = in
		searchButton(pal.muted, now(func() bool { return typed() != "" })).
			Style(s.Position(s.Absolute), s.Left(7), s.Top(2)).OnClick(search)
		// With something typed, an ✕ takes it all away; the field keeps
		// the focus it had.
		when(func() bool { return a.query != "" }, func() {
			iconButton(iconX, 14, pal.muted, "清除").Style(s.Width(24), s.Height(28)).KeepFocus().OnClick(func() { a.query = "" })
		})
		a.songRecognitionButton(field)
		type want struct {
			q  string
			on bool
		}
		follow(func() want {
			q := typed()
			return want{q, in.Focused() && cb.Open() && q != ""}
		}, func(w, _ want) {
			if w.on {
				a.suggest(w.q)
			} else if a.suggestions.query != "" {
				a.dismissSuggestions()
			}
		})
		// Empty, it lists the searches before, if any.
		follow(func() bool { return cb.Open() && typed() == "" && len(a.settings.SearchHistory) == 0 }, func(bare, _ bool) {
			if bare {
				cb.SetOpen(false)
			}
		})
		cb.Popup(func(panel ui.Element) { a.suggestList(cb, panel, typed) }, ui.Placement{Offset: 9})
	})
}

// choose goes where the option chosen in the search field's popup goes.
func (a *app) choose(key, q string) {
	if h, ok := strings.CutPrefix(key, "history:"); ok {
		a.query = h
		a.search(h)
		return
	}
	if key == "query" {
		a.search(q)
		return
	}
	for _, sg := range a.suggestions.items {
		if sg.key != key {
			continue
		}
		if sg.route.page == pageSearch {
			a.query = sg.route.query
			a.searchFor(sg.route)
			return
		}
		a.rememberSearch(q)
		a.dismissSuggestions()
		a.open(sg.route)
		return
	}
}

// suggestClose is how the search field's popup goes back into it.
var suggestClose = ui.Animation{Duration: 260 * time.Millisecond, Ease: nOutCubic}

// suggestList fills the search field's popup, panel: the searches before,
// with nothing typed, or what the query typed may be after. It grows down
// out of the field's foot, as Spotlight's: over the field, it hid what is
// typed.
func (a *app) suggestList(cb *ui.ComboboxParts, panel ui.Element, typed func() string) {
	const width, radius = 360, 20
	// The panel is a layer's: s.Collapse doesn't open it (it showed nothing
	// for a while, then all of it at once), and closing takes what is in it
	// away at once, but for a child with an Exit of its own. So a pane grows
	// in it, as the menus do, from a sliver as wide as it, held in a box that
	// goes back up into the field.
	hold := ui.Box().Style(s.Width(width))
	// It is as tall as its rows, or as the pane still easing to fewer.
	var rows, pane ui.Reader[ui.Size]
	tall := func() float32 {
		if pane == nil {
			return 0
		}
		return max(rows.Get().Height, pane.Get().Height)
	}
	opening := growOpen
	switch a.motion {
	case motionFull:
		// At rest the clip is outside, clear of the shadow however few the
		// rows. It stays opaque on its way: faded, its rows read through the
		// pages' names.
		const shade = 60
		hold.Style(s.ClipInset(func() s.Inset {
			return s.Inset{Top: -10, Right: -10, Bottom: -100 * shade / max(tall(), 40), Left: -10, Radius: radius, Percent: true}
		}), s.Exit(s.ClipInset(s.Inset{Bottom: 100, Radius: radius, Percent: true})),
			ui.Animate(&ui.Transition{ClipInset: true, Animation: suggestClose}))
	case motionLite:
		opening = motionFade
		hold.Style(s.Exit(s.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Animation: motionFade}))
	}
	g := &grown{growKeep: a.growKeep("suggest"), key: "suggest", k: ui.NewAnimated(0, opening), open: func() bool { return true }, lite: a.motion == motionLite}
	g.from, g.radius, g.use = ui.Rect{W: width, H: 10}, 5, true
	if a.motion == motionOff {
		g.k.Jump(1)
	} else {
		afterPaint(func() { g.k.Animate(1, opening) })
	}
	hold.Children(func() {
		pane = a.growPane(g, growSpec{full: func() ui.Rect { return ui.Rect{W: width} }, guess: 60, radius: radius, easeH: true}, func(body ui.Element) {
			rows = body.Size()
			a.suggestRows(cb, body.Style(s.Padding(6)), typed)
		}).Size()
	})
	hold.Style(s.Height(tall))
	panel.Label(now(func() string {
		if typed() == "" {
			return "搜索历史"
		}
		return "搜索建议"
	}))
}

// suggestRows are the rows of the search field's popup, in body.
func (a *app) suggestRows(cb *ui.ComboboxParts, body ui.Element, typed func() string) {
	// An option sets the field to its value as it is chosen.
	row := func(value, label string) ui.Element {
		return cb.Item(value).Label(label).Style(s.Direction(s.Horizontal), s.MinHeight(36), s.Padding(6, 10), s.Gap(10), s.Radius(14), s.Align(s.Center),
			s.Checked(s.Background(pal.hover)))
	}
	// What it shows: the items are those for what is typed, or none yet.
	items := func() []suggestion {
		if s := &a.suggestions; s.query == typed() {
			return s.items
		}
		return nil
	}
	type shown struct {
		q              string
		history, items listID
	}
	by(func() shown {
		if q := typed(); q != "" {
			return shown{q: q, items: sliceID(items())}
		}
		return shown{history: sliceID(a.settings.SearchHistory)}
	}, func(now shown) {
		q := now.q
		if q == "" {
			history := a.settings.SearchHistory
			if len(history) == 0 {
				return
			}
			ui.Row().Style(s.Padding(2, 4, 2, 10), s.Align(s.Center)).Children(func() {
				ui.Text("搜索历史").Style(s.FontSize(12), s.TextColor(pal.muted), s.Grow(1))
				iconButton(iconTrash, 14, pal.muted, "清空搜索历史").KeepFocus().OnClick(a.clearSearchHistory)
			})
			for _, h := range history {
				row(h, h).OnClick(func() { a.choose("history:"+h, "") }).Children(func() {
					ui.Icon(iconSearch).Style(square(13), s.TextColor(pal.muted))
					ui.Text(h).Style(s.FontSize(13), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
				})
			}
			return
		}
		// The query first, which Enter searches as typed.
		row(q, "搜索“"+q+"”").OnClick(func() { a.choose("query", q) }).Children(func() {
			ui.Icon(iconSearch).Style(square(13), s.TextColor(pal.muted))
			ui.Text("搜索“"+q+"”").Style(s.FontSize(13), s.FontWeight(500), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
		})
		for _, sg := range items() {
			value := q
			if sg.route.page == pageSearch {
				value = sg.route.query
			}
			row(value, sg.kind+"："+sg.name).OnClick(func() { a.choose(sg.key, q) }).Children(func() {
				ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(sg.name).Style(s.FontSize(13), s.SingleLine(true))
					if sg.detail != "" {
						ui.Text(sg.detail).Style(s.FontSize(11.5), s.TextColor(pal.muted), s.SingleLine(true))
					}
				})
				ui.Text(sg.kind).Style(s.FontSize(11.5), s.TextColor(pal.faint))
			})
		}
	})
}
