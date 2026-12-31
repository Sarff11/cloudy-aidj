package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The window can take the whole screen, the taskbar too: F11, from any
// page, or the button at Now Playing's top right go in and out, as Escape
// goes out. Hiding the window or quitting leaves it, so that it never
// comes back covering the screen.

var (
	iconFullScreen = strokeIcon(`<path d="M15 3h6v6"/><path d="M9 21H3v-6"/><path d="M21 3l-7 7"/><path d="M3 21l7-7"/>`)
	iconLeaveFull  = strokeIcon(`<path d="M4 14h6v6"/><path d="M20 10h-6V4"/><path d="M14 10l7-7"/><path d="M3 21l7-7"/>`)
)

// setNpFull puts the main window in full screen, or takes it out.
func (a *app) setNpFull(v bool) {
	if a.npFull == v {
		return
	}
	a.npFull = v
	if a.win != nil {
		a.win.SetFullScreen(v)
	}
	// The desktop and taskbar lyrics hide or come back right away, not up to a
	// second later (#594).
	a.desk.checked = time.Time{}
	a.syncTaskbarHost()
}

// sawFullScreen takes the window for as the system says it is: macOS's green
// button and a Linux desktop's own keys take it in and out too.
func (a *app) sawFullScreen(full bool) {
	if a.npFull == full {
		return
	}
	a.npFull = full
	a.desk.checked = time.Time{}
	a.syncTaskbarHost()
	a.redraw()
}

// hideMain hides the main window, out of full screen first, so that it
// does not come back covering the screen.
func (a *app) hideMain() {
	a.closeSongRecognition()
	a.closePrivateMessages()
	a.setNpFull(false)
	if a.win != nil {
		a.win.Hide()
	}
}

// fullHintFor is how long the bubble under the button says F11 is there,
// the first time Now Playing opens after the app starts.
const fullHintFor = 5 * time.Second

// npCloseButton is the chevron that closes Now Playing, there while shown
// holds.
func (a *app) npCloseButton(shown func() bool) {
	reveal(ui.Box().Key("close-reveal"), shown).Children(func() {
		iconButton(iconDown, 22, white.Alpha(0.7), "关闭").OnClick(func() {
			a.nowPlaying = false
		})
	})
}

// npTopButtons places the controls beside the window's buttons. On Linux the
// close chevron joins them. A first-use hint points to the full screen button.
func (a *app) npTopButtons(shown func() bool, groupClose bool) {
	c := ui.Current()
	if a.fullHintAt.IsZero() {
		a.fullHintAt = c.Now()
	}
	if left := fullHintFor - c.Now().Sub(a.fullHintAt); left > 0 {
		c.After(left, func() {}) // read again as it goes
	}
	hint := func() bool { return !a.npFull && c.Now().Sub(a.fullHintAt) < fullHintFor }
	bar := c.TitleBar()
	height := func() float32 {
		// GTK's buttons keep their height when the page is zoomed.
		if h := bar.Get().Height; groupClose && h > 0 {
			return h
		}
		return stripOf(bar.Get())
	}
	right := func() float32 {
		if groupClose {
			return bar.Get().Right + npTopGap
		}
		return bar.Get().Right + 14
	}
	row := ui.Row().Key("full-reveal").Style(s.Position(s.Absolute), s.Top(0), s.Gap(npTopGap), s.Align(s.Center),
		s.Dynamic(now(func() s.Attr { return s.Of(s.Right(right()), s.Height(height())) })))
	reveal(row, func() bool { return shown() || hint() }).Children(func() {
		if groupClose {
			a.npCloseButton(shown)
		}
		iconButton(now(func() *ui.SVG {
			if a.npFull {
				return iconLeaveFull
			}
			return iconFullScreen
		}), 18, white.Alpha(0.7), now(func() string {
			if a.npFull {
				return "退出全屏 (Esc)"
			}
			return "全屏 (F11)"
		})).OnClick(func() { a.setNpFull(!a.npFull) })
		// The settings at the corner, as on the main window: those of
		// the tab showing (#111, whose pure music had no way there).
		gear := iconButton(iconSettings, 18, white.Alpha(0.7), "设置")
		gear.OnClick(func() {
			a.growFrom("settings", gear, 14)
			a.openSettingsAt(a.npSettingsAt())
			a.settingsView.fromNp = true
		})
	})
	when(hint, func() {
		// Under the full screen button, left of the settings.
		ui.Row().Key("full-hint").PassThrough(true).Style(s.Position(s.Absolute), s.Height(30), s.PaddingX(12), s.Radius(999), s.Align(s.Center),
			s.Background(s.RGBA(0, 0, 0, 0.55)), s.BorderWidth(0.5), s.BorderColor(white.Alpha(0.16)),
			s.Dynamic(now(func() s.Attr { return s.Of(s.Top(height()-2), s.Right(right()-8+npTopButton+npTopGap)) })),
			ui.Animate(&ui.Transition{Pose: true, Animation: motionPane}), s.Enter(s.Y(-6)), s.Exit(s.Y(-6))).
			Children(func() {
				ui.Text("按 F11 全屏，Esc 退出").Style(s.FontSize(12.5), s.TextColor(white.Alpha(0.92)), s.SingleLine(true))
			})
	})
}

// npTopButton is how wide a button at Now Playing's top right is
// (roundButton of an 18 icon), and npTopGap the gap between them.
const (
	npTopButton = 18 + 16
	npTopGap    = 4
)

// npSettingsFor is the page of the settings Now Playing's gear opens on
// pane: the lyrics' for the lyrics and the stage, else Now Playing's own.
// npSettingsAt is where Now Playing's gear opens the settings: at 播放页
// or 歌词, whichever the listener last looked at from there, for one who
// comes to change how it looks not to go past the lyrics each time; at
// first, those of the tab showing.
func (a *app) npSettingsAt() settingsCategory {
	switch a.settings.NpGear {
	case "nowPlaying":
		return settingsNowPlaying
	case "lyrics":
		return settingsLyrics
	}
	return npSettingsFor(a.npPane)
}

// keepNpGear keeps tab, chosen in the settings Now Playing's gear opened,
// as where the gear opens them next, if it is 播放页 or 歌词.
func (a *app) keepNpGear(tab settingsCategory) {
	if !a.settingsView.fromNp {
		return
	}
	was := a.settings.NpGear
	switch tab {
	case settingsNowPlaying:
		a.settings.NpGear = "nowPlaying"
	case settingsLyrics:
		a.settings.NpGear = "lyrics"
	}
	if a.settings.NpGear != was {
		a.settings.save()
	}
}

func npSettingsFor(pane int) settingsCategory {
	switch pane {
	case paneLyrics, paneStage:
		return settingsLyrics
	}
	return settingsNowPlaying
}
