package app

import (
	"math"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// What the sidebar lists is the listener's to choose: which of its entries
// and its groups of playlists show, in what order, and which groups start
// folded (viewers asked to hide 播客 or 云盘, and to fold 我的歌单, 1.3.x).
// 为你推荐 always shows, where the app starts. They are changed from the
// settings (首页与侧栏 → 侧边栏), or from the sidebar's own menu: a right
// press on an entry, a group's title, or nothing.

// A sideItem is an entry of the sidebar, or a group of playlists in it.
type sideItem struct {
	id, label string
	icon      *ui.SVG
	group     bool // a group of playlists, under a title that folds it
	fixed     bool // always shown
}

// sideItems are what the sidebar can list, in the order it lists them
// unless the listener chose another.
var sideItems = []sideItem{
	{id: "home", label: "为你推荐", icon: iconHome, fixed: true},
	{id: "fm", label: "私人 FM", icon: iconRadio},
	{id: "charts", label: "排行榜", icon: iconCharts},
	{id: "podcasts", label: "播客", icon: iconPodcast},
	{id: "downloads", label: "下载歌曲", icon: iconDownload},
	{id: "local", label: "本地音乐", icon: iconLibrary},
	{id: "recent", label: "最近播放", icon: iconHistory},
	{id: "cloud", label: "我的音乐云盘", icon: iconCloud},
	{id: "mine", label: "我的歌单", icon: iconNote, group: true},
	{id: "saved", label: "收藏的歌单", icon: iconNote, group: true},
	{id: "albums", label: "我的专辑", icon: iconAlbum, group: true},
}

// sideItemOf returns the item of id.
func sideItemOf(id string) (sideItem, bool) {
	for _, it := range sideItems {
		if it.id == id {
			return it, true
		}
	}
	return sideItem{}, false
}

// sideOrder returns the ids of all the sidebar's items in the order the
// listener chose, those it never knew of (added since) where they come
// by default, after the one before them.
func (s settings) sideOrder() []string {
	var out []string
	for _, id := range s.SideOrder {
		if _, ok := sideItemOf(id); ok && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	for i, it := range sideItems {
		if slices.Contains(out, it.id) {
			continue
		}
		at := 0
		if i > 0 {
			at = slices.Index(out, sideItems[i-1].id) + 1
		}
		out = slices.Insert(out, at, it.id)
	}
	return out
}

// sideOn reports whether the sidebar shows id.
func (s settings) sideOn(id string) bool {
	if it, ok := sideItemOf(id); ok && it.fixed {
		return true
	}
	return !slices.Contains(s.SideHidden, id)
}

// sideFolded reports whether the group id starts folded.
func (s settings) sideFolded(id string) bool { return slices.Contains(s.SideFolded, id) }

// sideFold folds the groups as the settings start them.
func (a *app) sideFold() {
	s := &a.settings
	a.mineCollapsed, a.savedCollapsed, a.albumsCollapsed = s.sideFolded("mine"), s.sideFolded("saved"), s.sideFolded("albums")
}

// setSideShown shows id in the sidebar, or hides it.
func (a *app) setSideShown(id string, on bool) {
	s := &a.settings
	s.SideHidden = slices.DeleteFunc(slices.Clone(s.SideHidden), func(x string) bool { return x == id })
	if !on {
		if it, ok := sideItemOf(id); ok && it.fixed {
			return
		}
		s.SideHidden = append(s.SideHidden, id)
	}
	a.changed()
}

// setSideFolded has the group id start folded, or open; it folds or opens
// now too.
func (a *app) setSideFolded(id string, folded bool) {
	s := &a.settings
	s.SideFolded = slices.DeleteFunc(slices.Clone(s.SideFolded), func(x string) bool { return x == id })
	if folded {
		s.SideFolded = append(s.SideFolded, id)
	}
	switch id {
	case "mine":
		a.mineCollapsed = folded
	case "saved":
		a.savedCollapsed = folded
	case "albums":
		a.albumsCollapsed = folded
	}
	a.changed()
}

// sideReorder keeps shown, the ids of the items shown, as their order,
// those hidden where they were.
func (a *app) sideReorder(shown []string) {
	order := a.settings.sideOrder()
	k := 0
	for i, id := range order {
		if a.sideAvailable(id) && a.settings.sideOn(id) && k < len(shown) {
			order[i] = shown[k]
			k++
		}
	}
	a.settings.SideOrder = order
	a.changed()
}

// sideSearchID is the row of the search results in the sidebar's list: not
// an entry of its own, shown where the groups are while a search is open.
const sideSearchID = "\x00search"

// sideShownIDs are the ids the sidebar lists, in order: the entries and
// groups chosen, with the search results before the first group while
// there are some, or after them all when no group shows.
func (a *app) sideShownIDs() []string {
	var ids []string
	at := -1
	for _, id := range a.settings.sideOrder() {
		if !a.sideAvailable(id) || !a.settings.sideOn(id) {
			continue
		}
		if it, _ := sideItemOf(id); it.group && at < 0 {
			at = len(ids)
		}
		ids = append(ids, id)
	}
	if a.searched.query != "" && installedSource(a.searched.searchSource()) {
		if at < 0 {
			at = len(ids)
		}
		ids = slices.Insert(ids, at, sideSearchID)
	}
	return ids
}

// sideList lists the sidebar's entries and groups as the settings have
// them, each row kept by its id as the list changes: hiding or showing one
// leaves the others where they are, closing the gap or making room a little
// at a time (#779). With motion off they simply come and go.
func (a *app) sideList() {
	ui.For(now(a.sideShownIDs), func(id string) string { return id }, a.sideEntry)
}

// sideRowStyles is how a row of the sidebar comes and goes: it opens its
// room as it fades in, and closes it as it fades away, the rows after it
// moving along with it, on the curve a list's rows close a gap on (#304).
// With motion off it is there at once.
var sideRowStyles = [3]s.Attr{
	motionLite: s.Of(
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: rowLeaveLiteClose, Ease: nOutCubic}, Opacity: true, ExitDuration: rowLeaveLiteClose, ExitEase: nOutCubic}),
		s.Enter(s.Opacity(0), s.Collapse(true)),
		s.Exit(s.Opacity(0), s.Collapse(true)),
	),
	motionFull: s.Of(
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: rowLeaveClose, Ease: rowClose}, Opacity: true, Pose: true, ExitDuration: rowLeaveClose, ExitEase: rowClose}),
		s.Enter(s.Opacity(0), s.Scale(0.97), s.Collapse(true)),
		s.Exit(s.Opacity(0), s.Scale(0.97), s.Collapse(true)),
	),
}

// sideEntry is the row of id in the sidebar, coming and going with its
// motion: it fades in as it opens its room, and goes as the rows after it
// close up where it was.
func (a *app) sideEntry(id string) {
	row := ui.Column().Style(s.Width(s.Fill), s.Gap(4), s.Dynamic(now(func() s.Attr { return sideRowStyles[a.motion] })))
	row.Children(func() {
		if id == sideSearchID {
			by(func() route { return a.searched }, func(r route) { a.navItem(iconSearch, "搜索结果", r) })
			return
		}
		it, _ := sideItemOf(id)
		switch id {
		case "home":
			a.navItem(it.icon, it.label, route{page: pageHome})
		case "fm":
			a.navItem(it.icon, it.label, route{page: pageFM})
		case "charts":
			a.navItem(it.icon, it.label, route{page: pageCharts})
		case "podcasts":
			a.navItem(it.icon, it.label, route{page: pagePodcasts})
		case "downloads":
			a.navItem(it.icon, it.label, route{page: pageDownloads})
		case "local":
			a.navItem(it.icon, it.label, route{page: pageLocal})
		case "recent":
			a.navItem(it.icon, it.label, route{page: pageRecent})
		case "cloud":
			if a.profile != nil && accountExtensions().Cloud != nil {
				a.navItem(it.icon, it.label, route{page: pageCloud})
			}
		case "mine":
			a.myPlaylists(it.label, a.mine, true, &a.mineCollapsed)
		case "saved":
			a.myPlaylists(it.label, a.saved, false, &a.savedCollapsed)
		case "albums":
			a.myAlbumsSection()
		}
	})
}

// sideMenu is the menu a right press on the sidebar opens: over the entry
// or group label, if any, to hide it, or fold it by default; and to edit
// the sidebar.
func (a *app) sideMenu(label string) [][]menuAction {
	edit := menuAction{label: "编辑侧栏…", icon: iconSettings, do: a.editSidebar}
	var it sideItem
	for _, x := range sideItems {
		if x.label == label {
			it = x
		}
	}
	if it.id == "" {
		return [][]menuAction{{edit}}
	}
	var mine []menuAction
	if !it.fixed {
		id := it.id
		mine = append(mine, menuAction{label: "从侧栏隐藏「" + it.label + "」", icon: iconEyeOff, do: func() {
			a.setSideShown(id, false)
			a.toast = "已隐藏「" + it.label + "」，可在侧栏右键「编辑侧栏」里加回来"
		}})
	}
	if it.group {
		id, folded := it.id, a.settings.sideFolded(it.id)
		label, icon := "默认收起", iconUp
		if folded {
			label, icon = "默认展开", iconDown
		}
		mine = append(mine, menuAction{label: label, icon: icon, do: func() { a.setSideFolded(id, !folded) }})
	}
	if len(mine) == 0 {
		return [][]menuAction{{edit}}
	}
	return [][]menuAction{mine, {edit}}
}

// editSidebar opens the settings where the sidebar's contents are, their
// list open.
func (a *app) editSidebar() {
	a.sideDrawer, a.homePart = true, partSide
	a.openSettingsAt(settingsHome)
}

// sideSummary names what the sidebar shows, and how many are hidden.
func (a *app) sideSummary() string {
	var hidden []string
	for _, id := range a.settings.sideOrder() {
		if !a.sideAvailable(id) {
			continue
		}
		if !a.settings.sideOn(id) {
			it, _ := sideItemOf(id)
			hidden = append(hidden, it.label)
		}
	}
	if len(hidden) == 0 {
		return "全部显示 · 可以隐藏、调整顺序，或让分组默认收起"
	}
	return "已隐藏：" + strings.Join(hidden, "、")
}

// sideSettings is the sidebar's row in the settings, whose button opens
// the list of what it shows under it, as the calendar's does.
func (a *app) sideSettings(k *settingsKit) {
	open := func() bool { return a.sideDrawer }
	settingsBy(k, a.sideSummary, func(k *settingsKit) {
		k.opens("side-manage", managing(open, "侧栏内容"), "侧栏内容", a.sideSummary(), open, func() { a.sideDrawer = !a.sideDrawer })
	})
	if k.probe {
		return
	}
	drawer(open, func() {
		ui.Column().Style(s.Padding(0, 20, 16, 20)).Children(func() { a.sideManager(k.ink) })
	})
}

// sideSort is a row of the sidebar's list being dragged to a new place.
type sideSort struct {
	id       string
	dragging bool
	dy       float32
}

// sortList is a list of rows dragged into order, as the sidebar's and the
// home page's: of the ids there may be, those shown() lists, in its order.
type sortList struct {
	d            *sideSort
	ids          []string
	shown        func() []string
	rowH, rowGap float32
	ink          paneInk
	label        func(id string) string
	body         func(id string) // what a row holds after its grip
	reorder      func(shown []string)
}

// sortCaption is the words over a part of such a list.
func sortCaption(words string, ink paneInk) ui.Element {
	return ui.Text(words).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(ink.muted), s.Margin(10, 0, 4, 4))
}

// sortRows are the rows shown of l.
func (a *app) sortRows(l sortList) {
	step := l.rowH + l.rowGap
	d := l.d
	// Where the dragged row would go.
	drag := func(shown []string) (from, to int) {
		if from = slices.Index(shown, d.id); !d.dragging || from < 0 {
			return -1, -1
		}
		return from, max(0, min(len(shown)-1, from+int(math.Round(float64(d.dy/step)))))
	}
	type place struct {
		y, scale float32
		dragged  bool
	}
	placeOf := func(id string) place {
		shown := l.shown()
		i := slices.Index(shown, id)
		from, to := drag(shown)
		switch {
		case from < 0:
		case i == from:
			lo, hi := -float32(i)*step-6, float32(len(shown)-1-i)*step+6
			return place{y: float32(i)*step + max(lo, min(hi, d.dy)), scale: 1.02, dragged: true}
		case from < i && i <= to:
			i--
		case to <= i && i < from:
			i++
		}
		return place{y: float32(i) * step, scale: 1}
	}
	glide := ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.15}}
	row := func(id string) {
		at := now(func() place { return placeOf(id) })
		first := ui.Untrack(at)
		y, scale := ui.NewAnimated(first.y, glide), ui.NewAnimated(first.scale, glide)
		follow(at, func(p, _ place) {
			anim := glide
			if p.dragged {
				anim = ui.Animation{Spring: ui.SpringOptions{Duration: 70 * time.Millisecond}}
			}
			y.Animate(p.y, anim)
			scale.Animate(p.scale, anim)
		})
		r := ui.Row().Key(id).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(l.rowH), s.Gap(10), s.Padding(6, 8, 6, 8), s.Radius(14), s.Align(s.Center),
			ui.LivePose(func() s.Transform { return s.Transform{Y: y.Get(), Scale: scale.Get()} }),
			s.ZIndex(now(func() int {
				if at().dragged {
					return 2
				}
				return 1
			})),
			s.Background(now(func() s.Color {
				switch {
				case !at().dragged:
					return l.ink.hover
				case a.pal.dark:
					return s.Hex("#323238")
				}
				return s.Hex("#ffffff")
			})),
			s.Shadow(now(func() []s.BoxShadow {
				if !at().dragged {
					return nil
				}
				return []s.BoxShadow{{Y: 10, Blur: 24, Spread: -8, Color: s.RGBA(0, 0, 0, 0.35)}}
			})),
			s.Cursor(now(func() s.CursorShape {
				if at().dragged {
					return s.CursorGrabbing
				}
				return s.CursorGrab
			}))).Label("拖动排序 " + l.label(id))
		pressed, pressY := false, float32(0)
		r.OnPointer(func(e ui.PointerEvent) {
			switch e.Kind {
			case ui.PointerPress:
				pressed, pressY = e.Button == 0, e.Window.Y
			case ui.PointerMove:
				dy := e.Window.Y - pressY
				if pressed && (d.dragging && d.id == id || dy > 3 || dy < -3) {
					*d = sideSort{id: id, dragging: true, dy: dy}
				}
			case ui.PointerRelease, ui.PointerCancel:
				pressed = false
				if !d.dragging || d.id != id {
					return
				}
				list := l.shown()
				if from, to := drag(list); from >= 0 && to != from {
					moved := slices.Delete(slices.Clone(list), from, from+1)
					l.reorder(slices.Insert(moved, to, id))
				}
				d.dragging = false
			}
		})
		r.Children(func() {
			// The grip: two columns of dots.
			ui.Box().Style(s.Width(14), s.Height(20), s.NoShrink(true)).Draw(func(p *ui.Painter, b ui.Rect) {
				for x := range 2 {
					for y := range 3 {
						p.Fill(ui.Rect{X: b.X + 3 + float32(x)*6, Y: b.Y + 3 + float32(y)*6, W: 2.5, H: 2.5}, l.ink.faint, 1.25)
					}
				}
			})
			l.body(id)
		})
	}
	ui.Box().Key("shown").Style(s.Height(now(func() float32 { return float32(len(l.shown()))*step - l.rowGap }))).Children(func() {
		for _, id := range l.ids {
			when(func() bool { return slices.Contains(l.shown(), id) }, func() { row(id) })
		}
	})
}

// sideManager is what the sidebar shows: the items shown, in their order,
// each dragged by its row to a new place, the others making room, each
// with a button that hides it (为你推荐 none), the groups a switch that
// folds them at the start; and those hidden, each with a button that shows
// it again, after the rest. As the calendar's (deckManager).
func (a *app) sideManager(ink paneInk) {
	set := &a.settings
	listed := func(on bool) []string {
		var out []string
		for _, id := range set.sideOrder() {
			if a.sideAvailable(id) && set.sideOn(id) == on {
				out = append(out, id)
			}
		}
		return out
	}
	words := func(it sideItem) {
		ui.Icon(it.icon).Style(square(16), s.TextColor(ink.muted), s.NoShrink(true))
		ui.Text(it.label).Style(s.FontSize(14), s.TextColor(ink.text), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0))
		if it.fixed {
			ui.Text("始终显示").Style(s.FontSize(12), s.TextColor(ink.muted), s.NoShrink(true), s.Margin(0, 6, 0, 0))
		}
	}
	const rowH, rowGap = float32(42), float32(4)
	ui.Column().Style(s.Gap(6)).Children(func() {
		sortCaption("显示中 · 拖动调整顺序，从上到下就是侧栏的顺序", ink)
		var ids []string
		for _, it := range sideItems {
			ids = append(ids, it.id)
		}
		a.sortRows(sortList{
			d: &a.sideSort, ids: ids, shown: func() []string { return listed(true) }, rowH: rowH, rowGap: rowGap, ink: ink, reorder: a.sideReorder,
			label: func(id string) string { it, _ := sideItemOf(id); return it.label },
			body: func(id string) {
				it, _ := sideItemOf(id)
				words(it)
				if it.group {
					ui.Text("默认收起").Style(s.FontSize(12), s.TextColor(ink.muted), s.NoShrink(true))
					settingSwitch(func() bool { return set.sideFolded(id) }, func() { a.setSideFolded(id, !set.sideFolded(id)) }).Key("fold").Label("默认收起 " + it.label)
				}
				if !it.fixed {
					iconButton(iconEyeOff, 16, ink.muted, "隐藏 "+it.label).Key("hide").OnClick(func() { a.setSideShown(id, false) })
				}
			},
		})
		by(func() string { return strings.Join(listed(false), " ") }, func(string) {
			list := listed(false)
			if len(list) == 0 {
				return
			}
			sortCaption("已隐藏", ink)
			for _, id := range list {
				it, _ := sideItemOf(id)
				ui.Row().Key(id).Style(s.Height(rowH), s.Gap(10), s.Padding(6, 8, 6, 8), s.Radius(14), s.Background(ink.hover), s.Align(s.Center)).Children(func() {
					ui.Box().Style(s.Width(14), s.Height(20), s.NoShrink(true))
					words(it)
					settingButton(ink, "显示", iconPlus, false, false).Key("show").Label("显示 " + it.label).OnClick(func() { a.setSideShown(id, true) })
				})
			}
		})
	})
}

var iconEyeOff = strokeIcon(`<path d="M10.7 5.1A10 10 0 0 1 12 5c5 0 9 4.5 10 7-.4 1-1.2 2.3-2.3 3.5"/><path d="M6.6 6.6C4.4 8 2.8 10.1 2 12c1 2.5 5 7 10 7 1.9 0 3.6-.6 5.1-1.5"/><path d="M9.9 9.9a3 3 0 0 0 4.2 4.2"/><path d="M3 3l18 18"/>`)
