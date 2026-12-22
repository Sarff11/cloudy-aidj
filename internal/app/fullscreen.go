package app

import (
	"time"

	"github.com/egoist/mygo/legacy/ui"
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
	// The desktop lyrics hide or come back on the next tick, not up to a
	// second later (#594).
	a.desk.checked = time.Time{}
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

// npCloseButton is the chevron that closes Now Playing.
func (a *app) npCloseButton(c *ui.Context, shown bool) {
	reveal(ui.Box(c.Key("close-reveal")), shown).Children(func() {
		if iconButton(c.Key("close"), iconDown, 22, white.Alpha(0.7), "关闭").Clicked() {
			a.nowPlaying = false
		}
	})
}

// npTopButtons places the controls beside the window's buttons. On Linux the
// close chevron joins them. A first-use hint points to the full screen button.
func (a *app) npTopButtons(c *ui.Context, shown, groupClose bool) {
	now := c.Now()
	if a.fullHintAt.IsZero() {
		a.fullHintAt = now
	}
	hint := false
	if left := fullHintFor - now.Sub(a.fullHintAt); left > 0 && !a.npFull {
		hint = true
		c.After(left)
	}
	icon, label := iconFullScreen, "全屏 (F11)"
	if a.npFull {
		icon, label = iconLeaveFull, "退出全屏 (Esc)"
	}
	bar := c.TitleBar()
	right, height := bar.Right+14, topBar(c)
	if groupClose {
		right = bar.Right + npTopGap
		if bar.Height > 0 {
			// GTK's buttons keep their height when the page is zoomed.
			height = bar.Height
		}
	}
	reveal(ui.Row(c.Key("full-reveal")).Absolute().Top(0).Right(right).Height(height).Gap(npTopGap).AlignItems(ui.Center), shown || hint).Children(func() {
		if groupClose {
			a.npCloseButton(c, shown)
		}
		if iconButton(c.Key("full"), icon, 18, white.Alpha(0.7), label).Clicked() {
			a.setNpFull(!a.npFull)
		}
		// The settings at the corner, as on the main window: those of
		// the tab showing (#111, whose pure music had no way there).
		gear := iconButton(c.Key("np-settings"), iconSettings, 18, white.Alpha(0.7), "设置")
		if gear.Clicked() {
			a.growFrom("settings", gear, 14)
			a.openSettingsAt(a.npSettingsAt())
			a.settingsView.fromNp = true
		}
	})
	if hint {
		// Under the full screen button, left of the settings.
		ui.Row(c.Key("full-hint")).Absolute().Top(height-2).Right(right-8+npTopButton+npTopGap).Height(30).PaddingX(12).Radius(999).AlignItems(ui.Center).
			Background(ui.RGBA(0, 0, 0, 0.55)).Border(0.5, white.Alpha(0.16)).PassThrough().
			Transition(ui.ElementTransition{Animation: &motionPane, Enter: &ui.Motion{Y: -6}, Exit: &ui.Motion{Y: -6}}).
			Children(func() {
				ui.Text(c, "按 F11 全屏，Esc 退出").FontSize(12.5).TextColor(white.Alpha(0.92)).SingleLine()
			})
	}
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
