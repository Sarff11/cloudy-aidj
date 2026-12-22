package app

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The global keys in the settings (#529), on a page of their own
// (ui_shortcuts_board.go): a press on an action's keys, shown as keycaps,
// records new ones in place, its switch turns it off, and 恢复默认 puts its
// default back. An action whose keys another app holds has a ⊘ beside its
// name.

// shortcutEditor is a key being recorded: for which action, since when, the
// field the keys pressed go to, and what went wrong, said of errFor; and
// the action chosen, and the layer of the keyboard picked, nil for the one
// that action is on.
type shortcutEditor struct {
	recording string
	since     time.Time
	capture   ui.Element
	focus     bool // the field is to take the keys, on its next build
	err       string
	errFor    string
	chosen    string
	layer     *string
}

// shortcutOff is the key of an action the listener turned off, one by one
// (a viewer, 1.3.1): it then has none, not even its default. "off:" and a
// key is one turned off that had that key, which on again it has back.
const shortcutOff = "off"

// iconInUse marks a key another app holds.
var iconInUse = strokeIcon(`<circle cx="12" cy="12" r="8.5"/><path d="m6 6 12 12"/>`)

// shortcutShown is the key act has, as its row shows it: the one chosen,
// else the one registered, else its first default; "" for none. held is
// whether another app holds it, all of its defaults for a default.
func (a *app) shortcutShown(act shortcutAction) (key string, held bool) {
	custom, _ := a.shortcutSetting(act.id)
	held = a.keys.taken[act.id]
	switch {
	case custom != "":
		return custom, held
	case a.keys.bound[act.id] != "":
		return a.keys.bound[act.id], false
	case len(act.keys) > 0:
		return act.keys[0], held
	}
	return "", false
}

// keysHolder says who holds the keys Cloudy could not register, ready for
// what follows: "另一个 Cloudy " with its space before the Chinese.
func (a *app) keysHolder() string {
	return holderWords(a.keys.holder)
}

// holderWords is who, "" for unknown, as the start of a sentence.
func holderWords(who string) string {
	if who == "" {
		return "其他软件"
	}
	if last := who[len(who)-1]; last < 0x80 {
		return who + " "
	}
	return who
}

// holderColor is the color a key held is marked in: the caution's, where
// Cloudy knows who has it; muted, where it can only say 其他软件.
func (a *app) holderColor(ink paneInk) s.Color {
	if a.keys.holder != "" {
		return warnColor
	}
	return ink.muted
}

// recordFor starts recording a key for action id.
func (a *app) recordFor(id string) {
	st := &a.keys.setup
	st.recording, st.since, st.focus, st.chosen = id, time.Now(), true, id
	st.err, st.errFor = "", ""
	a.redraw()
}

// shortcutRecording ends a recording whose page is gone, or whose field the
// keys no longer go to, a press elsewhere having taken them; and lets the
// global keys go while one goes on, so that the system does not run them in
// place of recording them. It follows the app from the window's view.
func (a *app) shortcutRecording() {
	follow(func() bool {
		st := &a.keys.setup
		if st.recording != "" {
			away := !st.focus && st.capture != (ui.Element{}) && !st.capture.Focused() && time.Since(st.since) > 300*time.Millisecond
			if !a.settingsView.open || away {
				st.recording = ""
			}
		}
		return st.recording != ""
	}, func(on, _ bool) { a.pauseKeys(on) })
}

// keycaps shows a combination as keys, each on a cap of its own: Ctrl,
// Alt, then the key.
func keycaps(keys string, ink paneInk) {
	for i, key := range strings.Split(keys, "+") {
		ui.Box().Key(i).Style(s.Height(24), s.MinWidth(24), s.Padding(0, 7, 0, 7), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Background(ink.hover), s.BorderWidth(0.5), s.BorderColor(ink.line), s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 0, Spread: 0, Color: ink.line})).Children(func() {
			ui.Text(strings.TrimSpace(key)).Style(s.FontSize(11.5), s.FontWeight(600), s.FontFeatures("tnum"), s.SingleLine(true))
		})
	}
}

// recordShortcut takes the keys pressed while an action records. What is
// wrong with them is said beside its keys, and it goes on recording.
func (a *app) recordShortcut(ev ui.InputEvent) bool {
	st := &a.keys.setup
	if st.recording == "" || ev.Kind != ui.InputKeyDown {
		return false
	}
	if ev.Repeat {
		return true
	}
	if ev.Key == ui.KeyEscape {
		st.recording, st.err = "", ""
		a.redraw()
		return true
	}
	var act shortcutAction
	for _, candidate := range shortcutActions {
		if candidate.id == st.recording {
			act = candidate
			break
		}
	}
	wrong := func(why string) bool {
		st.err, st.errFor = why, act.id
		a.redraw()
		return true
	}
	keys, ok := shortcutFromEvent(ev)
	if !ok {
		return wrong("要按 Ctrl/Alt 加一个键，或 F1–F12")
	}
	for _, other := range shortcutActions {
		if other.id == act.id {
			continue
		}
		if _, off := a.shortcutSetting(other.id); off {
			continue
		}
		if used, _ := a.shortcutShown(other); used != "" && strings.EqualFold(used, keys) {
			return wrong("已用于「" + other.label + "」")
		}
	}
	// Held by another app (NetEase's own player holds Ctrl+Alt+M), it would
	// not work: the listener learns it now, not after saving.
	if a.settings.GlobalKeys && !strings.EqualFold(a.keys.bound[act.id], keys) {
		if err := registerShortcut(keys, func() {}); err != nil {
			return wrong(holderWords(keyHolder()) + "正在用，换一个")
		}
		unregisterShortcut(keys)
	}
	if a.settings.Shortcuts == nil {
		a.settings.Shortcuts = map[string]string{}
	}
	// Recorded, it is on.
	a.settings.Shortcuts[act.id] = keys
	a.settings.save()
	a.applyGlobalKeys()
	st.recording, st.err, st.layer = "", "", nil
	if !a.settings.GlobalKeys {
		a.toast = "已保存；打开全局快捷键后生效"
	}
	a.redraw()
	return true
}

var shortcutKeyNames = map[ui.Key]string{
	ui.KeySpace: "Space", ui.KeyEnter: "Enter", ui.KeyTab: "Tab", ui.KeyBackspace: "Backspace",
	ui.KeyDelete: "Delete", ui.KeyInsert: "Insert", ui.KeyHome: "Home", ui.KeyEnd: "End",
	ui.KeyPageUp: "PageUp", ui.KeyPageDown: "PageDown", ui.KeyLeft: "Left", ui.KeyRight: "Right",
	ui.KeyUp: "Up", ui.KeyDown: "Down",
	ui.KeyMinus: "-", ui.KeyEqual: "=", ui.KeyComma: ",", ui.KeyPeriod: ".",
	ui.KeySlash: "/", ui.KeySemicolon: ";", ui.KeyQuote: "'", ui.KeyBracketLeft: "[",
	ui.KeyBracketRight: "]", ui.KeyBackslash: "\\", ui.KeyBackquote: "`",
	ui.Key0: "0", ui.Key1: "1", ui.Key2: "2", ui.Key3: "3", ui.Key4: "4",
	ui.Key5: "5", ui.Key6: "6", ui.Key7: "7", ui.Key8: "8", ui.Key9: "9",
	ui.KeyA: "A", ui.KeyB: "B", ui.KeyC: "C", ui.KeyD: "D", ui.KeyE: "E",
	ui.KeyF: "F", ui.KeyG: "G", ui.KeyH: "H", ui.KeyI: "I", ui.KeyJ: "J",
	ui.KeyK: "K", ui.KeyL: "L", ui.KeyM: "M", ui.KeyN: "N", ui.KeyO: "O",
	ui.KeyP: "P", ui.KeyQ: "Q", ui.KeyR: "R", ui.KeyS: "S", ui.KeyT: "T",
	ui.KeyU: "U", ui.KeyV: "V", ui.KeyW: "W", ui.KeyX: "X", ui.KeyY: "Y", ui.KeyZ: "Z",
	ui.KeyF1: "F1", ui.KeyF2: "F2", ui.KeyF3: "F3", ui.KeyF4: "F4",
	ui.KeyF5: "F5", ui.KeyF6: "F6", ui.KeyF7: "F7", ui.KeyF8: "F8",
	ui.KeyF9: "F9", ui.KeyF10: "F10", ui.KeyF11: "F11", ui.KeyF12: "F12",
}

// keypadKeyNames name the keypad's keys as accelerators do: the system
// tells them from the keys they type the same as (#93).
var keypadKeyNames = map[ui.KeyCode]string{
	ui.CodeNumpad0: "Num0", ui.CodeNumpad1: "Num1", ui.CodeNumpad2: "Num2", ui.CodeNumpad3: "Num3", ui.CodeNumpad4: "Num4",
	ui.CodeNumpad5: "Num5", ui.CodeNumpad6: "Num6", ui.CodeNumpad7: "Num7", ui.CodeNumpad8: "Num8", ui.CodeNumpad9: "Num9",
	ui.CodeNumpadAdd: "NumAdd", ui.CodeNumpadSubtract: "NumSub", ui.CodeNumpadDecimal: "NumDec", ui.CodeNumpadDivide: "NumDiv",
}

func shortcutFromEvent(ev ui.InputEvent) (string, bool) {
	name := shortcutKeyNames[ev.Key]
	// A keypad key types a character or comes with no name; with NumLock
	// off it is the arrow or whatever it is named.
	if n := keypadKeyNames[ev.Code]; n != "" && len(name) <= 1 {
		name = n
	}
	if name == "" {
		return "", false
	}
	var mods []string
	if ev.Mods&ui.Ctrl != 0 {
		mods = append(mods, "Ctrl")
	}
	if ev.Mods&ui.Alt != 0 {
		mods = append(mods, "Alt")
	}
	if ev.Mods&ui.Shift != 0 {
		mods = append(mods, "Shift")
	}
	if ev.Mods&ui.Super != 0 {
		mods = append(mods, "Super")
	}
	strong := ev.Mods&(ui.Ctrl|ui.Alt|ui.Super) != 0
	function := ev.Key >= ui.KeyF1 && ev.Key <= ui.KeyF12
	if !strong && !function {
		return "", false
	}
	if len(mods) == 0 {
		return name, true
	}
	return strings.Join(mods, "+") + "+" + name, true
}

// keypadLabels show the keypad's keys that are not digits.
// The plus is the full-width one: keycaps splits a combination at "+".
var keypadLabels = map[string]string{"NumAdd": "＋", "NumSub": "-", "NumMult": "*", "NumDiv": "/", "NumDec": "."}

// keyLabel shows a combination as the settings and menus write keys: the
// arrows as arrows, the keypad's keys as 小键盘 and what they type, the
// rest as they are named.
func keyLabel(acc string) string {
	parts := strings.Split(acc, "+")
	for i, p := range parts {
		if l := keypadLabels[p]; l != "" {
			parts[i] = "小键盘" + l
			continue
		}
		if len(p) == 4 && strings.HasPrefix(p, "Num") && p[3] >= '0' && p[3] <= '9' {
			parts[i] = "小键盘" + p[3:]
			continue
		}
		switch p {
		case "Left":
			parts[i] = "←"
		case "Right":
			parts[i] = "→"
		case "Up":
			parts[i] = "↑"
		case "Down":
			parts[i] = "↓"
		}
	}
	return strings.Join(parts, "+")
}

// setShortcutOff turns act's key off, or back on with the key it had: the
// one chosen, else its default.
func (a *app) setShortcutOff(act shortcutAction, off bool) {
	custom, _ := a.shortcutSetting(act.id)
	if a.settings.Shortcuts == nil {
		a.settings.Shortcuts = map[string]string{}
	}
	switch {
	case off && custom != "":
		a.settings.Shortcuts[act.id] = shortcutOff + ":" + custom
	case off:
		a.settings.Shortcuts[act.id] = shortcutOff
	case custom != "":
		a.settings.Shortcuts[act.id] = custom
	default:
		delete(a.settings.Shortcuts, act.id)
	}
	a.settings.save()
	a.applyGlobalKeys()
	if a.keys.setup.errFor == act.id {
		a.keys.setup.err = ""
	}
	a.redraw()
}

// resetShortcut gives act its default keys back, on.
func (a *app) resetShortcut(act shortcutAction) {
	delete(a.settings.Shortcuts, act.id)
	a.settings.save()
	a.applyGlobalKeys()
	if a.keys.setup.errFor == act.id {
		a.keys.setup.err = ""
	}
	a.redraw()
}
