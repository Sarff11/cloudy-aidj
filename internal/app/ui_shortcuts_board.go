package app

import (
	"fmt"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo/legacy/ui"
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
	c := k.c
	st := &a.keys.setup
	acts := a.shortcutsHere()
	words := "快捷键 全局快捷键 键盘 组合键 录制"
	for _, act := range acts {
		words += " " + act.label
	}
	chosen := acts[0]
	for _, act := range acts {
		if act.id == st.chosen {
			chosen = act
		}
	}
	k.lead("", func() {
		k.block(words, func() {
			a.keyboardHead(k)
			a.keyboard(k, acts, chosen)
			a.shortcutBar(k, chosen)
			// What the keys pressed while an action records go to: out of the
			// way, taking no room.
			capture := ui.Box(c.Key("shortcut-capture")).Absolute().Size(1, 1).Focusable().Bind(&st.capture)
			capture.HandleInput(func(ev ui.InputEvent) bool { return a.recordShortcut(ev) })
			if st.focus {
				st.focus = false
				st.capture.Focus(c)
			}
		})
	})
	k.group("全部快捷键", func() {
		k.block(words, func() {
			ui.Grid(c).Columns(2).GapX(6).GapY(2).Padding(6).Children(func() {
				for _, act := range acts {
					a.shortcutItem(k, act, act.id == chosen.id)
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
	c, s := k.c, &a.settings
	ui.Row(c).Height(56).Padding(0, 12, 0, 16).Gap(14).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "全局快捷键").FontSize(14).Shrink(0).Tooltip("在其他软件里也能用")
		if n := len(a.keys.taken); s.GlobalKeys && n > 0 {
			ui.Text(c, fmt.Sprintf("%s正在用其中 %d 个", a.keysHolder(), n)).FontSize(12.5).TextColor(a.holderColor(k.ink)).SingleLine().Shrink(1).MinWidth(0)
		}
		ui.Spacer(c)
		k.toggle("global-keys", "全局快捷键", &s.GlobalKeys, false, a.applyGlobalKeys)
	})
}

// keyboard is the keys, those of the layer shown lit.
func (a *app) keyboard(k *settingsKit, acts []shortcutAction, chosen shortcutAction) {
	c, ink, dark := k.c, k.ink, a.pal.dark
	st := &a.keys.setup
	layers := a.shortcutLayers()
	at := a.shortcutLayer(chosen, layers)
	layer := layers[at]
	// What each key does on this layer.
	lit := map[string]shortcutAction{}
	rows := keyBoard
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
		if len(key) > 1 && key[0] == 'F' && len(rows) == len(keyBoard) {
			rows = append([][]boardKey{boardFKeys}, keyBoard...)
		}
	}
	held := strings.Split(layer, "+")
	// The keys of the narrowest pane hold two characters.
	width, _ := c.Size()
	short := strings.NewReplacer()
	if width < 960 {
		short = strings.NewReplacer("上一首", "上首", "下一首", "下首")
	}
	face, edge := ui.Hex(pick2(dark, "#34333a", "#f6f5f8")), ui.Hex(pick2(dark, "#16151a", "#cfced5"))
	down := ui.Hex(pick2(dark, "#5a5961", "#c4c3cb"))
	accent := a.pal.accent
	box := ui.Column(c.Key("keyboard")).Padding(2, 12, 14, 16).Gap(5).Label("键盘，按住 " + layerName(layer))
	if !a.settings.GlobalKeys {
		box.Opacity(0.45)
	}
	box.Children(func() {
		for i, row := range rows {
			ui.Row(c.Key(i)).Height(44).Children(func() {
				for j, key := range row {
					act, on := lit[key.name]
					on = on && key.name != ""
					pressed := slices.Contains(held, key.name)
					b := ui.ButtonBase(c.Key(j)).Basis(0).Grow(float32(key.span)).MinWidth(0).Margin(0, 4, 0, 0).Height(42).Radius(8).
						Center().FocusRing(false).Cursor(ui.CursorDefault)
					fill, under, fg, weight := face, edge, ink.muted, 500
					switch {
					case on && a.keys.taken[act.id]:
						fill, fg, weight = ui.Hex(pick2(dark, "#5a4520", "#f6dfae")), ui.Hex(pick2(dark, "#ffdf9e", "#5c3b00")), 700
					case on:
						fill, fg, weight = accent, a.pal.onAccent, 700
						under = accent.Mix(ui.Hex("#000000"), 0.38)
					case pressed:
						fill, fg, weight = down, ink.text, 700
					}
					b.Label(strings.TrimSpace(key.shown))
					if on {
						b.Label(key.shown + "，" + act.label).Cursor(ui.CursorPointer)
						if b.Hovered() {
							fill = fill.Mix(white, 0.1)
						}
						if act.id == chosen.id {
							b.Border(2, ink.text)
						}
					}
					// Held down, the modifiers of the layer sit lower.
					b.Background(b.AnimateColor("key", fill, motionHover)).TextColor(fg)
					if pressed {
						b.Translate(0, 1.5).Shadow(0, 0.5, 0, 0, under)
					} else {
						b.Shadow(0, 2, 0, 0, under)
					}
					b.Children(func() {
						ui.Column(c).AlignItems(ui.Center).Children(func() {
							size := float32(13)
							if len(key.shown) > 1 && len(key.shown) != len("↑") {
								size = 11
							}
							ui.Text(c, key.shown).FontSize(size).FontWeight(weight).LineHeight(1.15).SingleLine()
							if on {
								ui.Text(c, short.Replace(shortcutCaps[act.id])).FontSize(10.5).FontWeight(600).LineHeight(1.25).SingleLine()
							}
						})
					})
					if b.Clicked() && on {
						a.chooseShortcut(act.id)
					}
				}
			})
		}
		if len(layers) > 1 {
			ui.Row(c).Justify(ui.Center).Margin(8, 4, 0, 0).Children(func() {
				names := make([]string, len(layers))
				for i, l := range layers {
					names[i] = layerName(l)
				}
				pick := func(i int) { st.layer = &layers[i] }
				if len(layers) <= 3 {
					if a.segmentedNamed(c.Key("layers"), "按住的键", &at, names...) {
						pick(at)
					}
					return
				}
				k.choose("layers", "按住的键", names[at], names, pick)
			})
		}
	})
}

// shortcutBar sets the action chosen: its keys, a press on them recording
// others, why they don't work where they don't, and its switch.
func (a *app) shortcutBar(k *settingsKit, act shortcutAction) {
	c, ink := k.c, k.ink
	st := &a.keys.setup
	key, held := a.shortcutShown(act)
	custom, off := a.shortcutSetting(act.id)
	global := a.settings.GlobalKeys
	held = held && global && !off
	recording := st.recording == act.id
	ui.Row(c.Key("shortcut-bar")).MinHeight(56).Padding(8, 12, 8, 16).Gap(12).AlignItems(ui.Center).
		Draw(func(p *ui.Painter, r ui.Rect) { a.barFill(p, r, ink, barLast) }).Children(func() {
		ui.Text(c, act.label).FontSize(14).FontWeight(600).SingleLine().Shrink(0)
		b := ui.ButtonBase(c.Key("keys")).Height(32).PaddingX(6).Gap(4).Radius(8).AlignItems(ui.Center).Shrink(0).
			FocusRing(false).Label(act.label + "的组合键").Tooltip("点击录制新的组合键")
		bg := ui.Transparent
		if b.Hovered() || recording {
			bg = ink.hover
		}
		b.Background(b.AnimateColor("bg", bg, motionHover))
		if recording {
			b.Border(1.5, a.pal.accent)
		}
		b.Children(func() {
			switch {
			case recording:
				ui.Text(c, "按下组合键… Esc 取消").FontSize(12.5).FontWeight(600).TextColor(a.pal.accent).SingleLine().Margin(0, 4, 0, 4)
			case key == "":
				ui.Text(c, "未设置").FontSize(12.5).TextColor(ink.muted).Margin(0, 4, 0, 4)
			default:
				ui.Row(c).Gap(4).AlignItems(ui.Center).Opacity(pick2(off || !global, float32(0.5), 1)).Children(func() { keycaps(c, keyLabel(key), ink) })
			}
		})
		record := func() {
			if recording {
				st.recording, st.err = "", ""
			} else {
				a.recordFor(act.id)
			}
			a.redraw()
		}
		if b.Clicked() {
			record()
		}
		said := ""
		switch {
		case st.errFor == act.id && st.err != "":
			said = st.err
		case held:
			said = a.keysHolder() + "正在用"
		}
		ui.Text(c, said).FontSize(12.5).TextColor(warnColor).SingleLine().Grow(1).Shrink(1).MinWidth(0).Tooltip(said)
		if !recording {
			label := "重新录制"
			if key == "" {
				label = "录制"
			}
			if k.button("record", label, nil, false, false).Clicked() {
				record()
			}
			if custom != "" && len(act.keys) > 0 {
				if k.button("default", "恢复默认", nil, false, false).Tooltip("恢复为 " + keyLabel(act.keys[0])).Clicked() {
					a.resetShortcut(act)
					st.layer = nil
				}
			}
		}
		on := !off
		// Off with all of them, it shows so, and may still be set.
		sw := settingSwitch(c.Key("on-"+act.id), &on).Label("启用" + act.label + "的快捷键")
		if !global {
			sw.Opacity(0.5)
		}
		if sw.Changed() {
			a.setShortcutOff(act, !on)
		}
	})
}

// shortcutItem is an action in the list of all: its name and its keys.
func (a *app) shortcutItem(k *settingsKit, act shortcutAction, chosen bool) {
	c, ink := k.c, k.ink
	key, held := a.shortcutShown(act)
	_, off := a.shortcutSetting(act.id)
	b := ui.ButtonBase(c.Key("shortcut-" + act.id)).Height(42).PaddingX(10).Gap(8).Radius(8).AlignItems(ui.Center).Justify(ui.Start).MinWidth(0).
		FocusRing(false).Label(act.label).Selected(chosen)
	bg := ui.Transparent
	if chosen {
		bg = ink.press
	} else if b.Hovered() {
		bg = ink.hover
	}
	fg := ink.text
	if off || !a.settings.GlobalKeys {
		fg = ink.muted
	}
	b.Background(bg).TextColor(fg).Children(func() {
		ui.Text(c, act.label).FontSize(14).SingleLine().Shrink(1).MinWidth(0)
		if held && !off && a.settings.GlobalKeys {
			why := a.keysHolder() + "正在用这个组合键"
			ui.Box(c).Shrink(0).Tooltip(why).Label(why).Children(func() {
				ui.Icon(c, iconInUse).Size(15, 15).TextColor(a.holderColor(ink))
			})
		}
		ui.Spacer(c)
		switch {
		case off:
			ui.Text(c, "已停用").FontSize(12.5).TextColor(ink.muted).Shrink(0)
		case key == "":
			ui.Text(c, "未设置").FontSize(12.5).TextColor(ink.muted).Shrink(0)
		default:
			ui.Row(c).Gap(3).Shrink(0).Children(func() { keycaps(c, keyLabel(key), ink) })
		}
	})
	if b.Clicked() {
		a.chooseShortcut(act.id)
	}
}
