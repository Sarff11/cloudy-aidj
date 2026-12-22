package app

import (
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The home page's sections under the calendar are the listener's to
// order, and to hide (#228): 今日为你推荐, 私人雷达, 官方榜单 and 推荐歌单.
// They are changed in the settings (首页与侧栏 → 首页 → 首页模块), as the
// sidebar's contents are. One shows at least.

// A homeSection is a section of the home page.
type homeSection struct {
	id, label string
	icon      *ui.SVG
}

// homeSections are the sections, in the order the page has them unless the
// listener chose another.
var homeSections = []homeSection{
	{id: "daily", label: "今日为你推荐", icon: iconSparkles},
	{id: "radar", label: "私人雷达", icon: iconRadar},
	{id: "charts", label: "官方榜单", icon: iconCharts},
	{id: "playlists", label: "推荐歌单", icon: iconNote},
}

// homeSectionOf returns the section of id.
func homeSectionOf(id string) (homeSection, bool) {
	for _, sec := range homeSections {
		if sec.id == id {
			return sec, true
		}
	}
	return homeSection{}, false
}

// homeOrder returns the ids of all the sections in the order the listener
// chose, those unknown dropped and those it never knew of (added since)
// where they come by default, after the one before them.
func (s settings) homeOrder() []string {
	var out []string
	for _, id := range s.HomeOrder {
		if _, ok := homeSectionOf(id); ok && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	for i, sec := range homeSections {
		if slices.Contains(out, sec.id) {
			continue
		}
		at := 0
		if i > 0 {
			at = slices.Index(out, homeSections[i-1].id) + 1
		}
		out = slices.Insert(out, at, sec.id)
	}
	return out
}

// homeOn reports whether the home page shows id: all show when the
// settings would hide every one.
func (s settings) homeOn(id string) bool {
	if !slices.Contains(s.HomeHidden, id) {
		return true
	}
	for _, sec := range homeSections {
		if !slices.Contains(s.HomeHidden, sec.id) {
			return false
		}
	}
	return true
}

// homeShown is how many sections the page shows.
func (s settings) homeShown() int {
	n := 0
	for _, sec := range homeSections {
		if s.homeOn(sec.id) {
			n++
		}
	}
	return n
}

// homeDefault reports whether the sections are as they were at first.
func (s settings) homeDefault() bool {
	for i, id := range s.homeOrder() {
		if id != homeSections[i].id || !s.homeOn(id) {
			return false
		}
	}
	return true
}

// setHomeShown shows id on the home page, or hides it: never the last one.
func (a *app) setHomeShown(id string, on bool) {
	s := &a.settings
	if !on && s.homeOn(id) && s.homeShown() <= 1 {
		return
	}
	s.HomeHidden = slices.DeleteFunc(slices.Clone(s.HomeHidden), func(x string) bool { return x == id })
	if !on {
		s.HomeHidden = append(s.HomeHidden, id)
	}
	a.changed()
}

// homeReorder keeps shown, the ids of the sections shown, as their order,
// those hidden where they were.
func (a *app) homeReorder(shown []string) {
	order := a.settings.homeOrder()
	k := 0
	for i, id := range order {
		if a.settings.homeOn(id) && k < len(shown) {
			order[i] = shown[k]
			k++
		}
	}
	a.settings.HomeOrder = order
	a.changed()
}

// resetHome puts the sections back as they were at first.
func (a *app) resetHome() {
	a.settings.HomeOrder, a.settings.HomeHidden = nil, nil
	a.changed()
}

// homeSummary names what the home page shows: its sections in order, and
// how many are hidden.
func (a *app) homeSummary() string {
	var shown []string
	hidden := 0
	for _, id := range a.settings.homeOrder() {
		sec, _ := homeSectionOf(id)
		if a.settings.homeOn(id) {
			shown = append(shown, sec.label)
		} else {
			hidden++
		}
	}
	text := strings.Join(shown, "、")
	if hidden > 0 {
		text += "（隐藏了 " + strconv.Itoa(hidden) + " 个）"
	}
	return text
}

// homeSettings is the sections' row in the settings, whose button opens
// the list of them under it, as the sidebar's does.
func (a *app) homeSettings(k *settingsKit) {
	open := func() bool { return a.homeDrawer }
	settingsBy(k, a.homeSummary, func(k *settingsKit) {
		k.opens("home-manage", managing(open, "首页模块"), "首页模块", a.homeSummary(), open, func() { a.homeDrawer = !a.homeDrawer })
	})
	if k.probe {
		return
	}
	drawer(open, func() {
		ui.Column().Style(s.Padding(0, 20, 16, 20)).Children(func() { a.homeManager(k.ink) })
	})
}

// homeManager is the home page's sections: those shown, in their order,
// each dragged by its row to a new place, the others making room, each
// with a button that hides it but the last; those hidden after, each with
// a button that shows it again; and, changed, a button that puts them
// back as they were. As the sidebar's (sideManager).
func (a *app) homeManager(ink paneInk) {
	set := &a.settings
	listed := func(on bool) []string {
		var out []string
		for _, id := range set.homeOrder() {
			if set.homeOn(id) == on {
				out = append(out, id)
			}
		}
		return out
	}
	shown := func() []string { return listed(true) }
	hidden := func() []string { return listed(false) }
	words := func(sec homeSection) {
		ui.Icon(sec.icon).Style(square(16), s.TextColor(ink.muted), s.NoShrink(true))
		ui.Text(sec.label).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(ink.text), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
	}
	const rowH, rowGap = float32(44), float32(6)
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Row().Style(s.Align(s.Center)).Children(func() {
			sortCaption("显示中 · 拖动调整顺序，从上到下就是首页的顺序", ink).Style(s.Grow(1), s.Shrink(1), s.MinWidth(0))
			when(func() bool { return !set.homeDefault() }, func() {
				reset := ui.ButtonBase().Key("home-reset").Style(s.Padding(4, 8), s.Radius(8), s.Margin(10, 0, 4, 0)).FocusRing(false).Label("恢复默认")
				// A text action, in the accent as the settings' are (k.button).
				over := hovering(reset)
				fg := inkTo(func() s.Color {
					if over.Get() {
						return a.pal.accent.Mix(ink.text, 0.25)
					}
					return a.pal.accent
				}, motionHover)
				reset.OnClick(a.resetHome)
				reset.Children(func() {
					ui.Text("恢复默认").Style(s.FontSize(12), s.FontWeight(600), s.TextColor(fg.Get))
				})
			})
		})
		var ids []string
		for _, sec := range homeSections {
			ids = append(ids, sec.id)
		}
		a.sortRows(sortList{
			d: &a.homeSort, ids: ids, shown: shown, rowH: rowH, rowGap: rowGap, ink: ink, reorder: a.homeReorder,
			label: func(id string) string { sec, _ := homeSectionOf(id); return sec.label },
			body: func(id string) {
				sec, _ := homeSectionOf(id)
				words(sec)
				by(func() bool { return len(shown()) <= 1 }, func(last bool) {
					hide := iconButton(iconEyeOff, 16, ink.muted, "隐藏 "+sec.label).Key("hide").Disabled(last)
					if last {
						hide.Tooltip("至少保留一个模块").Style(s.Opacity(0.35))
					}
					hide.OnClick(func() { a.setHomeShown(id, false) })
				})
			},
		})
		by(func() string { return strings.Join(hidden(), " ") }, func(string) {
			list := hidden()
			if len(list) == 0 {
				return
			}
			sortCaption("已隐藏", ink)
			for _, id := range list {
				sec, _ := homeSectionOf(id)
				ui.Row().Key(id).Style(s.Height(rowH), s.Gap(10), s.Padding(6, 8, 6, 8), s.Radius(14), s.Background(ink.hover), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(14), s.Height(20), s.NoShrink(true))
					words(sec)
					settingButton(ink, "显示", iconPlus, false, false).Key("show").Label("显示 " + sec.label).OnClick(func() { a.setHomeShown(id, true) })
				})
			}
		})
	})
}
