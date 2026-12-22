package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/legacy/ui"
	s "github.com/egoist/mygo/style"
	nui "github.com/egoist/mygo/ui"
)

// The more panel's choices: the style, the color, a color of one's own,
// and the font.

// nChoice is a capsule among choices, filled as fill has it, its label in
// ink; chosen, ringed and checked.
func (a *app) nChoice(l *live, label string, chosen func() bool, fill func() s.Attr, ink func() ui.Color, do func()) {
	chosen = from(l, chosen)
	words := s.TextColor(from(l, func() s.Color { return nc(ink()) }))
	nui.ButtonBase().Label(label).Role(nui.RoleRadio).Checked(chosen).OnClick(do).Style(
		s.Height(32), s.Grow(1), s.Basis(0), s.PaddingX(0), s.Radius(999), s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
		s.Dynamic(from(l, fill)), s.BorderWidth(1), s.BorderColor(nWhite(0.1)), nui.Animate(nCard),
		s.Hover(s.BorderColor(nWhite(0.45))), s.Checked(s.BorderWidth(2), s.BorderColor(nWhite(1))), a.nPress(0.95),
	).Children(func() {
		nui.Show(chosen, func() { nui.Icon(nIcon(iconCheck)).Style(s.Width(11), s.Height(11), words) })
		nui.Text(label).Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.SingleLine(true), words)
	})
}

// nChoiceRows lays n choices out three to a row, each as choice has it.
func nChoiceRows(n int, choice func(i int)) {
	nui.Column().Style(s.Gap(7), s.Padding(8)).Children(func() {
		for row := 0; row < n; row += 3 {
			nui.Row().Style(s.Gap(7)).Children(func() {
				for i := row; i < row+3; i++ {
					if i < n {
						choice(i)
					} else {
						nui.Box().Style(s.Grow(1), s.Basis(0))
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
func inkOn(c ui.Color) ui.Color {
	if luminance(c) > 0.5 {
		return ui.RGBA(18, 18, 22, 0.88)
	}
	return white
}

// ownColor is the listener's own color, as the picker has it.
func (m *deskMore) ownColor() ui.Color { return deskHSV(m.h, m.sat, m.val) }

// deskSwatches are the colors the lyrics can light in, each a capsule of
// itself with its name in it, three to a row, and the picker of one's own
// under them while it is open.
func (a *app) deskSwatches(l *live) {
	st, m := &a.settings, &a.desk.more
	type swatch struct {
		id, label string
		color     func() ui.Color
		light     float32 // how much lighter its end is
	}
	all := []swatch{
		// The cover's, as it changes from song to song.
		{"", "跟随封面", func() ui.Color {
			if accent, ok := a.coverAccent(); ok {
				return accent
			}
			return a.pal.accent
		}, 0.35},
		{"accent", "主题色", func() ui.Color { return a.pal.accent }, 0},
	}
	for _, d := range deskColors {
		all = append(all, swatch{d.id, d.label, func() ui.Color { return d.color }, 0})
	}
	all = append(all, swatch{"custom", "自定义", m.ownColor, 0.25})
	nChoiceRows(len(all), func(i int) {
		sw := all[i]
		fill := func() s.Attr {
			c := sw.color()
			if sw.light == 0 {
				return s.Background(nc(c))
			}
			return nui.GradientFill(nui.LinearGradient{From: nc(c), To: nc(c.Mix(white, sw.light)), Angle: 90})
		}
		ink := func() ui.Color { return inkOn(sw.color()) }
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
	nui.Show(from(l, func() bool { return m.pick }), func() { a.deskColorPicker(l) })
}

// deskColorPicker picks a color of one's own, as the pickers everyone knows
// do: its saturation across and brightness up a square of its hue, its hue
// on a rainbow under it, and the color with its hex and its red, green and
// blue, each to type.
func (a *app) deskColorPicker(l *live) {
	st, m := &a.settings, &a.desk.more
	knob := func(p *nui.Painter, x, y, r float32, fill ui.Color) {
		p.Fill(nui.Rect{X: x - r - 1, Y: y - r + 0.5, W: 2*r + 2, H: 2*r + 2}, s.RGBA(0, 0, 0, 0.28), r+1)
		k := nui.Rect{X: x - r, Y: y - r, W: 2 * r, H: 2 * r}
		p.Fill(k, nc(fill), r)
		p.Border(k, nWhite(1), 2.5, r)
	}
	// drag has e set the color while the pointer is down on it: where it is
	// across and down it, each 0 to 1.
	drag := func(e nui.Element, set func(x, y float32)) {
		e.OnPointer(func(ev nui.PointerEvent) {
			a.deskDragged(ev)
			r := e.LayoutBounds()
			if !m.dragging || r.W <= 0 || r.H <= 0 {
				return
			}
			set(clamp01(ev.X/r.W), clamp01(ev.Y/r.H))
			st.DeskColor = hexOf(m.ownColor())
			a.deskMoreShow()
		})
	}
	nui.Column().Style(
		s.Gap(12), s.Margin(0, 8, 8, 8), s.Padding(12), s.Radius(14), s.Background(s.RGBA(0, 0, 0, 0.2)),
		s.BorderWidth(1), s.BorderColor(nWhite(0.06)),
	).Children(func() {
		// The square: white into the hue across, all into black down.
		sq := nui.Box().Style(s.Height(150), s.Cursor(s.CursorCrosshair))
		drag(sq, func(x, y float32) { m.sat, m.val = x, 1-y })
		sq.Draw(func(p *nui.Painter, r nui.Rect) {
			p.Fill(r, nc(deskHSV(m.h, 1, 1)), 10)
			p.FillGradient(r, nui.LinearGradient{From: nWhite(1), To: nWhite(0), Angle: 90}, 10)
			p.FillGradient(r, nui.LinearGradient{From: s.RGBA(0, 0, 0, 0), To: s.RGBA(0, 0, 0, 1), Angle: 180}, 10)
			knob(p, r.X+m.sat*r.W, r.Y+(1-m.val)*r.H, 8, m.ownColor())
		})
		// The hue, a rainbow around the wheel.
		bar := nui.Box().Style(s.Height(18), s.Cursor(s.CursorPointer))
		drag(bar, func(x, _ float32) { m.h = min(x, 0.999) })
		rainbow := make([]nui.GradientStop, 7)
		for i := range rainbow {
			rainbow[i] = nui.GradientStop{Color: nc(deskHSV(float32(i)/6, 1, 1)), At: float32(i) / 6}
		}
		bar.Draw(func(p *nui.Painter, r nui.Rect) {
			strip := nui.Rect{X: r.X, Y: r.Y + 3, W: r.W, H: r.H - 6}
			p.FillGradient(strip, nui.LinearGradient{Stops: rainbow, Angle: 90}, strip.H/2)
			p.Border(strip, nWhite(0.12), 1, strip.H/2)
			knob(p, r.X+m.h*r.W, r.Y+r.H/2, 9, deskHSV(m.h, 1, 1))
		})
		nui.Watch(from(l, func() [3]float32 { return [3]float32{m.h, m.sat, m.val} }), func(_, _ [3]float32) {
			sq.Repaint()
			bar.Repaint()
		})
		// The color, and its numbers to type.
		nui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
			nui.Box().Style(
				s.Width(30), s.Height(30), s.Radius(8), s.Shrink(0), s.BorderWidth(1), s.BorderColor(nWhite(0.25)),
				s.Background(from(l, func() s.Color { return nc(m.ownColor()) })),
			)
			a.deskColorFields(l)
		})
	})
}

// deskColorFields are the picker's color to type: its hex, and its red,
// green and blue. They show the color while none of them has the keyboard.
func (a *app) deskColorFields(l *live) {
	st, m := &a.settings, &a.desk.more
	set := func(c ui.Color) {
		m.h, m.sat, m.val = toHSVKeep(c, m.h)
		st.DeskColor = hexOf(m.ownColor())
		a.deskMoreSet(false)
	}
	fields := []struct {
		name  string
		grow  float32
		show  func(c ui.Color) string
		typed func(v string)
	}{
		{"HEX", 2.2, func(c ui.Color) string { return strings.TrimPrefix(hexOf(c), "#") }, func(v string) {
			if c, ok := deskColorOf("#" + strings.TrimPrefix(v, "#")); ok {
				set(c)
			}
		}},
		{"R", 1, func(c ui.Color) string { return strconv.Itoa(int(c.R)) }, func(v string) {
			if n, err := strconv.ParseUint(v, 10, 8); err == nil {
				c := m.ownColor()
				c.R = uint8(n)
				set(c)
			}
		}},
		{"G", 1, func(c ui.Color) string { return strconv.Itoa(int(c.G)) }, func(v string) {
			if n, err := strconv.ParseUint(v, 10, 8); err == nil {
				c := m.ownColor()
				c.G = uint8(n)
				set(c)
			}
		}},
		{"B", 1, func(c ui.Color) string { return strconv.Itoa(int(c.B)) }, func(v string) {
			if n, err := strconv.ParseUint(v, 10, 8); err == nil {
				c := m.ownColor()
				c.B = uint8(n)
				set(c)
			}
		}},
	}
	typing := nui.NewSignal(-1) // the field with the keyboard
	for i, f := range fields {
		text := nui.NewSignal("")
		nui.Effect(func() {
			if l.rev.Get(); typing.Get() < 0 {
				text.Set(f.show(m.ownColor()))
			}
		})
		nui.Column().Style(s.Grow(f.grow), s.Basis(0), s.MinWidth(0), s.Gap(4)).Children(func() {
			nui.Text(f.name).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(nWhite(0.45)), s.TextAlign(s.Center))
			in := nui.TextInputBase(text).OnChange(func() { f.typed(strings.TrimSpace(text.Peek())) })
			in.Label(f.name).OnFocus(func(on bool) {
				if on {
					typing.Set(i)
				} else if typing.Peek() == i {
					typing.Set(-1)
				}
			}).Style(
				s.Height(30), s.PaddingX(6), s.Radius(8), s.MinWidth(0), s.FontSize(12.5), s.TextColor(nWhite(1)), s.TextAlign(s.Center),
				s.Background(nWhite(0.07)), s.BorderWidth(1), s.BorderColor(nWhite(0.08)), s.Focused(s.BorderColor(nWhite(0.5))),
			)
		})
	}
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
		return a.nLyricFamily()
	}))
	turn := nui.AnimateTo(func() float32 {
		if open() {
			return 180
		}
		return 0
	}, nui.Animation{Duration: 200 * time.Millisecond})
	nui.Column().Style(s.Padding(6), s.Gap(6)).Children(func() {
		nui.ButtonBase().Label("桌面歌词字体").Expanded(open).OnClick(func() {
			if m.fonts = !m.fonts; m.fonts && m.names == nil {
				m.names = systemFontNames()
			}
			l.changed()
		}).Style(
			s.Height(44), s.PaddingX(14), s.Gap(10), s.Radius(14), s.Align(s.Center), s.Justify(s.Start),
			s.Background(nWhite(0.06)), s.BorderWidth(1), s.BorderColor(nWhite(0.08)), nui.Animate(nHover),
			s.Hover(s.Background(nWhite(0.1))), s.When(open, s.Background(nWhite(0.1))),
		).Children(func() {
			nui.Text("Aa").Style(family, s.FontSize(15), s.FontWeight(s.Bold), s.Width(26), s.Shrink(0),
				s.TextColor(from(l, func() s.Color { return nc(a.deskLamp()) })))
			nui.Text(label).Style(family, s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(nWhite(1)),
				s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
			nui.Icon(nIcon(iconDown)).Style(s.Width(12), s.Height(12), s.TextColor(nWhite(0.6)), nui.LivePose(nui.AnimatedPose{Rotate: turn}))
		})
		nui.Show(open, func() { a.deskFontList(l) }, func() {
			nui.Text("只用于桌面歌词，不影响播放页").Style(s.FontSize(11), s.TextColor(nWhite(0.42)), s.Margin(0, 4))
		})
	})
}

// A deskFontItem is a font of the list: a heading, or a font to choose.
type deskFontItem struct {
	id, label, family, heading string
}

// deskFontItems are the fonts that query finds: those on offer, then the
// system's, each under its heading.
func (a *app) deskFontItems(query string) []deskFontItem {
	query = strings.ToLower(strings.TrimSpace(query))
	finds := func(label string) bool { return strings.Contains(strings.ToLower(label), query) }
	var offered, system []deskFontItem
	if finds("跟随歌词字体") {
		offered = append(offered, deskFontItem{label: "跟随歌词字体", family: a.nLyricFamily()})
	}
	for _, f := range a.fontChoices() {
		if !finds(f.label) {
			continue
		}
		it := deskFontItem{id: f.id, label: f.label}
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
	query := nui.NewSignal("")
	items := nui.NewMemoFunc(from(l, func() []deskFontItem { return a.deskFontItems(query.Get()) }), slices.Equal)
	lamp := func(alpha float32) func() s.Color {
		return from(l, func() s.Color { return nc(a.deskLamp().Alpha(alpha)) })
	}
	typing := nui.NewSignal(false)
	nui.Row().Style(
		s.Height(34), s.PaddingX(10), s.Gap(7), s.Radius(8), s.Align(s.Center), s.Background(nWhite(0.07)), s.BorderWidth(1),
		s.BorderColor(func() s.Color {
			if typing.Get() {
				return lamp(0.7)()
			}
			return nWhite(0.08)
		}),
	).Children(func() {
		nui.Icon(nIcon(iconSearch)).Style(s.Width(13), s.Height(13), s.TextColor(nWhite(0.5)))
		nui.TextInputBase(query).Placeholder("搜索字体").Label("搜索字体").AutoFocus().OnFocus(typing.Set).
			Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.TextColor(nWhite(1)))
		nui.Show(func() bool { return query.Get() != "" }, func() {
			nui.ButtonBase().Label("清除搜索").OnClick(func() { query.Set("") }).Style(
				s.Width(20), s.Height(20), s.Radius(999), s.Align(s.Center), s.Justify(s.Center), s.TextColor(nWhite(0.6)),
				nui.Animate(nHover), s.Background(nWhite(0)), s.Hover(s.Background(nWhite(0.1)), s.TextColor(nWhite(1))),
			).Children(func() { nui.Icon(nIcon(iconX)).Style(s.Width(10), s.Height(10)) })
		})
	})
	nui.Column().Style(s.Height(240), s.Shrink(0), s.Radius(14), s.Overflow(s.Clip), s.Background(s.RGBA(0, 0, 0, 0.16))).Children(func() {
		nui.Show(func() bool { return len(items.Get()) > 0 }, func() {
			key := func(it deskFontItem) string { return it.heading + "/" + it.id + "/" + it.label }
			list := nui.List(items, key, func(it deskFontItem, _ nui.ListRow) { a.deskFontRowOf(l, it, lamp) })
			list.RowHeight(deskFontRow).Style(s.Grow(1), s.Padding(4))
			nui.Watch(query.Get, func(_, _ string) { list.ScrollTo(0, s.Start) })
		}, func() {
			nui.Text("没有找到匹配的字体").Style(s.FontSize(12), s.TextColor(nWhite(0.45)), s.Margin(20, 16))
		})
	})
}

// deskFontRowOf is a row of the list of fonts.
func (a *app) deskFontRowOf(l *live, it deskFontItem, lamp func(float32) func() s.Color) {
	st := &a.settings
	if it.heading != "" {
		nui.Row().Style(s.Height(deskFontRow), s.PaddingX(10), s.PaddingBottom(6), s.Align(s.End)).Children(func() {
			nui.Text(it.heading).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(nWhite(0.42)))
		})
		return
	}
	chosen := from(l, func() bool { return st.DeskFont == it.id })
	nui.ButtonBase().Label(it.label).Checked(chosen).OnClick(func() {
		if f := fontOf(it.id); f.id != "" {
			a.loadFontOf(f.id)
		}
		st.DeskFont = it.id
		a.deskMoreSet(false)
	}).Style(
		s.Width(s.Fill), s.Height(deskFontRow), s.PaddingX(10), s.Gap(8), s.Radius(8), s.Align(s.Center), s.Justify(s.Start),
		nui.Animate(nHover), s.Dynamic(from(l, func() s.Attr {
			if chosen() {
				return s.Background(lamp(0.18)())
			}
			return s.Of(s.Background(nWhite(0)), s.Hover(s.Background(nWhite(0.07))))
		})),
	).Children(func() {
		name := nui.Text(it.label).Style(s.FontSize(13.5), s.TextColor(nWhite(0.92)), s.Grow(1), s.Shrink(1), s.MinWidth(0), s.SingleLine(true))
		if it.family != "" {
			name.Style(s.Font(it.family))
		}
		nui.Show(chosen, func() { nui.Icon(nIcon(iconCheck)).Style(s.Width(12), s.Height(12), s.TextColor(lamp(1))) })
	})
}

// toHSVKeep is toHSV, keeping hue h where c is grey and has none.
func toHSVKeep(c ui.Color, h float32) (float32, float32, float32) {
	nh, sat, v := toHSV(c)
	if sat == 0 {
		nh = h
	}
	return nh, sat, v
}
