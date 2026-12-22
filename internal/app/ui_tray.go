package app

import (
	"image"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/legacy/ui"
	s "github.com/egoist/mygo/style"
	nui "github.com/egoist/mygo/ui"
)

const (
	trayPopupWidth  = 288 // 240 DIP menu, with room for its transparent shadow
	trayPopupHeight = 435
	trayPopupMargin = 24
	// trayPopupGap is between the icon and the card, not the window: the
	// window's transparent margin reaches over it.
	trayPopupGap = 8
	// trayClickGap keeps the visible card slightly clear of the right-click point.
	trayClickGap = 4
	// The card's shadow: down by Y, blurred by Blur, drawn in by Spread,
	// it reaches Y+Blur+Spread below the card, within trayPopupMargin.
	trayShadowY, trayShadowBlur, trayShadowSpread = 8, 22, -8
)

// trayGlass reports whether the tray menu is glass: it follows 界面玻璃 (or
// global glass), as the app's own menus do.
var trayGlass = func(a *app) bool { return a.settings.glassIn(sceneMenu) }

// The platform's parts, replaced in tests: where the icon right-clicked is,
// and a copy of the screen under the menu for its glass.
var (
	trayHost          = trayHostAtCursor
	trayCaptureBehind = captureBehind
	trayPlace         = trayPlaceAtCursor
)

// trayPopupPos places the outer flyout window (including its trayPopupMargin
// shadow) in DIPs so the visible card opens right beside click, flipping
// horizontally or vertically when needed and staying inside mon.
func trayPopupPos(click mygo.Point, win, mon mygo.Rectangle) mygo.Point {
	winW, winH := win.Width, win.Height
	if winW <= 0 || winH <= 0 {
		winW, winH = trayPopupWidth, trayPopupHeight
	}
	cardW, cardH := winW-2*trayPopupMargin, winH-2*trayPopupMargin

	winX := click.X - trayPopupMargin
	if winX+winW > mon.X+mon.Width {
		if leftX := click.X - cardW - trayPopupMargin; leftX >= mon.X || click.X-mon.X >= (mon.X+mon.Width)-click.X {
			winX = leftX
		}
	}
	winX = clampInt(winX, mon.X, mon.X+mon.Width-winW)

	winY := click.Y + trayClickGap - trayPopupMargin
	if winY+winH > mon.Y+mon.Height {
		if upY := click.Y - trayClickGap - cardH - trayPopupMargin; upY >= mon.Y || click.Y-mon.Y >= (mon.Y+mon.Height)-click.Y {
			winY = upY
		}
	}
	winY = clampInt(winY, mon.Y, mon.Y+mon.Height-winH)

	return mygo.Point{X: winX, Y: winY}
}

// trayLocal turns a click at (cx, cy) pixels into a monitor of w×h pixels at
// dpi into DIPs with the monitor at the origin, for trayPopupPos.
func trayLocal(cx, cy, w, h int32, dpi int) (mygo.Point, mygo.Rectangle) {
	d := func(v int32) int { return (int(v)*96 + dpi/2) / dpi }
	return mygo.Point{X: d(cx), Y: d(cy)}, mygo.Rectangle{Width: d(w), Height: d(h)}
}

// trayPx turns DIPs back into pixels at dpi.
func trayPx(v, dpi int) int { return (v*dpi + 48) / 96 }

func trayPopupOrigin(click, pos mygo.Point) ui.Point {
	cardW := float32(trayPopupWidth - 2*trayPopupMargin)
	cardH := float32(trayPopupHeight - 2*trayPopupMargin)
	return ui.Point{
		X: clamp01(float32(click.X-(pos.X+trayPopupMargin)) / cardW),
		Y: clamp01(float32(click.Y-(pos.Y+trayPopupMargin)) / cardH),
	}
}

var iconTrayUpdate = strokeIcon(`<path d="M20 7v5h-5"/><path d="M4 17v-5h5"/><path d="M6 7a7 7 0 0 1 11.5-2L20 8M4 16l2.5 3A7 7 0 0 0 18 17"/>`)

// Keep the window boundary small so interaction tests can drive dismissal and
// deferred actions without opening native windows or depending on the main one.
type trayPopupWindow interface {
	Show()
	Hide()
	Destroy()
	Update(func())
}

var newTrayPopupWindow = func(opts mygo.FlyoutOptions, onClose func(*mygo.CloseEvent)) trayPopupWindow {
	w := mygo.NewFlyout(opts)
	w.OnClose(onClose)
	return w
}

// toggleTrayPopup is only registered for Windows' distinct right-click event.
func (a *app) toggleTrayPopup() {
	if a.trayPopup != nil {
		a.closeTrayPopup()
		return
	}
	// A press on the icon closes the menu as a press outside it, then
	// comes back as this right click: that click only closes it.
	if a.tray == nil || a.quitting || time.Since(a.trayPopupClosed) < 400*time.Millisecond {
		return
	}
	// From the overflow of hidden icons, the menu does not take the
	// keyboard: activating it would fold the overflow, and leave the menu
	// alone on the desktop, far from its icon. The two stay open together
	// and close together.
	host, overflow := trayHost()
	if !overflow {
		host = 0
	}
	var click mygo.Point
	hasClick := mygo.App.IsReady()
	if hasClick {
		click = mygo.Screen.CursorScreenPoint()
	}
	opts := mygo.FlyoutOptions{
		Tray: a.tray, Placement: mygo.PlacementBottom, Gap: trayPopupGap - trayPopupMargin,
		Width: trayPopupWidth, Height: trayPopupHeight, Hidden: true, Focusable: !overflow,
		// Draw the rounded card and its shadow ourselves, including on Win10.
		// No text Effect: the solid card stays readable.
		Content: nui.View(a.trayPopupView),
	}
	a.trayPopupGlass, a.trayBackdrop = trayGlass(a), nil
	a.trayPopupOrigin = ui.Point{}
	var crop func(uintptr) image.Image
	if a.trayPopupGlass {
		// What the menu is about to cover, for its glass to blur as the
		// app's glass blurs the page: a desktop window has no page under it.
		crop = trayCaptureBehind()
	}
	var w trayPopupWindow
	w = newTrayPopupWindow(opts, func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			if a.trayPopup == w {
				a.closeTrayPopup()
			}
		}
	})
	a.trayPopup = w
	var hwnd uintptr
	if h, ok := w.(interface{ NativeHandle() uintptr }); ok {
		hwnd = h.NativeHandle()
	}
	if origin, ok := trayPlace(hwnd); ok {
		a.trayPopupOrigin = origin
	} else if hasClick {
		if p, ok := w.(interface {
			Bounds() mygo.Rectangle
			SetPosition(x, y int)
		}); ok {
			d := mygo.Screen.DisplayNearestPoint(click)
			if d.Bounds.Width > 0 && d.Bounds.Height > 0 {
				pos := trayPopupPos(click, p.Bounds(), d.Bounds)
				p.SetPosition(pos.X, pos.Y)
				a.trayPopupOrigin = trayPopupOrigin(click, pos)
			}
		}
	}
	w.Show()
	if crop != nil {
		if img := crop(hwnd); img != nil {
			a.trayBackdrop = nui.NewBitmap(img)
			a.trayLive.changed()
		}
	}
	done := make(chan struct{})
	a.trayPopupDone = done
	watchTrayPopup(hwnd, host, done, func() {
		w.Update(func() {
			if a.trayPopup == w {
				a.trayPopupClosed = time.Now()
				a.closeTrayPopup()
			}
		})
	})
}

func (a *app) closeTrayPopup() { a.finishTrayPopup(nil) }

// Hide before dispatch; destroy after the frame that may have clicked the row.
// Post through the popup itself, so a hidden main window is never a dependency.
func (a *app) finishTrayPopup(action func()) {
	w := a.trayPopup
	if w == nil {
		return
	}
	a.trayPopup, a.trayLive, a.trayBackdrop = nil, nil, nil
	if a.trayPopupDone != nil {
		close(a.trayPopupDone)
		a.trayPopupDone = nil
	}
	w.Hide()
	w.Update(func() {
		w.Destroy()
		if action != nil {
			action()
			a.redraw()
		}
	})
}

type trayCommand struct {
	icon     *ui.SVG
	label    string
	status   string
	disabled bool
	run      func()
}

// trayCommands are the menu's rows, in groups: the song playing and its
// buttons go between the first and the rest (trayNowPlaying).
func (a *app) trayCommands() [][]trayCommand {
	lockLabel, lockState := "锁定桌面歌词", ""
	if a.settings.DeskLock {
		lockLabel, lockState = "解锁桌面歌词", "已锁定"
	}
	lyricsState, taskbarState := "已关闭", "已关闭"
	if a.settings.DeskLyrics {
		lyricsState = "已开启"
	}
	if a.settings.TaskbarLyrics {
		taskbarState = "已开启"
	}
	miniOpen := a.miniWin != nil && a.miniWin.IsVisible()
	if onMiniOpen != nil {
		miniOpen = onMiniOpen(a)
	}
	miniLabel, miniRun := "迷你窗口", a.showMini
	if miniOpen {
		miniLabel, miniRun = "关闭迷你窗口", a.closeMini
	}
	front := func(fn func()) func() {
		return func() { mygo.App.Focus(); fn() }
	}
	return [][]trayCommand{
		{{icon: iconHome, label: "打开Cloudy", run: a.showMain}},
		{
			{icon: iconLyrics, label: "桌面歌词", status: lyricsState, run: a.toggleDeskLyrics},
			{icon: iconLyrics, label: "任务栏歌词", status: taskbarState, run: a.toggleTaskbarLyrics},
			{icon: iconLock, label: lockLabel, status: lockState, run: a.toggleDeskLock},
			{icon: iconMiniWin, label: miniLabel, run: miniRun},
		},
		{
			{icon: iconSettings, label: "设置…", run: front(a.openSettings)},
			{icon: iconTrayUpdate, label: "检查更新…", run: front(a.checkForUpdates)},
			{icon: iconSignOut, label: "退出Cloudy", run: mygo.App.Quit},
		},
	}
}

// trayRow is what a row of the menu shows, of its command.
type trayRow struct {
	icon          *ui.SVG
	label, status string
	disabled      bool
}

// trayPopupView shares the account menu's row metrics and colors. Its standalone
// card uses pane's solid fallback, since a desktop flyout has no app glass behind it.
func (a *app) trayPopupView() {
	l := newLive()
	a.trayLive = l
	a.nFloatTheme(l, a.pal.dark)
	p := a.pal
	nui.Shortcut(0, nui.KeyEscape, a.closeTrayPopup)
	cover := s.Of(s.Position(s.Absolute), s.Insets(0))
	// Match the panes' enter curve and scale.
	in := a.nComing(nPop)
	moves := a.nMotion() == motionFull
	pose := nui.LivePose(func() s.Transform {
		if !moves {
			return s.Transform{}
		}
		origin := a.trayPopupOrigin // known once the window is placed
		return s.Transform{Scale: lerp(0.86, 1, clamp01(in.Get())), OriginX: s.Frac(origin.X), OriginY: s.Frac(origin.Y)}
	})
	nui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// Under the card: a press on the transparent margin around it.
		nui.ButtonBase().Label("关闭托盘菜单").OnClick(a.closeTrayPopup).Style(cover)
		nui.Box().Style(s.Position(s.Absolute), s.Insets(trayPopupMargin), pose, nui.LiveOpacity(in)).Children(func() {
			nui.Show(from(l, func() bool { return a.trayPopupGlass && a.trayBackdrop != nil }), func() {
				// The desktop as it was under the card, which the card's glass
				// takes as the app's glass takes the page.
				nui.Box().Style(cover, s.Radius(20), s.Overflow(s.Clip)).Children(func() {
					nui.Image(a.trayBackdrop).Style(s.Position(s.Absolute), s.Top(-trayPopupMargin), s.Left(-trayPopupMargin),
						s.Width(trayPopupWidth), s.Height(trayPopupHeight))
				})
			})
			card := nui.Column().Style(cover, s.TextColor(nc(p.text)),
				// Its shadow ends within the window's margin: the panes' own, of
				// a window with room around it, was cut off square at its edges (#22).
				s.Shadow(s.BoxShadow{Y: trayShadowY, Blur: trayShadowBlur, Spread: trayShadowSpread, Color: s.RGBA(0, 0, 0, .3)}))
			if a.trayPopupGlass {
				a.nPaneSurface(card, 20, sceneMenu)
			} else {
				bg, edge := ui.Hex("#f6f6f8"), ui.RGBA(0, 0, 0, .12)
				if p.dark {
					bg, edge = ui.Hex("#232327"), white.Alpha(.12)
				}
				card.Style(s.Radius(20), s.Background(nc(bg)), s.BorderWidth(.5), s.BorderColor(nc(edge)))
			}
			card.Children(func() {
				nui.ScrollView().Role(nui.RoleMenu).Label("托盘菜单").FocusGroup(nui.Vertical).
					Style(s.Grow(1), s.MinHeight(0), s.Padding(6), s.Gap(1)).Children(func() { a.trayRows(l) })
			})
		})
	})
}

// trayRows is what the menu holds: its commands, and the player among them.
func (a *app) trayRows(l *live) {
	rule := func() {
		nui.Box().Style(s.Height(.5), s.Shrink(0), s.Margin(4, 8), s.Background(nc(popoverColors(a.pal.dark).edge)))
	}
	for i, group := range a.trayCommands() {
		if i > 0 {
			rule()
		}
		if i == 1 {
			a.trayNowPlaying(l)
			rule()
		}
		for j := range group {
			row := nui.NewMemo(from(l, func() trayRow {
				c := a.trayCommands()[i][j]
				return trayRow{c.icon, c.label, c.status, c.disabled}
			}))
			b := a.nMenuItem(row, func() { a.finishTrayPopup(a.trayCommands()[i][j].run) })
			if i == 0 && j == 0 {
				b.AutoFocus()
			}
		}
	}
}

// nMenuItem is a row of the menu: menuItem for the new engine.
func (a *app) nMenuItem(row *nui.Memo[trayRow], choose func()) nui.Element {
	p := a.pal
	return nui.ButtonBase().Role(nui.RoleMenuItem).Label(func() string { return row.Get().label }).FocusRing(false).
		Disabled(func() bool { return row.Get().disabled }).OnClick(choose).Style(
		s.Height(30), s.Shrink(0), s.PaddingX(8), s.Gap(9), s.Radius(14), s.Align(s.Center), s.Justify(s.Start),
		s.Hover(s.Background(nc(p.press))), s.FocusVisible(s.Background(nc(p.press))),
	).Children(func() {
		nui.Icon(func() *nui.SVG { return nIcon(row.Get().icon) }).Style(s.Width(15), s.Height(15), s.TextColor(nc(p.muted)))
		nui.Text(func() string { return row.Get().label }).Style(s.FontSize(13), s.Grow(1))
		nui.Text(func() string { return row.Get().status }).Style(s.FontSize(12), s.TextColor(nc(p.faint)))
	})
}

// traySong is the song playing, as the menu shows it.
type traySong struct {
	name, artists, cover string
	hearts               bool // it has a heart
	none                 bool // nothing plays
}

// trayNowPlaying is the song playing, with its heart beside it, over
// previous, play and next in a row, as a player's own (#212). Its buttons
// leave the menu open, for one press after another; the rows under them
// close it as they act.
func (a *app) trayNowPlaying(l *live) {
	p := a.pal
	song := nui.NewMemo(from(l, func() traySong {
		tr := a.pl.Current()
		if tr == nil {
			return traySong{name: "未在播放", none: true}
		}
		return traySong{name: tr.Name, artists: tr.ArtistNames(), cover: tr.Album.ImageURL, hearts: !heartless(tr)}
	}))
	stay := func(fn func()) func() {
		return func() {
			fn()
			a.redraw()
		}
	}
	none := func() bool { return song.Get().none }
	ink := func() ui.Color { return p.text }
	nui.Column().Style(s.Shrink(0), s.Padding(4, 8, 2, 8), s.Gap(4)).Children(func() {
		nui.Row().Style(s.Height(40), s.Gap(10), s.Align(s.Center)).Children(func() {
			nui.DynamicOn(func() string { return song.Get().cover }, func(url string) { a.nCover(l, url, 96, 32, 8, nc(p.hover), nc(p.faint)) })
			nui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(1)).Children(func() {
				nui.Text(func() string { return song.Get().name }).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.SingleLine(true))
				nui.Show(func() bool { return song.Get().artists != "" }, func() {
					nui.Text(func() string { return song.Get().artists }).Style(s.FontSize(11.5), s.TextColor(nc(p.muted)), s.SingleLine(true))
				})
			})
			nui.Show(func() bool { return song.Get().hearts }, func() {
				liked := nui.NewMemo(from(l, func() bool {
					tr := a.pl.Current()
					return tr != nil && a.isLiked(tr)
				}))
				heart := func() ui.Color {
					if liked.Get() {
						return ui.Hex("#ff3b43")
					}
					return p.muted
				}
				label := func() string {
					if liked.Get() {
						return "取消喜欢"
					}
					return "喜欢"
				}
				a.trayButton(32, heart, label, stay(a.likeCurrent), func() {
					nui.Icon(func() *nui.SVG {
						if liked.Get() {
							return nIcon(iconHeartFill)
						}
						return nIcon(iconHeart)
					}).Style(s.Width(16), s.Height(16))
				})
			})
		})
		nui.Row().Style(s.Height(44), s.Gap(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			icon := func(svg *ui.SVG) func() {
				return func() { nui.Icon(nIcon(svg)).Style(s.Width(16), s.Height(16)) }
			}
			a.trayButton(36, ink, says("上一首"), stay(a.pl.Prev), icon(iconPrev)).Disabled(none)
			playing := from(l, a.pl.Playing)
			label := func() string {
				if playing() {
					return "暂停"
				}
				return "播放"
			}
			a.nRoundButton(just(float32(40)), ink, label, stay(a.pl.TogglePlay), func() { nPlayPause(playing, just(float32(18))) }).
				Role(nui.RoleMenuItem).FocusRing(false).Disabled(none).
				Style(s.Background(nc(p.hover)), s.Hover(s.Background(nc(p.press))), s.FocusVisible(s.Background(nc(p.press))))
			a.trayButton(36, ink, says("下一首"), stay(a.pl.Next), icon(iconNext)).Disabled(none)
		})
	})
}

// trayButton is a round button of the tray menu's player, size across: a
// menu's item, for the keys that go through it.
func (a *app) trayButton(size float32, ink func() ui.Color, label func() string, press, content func()) nui.Element {
	return a.nRoundButton(just(size), ink, label, press, content).Role(nui.RoleMenuItem).Tooltip(label).FocusRing(false).
		Style(s.FocusVisible(s.Background(nc(a.pal.press))))
}
