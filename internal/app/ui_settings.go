package app

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/legacy/ui"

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
var warnColor = ui.Hex("#e0a84e")

// dangerColor is the color of a button that deletes what it names.
var dangerColor = ui.Hex("#e5484d")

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
	// Every window, the floating ones too, from their next frame.
	ui.SetIgnoreReduceMotion(a.settings.IgnoreSystemMotion)
	if a.win != nil {
		// The theme source reaches the app's loop, which a view built in a
		// test has none of.
		a.settings.applyAppearance()
		if material := a.settings.mainWindowMaterial(); material != a.windowMaterial {
			a.windowMaterial = material
			a.win.SetVibrancy(material)
		}
	}
	if a.notch != nil {
		a.notch.setEnabled(a.settings.Notch)
	}
	a.redraw()
}

// settingsPanel is the settings, a pane over the window while they are open.
func (a *app) settingsPanel(c *ui.Context) {
	if a.settingsView.open && a.settingsView.tab == settingsAccount && !installedSource(accountSource()) {
		a.settingsView.tab = settingsPlayback
	}
	w, h := c.Size()
	ink := a.inkOn(false)
	a.settingsView.drawn = a.dialogProgress(c, "settings", 0.3, &a.settingsView.open, func(panel ui.Element, _ float32, _ bool) {
		// It grows from the corner of who listens, whose row opens it.
		panel.Width(min(940, w-48)).Height(max(h-72, 320)).TextColor(ink.text).Label("设置")
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			a.scalingBody(c, func() {
				ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
					a.settingsSidebar(c)
					a.settingsBody(c)
				})
				ui.Box(c).Absolute().Top(16).Right(16).Children(func() {
					// Over Now Playing in small, pinned under it, it is as
					// Now Playing's own buttons are: light on a shade.
					// Over a page scrolled under it, it is solid, for the cards
					// not to show through.
					fg, bg := ink.muted, ink.hover
					if a.settingsScrolled() {
						bg = a.settingsPlate()
					}
					if a.previewPinned() {
						fg, bg = a.inkOn(true).text, ui.RGBA(0, 0, 0, 0.28)
					}
					close := iconButton(c.Key("close"), iconX, 14, fg, "关闭")
					close.Background(close.AnimateColor("pinned", bg, motionHover)).TextColor(close.AnimateColor("pinned-ink", fg, motionHover))
					if close.Clicked() {
						a.settingsView.open = false
					}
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
		return v.searchScroll.Y > 8
	}
	return v.scroll[v.tab].Y > 8
}

// settingsPlate is a small control's fill over what scrolls under it.
func (a *app) settingsPlate() ui.Color {
	if a.pal.dark {
		return ui.Hex("#3a3940")
	}
	return white
}

func (a *app) globalGlassDialog(c *ui.Context) {
	sv := &a.settingsView
	if !sv.open {
		sv.confirmGlass = false
	}
	a.dialog(c, "confirm-global-glass", 0.25, &sv.confirmGlass, func(panel ui.Element) {
		ink := a.inkOn(false)
		panel.Width(410).TextColor(ink.text).Label("全局液态玻璃确认")
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			dialogHeader(c, ink, "开启全局液态玻璃？", "", func() { sv.confirmGlass = false })
			ui.Row(c).PaddingX(28).Gap(8).AlignItems(ui.Start).Children(func() {
				ui.Icon(c, iconWarn).Size(16, 16).Shrink(0).TextColor(warnColor)
				ui.Text(c, "实时折射会增加性能开销，部分背景下文字可能略难读。").
					FontSize(13).LineHeight(1.4).TextColor(ink.muted).Shrink(1).MinWidth(0)
			})
			dialogFooter(c, func() {
				if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
					sv.confirmGlass = false
				}
				if primaryButton(c.Key("confirm"), "确认开启", nil, a.pal, false).Clicked() {
					sv.confirmGlass = false
					a.settings.GlobalGlass = true
					a.leavePowerSaver()
					a.changed()
				}
			})
		})
	})
}

// settingsSidebar keeps the destinations, and the search over all of them,
// visible while their contents scroll.
func (a *app) settingsSidebar(c *ui.Context) {
	ink := a.inkOn(false)
	searching := strings.TrimSpace(a.settingsView.query) != ""
	line := ink.line
	ui.Column(c.Key("settings-nav")).Width(224).Shrink(0).Padding(22, 12, 16, 14).Gap(2).Label("设置分类").Draw(func(p *ui.Painter, r ui.Rect) {
		// A hairline between it and what it lists.
		p.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y + 20, W: 1, H: r.H - 40}, line, 0)
	}).Children(func() {
		field := ui.Row(c.Key("settings-search")).Height(34).PaddingX(10).Gap(8).Radius(8).AlignItems(ui.Center).
			Background(ink.hover).Margin(0, 0, 12, 0)
		field.Children(func() {
			ui.Icon(c, iconSearch).Size(15, 15).Shrink(0).TextColor(ink.muted)
			in := ui.TextInputBase(c.Key("settings-query"), &a.settingsView.query).Bind(&a.settingsView.searchBox).Grow(1).MinWidth(0).
				FontSize(13).Label("搜索设置").Placeholder("搜索")
			if in.Changed() {
				a.settingsView.searchScroll = ui.ScrollState{}
			}
			if a.settingsView.query != "" {
				if iconButton(c.Key("settings-clear"), iconX, 11, ink.muted, "清除搜索").Size(22, 22).Clicked() {
					a.settingsView.query = ""
				}
			}
		})
		ui.Scroll(c.Key("settings-nav-list")).Grow(1).MinHeight(0).Gap(2).Margin(0, -6, 0, -6).Padding(0, 6).Children(func() { a.settingsNavItems(c, ink, searching) })
	})
}

// settingsNavItems are the categories: who listens first, as a card,
// then the rest, each with its icon on a small square, the accent's
// where it is the one chosen.
func (a *app) settingsNavItems(c *ui.Context, ink paneInk, searching bool) {
	for i, category := range settingsCategories {
		selected := a.settingsView.tab == settingsCategory(i) && !searching
		account := settingsCategory(i) == settingsAccount
		if account && !installedSource(accountSource()) {
			continue
		}
		button := ui.ButtonBase(c.Key(category.label)).Gap(10).AlignItems(ui.Center).Justify(ui.Start).
			FocusRing(false).Label("设置分类：" + category.label).Selected(selected)
		if account {
			button.Padding(8, 10).Radius(14).Margin(0, 0, 12, 0)
		} else {
			button.Height(36).PaddingX(8).Radius(8)
			if category.gap {
				button.Margin(12, 0, 0, 0)
			}
		}
		bg, weight := ui.Transparent, 400
		if selected {
			bg, weight = ink.press, 600
		} else if button.Hovered() {
			bg = ink.hover.Alpha(0.6)
		}
		// At once, as the page it names changes at once.
		button.Background(bg).TextColor(ink.text)
		button.Children(func() {
			if account {
				name, sub := "未登录", "登录"+accountSourceName()+"账号"
				if a.profile != nil {
					name, sub = a.profile.Name, accountSourceName()+"账号"
					a.avatar(c, a.profile.ImageURL, 42, ink.press)
				} else {
					ui.Box(c).Size(42, 42).Radius(999).Center().Shrink(0).Background(ink.press).Children(func() {
						ui.Icon(c, iconUser).Size(20, 20).TextColor(ink.muted)
					})
				}
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, name).FontSize(15).FontWeight(600).SingleLine()
					ui.Text(c, sub).FontSize(12).TextColor(ink.muted).SingleLine()
				})
				return
			}
			// One color in the whole list: the accent, on the one chosen.
			tile, glyph := ink.hover, ink.muted
			if selected {
				tile, glyph = a.pal.accent, white
			}
			ui.Box(c).Size(24, 24).Radius(8).Center().Shrink(0).Background(tile).Children(func() {
				ui.Icon(c, category.icon).Size(15, 15).TextColor(glyph)
			})
			ui.Text(c, category.label).FontSize(14).FontWeight(weight)
		})
		if button.Clicked() {
			a.settingsView.tab = settingsCategory(i)
			a.keepNpGear(a.settingsView.tab)
			a.settingsView.query = ""
			a.support.page = false
		}
	}
}

// A settingsKit builds the rows of the settings: in groups, on cards, with
// hairlines between. While the listener searches, it builds only the rows
// whose words match, and the groups and categories that have one; to know
// which, a category is first run as a probe, which counts rows and builds
// nothing.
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
	key, name string // name is what it is called, as 管理台历内容
	open      bool
	toggle    func()
	hovered   bool     // whether the pointer is over it
	lit       ui.Color // its light under the pointer
	at        ui.Rect  // where it is in the window, for what it opens to grow out of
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
		ui.Box(k.c).Height(top - 10) // the about card heads its page, untitled
	} else {
		ui.Text(k.c, title).FontSize(12.5).FontWeight(600).TextColor(k.ink.muted).Margin(top, 0, 8, 16)
	}
	k.card(rows)
}

// cardColors are the fill and edge of a card on the settings' pane.
func (a *app) cardColors() (fill, edge ui.Color) {
	if a.pal.dark {
		return white.Alpha(0.05), white.Alpha(0.09)
	}
	return white.Alpha(0.6), ui.RGBA(0, 0, 0, 0.07)
}

func (k *settingsKit) card(rows func()) {
	n := k.rows
	k.rows = 0
	fill, edge := k.a.cardColors()
	card := ui.Column(k.c).Background(fill)
	if k.plain {
		card.Radius(max(14, k.radius))
	} else {
		card.Radius(20).Border(0.5, edge)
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
func (k *settingsKit) sub(label, desc string, on bool, control func()) {
	if !on && !k.searching {
		return
	}
	k.rowOf(settingRow{label: label, desc: desc, sub: true}, control)
}

func (k *settingsKit) rowOf(r settingRow, control func()) {
	if !k.match(r.label, r.desc, r.tip) {
		return
	}
	if k.probe {
		k.hits++
		return
	}
	c, ink := k.c, k.ink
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
	row.Padding(11, 20, 11, left).Gap(20).AlignItems(ui.Center).MinHeight(62).
		Draw(func(p *ui.Painter, b ui.Rect) {
			rowLit(p, b, r.opens)
			if !first {
				p.Fill(ui.Rect{X: b.X + 20, Y: b.Y, W: b.W - 40, H: 1}, line, 0)
			}
			if sub {
				p.Fill(ui.Rect{X: b.X + 30, Y: b.Y + 16, W: 2, H: b.H - 32}, line, 1)
			}
		}).
		Children(func() {
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, r.label).FontSize(14).FontWeight(500).Shrink(1).MinWidth(0)
					if r.badge != "" {
						ui.Box(c).Height(20).PaddingX(8).Radius(999).Center().Shrink(0).Background(ink.hover).Border(0.5, ink.line).Children(func() {
							ui.Text(c, r.badge).FontSize(11).FontWeight(600).TextColor(ink.muted)
						})
					}
					if r.tip != "" {
						infoTip(c, r.tip, ink)
					}
				})
				if r.desc != "" {
					if r.warn {
						ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
							ui.Icon(c, iconWarn).Size(13, 13).Shrink(0).TextColor(warnColor)
							ui.Text(c, r.desc).FontSize(12.5).TextColor(warnColor).LineHeight(1.4).Shrink(1).MinWidth(0)
						})
					} else {
						ui.Text(c, r.desc).FontSize(12.5).TextColor(ink.muted).LineHeight(1.4)
					}
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(control)
		})
}

// subIndent is how far in a sub-row stands from the row it belongs to.
const subIndent = 18

// plainRow is a row as the settings have them: its name, and its
// control at the end of the line; under its name what it has to say
// only if that is a caution or how things stand, or while searching,
// where it may be what was found.
func (k *settingsKit) plainRow(r settingRow, first bool, control func()) {
	c, ink := k.c, k.ink
	line := ink.line.Alpha(0.75)
	// A row of the one above it stands in from it, its hairline with it.
	left := float32(16)
	if r.sub {
		left += subIndent
	}
	// Under its name only a caution, or anything while searching, where it
	// may be what was found. How things stand is its value, at its end
	// (keep); what it is, said as the pointer rests on its name.
	said := r.desc != "" && (r.warn || k.searching)
	state := r.keep && r.desc != "" && !said
	row := k.rowOpening(r.opens)
	row.Padding(4, 12, 4, left).Gap(16).AlignItems(ui.Center).MinHeight(48).
		Draw(func(p *ui.Painter, b ui.Rect) {
			rowLit(p, b, r.opens)
			if !first {
				p.Fill(ui.Rect{X: b.X + left, Y: b.Y, W: b.W - left, H: 1}, line, 0)
			}
		}).
		Children(func() {
			// Three characters at least, whatever its control asks for.
			ui.Column(c).Grow(1).Shrink(1).MinWidth(44).Gap(3).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					label := ui.Text(c, r.label).FontSize(14).Shrink(1).MinWidth(0)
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
						ui.Box(c).Height(20).PaddingX(8).Radius(999).Center().Shrink(0).Background(ink.hover).Children(func() {
							ui.Text(c, r.badge).FontSize(11).FontWeight(600).TextColor(ink.muted)
						})
					}
				})
				if said {
					color := ink.muted
					if r.warn {
						color = warnColor
					}
					ui.Text(c, r.desc).FontSize(12).TextColor(color).LineHeight(1.4)
				}
			})
			ui.Row(c).Gap(4).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
				if state {
					ui.Text(c, r.desc).FontSize(14).TextColor(ink.muted).SingleLine().Shrink(1).MinWidth(0).Margin(0, 6, 0, 0).Tooltip(r.desc)
				}
				control()
			})
		})
}

// infoTip is an ⓘ that says tip as the pointer is over it.
func infoTip(c *ui.Context, tip string, ink paneInk) {
	ui.Box(c.Key("tip")).Size(16, 16).Center().Shrink(0).Tooltip(tip).Label(tip).Children(func() {
		ui.Icon(c, iconInfo).Size(14, 14).TextColor(ink.faint)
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
func (k *settingsKit) button(key any, label string, icon *ui.SVG, disabled, danger bool) ui.Element {
	b := settingAction(k.c.Key(key), k.ink, k.ink.text, label, icon, disabled, danger)
	if b.Clicked() {
		k.a.pressedFrom(b, 14) // what it opens flies out of it
	}
	return b
}

// settingAction is an action of the settings' rows (settingsKit.button), its
// words in color. Of the icons only two show: a + before them, and the arrow
// out after them.
func settingAction(c *ui.Context, ink paneInk, color ui.Color, label string, icon *ui.SVG, disabled, danger bool) ui.Element {
	b := ui.ButtonBase(c).Height(32).PaddingX(8).Gap(5).Radius(8).AlignItems(ui.Center).Shrink(0).
		FocusRing(false).Label(label).Disabled(disabled)
	hot := b.Hovered() && !disabled
	bg, fg := ui.Transparent, color
	if danger {
		fg = ink.muted
		if hot {
			fg = dangerColor
		}
	}
	if hot {
		bg = ink.hover
	}
	b.Background(b.AnimateColor("bg", bg, motionHover)).TextColor(b.AnimateColor("fg", fg, motionHover))
	if disabled {
		b.Opacity(0.4)
	}
	b.Children(func() {
		if icon == iconPlus {
			ui.Icon(c, icon).Size(13, 13)
		}
		ui.Text(c, label).FontSize(14).FontWeight(500).SingleLine()
		if icon == iconExternal {
			ui.Icon(c, icon).Size(12, 12).Shrink(0)
		}
	})
	return b
}

// back is the way back from a page within a category, over its title.
func (k *settingsKit) back(key, to string, run func()) {
	c, ink := k.c, k.ink
	b := ui.ButtonBase(c.Key(key)).Height(28).Padding(0, 10, 0, 6).Gap(4).Radius(999).AlignItems(ui.Center).
		AlignSelf(ui.Start).FocusRing(false).Label("返回"+to).Margin(0, 0, 6, -4)
	bg := ui.Transparent
	if b.Hovered() {
		bg = ink.hover
	}
	b.Background(b.AnimateColor("bg", bg, motionHover)).TextColor(ink.muted).Children(func() {
		ui.Icon(c, iconBack).Size(14, 14)
		ui.Text(c, to).FontSize(13)
	})
	if b.Clicked() {
		run()
	}
}

// pick is a segmented control, for a choice of two or three short words
// (four characters at most, no membership tag): the rest are a value and
// its ⌄ (choose). It reports a change.
func (k *settingsKit) pick(key, label string, i *int, labels ...string) bool {
	return k.a.segmentedControl(k.c.Key(key), i, labels, true, nil)
}

// pickTips is pick with each of labels explained, as the pointer rests on
// it, by its tip.
func (k *settingsKit) pickTips(key string, i *int, tips []string, labels ...string) bool {
	return k.a.segmentedTips(k.c.Key(key), i, labels, tips)
}

// pickIcons is pick of icons, named by labels, as 外观's sun, moon and
// screen.
func (k *settingsKit) pickIcons(key string, i *int, icons []*ui.SVG, labels ...string) bool {
	return k.a.segmentedIcons(k.c.Key(key), i, icons, labels, nil)
}

// menu is a value with what can be done with it, as a folder's path: its
// ⌄ opens the actions, run with the one chosen.
func (k *settingsKit) menu(key, label, value string, actions []string, run func(i int)) {
	shown := value
	changed := k.a.valueSelect(k.c.Key(key), label, &shown, actions)
	if !changed {
		return
	}
	for i, act := range actions {
		if act == shown {
			run(i)
		}
	}
}

// confirm is an action that takes something away for good, as 清除: asked
// once, it asks again, red, for a few seconds, and does it only then.
func (k *settingsKit) confirm(key, label string, disabled bool, run func()) {
	v := &k.a.settingsView
	asking := v.confirming == key && time.Since(v.confirmAt) < 4*time.Second
	words, ink := label, k.ink
	if asking {
		words = "确认" + label
		ink.muted = dangerColor
	}
	b := settingAction(k.c.Key(key), ink, ink.text, words, nil, disabled, true)
	if !b.Clicked() {
		return
	}
	if asking {
		v.confirming = ""
		run()
		return
	}
	v.confirming, v.confirmAt = key, time.Now()
	a := k.a
	time.AfterFunc(4*time.Second, func() { a.post(a.redraw) })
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
	c, ink := k.c, k.ink
	first := k.rows == 0
	k.rows++
	line := ink.line.Alpha(0.75)
	b := ui.ButtonBase(c.Key(key)).Padding(4, 12, 4, 16).Gap(8).MinHeight(48).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(label)
	hot := b.Hovered()
	b.Draw(func(p *ui.Painter, r ui.Rect) {
		if hot {
			p.Fill(ui.Rect{X: r.X + 4, Y: r.Y + 2, W: r.W - 8, H: r.H - 4}, ink.hover, 8)
		}
		if !first {
			p.Fill(ui.Rect{X: r.X + 16, Y: r.Y, W: r.W - 16, H: 1}, line, 0)
		}
	}).TextColor(ink.text).Children(func() {
		ui.Icon(c, iconPlus).Size(14, 14).Shrink(0)
		ui.Text(c, label).FontSize(14).FontWeight(500)
	})
	if b.Clicked() {
		run()
	}
}

func settingButton(c *ui.Context, ink paneInk, label string, icon *ui.SVG, disabled, danger bool) ui.Element {
	b := ui.ButtonBase(c).Height(32).PaddingX(16).Gap(6).Radius(999).AlignItems(ui.Center).Shrink(0).
		FocusRing(false).Label(label).Disabled(disabled)
	bg, fg := ink.hover, ink.text
	if danger {
		fg = dangerColor
	}
	if b.Hovered() && !disabled {
		bg = ink.press
	}
	b.Background(b.AnimateColor("bg", bg, motionHover)).Border(0.5, ink.line).TextColor(fg)
	if disabled {
		b.Opacity(0.45)
	}
	pose := ui.Pose{}
	if b.Pressed() && !disabled {
		pose.Scale = 0.96
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14)
		}
		ui.Text(c, label).FontSize(13.5).FontWeight(500).SingleLine()
	})
	return b
}

// choose is a select of a setting among labels, calling pick with the one
// chosen.
func (k *settingsKit) choose(key, label, chosen string, labels []string, pick func(i int)) {
	changed := k.a.valueSelect(k.c.Key(key), label, &chosen, labels)
	if changed {
		for i, l := range labels {
			if l == chosen {
				pick(i)
			}
		}
	}
}

// chooseLevel is choose for levels of audio, each marked with the membership
// it needs.
func (k *settingsKit) chooseLevel(key, label, chosen string, labels []string, needs []*music.Needs, pick func(i int)) {
	k.a.selectNeeds = needs
	defer func() { k.a.selectNeeds = nil }()
	k.choose(key, label, chosen, labels, pick)
}

// toggle is the switch of a setting, calling then as it changes.
func (k *settingsKit) toggle(key, label string, on *bool, disabled bool, then func()) {
	if settingSwitch(k.c.Key(key), on).Label(label).Disabled(disabled).Changed() {
		if then != nil {
			then()
		}
		k.a.changed()
	}
}

// settingsBody shows one category, keeping its scroll position between
// visits, or while the listener searches, what matches in all of them.
func (a *app) settingsBody(c *ui.Context) {
	k := &settingsKit{a: a, c: c, ink: a.inkOn(false), plain: true, query: strings.ToLower(strings.TrimSpace(a.settingsView.query))}
	k.searching = k.query != ""
	key, scroll, label := any(a.settingsView.tab), &a.settingsView.scroll[a.settingsView.tab], settingsCategories[a.settingsView.tab].label
	if k.query != "" {
		key, scroll, label = "search", &a.settingsView.searchScroll, "搜索"
	}
	// It passes under the pane's own edges, not cut off short of them; its
	// scroll bar alone keeps clear of the round corners. 播放页's keeps
	// clear above, where its preview is pinned.
	const clear = 22
	top := float32(0)
	if a.settingsView.tab == settingsNowPlaying && !k.searching {
		top = clear
	}
	viewport := ui.Box(c.Key("settings-viewport")).Grow(1).Shrink(1).MinWidth(0).Margin(top, 0, 0, 0)
	viewport.Draw(func(p *ui.Painter, r ui.Rect) { a.settingsView.viewTop = r.Y })
	// Keep settings text on the final target. An edge Effect resamples the
	// entire viewport, softening even the text well outside its fade band.
	viewport.Children(func() {
		page := ui.Scroll(c.Key(key)).Label(label+"设置项").TrackScroll(scroll).Fill().Padding(4+clear-top, 30, 12+clear, 26).ScrollbarInsets(clear-top, 0, clear, 0)
		if a.motion != motionOff {
			// The category before goes at once, nearly: the next comes in
			// over where it was.
			page.Transition(ui.ElementTransition{Animation: &settingsLeave, Exit: &ui.Motion{}})
		}
		// Not as the settings open: they come in whole.
		swap := a.motion != motionOff && !a.dialogScaling
		if swap {
			// The scroll only fades, its clip where it is: moved, a clip
			// is drawn on the CPU, and the whole page with it.
			a.enterAfterPaint(page, ui.Pose{Fade: 1}, motionSwap)
		}
		body := func() {
			if k.query == "" {
				cat := settingsCategories[a.settingsView.tab]
				if a.settingsView.tab == settingsAbout && a.support.page {
					// 支持 Cloudy, in place of 关于's page, which it goes back to.
					col := ui.Column(c.Key("support"))
					if swap {
						a.enterAfterPaint(col, ui.Pose{Y: 8}, motionSwap)
					}
					col.Children(func() { a.supportPage(k) })
					return
				}
				col := ui.Column(c.Key(a.settingsView.tab))
				if swap {
					// What it holds rises, only moved: a move the renderer
					// folds into where it draws.
					a.enterAfterPaint(col, ui.Pose{Y: 8}, motionSwap)
				}
				col.Children(func() {
					ui.Text(c, cat.label).FontSize(26).FontWeight(700).Margin(0, 40, 0, 4)
					a.settingsPage(k, a.settingsView.tab)
				})
				return
			}
			ui.Text(c, "搜索结果").FontSize(26).FontWeight(700).Margin(0, 40, 0, 4)
			found := false
			for cat := settingsCategory(0); cat < settingsCategoryCount; cat++ {
				if k.count(func() { a.settingsPage(k, cat) }) == 0 {
					continue
				}
				found = true
				ui.Column(c.Key(cat)).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Margin(22, 0, -10, 4).Children(func() {
						ui.Box(c).Size(22, 22).Radius(8).Center().Shrink(0).Background(k.ink.hover).Children(func() {
							ui.Icon(c, settingsCategories[cat].icon).Size(14, 14).TextColor(k.ink.muted)
						})
						ui.Text(c, settingsCategories[cat].label).FontSize(16).FontWeight(700)
					})
					a.settingsPage(k, cat)
				})
			}
			if !found {
				ui.Column(c).Padding(80, 0).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconSearch).Size(28, 28).TextColor(k.ink.faint)
					ui.Text(c, "没有找到「"+strings.TrimSpace(a.settingsView.query)+"」相关的设置").FontSize(14).TextColor(k.ink.muted)
				})
			}
		}
		page.Children(func() {
			body()
			if a.previewPinned() {
				// Scrolled past, Now Playing in small stays at the top of
				// the view, where it stood as it reached it, over the
				// settings passing under it: a scroll's absolute child
				// stays where it is in it. In the scroll, not over it, so
				// that the wheel over it scrolls the page.
				ui.Column(c.Key("np-preview-pin")).Absolute().Top(0).Left(26).Right(30).Children(func() { a.nowPlayingPreview(c, true) })
			}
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
		a.settingsPluginsPage(k)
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
	c, s := k.c, &a.settings
	if !scrobbleWorks {
		// Shown, but not to be turned on, while NetEase counts none of
		// the plays told it: off whatever 1.2.0 kept.
		k.rowOf(settingRow{label: "计入" + accountSourceName() + "听歌记录", badge: "未开放", desc: accountSourceName() + "目前不会计入第三方客户端发来的听歌记录，修好后再开放",
			tip: "把听完或听满 30 秒的歌计入账号的听歌时长和排行"}, func() {
			off := false
			settingSwitch(c.Key("scrobble"), &off).Label("计入" + accountSourceName() + "听歌记录（未开放）").Disabled(true)
		})
		return
	}
	row := settingRow{label: "计入" + accountSourceName() + "听歌记录", desc: "以" + accountSourceName() + " Mac 客户端的身份上报，理论上有账号风险，社区暂无封号案例",
		tip: "听完或听满 30 秒的歌会计入最近播放、听歌排行和累计听歌，" + accountSourceName() + "几分钟后才显示。这是" + accountSourceName() + "未公开的接口，以官方 Mac 客户端的身份发送：理论上存在账号风险，目前社区里还没有因此被封号的案例；" + accountSourceName() + "也可能随时不再计入。默认关闭", warn: true}
	if pairedScrobble() {
		row.desc = "以" + accountSourceName() + " Windows 客户端的身份上报，理论上有账号风险，社区暂无封号案例"
		row.tip = "每首歌开始和结束时，像官方 Windows 客户端一样上传加密的播放日志，计入最近播放、听歌足迹和累计听歌，不足 30 秒的由" + accountSourceName() + "自己标出。这是" + accountSourceName() + "未公开的接口：理论上存在账号风险，目前社区里还没有因此被封号的案例；" + accountSourceName() + "也可能随时不再计入。默认关闭"
	}
	k.rowOf(row, func() {
		k.toggle("scrobble", "计入"+accountSourceName()+"听歌记录", &s.Scrobble, a.profile == nil, nil)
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
	c, ink, s := k.c, k.ink, &a.settings
	k.row("深浅", "外观用浅色、深色，或跟着系统切换", func() {
		modes := []string{"light", "dark", "system"}
		i := 0
		for k, m := range modes {
			if m == s.Appearance {
				i = k
			}
		}
		if k.pickIcons("appearance", &i, []*ui.SVG{iconSun, iconMoon, iconMonitor}, "浅色", "深色", "跟随系统") {
			// The new theme grows out of the segment chosen: the choice
			// is the setting's at once, the theme the window's once the
			// window as it was is kept (applyAppearance, in changed).
			s.Appearance = modes[i]
			a.revealTheme(a.mk.segAt, a.changed)
		}
	})
	a.materialRow(k)
	a.materialParts(k)
	// One row for where the accent comes from: a color of ours, the
	// desktop's, the cover's or one of the listener's own, a swatch
	// each, the one chosen ringed.
	k.row("主题色", "窗口和侧栏的底色、按钮与高亮都跟着它；也可以"+onSystem("跟随", "主题色")+"、当前歌曲的封面，或自己调一个颜色", func() {
		dark := c.Theme().Dark
		base := paletteFor(c.Theme())
		cover := s.AccentCover
		ui.Row(c.Key("accents")).Wrap().Gap(2).Justify(ui.End).AlignItems(ui.Center).Children(func() {
			for _, ac := range accentColors {
				fill := base.accent
				if ac.hex != "" {
					fill = accentFor(ui.Hex(ac.hex), dark)
				}
				if a.accentSwatch(c.Key("accent-"+ac.id), ink, "主题色："+ac.label, !cover && s.Accent == ac.hex, func(b ui.Element) { b.Background(fill) }) {
					s.Accent, s.AccentCover = ac.hex, false
					a.changed()
				}
			}
			ui.Box(c.Key("accent-rule")).Size(1, 16).Margin(0, 6).Background(ink.line)
			if a.sysAccent != "" || s.Accent == accentSystem {
				sys := base.accent
				if a.sysAccent != "" {
					sys = accentFor(ui.Hex(a.sysAccent), dark)
				}
				if a.accentSwatch(c.Key("accent-system"), ink, onSystem("跟随", "主题色"), !cover && s.Accent == accentSystem, func(b ui.Element) {
					b.Background(sys).Center().Children(func() { ui.Icon(c, iconMonitor).Size(11, 11).TextColor(white) })
				}) {
					s.Accent, s.AccentCover = accentSystem, false
					a.changed()
				}
			}
			art := ""
			if tr := a.pl.Current(); tr != nil {
				art = tr.Album.ImageURL
			}
			if a.accentSwatch(c.Key("accent-cover"), ink, "跟随当前歌曲的封面", cover, func(b ui.Element) {
				if art == "" {
					b.Background(ink.hover).Center().Children(func() { ui.Icon(c, iconDisc).Size(12, 12).TextColor(ink.muted) })
					return
				}
				b.Children(func() { a.coverFill(c, art, 60, 11) })
			}) {
				s.AccentCover = !cover
				a.changed()
			}
			own := s.Accent != "" && s.Accent != accentSystem
			for _, ac := range accentColors {
				if ac.hex == s.Accent {
					own = false
				}
			}
			var at ui.Rect
			if a.accentSwatch(c.Key("accent-custom"), ink, "自定义主题色", !cover && own, func(b ui.Element) {
				at = b.Bounds()
				b.Draw(func(pt *ui.Painter, r ui.Rect) { colorWheel(pt, r) })
			}) {
				a.growFromRect("accent", at, at.H/2) // the picker flies out of the wheel
				draft := base.accent
				if hex := a.chosenAccent(); hex != "" {
					draft = ui.Hex(hex)
				}
				a.settingsView.accentDraft = accentPick{open: true, color: draft}
				a.redraw()
			}
		})
	})
	// The app's icon as it runs: a preview of each, the one chosen
	// ringed. The listener's own asks for a picture, and for another
	// once it is the one chosen.
	where := "任务栏"
	if runtime.GOOS == "darwin" {
		where = "程序坞"
	}
	k.row("应用图标", "Cloudy 开着时"+where+"里的图标，跟着浅色、深色换配色；桌面和开始菜单里的快捷方式不变", func() {
		dark := c.Theme().Dark
		ui.Row(c.Key("icons")).Gap(4).AlignItems(ui.Center).Children(func() {
			for _, l := range iconLooks {
				on := s.IconLook == l.id
				var bmp *ui.Bitmap
				label := "应用图标：" + l.label
				tip := label
				if l.id == "custom" {
					_, bmp = readCustomIcon(a.customIconAt)
					switch {
					case bmp == nil:
						label = "选一张图片做应用图标"
					case on:
						label = "换一张图片做应用图标"
					}
					tip = label + "\n" + customIconTip
				} else {
					bmp = brandBitmap(l.id, dark)
				}
				if a.iconSwatch(c.Key("icon-"+l.id), ink, label, tip, on, bmp) {
					if l.id == "custom" && (bmp == nil || on) {
						a.pickCustomIcon()
						continue
					}
					s.IconLook = l.id
					a.changed()
				}
			}
		})
	})
}

// accentSwatch is a swatch of the accent row: a round of 22, filled by
// fill, ringed 3 out while it is chosen and lifting a little under the
// pointer. It reports a click.
func (a *app) accentSwatch(c *ui.Context, ink paneInk, label string, on bool, fill func(dot ui.Element)) bool {
	// The ring is the swatch's outline, 2 wide, leaving 2 between it and
	// the round: both laid out in the swatch and moved by its pose, so
	// they stay on one center at any scale.
	const box, dot = 30, 22
	b := ui.ButtonBase(c).Size(box, box).Radius(999).Center().FocusRing(false).Label(label).Tooltip(label)
	ring := b.AnimateTo("ring", b2f(on), motionHover)
	pose := ui.Pose{}
	if b.Hovered() && !on {
		pose.Scale = 1.08
	}
	b.AnimatePose(a.pressedLift(b, pose), motionHover)
	b.Children(func() {
		if ring > 0.01 {
			ui.Box(c.Key("ring")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(999).Border(2, ink.text.Alpha(ring)).PassThrough()
		}
		d := ui.Box(c.Key("dot")).Size(dot, dot).Radius(999).Border(0.5, ink.line)
		fill(d)
	})
	return b.Clicked()
}

// iconSwatch is a preview of an app icon: the icon at 26, ringed while it
// is chosen and lifting a little under the pointer, or a plus where there
// is no picture yet. It reports a click.
func (a *app) iconSwatch(c *ui.Context, ink paneInk, label, tip string, on bool, bmp *ui.Bitmap) bool {
	const box, icon = 34, 26
	b := ui.ButtonBase(c).Size(box, box).Radius(8).Center().FocusRing(false).Label(label).Tooltip(tip)
	ring := b.AnimateTo("ring", b2f(on), motionHover)
	pose := ui.Pose{}
	if b.Hovered() && !on {
		pose.Scale = 1.08
	}
	b.AnimatePose(a.pressedLift(b, pose), motionHover)
	b.Children(func() {
		if ring > 0.01 {
			ui.Box(c.Key("ring")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(8).Border(2, ink.text.Alpha(ring)).PassThrough()
		}
		if bmp == nil {
			ui.Box(c.Key("none")).Size(icon-2, icon-2).Radius(8).Background(ink.hover).Center().Children(func() {
				ui.Icon(c, iconPlus).Size(12, 12).TextColor(ink.muted)
			})
			return
		}
		ui.Image(c.Key("icon"), bmp).Size(icon, icon).Fit(ui.Contain)
	})
	return b.Clicked()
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

// settingSlider is a slider of a setting, from 0 to 1, with how far it is
// said beside it. It keeps the settings as the pointer lets go, rather than
// at each step of a drag.
func (a *app) settingSlider(c *ui.Context, label string, v *float64, on bool, ink paneInk) {
	opacity := float32(1)
	if !on {
		opacity = 0.4
	}
	ui.Row(c).Gap(10).AlignItems(ui.Center).Opacity(opacity).Children(func() {
		s := ui.SliderBase(c.Key("slider"), v, 0, 1).Width(200).Height(22).Step(0.01).FocusRing(false).Label(label).Disabled(!on).Cursor(ui.CursorPointer)
		if s.Changed() {
			a.settingsView.dirty = true
			a.redraw()
		}
		held := s.Pressed()
		if a.settingsView.dirty && !held {
			a.settingsView.dirty = false
			a.settings.save()
		}
		thick := float32(4)
		if s.Hovered() || held {
			thick = 5
		}
		thick = s.AnimateTo("thick", thick, ui.Snappy)
		at, accent := float32(*v), a.pal.accent
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			y := r.Y + (r.H-thick)/2
			p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: thick}, ink.press, thick/2)
			p.Fill(ui.Rect{X: r.X, Y: y, W: max(thick, r.W*at), H: thick}, accent, thick/2)
			const knob = 18
			k := ui.Rect{X: r.X + (r.W-knob)*at, Y: r.Y + (r.H-knob)/2, W: knob, H: knob}
			p.Shadow(k, knob/2, 0, 1, 4, 0, ui.RGBA(0, 0, 0, 0.3))
			p.Fill(k, white, knob/2)
		})
		ui.Text(c, fmt.Sprintf("%d%%", int(*v*100+0.5))).FontSize(12).FontFeatures("tnum").TextColor(ink.muted).Width(36).TextAlign(ui.End)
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
