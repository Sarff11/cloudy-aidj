package app

import (
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	iconCut       = strokeIcon(`<circle cx="6" cy="6" r="3"/><circle cx="6" cy="18" r="3"/><path d="M20 4 8.1 15.9"/><path d="M14.5 14.5 20 20"/><path d="M8.1 8.1 12 12"/>`)
	iconSelectAll = strokeIcon(`<path d="M4 8V6a2 2 0 0 1 2-2h2"/><path d="M16 4h2a2 2 0 0 1 2 2v2"/><path d="M20 16v2a2 2 0 0 1-2 2h-2"/><path d="M8 20H6a2 2 0 0 1-2-2v-2"/><path d="M8 10h8"/><path d="M8 14h5"/>`)
)

// textCommands are the editing commands of a text's menu, as the app says
// them whatever the system's language: the icon and the key each shows.
var textCommands = map[string]struct {
	label string
	icon  *ui.SVG
	key   string
}{
	"undo": {"撤销", iconUndo, "Z"}, "cut": {"剪切", iconCut, "X"}, "copy": {"复制", iconCopy, "C"},
	"paste": {"粘贴", iconClipboard, "V"}, "delete": {"删除", iconTrash, ""}, "selectAll": {"全选", iconSelectAll, "A"},
}

// textMenuWidth is how wide the menu of a text is: its words are few.
const textMenuWidth = 208

// textActions are the rows of m, a text's menu, in the app's menus. Those of
// the app's own among them have the icon of what they copy.
func textActions(m ui.AppMenu) [][]menuAction {
	groups := [][]menuAction{nil}
	for _, it := range m.Items {
		if it.Separator {
			groups = append(groups, nil)
			continue
		}
		act := menuAction{label: it.Label, icon: iconCopy, off: it.Disabled, do: it.Choose}
		if c, ok := textCommands[it.Command]; ok {
			act.label, act.icon = c.label, c.icon
			switch {
			case c.key == "":
			case runtime.GOOS == "darwin":
				act.note = "⌘" + c.key
			default:
				act.note = "Ctrl+" + c.key
			}
		}
		last := &groups[len(groups)-1]
		*last = append(*last, act)
	}
	return groups
}

// textMenu shows the menu a right click opens on a field, or on words that
// can be selected, as the app's others. The text keeps the keyboard, and so
// its selection, unless the menu key opened it.
func (a *app) textMenu(m ui.AppMenu) bool {
	switch {
	case a.menu.open && a.menu.field.Valid() && m.Owner.ID() == a.menu.field.ID():
		return false // the search of a menu open: there is one menu, so the system's shows
	case a.menuPressed:
		// What the field is in took the press for its own menu, which gives
		// way; or closed one, and that was the press.
		if !a.menu.open {
			return true
		}
	case a.menuJustShut():
		a.shutMenu()
		return true
	}
	// Now Playing is dark, but for the comments' drawer, which takes the
	// theme.
	onDark := a.nowPlaying && !a.npComments
	a.openMenu(m.At.X, m.At.Y, m.At.Y, onDark, textActions(m), nil)
	a.menu.wide, a.menu.text, a.menu.keys = textMenuWidth, m.Owner, m.Keys
	a.menu.source, a.menu.srcAt = m.Owner, m.Owner.LayoutBounds()
	return true
}

// textMenuKey is what k does while text, whose menu shows, has the keyboard:
// an arrow goes into the menu, at first, Escape shuts it, and any other key
// shuts it and is the text's. It reports whether it took k.
func textMenuKey(k ui.KeyEvent, text, first ui.Element, shut func()) bool {
	if !text.Valid() || !text.Focused() {
		return false
	}
	switch k.Key {
	case ui.KeyDown, ui.KeyUp:
		if first.Valid() {
			first.Focus()
		}
		return true
	case ui.KeyEscape:
		shut()
		return true
	}
	shut()
	return false
}

// deskTextMenu is textMenu in the desktop lyrics' panel, a window of its own.
func (a *app) deskTextMenu() {
	const edge = 8
	shown := ui.NewSignal(false)
	var first ui.Element
	var menu ui.AppMenu
	c := ui.Current()
	c.SetAppMenus(func(m ui.AppMenu) bool {
		menu = m
		shown.Set(false)
		shown.Set(true)
		return true
	})
	c.OnKeyFirst(func(k ui.KeyEvent) bool {
		return shown.Peek() && textMenuKey(k, menu.Owner, first, func() { shown.Set(false) })
	})
	ui.Show(shown.Get, func() {
		first = ui.Element{}
		groups, m := textActions(menu), menu
		tall, win := 12+menuRows(groups), c.Size().Peek()
		shut := func() { shown.Set(false) }
		back := func() {
			shut()
			m.Owner.Focus()
		}
		ui.Overlay(func() {
			pane := ui.Column().Role(ui.RoleMenu).Label("菜单").FocusGroup(ui.Vertical).Style(s.Position(s.Absolute), s.Width(textMenuWidth), s.Padding(6), s.Gap(1), s.Radius(20),
				s.Left(max(min(m.At.X, win.Width-textMenuWidth-edge), edge)), s.Top(max(min(m.At.Y, win.Height-tall-edge), edge)),
				s.Background(s.Hex("#242428")), s.BorderWidth(1), s.BorderColor(nWhite(0.1)), paneShade,
				ui.Animate(&ui.Transition{Opacity: true, Animation: motionHover}), s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)))
			covers(pane).OnPressOutside(shut)
			escapes(pane, shown.Get, back)
			pane.KeepFocus().Children(func() {
				for i, g := range groups {
					if i > 0 {
						menuLine(darkInk)
					}
					for _, act := range g {
						row := a.menuRowIn(act, false, menuIcon, darkInk).OnClick(func() {
							back()
							act.do()
						})
						if !act.off && !first.Valid() {
							if first = row; m.Keys {
								row.AutoFocus()
							}
						}
					}
				}
			})
		})
	})
}
