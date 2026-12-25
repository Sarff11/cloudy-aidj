package app

import (
	"fmt"
	"runtime"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 快捷键's picture is a keyboard, the keys Cloudy has lit on it with what
// each does: those of one combination of modifiers at a time. The action
// chosen, on the keyboard or in the list of all of them, is set in the bar
// under it.

// A boardKey is a key of the keyboard drawn: its name in a combination, ""
// for one that is only held or cannot be recorded; what is on it, where
// that is not its name; and its width, of the 60 of a row.
type boardKey struct {
	name, shown string
	span        int
}

// keyBoard is the keyboard, a row of function keys over it where one of
// them is used (boardFKeys).
var keyBoard = func() [][]boardKey {
	plain := func(names string) []boardKey {
		var out []boardKey
		for _, n := range strings.Fields(names) {
			out = append(out, boardKey{n, n, 4})
		}
		return out
	}
	row := func(parts ...[]boardKey) []boardKey { return slices.Concat(parts...) }
	one := func(name, shown string, span int) []boardKey { return []boardKey{{name, shown, span}} }
	alt, super := "Alt", "Win"
	switch runtime.GOOS {
	case "darwin":
		alt, super = "Option", "Cmd"
	case "linux":
		super = "Super"
	}
	return [][]boardKey{
		row(plain("` 1 2 3 4 5 6 7 8 9 0 - ="), one("Backspace", "Back", 8)),
		row(one("Tab", "Tab", 6), plain("Q W E R T Y U I O P [ ]"), one("\\", "\\", 6)),
		row(one("", "Caps", 7), plain("A S D F G H J K L ; '"), one("Enter", "Enter", 9)),
		row(one("Shift", "Shift", 8), plain("Z X C V B N M , . /"), one("", "Fn", 4), one("Up", "↑", 4), one("Delete", "Del", 4)),
		row(one("Ctrl", "Ctrl", 5), one("Super", super, 5), one("Alt", alt, 5), one("Space", "Space", 25), one("Alt", alt, 4), one("", "Menu", 4),
			one("Left", "←", 4), one("Down", "↓", 4), one("Right", "→", 4)),
	}
}()

var boardFKeys = func() []boardKey {
	var out []boardKey
	for i := range 12 {
		n := fmt.Sprint("F", i+1)
		out = append(out, boardKey{n, n, 5})
	}
	return out
}()

// shortcutCaps are what the actions are called on a key.
var shortcutCaps = map[string]string{
	"play": "播放", "next": "下一首", "prev": "上一首", "again": "再听", "volume-up": "音量+", "volume-down": "音量-",
	"mute": "静音", "like": "喜欢", "show": "窗口", "desk": "歌词", "desk-lock": "锁歌词",
}

// splitKeys is a combination's modifiers, as Ctrl+Alt, and its key.
func splitKeys(keys string) (mods, key string) {
	if i := strings.LastIndex(keys, "+"); i > 0 {
		return keys[:i], keys[i+1:]
	}
	return "", keys
}

// shortcutsHere are the actions there are to set: 喜欢 needs an account.
func (a *app) shortcutsHere() []shortcutAction {
	var out []shortcutAction
	for _, act := range shortcutActions {
		if act.id != "like" || installedSource(accountSource()) {
			out = append(out, act)
		}
	}
	return out
}

// shortcutLayers are the modifiers the keyboard is shown with: the two the
// defaults have, then any other an action was given, none of them (a
// function key alone) last.
func (a *app) shortcutLayers() []string {
	layers := []string{"Ctrl+Alt", "Ctrl+Alt+Shift"}
	alone := false
	for _, act := range a.shortcutsHere() {
		key, _ := a.shortcutShown(act)
		if key == "" {
			continue
		}
		mods, _ := splitKeys(key)
		if mods == "" {
			alone = true
		} else if !slices.Contains(layers, mods) {
			layers = append(layers, mods)
		}
	}
	if alone {
		layers = append(layers, "")
	}
	return layers
}

// layerName is a layer as its switch says it.
func layerName(mods string) string {
	if mods == "" {
		return "单键"
	}
	return strings.ReplaceAll(mods, "+", " + ")
}

// settingsShortcutsPage is 快捷键: the keyboard, then all the actions.
func (a *app) settingsShortcutsPage(k *settingsKit) {
	st := &a.keys.setup
	acts := a.shortcutsHere()
	words := "快捷键 全局快捷键 键盘 组合键 录制"
	for _, act := range acts {
		words += " " + act.label
	}
	chosen := func() shortcutAction {
		for _, act := range acts {
			if act.id == st.chosen {
				return act
			}
		}
		return acts[0]
	}
	k.lead("", func() {
		k.block(words, func() {
			a.keyboardHead(k)
			a.keyboard(k, acts, chosen)
			a.shortcutBar(k, chosen)
			// What the keys pressed while an action records go to: out of the
			// way, taking no room.
			capture := ui.Box().Key("shortcut-capture").Style(s.Position(s.Absolute), square(1)).Focusable().Ref(&st.capture)
			capture.OnKey(func(ev ui.KeyEvent) bool {
				return a.recordShortcut(ui.InputEvent{Kind: ui.InputKeyDown, Key: ev.Key, Code: ev.Code, Mods: ev.Mods, Repeat: ev.Repeat})
			})
			follow(func() bool { return st.focus }, func(wanted, _ bool) {
				if wanted {
					ui.OnFrame(func(ui.Frame) bool {
						st.focus = false
						capture.Focus()
						return false
					})
				}
			})
		})
	})
	k.group("全部快捷键", func() {
		k.block(words, func() {
			grid(just(2)).Style(s.GapX(6), s.GapY(2), s.Padding(6)).Children(func() {
				for _, act := range acts {
					a.shortcutItem(k, act, func() bool { return chosen().id == act.id })
				}
			})
		})
		k.row("恢复默认快捷键", "自己录的组合键和停用的都会清掉", func() {
			k.confirm("shortcut-reset", "恢复", false, func() {
				a.settings.Shortcuts = nil
				a.settings.save()
				a.applyGlobalKeys()
				st.recording, st.err = "", ""
				a.toast = "已恢复默认快捷键"
				a.redraw()
			})
		})
	})
}

// chooseShortcut has the bar and the keyboard show action id.
func (a *app) chooseShortcut(id string) {
	st := &a.keys.setup
	if st.recording != id {
		st.recording = ""
	}
	st.chosen, st.layer = id, nil
	a.redraw()
}

// shortcutLayer is the layer the keyboard shows: the one picked, else the
// one the action chosen is on.
func (a *app) shortcutLayer(chosen shortcutAction, layers []string) int {
	at := "Ctrl+Alt"
	if picked := a.keys.setup.layer; picked != nil {
		at = *picked
	} else if key, _ := a.shortcutShown(chosen); key != "" {
		at, _ = splitKeys(key)
	}
	return max(0, slices.Index(layers, at))
}

// keyboardHead is the line over the keyboard: whether the keys work in
// other apps too, and how many of them one holds.
func (a *app) keyboardHead(k *settingsKit) {
	set := &a.settings
	ui.Row().Style(s.Height(56), s.Padding(0, 12, 0, 16), s.Gap(14), s.Align(s.Center)).Children(func() {
		ui.Text("全局快捷键").Style(s.FontSize(14), s.NoShrink(true)).Tooltip("在其他软件里也能用")
		when(func() bool { return set.GlobalKeys && len(a.keys.taken) > 0 }, func() {
			ui.Text(now(func() string { return fmt.Sprintf("%s正在用其中 %d 个", a.keysHolder(), len(a.keys.taken)) })).
				Style(s.FontSize(12.5), s.TextColor(now(func() s.Color { return a.holderColor(k.ink) })), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
		})
		ui.Spacer()
		k.toggle("global-keys", "全局快捷键", &set.GlobalKeys, false, a.applyGlobalKeys)
	})
}

// keyboardShows is the layer the keyboard shows, what each key does on it,
// and whether a row of function keys is over it.
func (a *app) keyboardShows(acts []shortcutAction, chosen shortcutAction) (layer string, lit map[string]shortcutAction, fRow bool) {
	layers := a.shortcutLayers()
	layer = layers[a.shortcutLayer(chosen, layers)]
	lit = map[string]shortcutAction{}
	for _, act := range acts {
		if _, off := a.shortcutSetting(act.id); off {
			continue
		}
		shown, _ := a.shortcutShown(act)
		if shown == "" {
			continue
		}
		mods, key := splitKeys(shown)
		if mods == layer {
			lit[key] = act
		}
		if len(key) > 1 && key[0] == 'F' {
			fRow = true
		}
	}
	return layer, lit, fRow
}

// keyboard is the keys, those of the layer shown lit.
func (a *app) keyboard(k *settingsKit, acts []shortcutAction, chosen func() shortcutAction) {
	st := &a.keys.setup
	layer := func() string { l, _, _ := a.keyboardShows(acts, chosen()); return l }
	box := ui.Column().Key("keyboard").Style(s.Padding(2, 12, 14, 16), s.Gap(5)).
		Label(now(func() string { return "键盘，按住 " + layerName(layer()) }))
	box.Children(func() {
		by(func() bool { _, _, f := a.keyboardShows(acts, chosen()); return f }, func(fRow bool) {
			rows := keyBoard
			if fRow {
				rows = append([][]boardKey{boardFKeys}, keyBoard...)
			}
			for i, row := range rows {
				ui.Row().Key(i).Style(s.Height(44)).Children(func() {
					for j, key := range row {
						a.boardKeyCap(k, j, key, acts, chosen)
					}
				})
			}
		})
		layers := func() string { return strings.Join(a.shortcutLayers(), "\n") }
		by(layers, func(string) {
			all := a.shortcutLayers()
			if len(all) < 2 {
				return
			}
			ui.Row().Style(s.Justify(s.Center), s.Margin(8, 4, 0, 0), s.When(now(func() bool { return !a.settings.GlobalKeys }), s.Opacity(0.45))).Children(func() {
				names := make([]string, len(all))
				for i, l := range all {
					names[i] = layerName(l)
				}
				at := func() int { return a.shortcutLayer(chosen(), all) }
				pick := func(i int) {
					st.layer = &all[i]
					a.redraw()
				}
				if len(all) <= 3 {
					a.segmented(at, pick, names...).Label("按住的键")
					return
				}
				k.choose("layers", "按住的键", func() string { return names[at()] }, names, pick)
			})
		})
	})
}

// boardKeyCap is one key of the keyboard, the jth of its row.
func (a *app) boardKeyCap(k *settingsKit, j int, key boardKey, acts []shortcutAction, chosen func() shortcutAction) {
	ink := k.ink
	// lit is what the key does on the layer shown.
	lit := func() (shortcutAction, bool) {
		_, on, _ := a.keyboardShows(acts, chosen())
		act, ok := on[key.name]
		return act, ok && key.name != ""
	}
	isLit := now(func() bool { _, on := lit(); return on })
	pressed := now(func() bool {
		layer, _, _ := a.keyboardShows(acts, chosen())
		return slices.Contains(strings.Split(layer, "+"), key.name)
	})
	b := ui.ButtonBase().Key(j).Style(s.Basis(0), s.Grow(float32(key.span)), s.MinWidth(0), s.Margin(0, 4, 0, 0), s.Height(42), s.Radius(8), centered).
		FocusRing(false)
	over := hovering(b)
	dim := func() float32 { return pick2(a.settings.GlobalKeys, float32(1), 0.45) }
	// look is the key's face, the shade under it, its ink and its weight.
	look := func() (fill, under, fg s.Color, weight int) {
		dark := a.pal.dark
		fill = s.Hex(pick2(dark, "#34333a", "#f6f5f8"))
		under, fg, weight = s.Hex(pick2(dark, "#16151a", "#cfced5")), ink.muted, 500
		act, on := lit()
		switch {
		case on && a.keys.taken[act.id]:
			fill, fg, weight = s.Hex(pick2(dark, "#5a4520", "#f6dfae")), s.Hex(pick2(dark, "#ffdf9e", "#5c3b00")), 700
		case on:
			fill, fg, weight = a.pal.accent, a.pal.onAccent, 700
			under = fill.Mix(s.Hex("#000000"), 0.38)
		case pressed():
			fill, fg, weight = s.Hex(pick2(dark, "#5a5961", "#c4c3cb")), ink.text, 700
		}
		if on && over.Get() {
			fill = fill.Mix(white, 0.1)
		}
		// With the global keys off, each of the key's colors fades by itself,
		// white on the accent staying whitish: an opacity would fade the key
		// whole, its words into grey.
		d := dim()
		return fill.Alpha(d), under.Alpha(d), fg.Alpha(d), weight
	}
	fill := inkTo(func() s.Color { f, _, _, _ := look(); return f }, motionHover)
	weight := now(func() s.Weight { _, _, _, w := look(); return s.Weight(w) })
	b.Label(now(func() string {
		if act, on := lit(); on {
			return key.shown + "，" + act.label
		}
		return strings.TrimSpace(key.shown)
	}))
	b.Style(s.Background(fill.Get), s.TextColor(now(func() s.Color { _, _, fg, _ := look(); return fg })),
		s.Cursor(now(func() s.CursorShape {
			if isLit() {
				return s.CursorPointer
			}
			return s.CursorDefault
		})),
		s.When(now(func() bool { act, on := lit(); return on && act.id == chosen().id }), s.BorderWidth(2), s.BorderColor(ink.text)),
		s.When(now(func() bool { return !a.settings.GlobalKeys }), s.BorderColor(ink.text.Alpha(0.45))),
		// Held down, the modifiers of the layer sit lower.
		s.Dynamic(now(func() s.Attr {
			_, under, _, _ := look()
			if pressed() {
				return s.Shadow(s.BoxShadow{Y: 0.5, Color: under})
			}
			return s.Shadow(s.BoxShadow{Y: 2, Color: under})
		})), ui.LivePose(func() s.Transform {
			if pressed() {
				return s.Transform{Y: 1.5}
			}
			return s.Transform{}
		}))
	b.OnClick(func() {
		if act, on := lit(); on {
			a.chooseShortcut(act.id)
		}
	})
	// The keys of the narrowest pane hold two characters.
	short := strings.NewReplacer("上一首", "上首", "下一首", "下首")
	b.Children(func() {
		ui.Column().Style(s.Align(s.Center)).Children(func() {
			size := float32(13)
			if len(key.shown) > 1 && len(key.shown) != len("↑") {
				size = 11
			}
			ui.Text(key.shown).Style(s.FontSize(size), s.FontWeight(weight), s.LineHeight(1.15), s.SingleLine(true))
			when(isLit, func() {
				ui.Text(now(func() string {
					act, _ := lit()
					words := shortcutCaps[act.id]
					if a.wc.Size().Get().Width < 960 {
						words = short.Replace(words)
					}
					return words
				})).Style(s.FontSize(10.5), s.FontWeight(600), s.LineHeight(1.25), s.SingleLine(true))
			})
		})
	})
}

// shortcutBar sets the action chosen: its keys, a press on them recording
// others, why they don't work where they don't, and its switch.
func (a *app) shortcutBar(k *settingsKit, chosen func() shortcutAction) {
	ink := k.ink
	st := &a.keys.setup
	ui.Row().Key("shortcut-bar").Style(s.MinHeight(56), s.Padding(8, 12, 8, 16), s.Gap(12), s.Align(s.Center)).
		Draw(func(p *ui.Painter, r ui.Rect) { a.barFill(p, r, ink, barLast) }).Children(func() {
		by(func() string { return chosen().id }, func(string) {
			act := chosen()
			type shown struct {
				key                    string
				off, global, recording bool
			}
			is := func() shown {
				key, _ := a.shortcutShown(act)
				_, off := a.shortcutSetting(act.id)
				return shown{key, off, a.settings.GlobalKeys, st.recording == act.id}
			}
			recording := now(func() bool { return is().recording })
			record := func() {
				if st.recording == act.id {
					st.recording, st.err = "", ""
				} else {
					a.recordFor(act.id)
				}
				a.redraw()
			}
			ui.Text(act.label).Style(s.FontSize(14), s.FontWeight(600), s.SingleLine(true), s.NoShrink(true))
			b := ui.ButtonBase().Key("keys").Style(s.Height(32), s.PaddingX(6), s.Gap(4), s.Radius(8), s.Align(s.Center), s.NoShrink(true)).
				FocusRing(false).Label(act.label + "的组合键").Tooltip("点击录制新的组合键")
			over := hovering(b)
			bg := inkTo(func() s.Color {
				if over.Get() || recording() {
					return ink.hover
				}
				return s.Transparent
			}, motionHover)
			b.Style(s.Background(bg.Get), s.BorderColor(now(func() s.Color { return a.pal.accent })), s.BorderWidth(func() float32 { return 1.5 * b2f(recording()) }))
			b.OnClick(record)
			b.Children(func() {
				by(is, func(v shown) {
					switch {
					case v.recording:
						ui.Text("按下组合键… Esc 取消").Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(a.pal.accent), s.SingleLine(true), s.Margin(0, 4, 0, 4))
					case v.key == "":
						ui.Text("未设置").Style(s.FontSize(12.5), s.TextColor(ink.muted), s.Margin(0, 4, 0, 4))
					default:
						ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Opacity(pick2(v.off || !v.global, float32(0.5), 1))).Children(func() { keycaps(keyLabel(v.key), ink) })
					}
				})
			})
			said := now(func() string {
				_, held := a.shortcutShown(act)
				_, off := a.shortcutSetting(act.id)
				switch {
				case st.errFor == act.id && st.err != "":
					return st.err
				case held && a.settings.GlobalKeys && !off:
					return a.keysHolder() + "正在用"
				}
				return ""
			})
			ui.Text(said).Style(s.FontSize(12.5), s.TextColor(warnColor), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.MinWidth(0)).Tooltip(said)
			when(func() bool { return !recording() }, func() {
				k.button("record", func() string {
					if is().key == "" {
						return "录制"
					}
					return "重新录制"
				}, nil, false, false).OnClick(record)
				when(func() bool {
					custom, _ := a.shortcutSetting(act.id)
					return custom != "" && len(act.keys) > 0
				}, func() {
					k.button("default", "恢复默认", nil, false, false).Tooltip("恢复为 " + keyLabel(act.keys[0])).OnClick(func() {
						a.resetShortcut(act)
						st.layer = nil
					})
				})
			})
			off := func() bool { _, off := a.shortcutSetting(act.id); return off }
			// Off with all of them, it shows so, and may still be set.
			sw := settingSwitch(func() bool { return !off() }, func() { a.setShortcutOff(act, !off()) }).Label("启用" + act.label + "的快捷键")
			sw.Style(s.When(now(func() bool { return !a.settings.GlobalKeys }), s.Opacity(0.5)))
		})
	})
}

// shortcutItem is an action in the list of all: its name and its keys.
func (a *app) shortcutItem(k *settingsKit, act shortcutAction, chosen func() bool) {
	ink := k.ink
	chosen = now(chosen)
	type shown struct {
		key               string
		held, off, global bool
		holder            string
	}
	is := func() shown {
		key, held := a.shortcutShown(act)
		_, off := a.shortcutSetting(act.id)
		return shown{key, held, off, a.settings.GlobalKeys, a.keys.holder}
	}
	b := ui.ButtonBase().Key("shortcut-"+act.id).Style(s.Height(42), s.PaddingX(10), s.Gap(8), s.Radius(8), s.Align(s.Center), s.Justify(s.Start), s.MinWidth(0)).
		FocusRing(false).Label(act.label).AccessSelected(chosen)
	over := hovering(b)
	b.Style(s.Background(now(func() s.Color {
		switch {
		case chosen():
			return ink.press
		case over.Get():
			return ink.hover
		}
		return s.Transparent
	})), s.TextColor(now(func() s.Color {
		if v := is(); v.off || !v.global {
			return ink.muted
		}
		return ink.text
	})))
	b.OnClick(func() { a.chooseShortcut(act.id) })
	b.Children(func() {
		ui.Text(act.label).Style(s.FontSize(14), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
		by(is, func(v shown) {
			if v.held && !v.off && v.global {
				why := a.keysHolder() + "正在用这个组合键"
				ui.Box().Style(s.NoShrink(true)).Tooltip(why).Label(why).Children(func() {
					ui.Icon(iconInUse).Style(square(15), s.TextColor(a.holderColor(ink)))
				})
			}
			ui.Spacer()
			switch {
			case v.off:
				ui.Text("已停用").Style(s.FontSize(12.5), s.TextColor(ink.muted), s.NoShrink(true))
			case v.key == "":
				ui.Text("未设置").Style(s.FontSize(12.5), s.TextColor(ink.muted), s.NoShrink(true))
			default:
				ui.Row().Style(s.Gap(3), s.NoShrink(true)).Children(func() { keycaps(keyLabel(v.key), ink) })
			}
		})
	})
}
