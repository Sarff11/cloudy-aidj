package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The more panel's choices: the style, the color, a color of one's own,
// and the font.

// nChoice is a capsule among choices, filled as fill has it, its label in
// ink; chosen, ringed and checked.
func (a *app) nChoice(l *live, label string, chosen func() bool, fill func() s.Attr, ink func() s.Color, do func()) {
	chosen = from(l, chosen)
	words := s.TextColor(from(l, func() s.Color { return ink() }))
	ui.ButtonBase().Label(label).Role(ui.RoleRadio).Checked(chosen).OnClick(do).Style(
		s.Height(32), s.Grow(1), s.Basis(0), s.PaddingX(0), s.Radius(999), s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
		s.Dynamic(from(l, fill)), s.BorderWidth(1), s.BorderColor(nWhite(0.1)), ui.Animate(nCard),
		s.Hover(s.BorderColor(nWhite(0.45))), s.Checked(s.BorderWidth(2), s.BorderColor(nWhite(1))), a.nPress(0.95),
	).Children(func() {
		ui.Show(chosen, func() { ui.Icon(iconCheck).Style(s.Width(11), s.Height(11), words) })
		ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.SingleLine(true), words)
	})
}

// nChoiceRows lays n choices out three to a row, each as choice has it.
func nChoiceRows(n int, choice func(i int)) {
	ui.Column().Style(s.Gap(7), s.Padding(8)).Children(func() {
		for row := 0; row < n; row += 3 {
			ui.Row().Style(s.Gap(7)).Children(func() {
				for i := row; i < row+3; i++ {
					if i < n {
						choice(i)
					} else {
						ui.Box().Style(s.Grow(1), s.Basis(0))
					}
				}
			})
		}
	})
}

// deskStylePicks are the lyrics' styles, a capsule each.
func (a *app) deskStylePicks(l *live) {
	st := &a.settings
	nChoiceRows(len(deskStyles), func(i int) {
		d := deskStyles[i]
		chosen := func() bool { return st.DeskStyle == d.id || (st.DeskStyle == "" && d.id == "glass") }
		a.nChoice(l, d.label, chosen, a.deskPickFill(chosen), deskPickInk, func() {
			st.DeskStyle = d.id
			a.deskMoreSet(false)
		})
	})
}

// inkOn returns the color words read in on c.
func inkOn(c s.Color) s.Color {
	if luminance(c) > 0.5 {
		return s.RGBA(18, 18, 22, 0.88)
	}
	return white
}

// ownColor is the listener's own color, as the picker has it.
func (m *deskMore) ownColor() s.Color { return deskHSV(m.h, m.sat, m.val) }

// deskSwatches are the colors the lyrics can light in, each a capsule of
// itself with its name in it, three to a row, and the picker of one's own
// under them while it is open.
func (a *app) deskSwatches(l *live) {
	st, m := &a.settings, &a.desk.more
	type swatch struct {
		id, label string
		color     func() s.Color
		light     float32 // how much lighter its end is
	}
	all := []swatch{
		// The cover's, as it changes from song to song.
		{"", "跟随封面", func() s.Color {
			if accent, ok := a.coverAccent(); ok {
				return accent
			}
			return a.pal.accent
		}, 0.35},
		{"accent", "主题色", func() s.Color { return a.pal.accent }, 0},
	}
	for _, d := range deskColors {
		all = append(all, swatch{d.id, d.label, func() s.Color { return d.color }, 0})
	}
	all = append(all, swatch{"custom", "自定义", m.ownColor, 0.25})
	nChoiceRows(len(all), func(i int) {
		sw := all[i]
		fill := func() s.Attr {
			c := sw.color()
			if sw.light == 0 {
				return s.Background(c)
			}
			return ui.GradientFill(ui.LinearGradient{From: c, To: c.Mix(white, sw.light), Angle: 90})
		}
		ink := func() s.Color { return inkOn(sw.color()) }
		if sw.id == "custom" {
			a.nChoice(l, sw.label, func() bool { return strings.HasPrefix(st.DeskColor, "#") }, fill, ink, func() {
				m.pick = !m.pick
				st.DeskColor = hexOf(m.ownColor())
				a.deskMoreSet(false)
			})
			return
		}
		a.nChoice(l, sw.label, func() bool { return st.DeskColor == sw.id }, fill, ink, func() {
			st.DeskColor = sw.id
			m.pick = false
			a.deskMoreSet(false)
		})
	})
	ui.Show(from(l, func() bool { return m.pick }), func() { a.deskColorPicker(l) })
}

// deskColorPicker picks a color of one's own, in the panel.
func (a *app) deskColorPicker(l *live) {
	st, m := &a.settings, &a.desk.more
	ui.Column().Style(
		s.Gap(12), s.Margin(0, 8, 8, 8), s.Padding(12), s.Radius(14), s.Background(s.RGBA(0, 0, 0, 0.2)),
		s.BorderWidth(1), s.BorderColor(nWhite(0.06)),
	).Children(func() {
		colorPicker(l, colorPick{
			h: &m.h, sat: &m.sat, val: &m.val, tall: 150,
			label: nWhite(0.45), text: nWhite(1), field: nWhite(0.07), line: nWhite(0.08), lit: nWhite(0.5),
			held: func(ev ui.PointerEvent) bool {
				a.deskDragged(ev)
				return m.dragging
			},
			picked: func(typed bool) {
				st.DeskColor = hexOf(m.ownColor())
				if typed {
					a.deskMoreSet(false)
				} else {
					a.deskMoreShow()
				}
			},
		})
	})
}

// deskFontSelect is the desktop lyrics' font: a select showing the font
// chosen in itself, that opens a search and a list of the fonts on offer
// and the system's, each in itself.
func (a *app) deskFontSelect(l *live) {
	st, m := &a.settings, &a.desk.more
	open := from(l, func() bool { return m.fonts })
	label := from(l, func() string {
		switch st.DeskFont {
		case "":
			return "跟随歌词字体"
		case deskDefaultFont:
			return "默认"
		}
		return fontOf(st.DeskFont).label
	})
	family := s.Font(from(l, func() string {
		if st.DeskFont != "" {
			return familyOf(st.DeskFont)
		}
		return a.lyricFamily()
	}))
	turn := ui.AnimateTo(func() float32 {
		if open() {
			return 180
		}
		return 0
	}, ui.Animation{Duration: 200 * time.Millisecond})
	ui.Column().Style(s.Padding(6), s.Gap(6)).Children(func() {
		ui.ButtonBase().Label("桌面歌词字体").Expanded(open).OnClick(func() {
			if m.fonts = !m.fonts; m.fonts && m.names == nil {
				m.names = systemFontNames()
			}
			l.changed()
		}).Style(
			s.Height(44), s.PaddingX(14), s.Gap(10), s.Radius(14), s.Align(s.Center), s.Justify(s.Start),
			s.Background(nWhite(0.06)), s.BorderWidth(1), s.BorderColor(nWhite(0.08)), ui.Animate(nHover),
			s.Hover(s.Background(nWhite(0.1))), s.When(open, s.Background(nWhite(0.1))),
		).Children(func() {
			ui.Text("Aa").Style(family, s.FontSize(15), s.FontWeight(s.Bold), s.Width(26), s.Shrink(0),
				s.TextColor(from(l, func() s.Color { return a.deskLamp() })))
			ui.Text(label).Style(family, s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(nWhite(1)),
				s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
			ui.Icon(iconDown).Style(s.Width(12), s.Height(12), s.TextColor(nWhite(0.6)), ui.LivePose(ui.AnimatedPose{Rotate: turn}))
		})
		ui.Show(open, func() { a.deskFontList(l) }, func() {
			ui.Text("只用于桌面歌词，不影响播放页").Style(s.FontSize(11), s.TextColor(nWhite(0.42)), s.Margin(0, 4))
		})
	})
}

// A deskFontItem is a font of the list: a heading, or a font to choose.
type deskFontItem struct {
	id, label, family, heading string
	note                       string // said after the label (fontNote)
}

// deskFontItems are the fonts that query finds: those on offer, then the
// system's, each under its heading.
func (a *app) deskFontItems(query string) []deskFontItem {
	query = strings.ToLower(strings.TrimSpace(query))
	finds := func(label string) bool { return strings.Contains(strings.ToLower(label), query) }
	var offered, system []deskFontItem
	if finds("跟随歌词字体") {
		offered = append(offered, deskFontItem{label: "跟随歌词字体", family: a.lyricFamily()})
	}
	for _, f := range a.fontChoices() {
		if !finds(f.label) {
			continue
		}
		it := deskFontItem{id: f.id, label: f.label, note: a.fontNote(f)}
		if f.id == "" {
			it.id = deskDefaultFont
		}
		if f.id == "" || a.fontsLoaded[f.id] || (len(f.files) == 0 && f.imported == "") {
			it.family = familyOf(f.id)
		}
		offered = append(offered, it)
	}
	for _, name := range a.desk.more.names {
		if finds(name) {
			system = append(system, deskFontItem{id: systemFontPrefix + name, label: name, family: name})
		}
	}
	var items []deskFontItem
	if len(offered) > 0 {
		items = append(append(items, deskFontItem{heading: "常用"}), offered...)
	}
	if len(system) > 0 {
		items = append(append(items, deskFontItem{heading: fmt.Sprintf("本机字体（%d）", len(system))}), system...)
	}
	return items
}

// deskFontList is a search over the list of fonts it finds, only those in
// view made, each drawn in its own font, which the system loads the first
// time.
func (a *app) deskFontList(l *live) {
	query := ui.NewSignal("")
	items := ui.NewMemoFunc(from(l, func() []deskFontItem { return a.deskFontItems(query.Get()) }), slices.Equal)
	lamp := func(alpha float32) func() s.Color {
		return from(l, func() s.Color { return a.deskLamp().Alpha(alpha) })
	}
	typing := ui.NewSignal(false)
	ui.Row().Style(
		s.Height(34), s.PaddingX(10), s.Gap(7), s.Radius(8), s.Align(s.Center), s.Background(nWhite(0.07)), s.BorderWidth(1),
		s.BorderColor(func() s.Color {
			if typing.Get() {
				return lamp(0.7)()
			}
			return nWhite(0.08)
		}),
	).Children(func() {
		ui.Icon(iconSearch).Style(s.Width(13), s.Height(13), s.TextColor(nWhite(0.5)))
		ui.TextInputBase(query).Placeholder("搜索字体").Label("搜索字体").AutoFocus().OnFocus(typing.Set).
			Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.TextColor(nWhite(1)))
		ui.Show(func() bool { return query.Get() != "" }, func() {
			ui.ButtonBase().Label("清除搜索").OnClick(func() { query.Set("") }).Style(
				s.Width(20), s.Height(20), s.Radius(999), s.Align(s.Center), s.Justify(s.Center), s.TextColor(nWhite(0.6)),
				ui.Animate(nHover), s.Background(nWhite(0)), s.Hover(s.Background(nWhite(0.1)), s.TextColor(nWhite(1))),
			).Children(func() { ui.Icon(iconX).Style(s.Width(10), s.Height(10)) })
		})
	})
	ui.Column().Style(s.Height(240), s.Shrink(0), s.Radius(14), s.Overflow(s.Clip), s.Background(s.RGBA(0, 0, 0, 0.16))).Children(func() {
		ui.Show(func() bool { return len(items.Get()) > 0 }, func() {
			key := func(it deskFontItem) string { return it.heading + "/" + it.id + "/" + it.label }
			list := ui.List(items, key, func(it deskFontItem, _ ui.ListRow) { a.deskFontRowOf(l, it, lamp) })
			list.RowHeight(deskFontRow).Style(s.Grow(1), s.Padding(4))
			slimBar(list.Element, 0, 6, 6)
			ui.Watch(query.Get, func(_, _ string) { list.ScrollTo(0, s.Start) })
		}, func() {
			ui.Text("没有找到匹配的字体").Style(s.FontSize(12), s.TextColor(nWhite(0.45)), s.Margin(20, 16))
		})
	})
}

// deskFontRowOf is a row of the list of fonts.
func (a *app) deskFontRowOf(l *live, it deskFontItem, lamp func(float32) func() s.Color) {
	st := &a.settings
	if it.heading != "" {
		ui.Row().Style(s.Height(deskFontRow), s.PaddingX(10), s.PaddingBottom(6), s.Align(s.End)).Children(func() {
			ui.Text(it.heading).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(nWhite(0.42)))
		})
		return
	}
	chosen := from(l, func() bool { return st.DeskFont == it.id })
	ui.ButtonBase().Label(it.label).Checked(chosen).OnClick(func() {
		st.DeskFont = it.id
		a.loadFont()
		a.deskMoreSet(false)
	}).Style(
		s.Width(s.Fill), s.Height(deskFontRow), s.PaddingX(10), s.Gap(8), s.Radius(8), s.Align(s.Center), s.Justify(s.Start),
		ui.Animate(nHover), s.Dynamic(from(l, func() s.Attr {
			if chosen() {
				return s.Background(lamp(0.18)())
			}
			return s.Of(s.Background(nWhite(0)), s.Hover(s.Background(nWhite(0.07))))
		})),
	).Children(func() {
		name := ui.Text(it.label).Style(s.FontSize(13.5), s.TextColor(nWhite(0.92)), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
		if it.family != "" {
			name.Style(s.Font(it.family))
		}
		if it.note != "" {
			ui.Text(it.note).Style(s.FontSize(11), s.TextColor(nWhite(0.45)), s.Shrink(0), s.SingleLine(true))
		}
		ui.Show(chosen, func() { ui.Icon(iconCheck).Style(s.Width(12), s.Height(12), s.TextColor(lamp(1))) })
	})
}

// toHSVKeep is toHSV, keeping hue h where c is grey and has none.
func toHSVKeep(c s.Color, h float32) (float32, float32, float32) {
	nh, sat, v := toHSV(c)
	if sat == 0 {
		nh = h
	}
	return nh, sat, v
}
