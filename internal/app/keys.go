package app

import (
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

type shortcutAction struct {
	id, label string
	keys      []string
	do        func(a *app)
}

// shortcutActions are the keys that work from any app. The first key of
// each that no other app holds is used, for no one key is free on every
// computer. A custom key in the settings replaces the defaults.
var shortcutActions = []shortcutAction{
	{"play", "播放/暂停", []string{"Ctrl+Alt+P", "Ctrl+Alt+Space", "Ctrl+Alt+Home"}, func(a *app) { a.pl.TogglePlay() }},
	{"next", "下一首", []string{"Ctrl+Alt+Right"}, func(a *app) { a.pl.Next() }},
	{"prev", "上一首", []string{"Ctrl+Alt+Left"}, func(a *app) { a.pl.Prev() }},
	// No key of its own: one more would take another from the listener's
	// other apps. They choose one (a viewer, 2026-12-11).
	{"again", "再听一遍", nil, func(a *app) { a.toggleAgain() }},
	{"volume-up", "音量 +", []string{"Ctrl+Alt+Up"}, func(a *app) { a.nudgeVolume(0.05) }},
	{"volume-down", "音量 -", []string{"Ctrl+Alt+Down"}, func(a *app) { a.nudgeVolume(-0.05) }},
	{"mute", "静音/取消静音", []string{"Ctrl+Alt+Shift+M"}, func(a *app) { a.toggleMute() }},
	{"like", "喜欢当前歌曲", []string{"Ctrl+Alt+V", "Ctrl+Alt+L"}, func(a *app) { a.likeCurrent() }},
	{"show", "显示/隐藏窗口", []string{"Ctrl+Alt+M"}, func(a *app) { a.toggleWindow() }},
	{"desk", "桌面歌词 开/关", []string{"Ctrl+Alt+D", "Ctrl+Alt+Shift+D"}, func(a *app) { a.toggleDeskLyrics() }},
	{"desk-lock", "桌面歌词 锁定/解锁", []string{"Ctrl+Alt+Shift+K"}, func(a *app) { a.toggleDeskLock() }},
}

// These are the system's shortcut registry; tests replace them.
var (
	registerShortcut   = mygo.GlobalShortcut.Register
	unregisterShortcut = mygo.GlobalShortcut.Unregister
)

// applyGlobalKeys registers the keys that work from any app, or lets them go.
// Other apps may hold all of those of something: keys.taken has it, and
// keys.holder says who, where it can tell.
func (a *app) applyGlobalKeys() {
	for _, key := range a.keys.held {
		unregisterShortcut(key)
	}
	a.keys.held, a.keys.taken, a.keys.holder = nil, map[string]bool{}, ""
	a.keys.bound = map[string]string{}
	if isolatedProfile || !a.settings.GlobalKeys {
		return
	}
	for _, k := range shortcutActions {
		keys := k.keys
		custom, off := a.shortcutSetting(k.id)
		if off {
			continue // turned off by the listener: no key, none taken
		}
		if custom != "" {
			keys = []string{custom}
		}
		if len(keys) == 0 {
			continue // none chosen, none held
		}
		do, taken := k.do, true
		for _, key := range keys {
			err := registerShortcut(key, func() {
				do(a)
				a.syncThumbs()
				a.redraw()
			})
			if err == nil {
				taken = false
				a.keys.held = append(a.keys.held, key)
				a.keys.bound[k.id] = key
				break
			}
			log.Printf("shortcut %s: %v", key, err)
		}
		if taken {
			a.keys.taken[k.id] = true
		}
	}
	if len(a.keys.taken) > 0 {
		a.keys.holder = keyHolder()
	}
}

// shortcutSetting is the key the listener chose for action id, "" for its
// default, and whether they turned it off: off, it keeps the key it had,
// for on again to have it back.
func (a *app) shortcutSetting(id string) (key string, off bool) {
	v := strings.TrimSpace(a.settings.Shortcuts[id])
	if v == shortcutOff {
		return "", true
	}
	if rest, ok := strings.CutPrefix(v, shortcutOff+":"); ok {
		return rest, true
	}
	return v, false
}

// toggleAgain has the song playing play once more as it ends, or not any
// more, as the song menu's 再听一遍 does. Not in a room, where both hear the
// same.
func (a *app) toggleAgain() {
	if a.pl.Current() == nil || a.together.in {
		return
	}
	on := !a.pl.Again()
	a.pl.SetAgain(on)
	a.toast = "这首播完再听一遍"
	if !on {
		a.toast = "播完不再重听"
	}
	a.redraw()
}

// pauseKeys lets go of the global shortcuts and turns off the menu items
// with keys while a shortcut is recorded, and takes them back after: the
// system runs a registered hot key, and the window a menu item's key,
// before the recording sees the keys, so that Ctrl+← skipped back a song
// instead of being recorded.
func (a *app) pauseKeys(on bool) {
	if a.keys.paused == on {
		return
	}
	a.keys.paused = on
	a.enableMenuKeys()
	if !on {
		a.applyGlobalKeys()
		return
	}
	for _, key := range a.keys.held {
		unregisterShortcut(key)
	}
	a.keys.held = nil
}

// typingKeys turns off the menu items whose keys move the caret, Ctrl+← and
// Ctrl+→, while the listener types in the window: it runs a menu item's key
// before the text sees it, and changed the song.
func (a *app) typingKeys(on bool) {
	if a.keys.typing != on {
		a.keys.typing = on
		a.enableMenuKeys()
	}
}

func (a *app) enableMenuKeys() {
	for _, it := range a.keys.items {
		caret := it.Accelerator == "CmdOrCtrl+Left" || it.Accelerator == "CmdOrCtrl+Right"
		it.SetEnabled(!a.keys.paused && !(a.keys.typing && caret))
	}
}

// endRecording gives up on a shortcut being recorded as the window goes: its
// field keeps the focus inside the window, and the global keys, let go for
// it, stayed off for as long as the listener was elsewhere.
func (a *app) endRecording() {
	if a.keys.setup.recording == "" {
		return
	}
	a.keys.setup.recording = ""
	a.pauseKeys(false)
	a.redraw()
}

// toggleWindow shows the window when it is hidden or minimized, and hides it
// when it is showing, for the global shortcut.
func (a *app) toggleWindow() {
	if a.win == nil {
		return
	}
	if a.win.IsVisible() && !a.win.IsMinimized() { // minimized, Windows says it is visible
		a.hideMain()
		return
	}
	a.showMain()
}

func (a *app) nudgeVolume(by float64) {
	a.volume = math.Max(0, math.Min(a.volume+by, 1))
	a.pl.SetVolume(a.volume)
	a.keepVolume()
}

// sleepChoices are how long music can play on for.
var sleepChoices = []struct {
	label   string
	minutes int
}{
	{"不定时", 0},
	{"15 分钟后", 15},
	{"30 分钟后", 30},
	{"45 分钟后", 45},
	{"60 分钟后", 60},
	{"90 分钟后", 90},
	{"播完当前歌曲", sleepAfterSong},
}

// sleepAfterSong is the choice that pauses as the song playing ends.
const sleepAfterSong = -1

// setSleep pauses the music after so many minutes, none to not, or as the
// song playing ends for sleepAfterSong.
func (a *app) setSleep(minutes int) {
	if a.sleep.timer != nil {
		a.sleep.timer.Stop()
		a.sleep.timer = nil
	}
	a.sleep.minutes, a.sleep.at = minutes, time.Time{}
	a.pl.StopAfterSong = minutes == sleepAfterSong
	if minutes <= 0 {
		return
	}
	d := time.Duration(minutes) * time.Minute
	a.sleep.at = time.Now().Add(d)
	a.sleep.timer = time.AfterFunc(d, func() { a.post(a.sleepNow) })
}

// sleepNow is the time up: the music fades out as it pauses.
func (a *app) sleepNow() {
	a.setSleep(0)
	if a.pl.Playing() {
		a.pl.TogglePlay()
		a.toast = "定时结束，已暂停播放"
	}
}

// sleepRow lets the listener choose when the music stops, and says when.
func (a *app) sleepRow(k *settingsKit) {
	// The settings say again how long is left, as it goes.
	turn := func() int { return 0 }
	if !k.probe {
		turn = ticking(func() time.Duration { return 30 * time.Second }, func() bool { return !a.sleep.at.IsZero() })
	}
	type sleeping struct {
		minutes int
		at      time.Time
		turn    int
	}
	settingsBy(k, func() sleeping { return sleeping{a.sleep.minutes, a.sleep.at, turn()} }, func(k *settingsKit) {
		desc := "到时间后暂停播放，声音会慢慢淡出；重新打开软件后需要再设置"
		if a.sleep.minutes == sleepAfterSong {
			desc = "当前这首播完后暂停播放"
		}
		if !a.sleep.at.IsZero() {
			left := time.Until(a.sleep.at)
			desc = "还有 " + longTime(left.Round(time.Minute)) + "后暂停播放"
		}
		// How long is left is the row's value; set none, what it does is
		// its description.
		row := k.row
		if a.sleep.minutes != 0 || !a.sleep.at.IsZero() {
			row = k.stateRow
		}
		row("定时关闭", desc, func() {
			a.valueSelect(choice{
				label: "定时关闭",
				at: func() string {
					for _, c := range sleepChoices {
						if c.minutes == a.sleep.minutes {
							return c.label
						}
					}
					return sleepChoices[0].label
				},
				options: func() []string {
					labels := make([]string, len(sleepChoices))
					for i, c := range sleepChoices {
						labels[i] = c.label
					}
					return labels
				},
				pick: func(chosen string) {
					for _, c := range sleepChoices {
						if c.label == chosen {
							a.setSleep(c.minutes)
						}
					}
				},
			})
		})
	})
}

// lyricShift is how far the lyrics of a song are moved on from what plays,
// as the listener set them.
func (a *app) lyricShift(ref music.Ref) time.Duration {
	return time.Duration(a.settings.LyricShift[ref]) * time.Millisecond
}

// lyricPos is where in the lyrics of the song playing the music is.
func (a *app) lyricPos() time.Duration {
	pos := a.pl.Position()
	if tr := a.pl.Current(); tr != nil {
		pos += a.lyricShift(tr.Ref())
	}
	return pos
}

// lyricScale is how much larger than as designed the lyrics are.
func (a *app) lyricScale() float32 {
	if s := a.settings.LyricScale; s > 0 {
		return float32(s)
	}
	return 1
}

// lyricTools are under the volume while the pointer is over the window, in
// at, a box in the row of the cover and the lyrics: their size, and how early
// or late they run, kept for each song. They are of the view rather than over
// it, as the tabs are: two capsules in a hairline, their words as faint as
// the tabs' until the pointer is on them, and a value set brighter than one
// left as it was. set says which of them the lyrics showing have use for.
func (a *app) lyricTools(id func() music.Ref, at func() ui.Rect, set func() lyricToolSet) {
	when(func() bool { return a.settings.keeps(id()) }, func() {
		a.keepWheeled()
		// Hidden till the pointer comes over them: most of the time no one
		// needs them, and they are in the way of the cover's calm.
		bar := ui.Row().Key("lyric-tools").Label("歌词调整").Style(s.Position(s.Absolute), s.Padding(8, 0), s.Justify(s.Center), s.Gap(10), s.Align(s.Center),
			s.Dynamic(now(func() s.Attr {
				at := at()
				return s.Of(s.Left(at.X), s.Top(at.Y-8), s.Width(at.W))
			})))
		reveal(bar, hovering(bar).Get).Children(func() {
			// The size, between a small A and a large one.
			when(func() bool { return set() >= lyricToolsPlain }, a.lyricSizeTools)
			// How early or late they run, and what shows under each line
			// (1.4.0): of lyrics with times.
			when(func() bool { return set() >= lyricToolsAll }, func() { a.lyricTimeTools(id) })
		})
	})
}

// keepWheeled keeps what the wheel set once it rests, not at each notch.
func (a *app) keepWheeled() {
	l, c := here(), ui.Current()
	stop := func() {}
	ui.Effect(func() {
		l.rev.Get()
		stop()
		stop = func() {}
		if a.lyricWheelAt.IsZero() {
			return
		}
		if left := lyricWheelRest - time.Since(a.lyricWheelAt); left > 0 {
			stop = c.After(left+20*time.Millisecond, func() {})
		} else {
			a.lyricWheelAt, a.lyricWheel = time.Time{}, 0
			a.settings.save()
		}
	})
}

// lyricGroup is a capsule of the lyrics' tools.
func lyricGroup(key string, chips func()) {
	ui.Row().Key(key).Style(s.Height(32), s.Padding(2), s.Radius(999), s.Align(s.Center), s.Background(white.Alpha(0.04))).Children(chips)
}

// lyricChip is a button of the lyrics' tools, brighter while set, and filled
// while chosen. Every button keeps its width, whatever it says: one that
// changed would move the ones beside it from under the pointer, between two
// clicks.
func (a *app) lyricChip(says string, wide float32, set, chosen func() bool, do func(), label func()) ui.Element {
	b := ui.ButtonBase().FocusRing(false).Label(says)
	b.Style(s.Width(wide), s.Height(26), s.Radius(999), centered, s.FontWeight(600), s.TextColor(white.Alpha(0.55)),
		s.Background(white.Alpha(0)), s.Hover(s.TextColor(white)),
		turnColors)
	if set != nil {
		b.Style(s.When(now(set), s.TextColor(white.Alpha(0.85))))
	}
	if chosen == nil {
		b.Style(s.Hover(s.Background(white.Alpha(0.1))))
	} else {
		b.Style(s.When(func() bool { return !chosen() }, s.Hover(s.Background(white.Alpha(0.1)))),
			s.When(now(chosen), s.Background(white.Alpha(0.14))))
	}
	b.Children(label)
	b.OnClick(func() {
		a.pressedFrom(b, 13)
		do()
		a.changed()
	})
	return b
}

func lyricWord(text string, size float32) func() {
	return func() { ui.Text(text).Style(s.FontSize(size), s.SingleLine(true)) }
}

func lyricNumber(text func() string) func() {
	return func() { ui.Text(now(text)).Style(s.FontSize(12), s.FontFeatures("tnum"), s.SingleLine(true)) }
}

// lyricSizeTools set how large the lyrics are.
func (a *app) lyricSizeTools() {
	st := &a.settings
	size := func(by float64) {
		st.LyricScale = math.Max(0.7, math.Min(float64(a.lyricScale())+by, 1.6))
	}
	scale := func() int { return int(math.Round(float64(a.lyricScale()) * 100)) }
	lyricGroup("size", func() {
		a.lyricChip("歌词字号减小", 30, nil, nil, func() { size(-0.1) }, lyricWord("A", 11))
		value := a.lyricChip("恢复歌词字号", 48, func() bool { return scale() != 100 }, nil, func() { st.LyricScale = 1 },
			lyricNumber(func() string { return fmt.Sprintf("%d%%", scale()) }))
		a.lyricWheelOn(value, "滚动滚轮微调字号，点击恢复 100%", func(n int) { size(float64(n) / 100) })
		a.lyricChip("歌词字号增大", 30, nil, nil, func() { size(0.1) }, lyricWord("A", 16))
	})
}

// lyricTimeTools set how early or late the lyrics of the song id run, and
// what shows under each line.
func (a *app) lyricTimeTools(id func() music.Ref) {
	st := &a.settings
	shift := func() int { return st.LyricShift[id()] }
	move := func(by int) {
		if st.LyricShift == nil {
			st.LyricShift = savedMap[int]{}
		}
		if v := shift() + by; v == 0 {
			delete(st.LyricShift, id())
		} else {
			st.LyricShift[id()] = v
		}
	}
	lyricGroup("time", func() {
		a.lyricChip("歌词提前 0.1 秒", 44, nil, nil, func() { move(100) }, lyricWord("提前", 13))
		value := a.lyricChip("恢复歌词时间", 52, func() bool { return shift() != 0 }, nil, func() { move(-shift()) }, lyricNumber(func() string {
			shift := shift()
			precision := 1
			if shift%100 != 0 {
				precision = 2
			}
			return fmt.Sprintf("%+.*fs", precision, float64(shift)/1000)
		}))
		a.lyricWheelOn(value, "滚动滚轮微调歌词时间，点击复位", func(n int) { move(n * 10) })
		a.lyricChip("歌词延后 0.1 秒", 44, nil, nil, func() { move(-100) }, lyricWord("延后", 13))
	})
	// What shows under each line: the one or the other (1.4.0).
	lyricGroup("under", func() {
		for i, l := range lyricUnderLabels {
			a.lyricChip("原文下方显示"+l, 44, nil, func() bool { return a.lyricUnder() == i }, func() { a.setLyricUnder(i) }, lyricWord(l, 13))
		}
	})
}

// lyricWheelRest is how long the wheel rests before what it set is kept.
const lyricWheelRest = 600 * time.Millisecond

// lyricWheelOn makes the wheel over b adjust a value in fine steps: one a
// notch, up for more, a touchpad's finer deltas adding up to one.
func (a *app) lyricWheelOn(b ui.Element, hint string, step func(int)) {
	b.Tooltip(hint)
	b.OnScroll(func(ev ui.ScrollEvent) bool {
		_, dy := ev.Distance()
		a.lyricWheel -= dy / 100
		if n := int(a.lyricWheel); n != 0 {
			a.lyricWheel -= float32(n)
			step(n)
		}
		a.lyricWheelAt = time.Now()
		a.redraw()
		return true
	})
}

// lyricToolSet is which of the lyrics' tools the lyrics showing have use
// for, each set holding those before it.
type lyricToolSet int

const (
	// lyricToolsNone: none, while the lyrics load or for a song without words.
	lyricToolsNone lyricToolSet = iota
	// lyricToolsPlain: their size, for lyrics without times.
	lyricToolsPlain
	// lyricToolsAll: their times and what shows under each line too.
	lyricToolsAll
)

// seekStep is how far ← and → move.
const seekStep = 5 * time.Second

// seekKeys has ← and → go back and on seekStep, held down again and again,
// anywhere in the window (#118; the owner, 2026-12-01): on the window, not
// its root, which takes keys only while the focus is in it, so that they
// worked on Now Playing until a click on nothing took the focus away.
// Where the arrows mean something else they are left to it: typing (the
// caller leaves them out then), a menu, a dialog, the settings, the volume
// open, and a row of choices, as a segmented control, which takes them
// before the window does.
func (a *app) seekKeys() {
	for key, d := range map[ui.Key]time.Duration{ui.KeyLeft: -seekStep, ui.KeyRight: seekStep} {
		ui.Shortcut(0, key, func() {
			if !a.menu.open && a.dialogsUp == 0 && !a.volumeOpen {
				a.seekBy(d)
			}
		})
	}
}

// seekBy moves playback by d, within the song: back before its start is
// its start, and on past its end stops short of it, which would end the
// song as the keys are held.
func (a *app) seekBy(d time.Duration) {
	if a.pl.Current() == nil {
		return
	}
	dur := a.pl.Duration()
	to := max(a.pl.Position()+d, 0)
	if dur > 0 {
		to = min(to, max(dur-time.Second, 0))
	}
	a.pl.Seek(to)
}
