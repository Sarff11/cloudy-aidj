package app

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// Panes are what floats over the app: menus, popovers, dialogs, toasts and
// the settings. All take their look from pane, so that they are of one
// material, dark glass or, with settings.GlassPanels off, plain.

// A paneInk holds the colors of what is on a pane.
type paneInk struct {
	text, muted, faint s.Color
	hover, press, line s.Color
}

// darkInk and themeInk are the colors on a pane that is dark whatever the
// theme, and on one that is as the theme is.
var (
	darkInk  = paneInk{white, white.Alpha(0.6), white.Alpha(0.42), white.Alpha(0.1), white.Alpha(0.16), white.Alpha(0.1)}
	themeInk = func() paneInk {
		ink := s.Hex("#1d1d1f")
		on := func(light, dark float32) s.Color { return s.LightDark(ink.Alpha(light), white.Alpha(dark)) }
		return paneInk{on(1, 1), on(0.62, 0.6), on(0.42, 0.42), on(0.07, 0.1), on(0.12, 0.16), on(0.1, 0.1)}
	}()
)

// inkOn returns the colors for a pane, white where it is dark. onDark is for
// a pane over Now Playing, which is dark whatever the theme.
func (a *app) inkOn(onDark bool) paneInk {
	if onDark {
		return darkInk
	}
	return themeInk
}

// paneShade is the shadow under a pane.
var paneShade = s.Shadow(s.BoxShadow{Y: 18, Blur: 44, Spread: -12, Color: s.RGBA(0, 0, 0, 0.45)})

// pane gives e the look of a pane, rounded by radius: a menu's, a
// popover's or a toast's (sceneMenu). Glass lightens what shows through in
// a light theme: a dark pane there takes more of its tint.
func (a *app) pane(e ui.Element, radius float32, onDark bool) ui.Element {
	return a.paneSurface(e.Style(paneShade), radius, onDark)
}

// dialogPane is pane for a dialog or the settings (sceneDialog), which may
// be glazed apart from the menus.
func (a *app) dialogPane(e ui.Element, radius float32, onDark bool) ui.Element {
	return a.paneSurfaceAt(e.Style(paneShade, s.Radius(radius)), onDark, nil, sceneDialog)
}

// paneGrowing is pane for a pane on its way to its size, whose shorter side
// there is basis: its glass is the one of that size all the way, rather
// than changing, blurring more and more, with each size on the way. It
// rounds itself.
func (a *app) paneGrowing(e ui.Element, onDark bool, basis func() float32) ui.Element {
	return a.paneSurfaceAt(e.Style(paneShade), onDark, basis, sceneMenu)
}

// paneSurface is pane without its shadow, for a pane that casts its own.
func (a *app) paneSurface(e ui.Element, radius float32, onDark bool) ui.Element {
	return a.paneSurfaceAt(e.Style(s.Radius(radius)), onDark, nil, sceneMenu)
}

// covers has e, which stands over other controls, take the pointer all over
// its box: between its own controls the engine would let a press through to
// what is under it, unseen. It takes e's OnHover, unless given one after.
func covers(e ui.Element) ui.Element { return e.OnHover(func(bool) {}) }

// paneSurfaceAt is paneSurface in the material of a pane whose shorter
// side is basis, if given, whatever its size now, glazed as the listener
// chose for its scene: liquid glass, by default, or frosted, or solid, with
// a hairline, in the palette's pane, where there is no glass. It follows
// what they choose.
func (a *app) paneSurfaceAt(e ui.Element, onDark bool, basis func() float32, scene glassScene) ui.Element {
	l := here()
	side := func() float32 {
		if basis == nil {
			return 0
		}
		return basis()
	}
	dark := func() bool { return onDark || a.pal.dark }
	plain := from(l, func() bool { return !a.settings.glassIn(scene) })
	lined := from(l, func() bool { return !a.settings.glassIn(scene) || a.settings.frosted(scene) })
	covers(e).MaterialFunc(func() ui.Material {
		l.rev.Get()
		switch {
		case !a.settings.glassIn(scene):
			return nil
		case !a.settings.frosted(scene):
			return a.paneGlass(dark(), side(), scene)
		case a.pal.dark:
			return glass.Glass{Tint: s.RGBA(14, 14, 18, 0.62), Basis: side()}
		case onDark:
			return glass.Glass{Tint: s.RGBA(14, 14, 18, 0.86), Basis: side()}
		}
		return glass.Glass{Tint: s.RGBA(250, 250, 252, 0.58), Basis: side()}
	})
	return e.Style(
		s.Background(from(l, func() s.Color {
			switch {
			case !plain():
				return s.Transparent
			case dark():
				return a.paneOverDark()
			}
			return a.pal.pane
		})),
		s.BorderWidth(func() float32 { return 0.5 * b2f(lined()) }),
		s.BorderColor(from(l, func() s.Color {
			switch {
			case plain() && dark():
				return white.Alpha(0.12)
			case plain():
				return s.RGBA(0, 0, 0, 0.12)
			case dark():
				return white.Alpha(0.14)
			}
			return s.RGBA(0, 0, 0, 0.1)
		})),
	)
}

// A menuAction is a row of a menu: what it does, or more rows it opens.
type menuAction struct {
	label string // what it says, in full
	// title and note say it in two parts where there is room for them: the
	// name of what it opens, and what kind of thing that is.
	title, note string
	icon        *ui.SVG
	checked     bool
	needs       *music.Needs // the membership it takes, marked, if any
	// locked, if set, says why it cannot be chosen: it shows dimmed, and a
	// press says so, keeping the menu open.
	locked string
	danger bool // it deletes: red under the pointer
	off    bool // it does nothing now, as 剪切 with nothing chosen: dimmed
	do     func()
	sub    [][]menuAction
	// key tells the row apart from others of the same label, as two of the
	// listener's playlists of one name (#365); nil, its label does.
	key any
	// pictured shows cover in place of its icon, or a cover's place while
	// it has none: a playlist's, for the listener to know it by more than
	// its name (viewers' ask, 2026-12-05).
	pictured bool
	cover    string
}

// paneMenu is the menu open, one at a time, in a pane of its own over all:
// behind a button, or where the pointer pressed.
type paneMenu struct {
	open     bool
	x, y     float32
	up       float32 // what it rises from, where there is no room below y
	onDark   bool
	groups   [][]menuAction
	head     func(ink paneInk)
	sub      *menuAction        // what shows in place of groups, if anything
	anchor   ui.Element         // the control it opens under, for a window that changes size
	closedAt time.Time          // when a press outside closed it
	query    *ui.Signal[string] // what a long list in it is searched for
	source   ui.Element         // the element pressed for it with the secondary button, which keeps its hover
	srcAt    ui.Rect            // where it was laid out as the menu opened
	wide     float32            // how wide it is, menuWidth unless set
	text     ui.Element         // the text it is of, if any, which has the keyboard but as the menu is gone through by keys
	keys     bool               // the menu key opened it: it starts on its first row
	field    ui.Element         // its search
	first    ui.Element         // a text's first row that can be chosen
}

// width is how wide m is.
func (m *paneMenu) width() float32 { return cmp.Or(m.wide, menuWidth) }

// menuSearchFrom is how many rows a menu's list has for a search over it:
// the playlists to add a song to, say.
const menuSearchFrom = 9

// menuSearchHeight is how tall the search of a long list is.
const menuSearchHeight = 40

// listed is the list of m that shows: its groups, or those of its sub.
func (m *paneMenu) listed() [][]menuAction {
	if m.sub != nil {
		return m.sub.sub
	}
	return m.groups
}

// searchable reports whether m's list is long enough for a search.
func (m *paneMenu) searchable() bool {
	n := 0
	for _, g := range m.listed() {
		n += len(g)
	}
	return n >= menuSearchFrom
}

// matching keeps of groups the actions whose names have q, and the groups
// with any left.
func matching(groups [][]menuAction, q string) [][]menuAction {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return groups
	}
	var out [][]menuAction
	for _, g := range groups {
		var kept []menuAction
		for _, act := range g {
			name := act.title
			if name == "" {
				name = act.label
			}
			if strings.Contains(strings.ToLower(name+" "+act.note), q) {
				kept = append(kept, act)
			}
		}
		if len(kept) > 0 {
			out = append(out, kept)
		}
	}
	return out
}

// menuWidth is how wide a menu is; the heights are what its rows take, to
// place it before it is built.
const (
	menuWidth      = 268
	menuRowHeight  = 39
	menuLineHeight = 9
	menuHeadHeight = 66
	menuListHeight = 300
	menuTallest    = 520 // the most a menu's own groups take before they scroll
)

// menuRows is how tall groups are in a menu.
func menuRows(groups [][]menuAction) float32 {
	h := float32(0)
	for i, g := range groups {
		if i > 0 {
			h += menuLineHeight
		}
		h += float32(len(g)) * menuRowHeight
	}
	return h
}

// height returns how tall m shows in a window winH tall.
func (m *paneMenu) height(winH float32) float32 {
	search := float32(0)
	if m.searchable() {
		search = menuSearchHeight
	}
	if m.sub != nil {
		return 12 + menuRowHeight + menuLineHeight + search + min(menuRows(m.sub.sub), menuListHeight)
	}
	return m.chrome() + search + min(menuRows(m.groups), m.room(winH))
}

// chrome is how tall a menu is around its groups: its padding, and its head
// if it has one.
func (m *paneMenu) chrome() float32 {
	h := float32(12)
	if m.head != nil {
		h += menuHeadHeight
	}
	return h
}

// room is how tall the groups of m may be before they scroll: a long menu,
// such as the playlists to add a song to, keeps in the window.
func (m *paneMenu) room(winH float32) float32 {
	room := winH - 16 - m.chrome()
	if m.searchable() {
		room -= menuSearchHeight
	}
	return max(min(room, menuTallest), 3*menuRowHeight)
}

// openMenu opens a menu at x, y, rising from up where there is no room below.
func (a *app) openMenu(x, y, up float32, onDark bool, groups [][]menuAction, head func(ink paneInk)) {
	a.menu = paneMenu{open: true, x: x, y: y, up: up, onDark: onDark, groups: groups, head: head, query: ui.NewSignal("")}
	a.redraw()
}

// giveBack gives the keyboard back to the text the menu is of.
func (m *paneMenu) giveBack() {
	if m.text.Valid() {
		m.text.Focus()
	}
}

// menuJustShut reports whether a menu is open, or closed just now by the
// press being handled: a second right click closes it, wherever it lands,
// rather than open another (1.3.12, the user's ask).
func (a *app) menuJustShut() bool {
	return a.menu.open || time.Since(a.menu.closedAt) < 300*time.Millisecond
}

// shutMenu closes the menu open. The page showing stays as it goes: put back
// to the menu's first page now, it would change pages and height while it
// shrank.
func (a *app) shutMenu() {
	if !a.menu.open {
		return // a press on it as it goes: closed already, by a choice
	}
	a.menu.open, a.menu.closedAt = false, time.Now()
	a.menu.giveBack()
	a.redraw()
}

// menuBelow opens a menu under b, a button, unless the press on b just closed
// it: a click on a button of an open menu closes it, as a press outside it.
func (a *app) menuBelow(b ui.Element, onDark bool, groups [][]menuAction, head func(ink paneInk)) {
	if time.Since(a.menu.closedAt) < 300*time.Millisecond {
		return
	}
	r := b.Bounds()
	a.openMenu(r.X, r.Y+r.H+8, r.Y-8, onDark, groups, head)
	a.menu.anchor = b
	a.growFromRect("menu", r, min(min(r.W, r.H)/2, 14))
}

// contextMenu opens a menu where the secondary button presses el.
func (a *app) contextMenu(el ui.Element, onDark bool, groups func() [][]menuAction, head func(ink paneInk)) {
	el.ContextMenu(noMenu).OnMenuPress(func(at ui.Point) {
		// A press reaches the handlers of every element around the one
		// pressed, innermost first: only that one's menu is meant.
		if a.menuPressed {
			return
		}
		a.menuPressed = true
		ui.AfterFrame(func() { a.menuPressed = false })
		if a.menuJustShut() {
			a.shutMenu()
			return
		}
		a.openMenu(at.X, at.Y, at.Y, onDark, groups(), head)
		a.menu.source, a.menu.srcAt = el, el.LayoutBounds()
	})
}

// menuHeld reports whether el is what the menu open was opened for with the
// secondary button: it keeps its hover while the menu shows, as on macOS.
func (a *app) menuHeld(el ui.Element) bool {
	return a.menu.open && a.menu.source.Valid() && a.menu.source.ID() == el.ID()
}

// menuOverlay shows the menu open, if one is: grown out of the button that
// opened it, or out of the pointer, and going back into it as it closes.
func (a *app) menuOverlay() {
	c := ui.Current()
	// Another menu opened as one goes takes its place.
	by(func() *ui.Signal[string] { return a.menu.query }, func(q *ui.Signal[string]) {
		if q == nil {
			return
		}
		m := &a.menu
		a.growing("menu", func() bool { return m.open && m.query == q }, growOpen, func(g *grown) {
			win := c.Size().Peek()
			tall := m.height(win.Height)
			// Up or down is chosen once, as it opens: a page of it taller or
			// shorter keeps the side it opened to.
			rise := m.y+tall > win.Height-8
			l, x, y, up, wide := here(), m.x, m.y, m.up, m.width()
			anchor := m.anchor
			full := func() ui.Rect {
				l.rev.Get()
				size := c.Size().Get()
				if r := anchor.LayoutBounds(); r.W > 0 {
					x, y, up = r.X, r.Y+r.H+8, r.Y-8
				}
				at := ui.Rect{X: min(max(x, 8), size.Width-wide-8), W: wide}
				if rise {
					at.H = max(up, g.h+8)
					return at
				}
				at.Y = max(min(y, size.Height-8-g.h), 8)
				return at
			}
			if !anchor.Valid() {
				// Out of the pointer: a little of itself round it. Risen, it
				// grows up out of where it rose from.
				at, oy := ui.Untrack(full), y
				top := at.Y
				if rise {
					oy, top = up, at.H-tall
				}
				const k = 0.86
				g.from, g.radius, g.use = ui.Rect{X: x + (at.X-x)*k, Y: oy + (top-oy)*k, W: wide * k, H: tall * k}, 20, true
			}
			g.h = 0
			ui.Overlay(func() {
				ink := a.inkOn(m.onDark)
				shape := a.growPane(g, growSpec{full: full, guess: tall, radius: 20, onDark: m.onDark, easeH: true, up: rise}, func(panel ui.Element) {
					panel.Style(s.Padding(6), s.TextColor(ink.text)).Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("菜单")
					// The menu and a list of it are pages: the list comes in from the
					// right as the menu goes out to the left, and back the other way.
					by(func() *menuAction { return m.sub }, func(sub *menuAction) { a.menuPage(sub, win.Height, ink) })
				})
				shape.OnPressOutside(func() {
					m.text = ui.Element{} // the press gave the keyboard to what it was on
					a.shutMenu()
				})
				if m.text.Valid() {
					shape.KeepFocus()
				}
				escapes(shape, g.open, a.shutMenu)
				ui.AfterFrame(func() {
					// What it was opened on moved: its list scrolled, under the
					// wheel. The menu goes, as a context menu does (1.3.12). Laid
					// out, not as posed: a row easing in as its page does moves by
					// its pose, which is no scroll. Gone is not moved: the bar's
					// cover is another as the song changes, its menu still for the
					// song it opened on.
					if b := m.source.LayoutBounds(); m.open && b.H > 0 && (abs32(b.Y-m.srcAt.Y) > 2 || abs32(b.X-m.srcAt.X) > 2) {
						a.shutMenu()
					}
				})
			})
		})
	})
}

// menuPageIn is how the page coming in shows: once the one going has mostly
// gone, so that the two are not read through each other.
var menuPageIn = ui.Animation{Duration: 200 * time.Millisecond, Delay: 90 * time.Millisecond, Ease: motionEase}

// menuPage is the page of the menu open that shows sub's list, or with none
// the menu's own groups. The menu itself comes from and goes to the left, a
// list of it from and to the right, sliding a little as it fades.
func (a *app) menuPage(sub *menuAction, winH float32, ink paneInk) {
	m, side := &a.menu, float32(-1)
	if sub != nil {
		side = 1
	}
	page := ui.Column().Style(s.Gap(1), s.Shrink(0), ui.Animate(&ui.Transition{Animation: menuPageIn, Opacity: true, Pose: true,
		ExitDuration: 160 * time.Millisecond, ExitDelay: -1}), s.Enter(s.Opacity(0), s.X(36*side)), s.Exit(s.Opacity(0), s.X(36*side)))
	groups, room := m.groups, m.room(winH)
	slot := menuSlot(groups)
	if sub != nil {
		groups, room = sub.sub, menuListHeight
		slot = max(menuSlot(groups), menuIcon)
	}
	page.Children(func() {
		switch {
		case sub != nil:
			a.menuRowIn(menuAction{label: "返回", title: sub.label, icon: iconBack}, false, slot, ink).OnClick(func() {
				m.query.Set("")
				m.sub = nil
			})
			menuLine(ink)
		case m.head != nil:
			m.head(ink)
			menuLine(ink)
		}
		if m.searchable() {
			a.menuSearch(groups, ink)
		}
		list := func() {
			ui.DynamicOn(m.query.Get, func(q string) { a.menuGroups(matching(groups, q), slot, ink) })
		}
		if menuRows(groups) > room {
			slimBar(ui.ScrollView().Style(s.MaxHeight(room), s.Gap(1)), 6, 6, 6).Children(list)
		} else {
			list()
		}
	})
}

// menuSearch searches a long list of the menu open, as of the playlists to
// add a song to; a list that finds nothing says so.
func (a *app) menuSearch(groups [][]menuAction, ink paneInk) {
	q := a.menu.query
	ui.Row().Style(s.Height(32), s.Margin(0, 2, 6, 2), s.PaddingX(10), s.Gap(7), s.Radius(14), s.Align(s.Center), s.Background(ink.hover)).Children(func() {
		ui.Icon(iconSearch).Style(square(13), s.TextColor(ink.muted))
		in := ui.TextInputBase(q).Placeholder("搜索").Label("搜索").AutoFocus()
		in.Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5))
		a.menu.field = in
		ui.Show(func() bool { return q.Get() != "" }, func() {
			iconButton(iconX, 11, ink.muted, "清除搜索").Style(square(20)).OnClick(func() { q.Set("") })
		})
	})
	ui.Show(func() bool { return len(matching(groups, q.Get())) == 0 }, func() {
		ui.Text("没有找到").Style(s.FontSize(12.5), s.TextColor(ink.muted), s.Padding(10, 12))
	})
}

// menuGroups lists groups in the menu, a line between them; slot is the
// room of the icons of its page's rows, as menuSlot finds it.
func (a *app) menuGroups(groups [][]menuAction, slot float32, ink paneInk) {
	text := a.menu.text.Valid()
	for i, group := range groups {
		if i > 0 {
			menuLine(ink)
		}
		for _, act := range group {
			row := a.menuRowIn(act, act.sub != nil, slot, ink)
			if text && !act.off && !a.menu.first.Valid() {
				if a.menu.first = row; a.menu.keys {
					row.AutoFocus()
				}
			}
			row.OnClick(func() {
				switch {
				case act.locked != "":
					a.toast = act.locked
				case act.sub != nil:
					a.menu.query.Set("")
					a.menu.sub = &act
				default:
					a.menu.open = false // on the page it was chosen on, as it goes
					a.pressedFrom(row, 14)
					a.menu.giveBack()
					act.do()
				}
				a.redraw()
			})
		}
	}
}

// How wide the icons of a menu's rows are: icons, and covers. A page of
// covers puts the icons of its other rows in the middle of as wide a room,
// for all the words to start in one line.
const (
	menuIcon  = 16
	menuCover = 26
)

// menuSlot is the room the icons of the rows of groups take: none, that of
// an icon, or that of a cover. Rows with none keep the room then, for all
// the words to start in one line. Give every row of a menu an icon, or
// none (TestMenusHaveIconsOrNone).
func menuSlot(groups [][]menuAction) float32 {
	slot := float32(0)
	for _, g := range groups {
		for _, act := range g {
			switch {
			case act.pictured:
				return menuCover
			case act.icon != nil:
				slot = menuIcon
			}
		}
	}
	return slot
}

// menuRow is a row of a menu, its corners concentric with the pane's,
// lighter under the pointer; opens says that it opens more, icons that rows
// of the menu have icons.
func (a *app) menuRow(act menuAction, opens, icons bool, ink paneInk) ui.Element {
	return a.menuRowIn(act, opens, menuIcon*b2f(icons), ink)
}

// menuRowIn is menuRow with its icon in a room slot wide.
func (a *app) menuRowIn(act menuAction, opens bool, slot float32, ink paneInk) ui.Element {
	b := ui.ButtonBase().Role(ui.RoleMenuItem).Label(act.label).FocusRing(false).Group().Style(s.Height(38), s.PaddingX(10), s.Gap(11), s.Radius(14),
		s.Align(s.Center), s.Justify(s.Start), s.Background(s.Transparent), ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 100 * time.Millisecond}}))
	switch {
	case act.off:
		b.Disabled(true).Style(s.Disabled(s.Opacity(0.42)))
	case act.locked != "":
		// Dimmed, and still: its tooltip says why.
		b.Style(s.Opacity(0.42)).Tooltip(act.locked)
	default:
		b.Style(s.Hover(s.Background(ink.hover)), s.FocusVisible(s.Background(ink.hover)), s.Pressed(s.Background(ink.press)))
	}
	red := s.Attr{}
	if act.danger {
		red = s.Of(turnColors, s.GroupHover(s.TextColor(dangerColor)), s.GroupFocusWithin(s.TextColor(dangerColor)))
	}
	title := act.title
	if title == "" {
		title = act.label
	}
	return b.Children(func() {
		switch {
		case act.pictured:
			a.cover(act.cover, 96, menuCover, 8)
		case act.icon != nil:
			ui.Box().Style(s.Width(max(slot, menuIcon)), s.Height(menuIcon), s.Shrink(0), centered).Children(func() {
				ui.Icon(act.icon).Style(square(menuIcon), s.TextColor(ink.muted), red)
			})
		case slot > 0:
			ui.Box().Style(s.Width(slot), s.Height(menuIcon), s.Shrink(0))
		}
		ui.Text(title).Style(s.FontSize(13.5), s.FontWeight(s.Medium), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.TextColor(ink.text), red)
		needsTag(act.needs)
		if act.note != "" {
			ui.Text(act.note).Style(s.FontSize(12), s.TextColor(ink.faint), s.Shrink(0))
		}
		if act.checked {
			ui.Icon(iconCheck).Style(square(15), s.Shrink(0), s.TextColor(pal.accent))
		}
		if opens {
			ui.Icon(iconForward).Style(square(14), s.Shrink(0), s.TextColor(ink.faint))
		}
	})
}

// menuLine parts groups of a menu.
func menuLine(ink paneInk) {
	ui.Box().Style(s.Height(0.5), s.Margin(4, 10), s.Background(ink.line))
}

// A choice is what a select chooses between.
type choice struct {
	label   string
	at      func() string
	options func() []string
	pick    func(string)
	// family, if given, is the font each option is shown in, and needs the
	// membership it takes, marked.
	family func(option string) string
	needs  func(option string) *music.Needs
	// note, if given, is said faintly after an option, "" for nothing: one
	// with a note can be picked again.
	note func(option string) string
}

// valueSelect is a select as the settings' rows have it: the value and its
// ⌄, with no capsule round it, its list a pane grown out of it.
func (a *app) valueSelect(o choice) ui.Element {
	const wide, rowH, rowGap, pad, minDrop = 190, 34, 1, 6, 300
	c, ink := ui.Current(), a.inkOn(false)
	open := ui.NewSignal(false)
	at := now(o.at)
	named := func(option func() string, st ...s.Attr) {
		t := ui.Text(option).Style(s.SingleLine(true), s.Shrink(1), s.MinWidth(0)).Style(st...)
		if o.family != nil {
			t.Style(s.Font(func() string { return o.family(option()) }))
		}
		if o.needs != nil {
			ui.DynamicOn(option, func(v string) { needsTag(o.needs(v)) })
		}
		if o.note != nil {
			note := now(func() string { return o.note(option()) })
			ui.Show(func() bool { return note() != "" }, func() {
				ui.Text(note).Style(s.SingleLine(true), s.Shrink(0), s.FontSize(11.5), s.TextColor(ink.faint))
			})
		}
	}
	key := "select:" + o.label
	b := ui.ButtonBase().Label(o.label).Tooltip(at).Value(at).HasPopup(ui.PopupListBox).Expanded(open).FocusRing(false).Style(
		s.MinWidth(0), s.MaxWidth(320), s.Height(32), s.PaddingX(10), s.Gap(6), s.Radius(8), s.Align(s.Center),
		s.Background(s.Transparent), s.Hover(s.Background(ink.hover)), s.FocusVisible(s.Background(ink.hover)),
		ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 100 * time.Millisecond}}))
	height := func() float32 { return float32(len(o.options())*(rowH+rowGap) - rowGap + 2*pad) }
	b.OnClick(func() {
		if !a.growJustShut(key) {
			open.Set(!open.Peek())
		}
	})
	b.Children(func() {
		named(at, s.FontSize(14), s.TextColor(ink.muted))
		// Keep every select's chevron pointing consistently downward at rest,
		// flipping up only while its menu is open.
		turn := ui.AnimateTo(func() float32 { return 180 * b2f(open.Get()) }, motionHover)
		ui.Icon(iconDown).Style(square(12), s.Shrink(0), s.TextColor(ink.faint), ui.LivePose(ui.AnimatedPose{Rotate: turn}))
	})
	a.pop(popSpec{key: key, open: open.Get, shut: func() { open.Set(false) }, anchor: b, anchorR: 16, gap: 6, width: wide, radius: 20,
		minDrop: minDrop, height: func() float32 { return min(height(), c.Size().Get().Height-16) }}, func(body ui.Element, g *grown) {
		options := o.options()
		hl, held := ui.NewSignal(slices.Index(options, o.at())), ui.NewSignal(false)
		body.Style(s.TextColor(ink.text)).Role(ui.RoleListBox).Label(o.label).FocusGroup(ui.Vertical)
		body.Children(func() {
			// The list has the padding, not the pane: what scrolls clips, and
			// the lens is wider than its row, which it would cut at both ends.
			ui.ScrollView().Scrollbars(false).Style(s.Grow(1), s.MinHeight(0), s.Padding(pad), s.Gap(rowGap)).Children(func() {
				// The highlight slides from row to row under the pointer,
				// rising into a lens of liquid glass on its way, or as its row
				// is held, and landing as it gets there.
				to := func() float32 { return float32(max(hl.Get(), 0)) }
				pos, lift := ui.AnimateTo(to, lensSlide), func() float32 { return 0 }
				liquid := a.liquidOK()
				if liquid {
					lift = lensLift(pos, to, held.Get)
				} else {
					pos = ui.AnimateTo(to, ui.Animation{Duration: time.Nanosecond})
				}
				ui.Show(func() bool { return hl.Get() >= 0 }, func() {
					ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(pad), s.Right(pad), s.Top(pad), s.Height(rowH), s.Radius(14), s.Background(ink.hover),
						ui.LivePose(func() s.Transform { return s.Transform{Y: pos.Get() * (rowH + rowGap)} }), ui.LiveOpacity(func() float32 { return 1 - lift() }))
				})
				for i, v := range options {
					// Its ring, not shown, has it scroll into view with the
					// padding past it, clear of the pane's round corners.
					row := ui.ButtonBase().Role(ui.RoleOption).Label(v).FocusRing(false).FocusRingOffset(pad-2).AccessSelected(func() bool { return at() == v }).
						Style(s.Height(rowH), s.PaddingX(10), s.Gap(8), s.Radius(14), s.Align(s.Center), s.Shrink(0), s.FontSize(13))
					if v == o.at() {
						row.AutoFocus()
					}
					row.OnHover(func(in bool) {
						if in {
							hl.Set(i)
						}
					}).OnFocus(func(on bool) {
						if on {
							hl.Set(i)
						}
					}).OnPress(held.Set).OnClick(func() {
						open.Set(false)
						if v != o.at() || o.note != nil && o.note(v) != "" {
							o.pick(v)
						}
					})
					row.Children(func() {
						named(just(v), s.Grow(1))
						ui.Show(func() bool { return at() == v }, func() { ui.Icon(iconCheck).Style(square(14), s.Shrink(0), s.TextColor(pal.accent)) })
					})
				}
				if liquid {
					a.liquidLens(func() ui.Rect {
						return ui.Rect{X: pad, Y: pad + pos.Get()*(rowH+rowGap), W: wide - 2*pad, H: rowH}
					}, lift, 0.04, 0.2)
				}
			})
		})
	})
	return b
}

// paneToasts has the window's toasts be panes, above the player.
func (a *app) paneToasts() {
	ui.ToastViewportBase(func(v ui.Element) {
		// Over the whole window, it takes the pointer only where a toast is.
		v.PassThrough(true).Style(fills, s.Padding(0, 0, playerBarHeight+10, 0), s.Align(s.Center), s.Justify(s.End), s.Gap(8))
	}, func(t ui.ToastParts) {
		a.pane(t.Root, 20, a.nowPlaying).Style(s.Direction(s.Horizontal), s.Padding(10, 16), s.TextColor(a.inkOn(a.nowPlaying).text),
			ui.Animate(&ui.Transition{Animation: ui.Snappy}), s.Enter(s.Opacity(0), s.Y(8)), s.Exit(s.Opacity(0)))
		t.Root.Children(func() { ui.Text(t.Title).Style(s.FontSize(13), s.FontWeight(s.Medium)) })
	})
}

// paneOverDark is a pane's grey where it shows over a dark stage: the
// palette's in the dark, and in the light theme, where Now Playing's toasts
// keep a dark pane, the dark theme's: in the color chosen, as there, and
// neither the cover's nor the default red when none is.
func (a *app) paneOverDark() s.Color {
	if a.pal.dark {
		return a.pal.pane
	}
	plate := s.Hex("#232327")
	if chosen := a.chosenAccent(); chosen != "" {
		plate = themeAccent(palette{dark: true, pane: plate}, chosen).pane
	}
	return plate
}
