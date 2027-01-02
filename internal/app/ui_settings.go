package app

import (
	"fmt"
	"math"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

type settingsCategory int

const (
	settingsAccount settingsCategory = iota
	settingsPlayback
	settingsNowPlaying
	settingsLyrics
	settingsAppearance
	settingsHome
	settingsStorage
	settingsShortcuts
	settingsSystem
	settingsPlugins
	settingsAbout
	settingsCategoryCount
)

// settingsCategories are the settings' destinations, in the order the
// sidebar lists them, the account first, as a card of its own: gap sets
// one apart from those above it.
var settingsCategories = [...]struct {
	label string
	gap   bool
	icon  *ui.SVG
}{
	{"账号", false, iconUser},
	{"播放", false, iconHeadset},
	{"播放页", false, iconSparkles},
	{"歌词", false, iconLyrics},
	{"外观", true, iconSun},
	{"首页与侧栏", false, iconHome},
	{"下载与缓存", true, iconDownload},
	{"快捷键", false, iconKeyboard},
	{"系统", false, iconMonitor},
	{"插件", false, iconPuzzle},
	{"关于", true, iconInfo},
}

var (
	iconSparkles = strokeIcon(`<path d="M12 3l1.8 4.7L18.5 9.5l-4.7 1.8L12 16l-1.8-4.7L5.5 9.5l4.7-1.8z"/><path d="M19 15l.8 2.2L22 18l-2.2.8L19 21l-.8-2.2L16 18l2.2-.8z"/>`)
	iconKeyboard = strokeIcon(`<rect x="2.5" y="6" width="19" height="12" rx="2.5"/><path d="M6.5 10h.01M10 10h.01M14 10h.01M17.5 10h.01M8 14h8"/>`)
	iconExternal = strokeIcon(`<path d="M14 4h6v6"/><path d="M20 4l-9 9"/><path d="M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5"/>`)
	iconWarn     = strokeIcon(`<path d="M12 4 2.5 20h19z"/><path d="M12 10v4.5M12 17.5h.01"/>`)
)

// warnColor is the color of a word of caution under a setting.
var warnColor = style.Hex("#e0a84e")

// dangerColor is the color of a button that deletes what it names.
var dangerColor = style.Hex("#e5484d")

// openSettings shows the settings over the main window, where its glass has
// the app to show through: a window of its own would have nothing under it.
func (a *app) openSettings() {
	a.closePrivateMessages()
	a.measureCache()
	a.measureOtherCache()
	a.dl.pathDraft = a.downloadFolder()
	a.settingsView.query = ""
	a.settingsView.open = true
	a.settingsView.fromNp = false
	a.warmScenes()
	a.showMain()
	a.redraw()
}

// openSettingsAt shows the settings at a category.
func (a *app) openSettingsAt(category settingsCategory) {
	a.settingsView.tab = category
	a.openSettings()
}

// changed applies the settings everywhere and keeps them.
func (a *app) changed() {
	a.settings.save()
	// Motion follows the settings in each window.
	if a.win != nil {
		// The theme source reaches the app's loop, which a view built in a
		// test has none of.
		a.settings.applyAppearance()
		if material := a.settings.mainWindowMaterial(); material != a.windowMaterial {
			a.windowMaterial = material
			a.win.SetVibrancy(material)
			a.keepGlass()
		}
	}
	if a.notch != nil {
		a.notch.setEnabled(a.settings.Notch)
	}
	a.redraw()
}

// keepGlass keeps the glass all over the window while another has the
// keyboard: Windows draws a window's material as a solid fill then, and the
// window went from glass to plain and back with each click elsewhere, as on
// a second display. macOS fades its own to gray, as other apps' there.
func (a *app) keepGlass() {
	if runtime.GOOS == "windows" {
		a.win.SetActiveAppearance(a.windowMaterial == mygo.VibrancyGlassClear)
	}
}

// settingsPanel is the settings, a pane over the window while they are open.
func (a *app) settingsPanel() {
	v, c, ink := &a.settingsView, ui.Current(), a.inkOn(false)
	follow(func() bool { return v.open && v.tab == settingsAccount && !installedSource(accountSource()) }, func(fallback, _ bool) {
		if fallback {
			v.tab = settingsPlayback
			a.redraw()
		}
	})
	a.dialogOf("settings", .3, &v.open, func(panel ui.Element, d *dialogCome) {
		for i := range v.scroll {
			if reflect.ValueOf(v.scroll[i]).IsZero() {
				v.scroll[i] = *ui.NewScrollState()
			}
		}
		if reflect.ValueOf(v.searchScroll).IsZero() {
			v.searchScroll = *ui.NewScrollState()
		}
		v.drawn = true
		ui.OnCleanup(func() { v.drawn = false })
		panel.Style(style.Width(func() float32 { return min(940, c.Size().Get().Width-48) }), style.Height(func() float32 { return max(c.Size().Get().Height-72, 320) }), style.TextColor(ink.text)).Label("设置")
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogBody(d, func() {
				ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch)).Children(func() { a.settingsSidebar(); a.settingsBody() })
				ui.Box().Style(style.Position(style.Absolute), style.Top(16), style.Right(16)).Children(func() {
					fg := now(func() style.Color {
						if a.previewPinned() {
							return white
						}
						return ink.muted
					})
					bg := now(func() style.Color {
						if a.previewPinned() {
							return style.RGBA(0, 0, 0, .28)
						}
						if a.settingsScrolled() {
							return a.settingsPlate()
						}
						return ink.hover
					})
					iconButton(iconX, 14, fg, "关闭").Style(style.Background(bg), turnColors).OnClick(func() { v.open = false })
				})
			})
		})
	})
}

// settingsScrolled reports whether the page shown is scrolled off its top.
func (a *app) settingsScrolled() bool {
	v := &a.settingsView
	switch {
	case v.searching():
		return v.searchScroll.Y() > 8
	}
	return v.scroll[v.tab].Y() > 8
}

// settingsPlate is a small control's fill over what scrolls under it.
func (a *app) settingsPlate() style.Color {
	if a.pal.dark {
		return style.Hex("#3a3940")
	}
	return white
}

func (a *app) globalGlassDialog() {
	sv := &a.settingsView
	follow(func() bool { return sv.open }, func(open, _ bool) {
		if !open && sv.confirmGlass {
			sv.confirmGlass = false
			a.redraw()
		}
	})
	a.dialog("confirm-global-glass", 0.25, &sv.confirmGlass, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Style(style.Width(410)).Style(style.TextColor(ink.text)).Label("全局液态玻璃确认")
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogHeader(ink, "开启全局液态玻璃？", "", func() { sv.confirmGlass = false })
			ui.Row().Style(style.PaddingX(28)).Style(style.Gap(8)).Style(style.Align(style.Start)).Children(func() {
				ui.Icon(iconWarn).Style(style.Width(16), style.Height(16), style.AlignSelf(style.Start)).Style(style.Shrink(0)).Style(style.TextColor(warnColor))
				ui.Text("实时折射会增加性能开销，部分背景下文字可能略难读。").Style(style.FontSize(13)).Style(style.LineHeight(1.4)).Style(style.TextColor(ink.muted)).Style(style.Shrink(1)).Style(style.MinWidth(0))
			})
			dialogFooter(func() {
				settingButton(ink, "取消", nil, false, false).OnClick(func() {
					sv.confirmGlass = false
				})
				primaryButton("确认开启", nil).OnClick(func() {
					sv.confirmGlass = false
					a.settings.GlobalGlass = true
					a.leavePowerSaver()
					a.changed()
				})
			})
		})
	})
}

// settingsSidebar keeps the destinations, and the search over all of them,
// visible while their contents scroll.
func (a *app) settingsSidebar() {
	ink := a.inkOn(false)
	v := &a.settingsView
	line := ink.line
	ui.Column().Style(style.Width(224)).Style(style.Shrink(0)).Style(style.Padding(22, 12, 16, 14)).Style(style.Gap(2)).Label("设置分类").Draw(func(p *ui.Painter, r ui.Rect) {
		// A hairline between it and what it lists.
		p.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y + 20, W: 1, H: r.H - 40}, line, 0)
	}).Children(func() {
		field := ui.Row().Style(style.Height(34)).Style(style.PaddingX(10)).Style(style.Gap(8)).Style(style.Radius(8)).Style(style.Align(style.Center)).Style(style.Background(ink.hover)).Style(style.Margin(0, 0, 12, 0))
		field.Children(func() {
			ui.Icon(iconSearch).Style(style.Width(15), style.Height(15)).Style(style.Shrink(0)).Style(style.TextColor(ink.muted))
			in := ui.TextInputBase(a.typed(func() *string { return &v.query })).Placeholder("搜索").OnChange(func() { v.searchScroll.ScrollTo(0, 0) })
			v.searchBox = in.Element.Style(style.Grow(1), style.MinWidth(0), style.FontSize(13)).Label("搜索设置")
			when(func() bool { return v.query != "" }, func() {
				iconButton(iconX, 11, ink.muted, "清除搜索").Style(square(22)).OnClick(func() { v.query = "" })
			})
		})
		barBeside(ui.ScrollView().Style(style.Grow(1)).Style(style.MinHeight(0)).Style(style.Gap(2)).Style(style.Margin(0, 0, 0, -6)).Style(style.Padding(0, 0, 0, 6)), 12).Children(func() {
			by(func() [4]string {
				name := "-"
				if a.profile != nil {
					name = "+" + a.profile.Name
				}
				return [4]string{name, accountSourceName(), fmt.Sprint(installedSource(accountSource())), fmt.Sprint(a.showsPlugins())}
			}, func([4]string) { a.settingsNavItems(ink) })
		})
	})
}

// settingsNavItems are the categories: who listens first, as a card,
// then the rest, each with its icon on a small square, the accent's
// where it is the one chosen. The pill behind that one slides from the one
// chosen before, its icon's colors turning with it, as in the sidebar.
func (a *app) settingsNavItems(ink paneInk) {
	turns := ui.Animate(&ui.Transition{Colors: true, Animation: navMotion(a.motion)})
	for i, category := range settingsCategories {
		selected := now(func() bool { return a.settingsView.tab == settingsCategory(i) && !a.settingsView.searching() })
		account := settingsCategory(i) == settingsAccount
		if account && !installedSource(accountSource()) || settingsCategory(i) == settingsPlugins && !a.showsPlugins() {
			continue
		}
		button := ui.ButtonBase().Style(style.Gap(10)).Style(style.Align(style.Center)).Style(style.Justify(style.Start)).FocusRing(false).Label("设置分类：" + category.label).Checked(selected)
		if account {
			button.Style(style.Padding(8, 10)).Style(style.Radius(14)).Style(style.Margin(0, 0, 12, 0))
		} else {
			button.Style(style.Height(settingsRowHeight)).Style(style.PaddingX(8)).Style(style.Radius(8))
			if category.gap {
				button.Style(style.Margin(12, 0, 0, 0))
			}
		}
		button.Style(style.Background(style.Transparent), style.When(func() bool { return !selected() }, style.Hover(style.Background(ink.hover.Alpha(.6)))), style.TextColor(ink.text), turnColors)
		button.Children(func() {
			ui.Show(selected, func() { a.settingsNavPill(ink) })
			if account {
				name, sub := "未登录", "登录"+accountSourceName()+"账号"
				if a.profile != nil {
					name, sub = a.profile.Name, accountSourceName()+"账号"
					a.avatar(func() string {
						if a.profile == nil {
							return ""
						}
						return a.profile.ImageURL
					}, 42, ink.press)
				} else {
					ui.Box().Style(style.Width(42), style.Height(42)).Style(style.Radius(999)).Style(centered).Style(style.Shrink(0)).Style(style.Background(ink.press)).Children(func() {
						ui.Icon(iconUser).Style(style.Width(20), style.Height(20)).Style(style.TextColor(ink.muted))
					})
				}
				ui.Column().Style(style.Grow(1)).Style(style.Shrink(1)).Style(style.MinWidth(0)).Style(style.Gap(2)).Children(func() {
					ui.Text(name).Style(style.FontSize(15)).Style(style.FontWeight(600)).Style(style.SingleLine(true))
					ui.Text(sub).Style(style.FontSize(12)).Style(style.TextColor(ink.muted)).Style(style.SingleLine(true))
				})
				return
			}
			// One color in the whole list: the accent, on the one chosen.
			ui.Box().Style(style.Width(24), style.Height(24)).Style(style.Radius(8)).Style(centered).Style(style.Shrink(0)).Style(style.Background(ink.hover), style.When(selected, style.Background(pal.accent)), turns).Children(func() {
				ui.Icon(category.icon).Style(style.Width(15), style.Height(15)).Style(style.TextColor(ink.muted), style.When(selected, style.TextColor(white)), turns)
			})
			ui.Text(category.label).Style(style.FontSize(14)).Style(style.When(selected, style.FontWeight(600)))
		})
		button.OnClick(func() {
			a.settingsView.tab = settingsCategory(i)
			a.keepNpGear(a.settingsView.tab)
			a.settingsView.query = ""
			a.support.page = false
		})
	}
}

// settingsPillMatch is the pill behind the category chosen, apart from the
// sidebar's, which shows behind the settings.
type settingsPillMatch struct{}

// The heights of a category's row and of the account's card, whose corners
// are rounder.
const (
	settingsRowHeight  = 36
	settingsCardHeight = 58
)

// settingsNavPill is that pill. Its corners go by its height, to turn from
// the card's to a row's on the way between them.
func (a *app) settingsNavPill(ink paneInk) {
	pill := ui.Box().PassThrough(true).Style(fills).Draw(func(p *ui.Painter, r ui.Rect) {
		k := clamp01((r.H - settingsRowHeight) / (settingsCardHeight - settingsRowHeight))
		p.Fill(r, ink.press, lerp(8, 14, k))
	})
	a.navSlides(pill, settingsPillMatch{})
}

// A settingsKit builds the rows of the settings: in groups, on cards, with
// hairlines between. While the listener searches, it builds only the rows
// whose words match, and the groups and categories that have one; to know
// which, a category is first run as a probe, which counts rows and builds
// nothing.
//
// Controls run only for matches. Pass a pointer or getter to toggle, a
// getter and a setter to pickIndex, and a string or getter to choose and menu.
// A toggle saves after then. Other controls leave saving to their handler.
// Use sub for a dependent row. Keep the probe free of elements and effects.
//
//	s := &a.settings
//	k.group("播放", func() {
//	    k.row("音量均衡", "按音源的响度调整音量", func() {
//	        k.toggle("normalize", "音量均衡", &s.Normalize, false, nil)
//	    })
//	    k.row("单击歌曲时", "", func() {
//	        k.pickIndex("click-adds", "单击歌曲时", func() int { return int(b2f(s.ClickAdds)) },
//	            func(i int) { s.ClickAdds = i == 1; a.changed() }, "替换列表", "插播")
//	    })
//	})
type settingsKit struct {
	a     *app
	c     *ui.Context
	ink   paneInk
	query string // what is searched, lowered; empty while not searching
	// searching is whether the listener searches, while a group whose
	// title matched shows all its rows, query emptied.
	searching bool
	probe     bool // counting the rows that match, building nothing
	// plain is the settings' own way with rows: a row is its name and
	// its control, on one line; what more there is to say of it is said
	// under its card (foot), or as the pointer rests on it, unless it
	// is a caution, or says how things stand (settingRow.keep).
	plain bool
	hits  int // rows that matched in a probe
	rows  int // rows on the card being built
	// radius is the corner of the card being built, where it is not 14.
	radius float32
}

// A settingRow is a row of a setting, as it says it.
type settingRow struct {
	label, desc string
	tip         string // said in full as the pointer is over the ⓘ
	warn        bool   // its desc is a word of caution
	badge       string // a word on a capsule beside its label, as 未开放
	sub         bool   // it belongs to the row above it
	keep        bool   // its desc says how things stand: shown whatever the kit
	opens       *rowOpens
}

// rowOpens is a row that opens what is under it, all of it a button, as
// a disclosure's row in System Settings: its chevron turns as it opens.
type rowOpens struct {
	key     string
	name    func() string // what it is called, as 管理台历内容
	open    func() bool
	toggle  func()
	hovered func() bool // whether the pointer is over it
	row     ui.Element  // the row itself, for what it opens to grow out of
}

func (k *settingsKit) match(texts ...string) bool {
	if k.query == "" {
		return true
	}
	for _, t := range texts {
		if strings.Contains(strings.ToLower(t), k.query) {
			return true
		}
	}
	return false
}

// count runs rows as a probe, saying how many match.
func (k *settingsKit) count(rows func()) int {
	probe, hits := k.probe, k.hits
	k.probe, k.hits = true, 0
	rows()
	n := k.hits
	k.probe, k.hits = probe, hits
	return n
}

// group is a titled card of rows. A search matching its title shows all of
// them.
func (k *settingsKit) group(title string, rows func()) {
	q := k.query
	defer func() { k.query = q }()
	if q != "" && k.match(title) {
		k.query = ""
	}
	if k.probe {
		if q != "" && k.query == "" {
			k.hits++
			return
		}
		rows()
		return
	}
	if k.query != "" && k.count(rows) == 0 {
		return
	}
	top := float32(18)
	if k.plain {
		top = 24
	}
	if title == "" {
		ui.Box().Style(style.Height(top - 10)) // the about card heads its page, untitled
	} else {
		ui.Text(title).Style(style.FontSize(12.5)).Style(style.FontWeight(600)).Style(style.TextColor(k.ink.muted)).Style(style.Margin(top, 0, 8, 16))
	}
	k.card(rows)
}

// cardColors are the fill and edge of a card on the settings' pane.
func (a *app) cardColors() (fill, edge style.Color) {
	if a.pal.dark {
		return white.Alpha(0.05), white.Alpha(0.09)
	}
	return white.Alpha(0.6), style.RGBA(0, 0, 0, 0.07)
}

func (k *settingsKit) cardRadius() float32 {
	if k.plain {
		return max(14, k.radius)
	}
	return mainRadius
}

func (k *settingsKit) card(rows func()) {
	n := k.rows
	k.rows = 0
	fill := now(func() style.Color { v, _ := k.a.cardColors(); return v })
	edge := now(func() style.Color { _, v := k.a.cardColors(); return v })
	card := ui.Column().Style(style.Background(fill), style.Radius(k.cardRadius()))
	if !k.plain {
		card.Style(style.BorderWidth(0.5), style.BorderColor(edge))
	}
	card.Children(rows)
	k.rows = n
}

// stateRow is a row whose desc says how things stand, not what it is.
func (k *settingsKit) stateRow(label, desc string, control func()) {
	k.rowOf(settingRow{label: label, desc: desc, keep: true}, control)
}

// row is a setting and its control.
func (k *settingsKit) row(label, desc string, control func()) {
	k.rowOf(settingRow{label: label, desc: desc}, control)
}

// sub is a setting of the one above it, shown while that one is on.
func (k *settingsKit) sub(label, desc string, on any, control func()) {
	r := settingRow{label: label, desc: desc, sub: true}
	if k.searching || k.probe {
		k.rowOf(r, control)
		return
	}
	first := k.rows == 0
	k.rows++
	when(said[bool](on), func() { k.plainRow(r, first, control) })
}

func (k *settingsKit) rowOf(r settingRow, control func()) {
	if !k.match(r.label, r.desc, r.tip) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	ink := k.ink
	first := k.rows == 0
	k.rows++
	left := float32(20)
	if r.sub {
		left = 48
	}
	line := ink.line.Alpha(0.75)
	sub := r.sub
	if k.plain {
		k.plainRow(r, first, control)
		return
	}
	row := k.rowOpening(r.opens)
	row.Style(style.Padding(11, 20, 11, left)).Style(style.Gap(20)).Style(style.Align(style.Center)).Style(style.MinHeight(62)).DrawOver(func(p *ui.Painter, b ui.Rect) {
		if !first {
			p.Fill(ui.Rect{X: b.X + 20, Y: b.Y, W: b.W - 40, H: 1}, line, 0)
		}
		if sub {
			p.Fill(ui.Rect{X: b.X + 30, Y: b.Y + 16, W: 2, H: b.H - 32}, line, 1)
		}
	}).Children(func() {
		ui.Column().Style(style.Grow(1)).Style(style.Shrink(1)).Style(style.MinWidth(0)).Style(style.Gap(4)).Children(func() {
			ui.Row().Style(style.Gap(6)).Style(style.Align(style.Center)).Children(func() {
				ui.Text(r.label).Style(style.FontSize(14)).Style(style.FontWeight(500)).Style(style.Shrink(1)).Style(style.MinWidth(0))
				if r.badge != "" {
					ui.Box().Style(style.Height(20)).Style(style.PaddingX(8)).Style(style.Radius(999)).Style(centered).Style(style.Shrink(0)).Style(style.Background(ink.hover)).Style(style.BorderWidth(0.5), style.BorderColor(ink.line)).Children(func() {
						ui.Text(r.badge).Style(style.FontSize(11)).Style(style.FontWeight(600)).Style(style.TextColor(ink.muted))
					})
				}
				if r.tip != "" {
					infoTip(r.tip, ink)
				}
			})
			if r.desc != "" {
				if r.warn {
					ui.Row().Style(style.Gap(5)).Style(style.Align(style.Center)).Children(func() {
						ui.Icon(iconWarn).Style(style.Width(13), style.Height(13)).Style(style.Shrink(0)).Style(style.TextColor(warnColor))
						ui.Text(r.desc).Style(style.FontSize(12.5)).Style(style.TextColor(warnColor)).Style(style.LineHeight(1.4)).Style(style.Shrink(1)).Style(style.MinWidth(0))
					})
				} else {
					ui.Text(r.desc).Style(style.FontSize(12.5)).Style(style.TextColor(ink.muted)).Style(style.LineHeight(1.4))
				}
			}
		})
		ui.Row().Style(style.Gap(8)).Style(style.Align(style.Center)).Style(style.Shrink(0)).Children(control)
	})
}

// subIndent is how far in a sub-row stands from the row it belongs to.
const subIndent = 18

// plainRow is a row as the settings have them: its name, and its
// control at the end of the line; under its name what it has to say
// only if that is a caution. A search shows it the same.
func (k *settingsKit) plainRow(r settingRow, first bool, control func()) {
	ink := k.ink
	line := ink.line.Alpha(0.75)
	// A row of the one above it stands in from it, its hairline with it.
	left := float32(16)
	if r.sub {
		left += subIndent
	}
	// Under its name only a caution. How things stand is its value, at its
	// end (keep); what it is, said as the pointer rests on its name.
	said := r.desc != "" && r.warn
	state := r.keep && r.desc != "" && !said
	row := k.rowOpening(r.opens)
	row.Style(style.Padding(4, 12, 4, left)).Style(style.Gap(16)).Style(style.Align(style.Center)).Style(style.MinHeight(48)).DrawOver(func(p *ui.Painter, b ui.Rect) {
		if !first {
			p.Fill(ui.Rect{X: b.X + left, Y: b.Y, W: b.W - left, H: 1}, line, 0)
		}
	}).Children(func() {
		// Three characters at least, whatever its control asks for.
		ui.Column().Style(style.Grow(1)).Style(style.Shrink(1)).Style(style.MinWidth(44)).Style(style.Gap(3)).Children(func() {
			ui.Row().Style(style.Gap(6)).Style(style.Align(style.Center)).Children(func() {
				label := ui.Text(r.label).Style(style.FontSize(14)).Style(style.Shrink(1)).Style(style.MinWidth(0))
				// Said as the pointer rests on its name, not anywhere on
				// the row; its ⓘ's words too, which has no ⓘ any more.
				tip := r.tip
				if r.desc != "" && !said && !state {
					tip = strings.TrimSpace(r.desc + "\n" + r.tip)
				}
				if tip != "" {
					label.Tooltip(tip)
				}
				if r.badge != "" {
					ui.Box().Style(style.Height(20)).Style(style.PaddingX(8)).Style(style.Radius(999)).Style(centered).Style(style.Shrink(0)).Style(style.Background(ink.hover)).Children(func() {
						ui.Text(r.badge).Style(style.FontSize(11)).Style(style.FontWeight(600)).Style(style.TextColor(ink.muted))
					})
				}
			})
			if said {
				color := ink.muted
				if r.warn {
					color = warnColor
				}
				ui.Text(r.desc).Style(style.FontSize(12)).Style(style.TextColor(color)).Style(style.LineHeight(1.4))
			}
		})
		ui.Row().Style(style.Gap(4)).Style(style.Align(style.Center)).Style(style.Shrink(1)).Style(style.MinWidth(0)).Children(func() {
			if state {
				ui.Text(r.desc).Style(style.FontSize(14)).Style(style.TextColor(ink.muted)).Style(style.SingleLine(true)).Style(style.Shrink(1)).Style(style.MinWidth(0)).Style(style.Margin(0, 6, 0, 0)).Tooltip(r.desc)
			}
			control()
		})
	})
}

// infoTip is an ⓘ that says tip as the pointer is over it.
func infoTip(tip string, ink paneInk) {
	ui.Box().Key("tip").Style(style.Width(16), style.Height(16), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Tooltip(tip).Label(tip).Children(func() {

		ui.Icon(iconInfo).Style(style.Width(14), style.Height(14), style.TextColor(ink.faint))
	})
}

// block is a part of a card that is not a row, found by words.
func (k *settingsKit) block(words string, fn func()) {
	if !k.match(words) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	k.rows++
	fn()
}

// button is an action of the settings: its words, with no capsule round
// them, in the text's color, the accent kept for what is on or chosen;
// grey, red under the pointer, for one that takes
// something away (danger). A row has one control: a switch, a value with
// its ⌄ (choose, menu) or this.
func (k *settingsKit) button(key any, label any, icon *ui.SVG, disabled any, danger bool) ui.Element {

	b := settingAction(k.ink, k.ink.text, label, icon, disabled, danger)
	b.OnPressInside(func() {
		k.a.pressedFrom(b, 14) // what it opens flies out of it
	})
	return b
}

// settingAction is an action of the settings' rows (settingsKit.button), its
// words in color. Of the icons only two show: a + before them, and the arrow
// out after them.
func settingAction(ink paneInk, color style.Color, label any, icon *ui.SVG, disabled any, danger bool) ui.Element {
	words, off := now(saidText(label)), now(said[bool](disabled))
	b := ui.ButtonBase().Style(style.Height(32), style.PaddingX(8), style.Gap(5), style.Radius(8), style.Align(style.Center), style.Shrink(0)).FocusRing(false).Label(words).Disabled(off)
	if danger {
		color = ink.muted
		b.Style(style.Hover(style.TextColor(dangerColor)))
	}
	b.Style(style.TextColor(color), style.Hover(style.Background(ink.hover)), style.Disabled(style.Background(style.Transparent), style.TextColor(color)), style.When(off, style.Opacity(.4)), turnColors)
	b.Children(func() {
		if icon == iconPlus {
			ui.Icon(icon).Style(style.Width(13), style.Height(13))
		}
		ui.Text(words).Style(style.FontSize(14), style.FontWeight(500), style.SingleLine(true))
		if icon == iconExternal {
			ui.Icon(icon).Style(style.Width(12), style.Height(12)).Style(style.Shrink(0))
		}
	})
	return b
}

// back is the way back from a page within a category, over its title.
func (k *settingsKit) back(key, to string, run func()) {
	ink := k.ink
	b := ui.ButtonBase().Style(style.Height(28)).Style(style.Padding(0, 10, 0, 6)).Style(style.Gap(4)).Style(style.Radius(999)).Style(style.Align(style.Center)).Style(style.AlignSelf(style.Start)).FocusRing(false).Label("返回" + to).Style(style.Margin(0, 0, 6, -4))
	b.Style(style.Hover(style.Background(ink.hover)), turnColors, style.TextColor(ink.muted)).Children(func() {
		ui.Icon(iconBack).Style(style.Width(14), style.Height(14))
		ui.Text(to).Style(style.FontSize(13))
	})
	b.OnClick(func() {
		run()
	})
}

// pickIndex is a segmented control, for a choice of two or three short words
// (four characters at most, no membership tag): the rest are a value and
// its ⌄ (choose). It calls pick on a change.
func (k *settingsKit) pickIndex(key, label string, at func() int, pick func(int), labels ...string) {
	k.a.segmented(at, pick, labels...).Label(label)
}

// pickWithTips is pickIndex with each of labels explained, as the pointer rests on
// it, by its tip.
func (k *settingsKit) pickWithTips(key string, at func() int, tips []string, pick func(int), labels ...string) {
	k.a.segmentedTips(at, labels, tips, pick)
}

// pickIcons is pick of icons, named by labels, as 外观's sun, moon and
// screen.
func (k *settingsKit) pickIcons(key string, at func() int, icons []*ui.SVG, pick func(int), labels ...string) {
	k.a.segmentedIcons(at, icons, labels, pick)
}

// menu is a value with what can be done with it, as a folder's path: its
// ⌄ opens the actions, run with the one chosen.
func (k *settingsKit) menu(key, label string, value any, actions []string, run func(int)) {
	k.choose(key, label, value, actions, run)
}

// confirm is an action that takes something away for good, as 清除: asked
// once, it asks again, red, for a few seconds, and does it only then.
func (k *settingsKit) confirm(key, label string, disabled any, run func()) {
	v := &k.a.settingsView
	asking := func() bool { return v.confirming == key && time.Since(v.confirmAt) < 4*time.Second }
	by(asking, func(yes bool) {
		words, ink := label, k.ink
		if yes {
			words = "确认" + label
			ink.muted = dangerColor
		}
		settingAction(ink, ink.text, words, nil, disabled, true).OnClick(func() {
			if asking() {
				v.confirming = ""
				run()
				return
			}
			v.confirming, v.confirmAt = key, time.Now()
			k.c.After(4*time.Second, k.a.redraw)
		})
	})
}

// addRow is a row that adds to the list over it, all of it a button: a +
// and its words, at the start of the line.
func (k *settingsKit) addRow(key, label string, run func()) {
	if !k.match(label) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	ink := k.ink
	first := k.rows == 0
	k.rows++
	line := ink.line.Alpha(0.75)
	b := ui.ButtonBase().Style(style.Padding(4, 12, 4, 16)).Style(style.Gap(8)).Style(style.MinHeight(48)).Style(style.Align(style.Center)).Style(style.Justify(style.Start)).FocusRing(false).Label(label)
	k.lightRow(b)
	b.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if !first {
			p.Fill(ui.Rect{X: r.X + 16, Y: r.Y, W: r.W - 16, H: 1}, line, 0)
		}
	}).Style(style.TextColor(ink.text)).Children(func() {
		ui.Icon(iconPlus).Style(style.Width(14), style.Height(14)).Style(style.Shrink(0))
		ui.Text(label).Style(style.FontSize(14)).Style(style.FontWeight(500))
	})
	b.OnClick(func() {
		run()
	})
}

func settingButton(ink paneInk, label any, icon *ui.SVG, disabled any, danger bool) ui.Element {
	words, off := now(saidText(label)), now(said[bool](disabled))
	fg := ink.text
	if danger {
		fg = dangerColor
	}
	b := ui.ButtonBase().FocusRing(false).Label(words).Disabled(off).Style(style.Height(32), style.PaddingX(16), style.Gap(6), style.Radius(999), style.Align(style.Center), style.Shrink(0), style.Background(ink.hover), style.TextColor(fg), style.BorderWidth(.5), style.BorderColor(ink.line), style.Hover(style.Background(ink.press)), style.Pressed(style.Scale(.96)), style.Disabled(style.Background(ink.hover), style.Scale(1)), style.When(off, style.Opacity(.45)), turnColors, ui.Animate(&ui.Transition{Pose: true, Animation: ui.Snappy}))
	b.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(style.Width(14), style.Height(14))
		}
		ui.Text(words).Style(style.FontSize(13.5)).Style(style.FontWeight(500)).Style(style.SingleLine(true))
	})
	return b
}

// choose is a select of a setting among labels, calling pick with the one
// chosen.
func (k *settingsKit) choose(key, label string, chosen any, labels []string, pick func(int)) {
	k.chooseLevel(key, label, chosen, labels, nil, pick)
}

// chooseLevel is choose for levels of audio, each marked with the membership
// it needs.
func (k *settingsKit) chooseLevel(key, label string, chosen any, labels []string, needs []*music.Needs, pick func(int)) {
	o := choice{label: label, at: saidText(chosen), options: func() []string { return labels }, pick: func(s string) {
		if i := slices.Index(labels, s); i >= 0 {
			pick(i)
		}
	}}
	if needs != nil {
		o.needs = func(s string) *music.Needs {
			if i := slices.Index(labels, s); i >= 0 && i < len(needs) {
				return needs[i]
			}
			return nil
		}
	}
	k.a.valueSelect(o)
}

// toggle writes a pointer before then runs. For a getter, then sets the new value.
func (k *settingsKit) toggle(key, label string, on any, disabled any, then func()) {
	settingSwitch(on, func() {
		if then != nil {
			then()
		}
		k.a.changed()
	}).Label(label).Disabled(now(said[bool](disabled)))
}

// settingsBody shows one category, keeping its scroll position between
// visits, or while the listener searches, what matches in all of them.
func (a *app) settingsBody() {
	v := &a.settingsView
	type pageKey struct {
		tab     settingsCategory
		q       string
		support bool
	}
	first, was := true, pageKey{}
	by(func() pageKey { return pageKey{v.tab, strings.TrimSpace(v.query), a.support.page} }, func(key pageKey) {
		// Typed on, a search stays the same page, and 支持 Cloudy is in 关于's.
		turned := !first && (key.tab != was.tab || (key.q == "") != (was.q == ""))
		rises := turned || !first && key.support != was.support
		first, was = false, key
		k := &settingsKit{a: a, c: ui.Current(), ink: a.inkOn(false), plain: true, query: strings.ToLower(strings.TrimSpace(a.settingsView.query))}
		k.searching = k.query != ""
		scroll, label := &a.settingsView.scroll[a.settingsView.tab], settingsCategories[a.settingsView.tab].label
		if k.query != "" {
			scroll, label = &a.settingsView.searchScroll, "搜索"
		}
		// It passes under the pane's own edges, not cut off short of them; its
		// scroll bar alone keeps clear of the round corners. 播放页's keeps
		// clear above, where its preview is pinned.
		const clear = 22
		top := float32(0)
		if a.settingsView.tab == settingsNowPlaying && !k.searching {
			top = clear
		}
		viewport := ui.Box().Style(style.Grow(1)).Style(style.Shrink(1)).Style(style.MinWidth(0)).Style(style.Margin(top, 0, 0, 0))
		viewport.Draw(func(p *ui.Painter, r ui.Rect) { a.settingsView.viewTop = r.Y })
		// Keep settings text on the final target. An edge Effect resamples the
		// entire viewport, softening even the text well outside its fade band.
		viewport.Children(func() {
			page := ui.ScrollView().Label(label + "设置项").TrackScroll(scroll).Style(fills).Style(style.Padding(4+clear-top, 30, 12+clear, 26)).ScrollbarInsets(style.Pad(clear-top, 0, clear, 0))
			swap := turned && a.motion != motionOff
			if swap {
				a.enters(page, came{fade: true}, motionSwap)
			}
			body := func() {
				if k.query == "" {
					cat := settingsCategories[a.settingsView.tab]
					if a.settingsView.tab == settingsAbout && a.support.page {
						// 支持 Cloudy, in place of 关于's page, which it goes back to.
						col := ui.Column()
						if rises && a.motion != motionOff {
							a.enters(col, came{y: 8}, motionSwap)
						}
						col.Children(func() { a.supportPage(k) })
						return
					}
					col := ui.Column()
					if rises && a.motion != motionOff {
						// What it holds rises, only moved: a move the renderer
						// folds into where it draws.
						a.enters(col, came{y: 8}, motionSwap)
					}
					col.Children(func() {
						ui.Text(cat.label).Style(style.FontSize(26)).Style(style.FontWeight(700)).Style(style.Margin(0, 40, 0, 4))
						a.settingsPage(k, a.settingsView.tab)
					})
					return
				}
				ui.Text("搜索结果").Style(style.FontSize(26)).Style(style.FontWeight(700)).Style(style.Margin(0, 40, 0, 4))
				found := false
				for cat := settingsCategory(0); cat < settingsCategoryCount; cat++ {
					if k.count(func() { a.settingsPage(k, cat) }) == 0 {
						continue
					}
					found = true
					ui.Column().Children(func() {
						ui.Row().Style(style.Gap(8)).Style(style.Align(style.Center)).Style(style.Margin(22, 0, -10, 4)).Children(func() {
							ui.Box().Style(style.Width(22), style.Height(22)).Style(style.Radius(8)).Style(centered).Style(style.Shrink(0)).Style(style.Background(k.ink.hover)).Children(func() {
								ui.Icon(settingsCategories[cat].icon).Style(style.Width(14), style.Height(14)).Style(style.TextColor(k.ink.muted))
							})
							ui.Text(settingsCategories[cat].label).Style(style.FontSize(16)).Style(style.FontWeight(700))
						})
						a.settingsPage(k, cat)
					})
				}
				if !found {
					ui.Column().Style(style.Padding(80, 0)).Style(style.Gap(8)).Style(style.Align(style.Center)).Children(func() {
						ui.Icon(iconSearch).Style(style.Width(28), style.Height(28)).Style(style.TextColor(k.ink.faint))
						ui.Text("没有找到「" + strings.TrimSpace(a.settingsView.query) + "」相关的设置").Style(style.FontSize(14)).Style(style.TextColor(k.ink.muted))
					})
				}
			}
			page.Children(func() {
				when(a.previewPinned, func() {
					// Scrolled past, Now Playing in small stays at the top of
					// the view, where it stood as it reached it, over the
					// settings passing under it: sticky, and taking no room. In
					// the scroll, not over it, so that the wheel over it
					// scrolls the page.
					ui.Column().Style(style.Position(style.Sticky), style.Top(0), style.Height(pinnedHeight), style.Margin(0, 0, -pinnedHeight, 0), style.NoShrink(true)).
						Children(func() { a.nowPlayingPreview(true) })
				})
				body()
			})
		})
	})
}

// settingsPage is the groups of a category.
func (a *app) settingsPage(k *settingsKit, category settingsCategory) {
	switch category {
	case settingsAccount:
		if installedSource(accountSource()) {
			a.settingsAccountPage(k)
		}
	case settingsPlayback:
		a.settingsPlaybackPage(k)
	case settingsNowPlaying:
		a.settingsNowPlayingPage(k)
	case settingsLyrics:
		a.settingsLyricsPage(k)
	case settingsAppearance:
		a.settingsAppearancePage(k)
	case settingsHome:
		a.settingsHomePage(k)
	case settingsStorage:
		a.settingsStoragePage(k)
	case settingsShortcuts:
		a.settingsShortcutsPage(k)
	case settingsSystem:
		a.settingsSystemPage(k)
	case settingsPlugins:
		if a.showsPlugins() {
			a.settingsPluginsPage(k)
		}
	case settingsAbout:
		a.settingsAboutPage(k)
	}
	a.pluginSettingsOn(k, category)
}

// scrobbleRow is whether the plays count on NetEase, under the account.
func (a *app) scrobbleRow(k *settingsKit) {
	if accountExtensions().Scrobble == nil {
		return
	}
	if !scrobbleWorks {
		// Shown, but not to be turned on, while NetEase counts none of
		// the plays told it: off whatever 1.2.0 kept.
		k.rowOf(settingRow{label: "计入" + accountSourceName() + "听歌记录", badge: "未开放", desc: accountSourceName() + "目前不会计入第三方客户端发来的听歌记录，修好后再开放",
			tip: "把听完或听满 30 秒的歌计入账号的听歌时长和排行"}, func() {
			off := false
			settingSwitch(&off).Label("计入" + accountSourceName() + "听歌记录（未开放）").Disabled(true)
		})
		return
	}
	row := settingRow{label: "计入" + accountSourceName() + "听歌记录", desc: "以" + accountSourceName() + " Mac 客户端的身份上报，理论上有账号风险，社区暂无封号案例",
		tip: "听完或听满 30 秒的歌会计入最近播放、听歌排行和累计听歌，" + accountSourceName() + "几分钟后才显示。这是" + accountSourceName() + "未公开的接口，以官方 Mac 客户端的身份发送：理论上存在账号风险，目前社区里还没有因此被封号的案例；" + accountSourceName() + "也可能随时不再计入。默认关闭", warn: true}
	if pairedScrobble() {
		row.desc = "以" + accountSourceName() + " Windows 客户端的身份上报，理论上有账号风险，社区暂无封号案例"
		row.tip = "每首歌开始和结束时，像官方 Windows 客户端一样上传加密的播放日志，计入最近播放、听歌足迹和累计听歌，不足 30 秒的由" + accountSourceName() + "自己标出。这是" + accountSourceName() + "未公开的接口：理论上存在账号风险，目前社区里还没有因此被封号的案例；" + accountSourceName() + "也可能随时不再计入。默认关闭"
	}
	if accountSource() != music.NetEase {
		row.desc = "由插件上报给" + accountSourceName() + "，有没有账号风险取决于插件的做法"
		row.tip = "听过的歌由「" + accountSourceName() + "」插件上报，怎么计入由" + accountSourceName() + "决定。默认关闭"
	}
	k.rowOf(row, func() {
		k.toggle("scrobble", "计入"+accountSourceName()+"听歌记录", a.scrobbleOn, func() bool { return a.profile == nil }, func() { a.setScrobble(!a.scrobbleOn()) })
	})
}

// scaleChoices are sizes of lyrics, from small to large, in tenths.
func scaleChoices(from, to int) (labels []string, values []float64) {
	for v := from; v <= to; v += 10 {
		labels = append(labels, fmt.Sprintf("%d%%", v))
		values = append(values, float64(v)/100)
	}
	return labels, values
}

// scaleLabel names a size of scaleChoices, 0 being 1.
func scaleLabel(v float64) string {
	if v <= 0 {
		v = 1
	}
	return fmt.Sprintf("%d%%", int(math.Round(v*10))*10)
}

// themeRows choose the theme, its colors, what the window is made of and
// the app's icon.
func (a *app) themeRows(k *settingsKit) {
	ink, s := k.ink, &a.settings
	k.row("深浅", "外观用浅色、深色，或跟着系统切换", func() {
		modes := []string{"light", "dark", "system"}
		k.pickIcons("appearance", func() int { return max(0, slices.Index(modes, s.Appearance)) }, []*ui.SVG{iconSun, iconMoon, iconMonitor}, func(i int) {
			// The new theme grows out of the segment chosen: the choice
			// is the setting's at once, the theme the window's once the
			// window as it was is kept (applyAppearance, in changed).
			s.Appearance = modes[i]
			a.revealTheme(a.mk.segAt, a.changed)
		}, "浅色", "深色", "跟随系统")
	})
	settingsBy(k, func() bool { return s.material() < 0 }, a.materialRow)
	a.materialParts(k)
	// One row for where the accent comes from: a color of ours, the
	// desktop's, the cover's or one of the listener's own, a swatch
	// each, the one chosen ringed.
	k.row("主题色", "窗口和侧栏的底色、按钮与高亮都跟着它；也可以"+onSystem("跟随", "主题色")+"、当前歌曲的封面，或自己调一个颜色", func() {
		by(func() [4]string {
			art := ""
			if tr := a.pl.Current(); tr != nil {
				art = tr.Album.ImageURL
			}
			return [4]string{fmt.Sprint(a.pal.dark, s.Accent == accentSystem), a.sysAccent, art}
		}, func([4]string) {
			dark := a.pal.dark
			base := paletteFor(ui.Untrack(ui.Current().Theme))
			// Whether the accent is the one of hex, rather than the cover's.
			is := func(hex string) func() bool {
				return func() bool { return !s.AccentCover && s.Accent == hex }
			}
			ui.Row().Style(style.Wrap(true)).Style(style.Gap(2)).Style(style.Justify(style.End)).Style(style.Align(style.Center)).Children(func() {
				for _, ac := range accentColors {
					fill := base.accent
					if ac.hex != "" {
						fill = accentFor(style.Hex(ac.hex), dark)
					}
					a.accentSwatch(ink, "主题色："+ac.label, is(ac.hex), func(b ui.Element) { b.Style(style.Background(fill)) }).OnClick(func() {
						s.Accent, s.AccentCover = ac.hex, false
						a.changed()
					})
				}
				ui.Box().Style(style.Width(1), style.Height(16)).Style(style.Margin(0, 6)).Style(style.Background(ink.line))
				if a.sysAccent != "" || s.Accent == accentSystem {
					sys := base.accent
					if a.sysAccent != "" {
						sys = accentFor(style.Hex(a.sysAccent), dark)
					}
					a.accentSwatch(ink, onSystem("跟随", "主题色"), is(accentSystem), func(b ui.Element) {
						b.Style(style.Background(sys)).Style(centered).Children(func() { ui.Icon(iconMonitor).Style(style.Width(11), style.Height(11)).Style(style.TextColor(white)) })
					}).OnClick(func() {
						s.Accent, s.AccentCover = accentSystem, false
						a.changed()
					})
				}
				art := ""
				if tr := a.pl.Current(); tr != nil {
					art = tr.Album.ImageURL
				}
				a.accentSwatch(ink, "跟随当前歌曲的封面", func() bool { return s.AccentCover }, func(b ui.Element) {
					if art == "" {
						b.Style(style.Background(ink.hover)).Style(centered).Children(func() { ui.Icon(iconDisc).Style(style.Width(12), style.Height(12)).Style(style.TextColor(ink.muted)) })
						return
					}
					b.Children(func() { a.coverFill(just(art), 60, 11) })
				}).OnClick(func() {
					s.AccentCover = !s.AccentCover
					a.changed()
				})
				own := func() bool {
					if s.AccentCover || s.Accent == "" || s.Accent == accentSystem {
						return false
					}
					for _, ac := range accentColors {
						if ac.hex == s.Accent {
							return false
						}
					}
					return true
				}
				var wheel ui.Element
				a.accentSwatch(ink, "自定义主题色", own, func(b ui.Element) {
					wheel = b
					b.Draw(func(pt *ui.Painter, r ui.Rect) { colorWheel(pt, r) })
				}).OnClick(func() {
					a.growFrom("accent", wheel, 11) // the picker flies out of the wheel
					draft := base.accent
					if hex := a.chosenAccent(); hex != "" {
						draft = style.Hex(hex)
					}
					a.settingsView.accentDraft = accentPick{open: true, color: draft}
					a.redraw()
				})
			})
		})
	})
	// The app's icon as it runs: a preview of each, the one chosen
	// ringed. The listener's own asks for a picture, and for another
	// once it is the one chosen.
	where := "任务栏和托盘里的图标，跟着浅色、深色换配色"
	switch {
	case runtime.GOOS == "darwin":
		where = "Cloudy 开着时程序坞里的图标，跟着浅色、深色换配色"
	case canSetShortcutIcon:
		where = "任务栏、托盘和快捷方式的图标，跟着浅色、深色换配色"
	}
	k.row("应用图标", where, func() {
		by(func() string { return fmt.Sprint(a.pal.dark, s.IconLook == "custom", a.customIconAt) }, func(string) {
			dark := a.pal.dark
			ui.Row().Style(style.Gap(4)).Style(style.Align(style.Center)).Children(func() {
				for _, l := range iconLooks {
					on := func() bool { return s.IconLook == l.id }
					var bmp *ui.Bitmap
					label := "应用图标：" + l.label
					tip := label
					if l.id == "custom" {
						_, bmp = readCustomIcon(a.customIconAt)
						switch {
						case bmp == nil:
							label = "选一张图片做应用图标"
						case on():
							label = "换一张图片做应用图标"
						}
						tip = label + "\n" + customIconTip
					} else {
						bmp = brandBitmap(l.id, dark)
					}
					a.iconSwatch(ink, label, tip, on, bmp).OnClick(func() {
						if l.id == "custom" && (bmp == nil || on()) {
							a.pickCustomIcon()
							return
						}
						s.IconLook = l.id
						a.changed()
					})
				}
			})
		})
	})
}

// accentSwatch is a swatch of the accent row: a round of 22, filled by
// fill, ringed 3 out while it is chosen and lifting a little under the
// pointer. It reports a click.
func (a *app) accentSwatch(ink paneInk, label string, on func() bool, fill func(dot ui.Element)) ui.Element {
	// The ring is the swatch's outline, 2 wide, leaving 2 between it and
	// the round: both laid out in the swatch and moved by its pose, so
	// they stay on one center at any scale.
	const box, dot = 30, 22
	b := ui.ButtonBase().Style(style.Width(box), style.Height(box)).Style(style.Radius(999)).Style(centered).FocusRing(false).Label(label).Tooltip(label)
	ring := easedOn(on, motionHover)
	b.Style(style.When(now(func() bool { return !on() }), style.Hover(style.Scale(1.08))), turnCard, a.pressTo(.96))
	b.Children(func() {
		ui.Box().Style(fills, style.Radius(999), style.BorderWidth(2), style.BorderColor(ink.text), ui.LiveOpacity(ring)).PassThrough(true)
		d := ui.Box().Style(style.Width(dot), style.Height(dot)).Style(style.Radius(999)).Style(style.BorderWidth(0.5), style.BorderColor(ink.line))
		fill(d)
	})
	return b
}

// iconSwatch is a preview of an app icon: the icon at 26, ringed while it
// is chosen and lifting a little under the pointer, or a plus where there
// is no picture yet. It reports a click.
func (a *app) iconSwatch(ink paneInk, label, tip string, on func() bool, bmp *ui.Bitmap) ui.Element {
	const box, icon = 34, 26
	b := ui.ButtonBase().Style(style.Width(box), style.Height(box)).Style(style.Radius(8)).Style(centered).FocusRing(false).Label(label).Tooltip(tip)
	ring := easedOn(on, motionHover)
	b.Style(style.When(now(func() bool { return !on() }), style.Hover(style.Scale(1.08))), turnCard, a.pressTo(.96))
	b.Children(func() {
		ui.Box().Style(fills, style.Radius(8), style.BorderWidth(2), style.BorderColor(ink.text), ui.LiveOpacity(ring)).PassThrough(true)
		if bmp == nil {
			ui.Box().Style(style.Width(icon-2), style.Height(icon-2)).Style(style.Radius(8)).Style(style.Background(ink.hover)).Style(centered).Children(func() {
				ui.Icon(iconPlus).Style(style.Width(12), style.Height(12)).Style(style.TextColor(ink.muted))
			})
			return
		}
		ui.Image(bmp).Fit(ui.Contain).Style(style.Width(icon), style.Height(icon))
	})
	return b
}

// shortPath is a folder as a row's value says it: its last two names, the
// whole of it in the row's tooltip and its menu.
func shortPath(dir string) string {
	var parts []string
	for _, p := range strings.FieldsFunc(filepath.Clean(dir), func(r rune) bool { return r == '\\' || r == '/' }) {
		if p != "" {
			parts = append(parts, p)
		}
	}
	if n := len(parts); n > 2 {
		parts = parts[n-2:]
	}
	return strings.Join(parts, " › ")
}

// cacheAmount says n bytes as the cache rows do: 76 MB, 1.2 GB, 2 GB.
func cacheAmount(n int64) string {
	if n >= 1<<30 {
		if g := float64(n) / (1 << 30); g == math.Trunc(g) {
			return fmt.Sprintf("%d GB", int(g))
		} else {
			return fmt.Sprintf("%.1f GB", g)
		}
	}
	return fmt.Sprintf("%d MB", max(n, 0)>>20)
}

// settingSlider is a slider of a setting, from 0 to 1 and def by default,
// with how far it is said beside it, brighter where it is not def. It keeps
// the settings as the pointer lets go, rather than at each step of a drag.
func (a *app) settingSlider(label string, v *float64, def float64, on bool, ink paneInk) {
	opacity := float32(1)
	if !on {
		opacity = 0.4
	}
	ui.Row().Style(style.Gap(10)).Style(style.Align(style.Center)).Style(style.Opacity(opacity)).Children(func() {
		dirty, held := false, false
		save := func() {
			if dirty {
				dirty = false
				a.settings.save()
			}
		}
		ui.OnCleanup(save)
		a.tickSlider(tickSlider{label: label, v: v, def: def, size: 1, off: !on, changed: func() {
			dirty = true
			if !held {
				save()
			}
			a.redraw()
		}, held: func(down bool) {
			held = down
			if !down {
				save()
			}
		}}).Style(style.Width(206))
		percent := func(v float64) int { return int(math.Round(v * 100)) }
		ui.Text(now(func() string { return fmt.Sprintf("%d%%", percent(*v)) })).Style(style.FontSize(12), style.FontFeatures("tnum"), style.Width(36), style.Shrink(0), style.TextAlign(style.End),
			style.TextColor(now(func() style.Color {
				if percent(*v) != percent(def) {
					return ink.text
				}
				return ink.muted
			})))
	})
}

// searching reports whether the settings show what a search found.
func (v *settingsView) searching() bool { return strings.TrimSpace(v.query) != "" }

// neteaseLevels says whether source's songs play at NetEase's levels, by
// Settings.Quality: its own, and those of no other source.
func neteaseLevels(source string) bool {
	return source == music.NetEase || source == music.Local || source == ""
}

// levelsOf are the levels source's songs may play at, the lowest first, as
// it names them: none for a source not installed, or that streams nothing.
// NetEase's are Cloudy's own, needing the memberships its plugin names.
func levelsOf(source string) []music.Quality {
	if neteaseLevels(source) {
		source = music.NetEase
	}
	src, err := sources.Of(music.Ref{Source: source})
	var theirs []music.Quality
	if err == nil && src.Can("stream") {
		theirs = slices.Clone(src.Info().Qualities)
		for i, q := range theirs {
			if q.Needs != nil && strings.TrimSpace(q.Needs.Label) == "" {
				theirs[i].Needs = nil
			}
		}
	}
	if source != music.NetEase {
		return theirs
	}
	named := slices.ContainsFunc(theirs, func(q music.Quality) bool { return q.Needs != nil })
	qs := make([]music.Quality, len(qualityLevels))
	for i, q := range qualityLevels {
		qs[i] = music.Quality{ID: q.level, Label: q.label, Needs: neteaseNeeds(q.level)}
		if named {
			at := slices.IndexFunc(theirs, func(t music.Quality) bool { return t.ID == q.level })
			if at >= 0 {
				qs[i].Needs = theirs[at].Needs
			}
		}
	}
	return qs
}

// qualityFor is the level to stream source's songs at: the one the listener
// picked for it, or for a source other than NetEase the middle of the
// levels it offers until they do.
func (a *app) qualityFor(source string) string {
	if neteaseLevels(source) {
		return a.settings.Quality
	}
	if q := a.settings.SourceQuality[source]; q != "" {
		return q
	}
	src, err := sources.Of(music.Ref{Source: source})
	if err != nil {
		return ""
	}
	qs := src.Info().Qualities
	if len(qs) == 0 {
		return ""
	}
	return qs[len(qs)/2].ID
}

// A probe needs the rows synchronously and must leave no binding behind.
// Keep a group's query and its position on the card for later rebuilds.
func settingsBy[T comparable](k *settingsKit, key func() T, rows func(*settingsKit)) {
	if k.probe {
		rows(k)
		return
	}
	start := *k
	by(key, func(_ T) { part := start; rows(&part) })
	k.rows++
}
