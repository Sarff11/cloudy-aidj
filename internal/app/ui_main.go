package app

import (
	"cmp"
	"context"
	"errors"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"github.com/nya-owo/cloudy/internal/music"
)

// sidebarWidth is the sidebar's width until the listener drags its edge.
const sidebarWidth = 232

// A dressing is what the theme of the window is made of.
type dressing struct {
	light, dark palette
	quiet       s.Color
	font        string
}

// dress works out the colors of the window and how much it moves, ahead of
// what reads them (live.before), and gives the window its theme, light and
// dark: pal's colors are the theme's.
func (a *app) dress() {
	// The desktop asking for opaque surfaces makes the app's own glass solid.
	a.settings.opaque = a.sysOpaque && !a.settings.IgnoreSystemTransparency
	a.motion = a.motionLevel()
	a.followCover()
	d := dressing{light: a.paletteOf(false), dark: a.paletteOf(true), quiet: a.quietAccent(), font: a.fontFamily()}
	c := a.wc
	if d != a.dressed {
		a.dressed = d
		theme := func(t *ui.Theme, p palette) *ui.Theme {
			t = p.themed(t)
			t.Font = d.font
			// The settings' switches: the app has no other use for it.
			if t.AccentPressed = p.accent; d.quiet != (s.Color{}) {
				t.AccentPressed = d.quiet
			}
			return t
		}
		c.SetThemes(theme(ui.LightTheme(), d.light), theme(ui.DarkTheme(), d.dark))
	}
	if a.pal = d.light; ui.Untrack(c.Theme).Dark {
		a.pal = d.dark
	}
	c.SetZoom(a.uiZoom())
}

// paletteOf is the app's colors, light or dark, as the listener chose them.
func (a *app) paletteOf(dark bool) palette {
	p := paletteFor(&ui.Theme{Dark: dark})
	if accent := a.chosenAccent(); accent != "" {
		// The color the listener chose: the buttons take it, and the window,
		// the sidebar and the panes with no glass a breath of it.
		p = themeAccent(p, accent)
	}
	if accent, ok := a.coverAccent(); ok && a.settings.AccentCover {
		// Following the cover, the buttons take its color, and the ink on
		// them is chosen for it; the window and the panes keep the color
		// chosen, not to change with every song (54fd5fa).
		p.accent = accent
		p.onAccent = inkOnAccent(accent)
	}
	return p
}

// quietAccent is the color of the settings' switches: that of what plays, a
// little quieter, not to outshine the rest of the pane; the zero color where
// that has none, for the app's own accent.
func (a *app) quietAccent() s.Color {
	if accent, ok := a.coverAccent(); ok {
		return accent.Mix(s.RGB(128, 128, 128), 0.22)
	}
	return s.Color{}
}

// view is the main window. It runs once: what it shows follows the app's
// state by a.live (live.go).
func (a *app) view() {
	c := ui.Current()
	a.wc = c
	a.live = newLive()
	a.live.before = a.dress
	livesIn(a.live)
	// The view may run again, in a window let go of while hidden: it has no
	// theme yet, whatever the one before was given.
	a.dressed = dressing{}
	a.dress()
	// The desktop turned light or dark, or asked for less motion.
	ui.Watch(func() [2]bool { return [2]bool{c.Theme().Dark, c.Preferences().ReduceMotion} }, func(_, _ [2]bool) { a.live.changed() })
	ui.Watch(now(func() ui.MotionSetting {
		if a.settings.IgnoreSystemMotion {
			return ui.MotionFull
		}
		return ui.MotionSystem
	}), func(m, _ ui.MotionSetting) { c.SetMotion(m) })
	// Poll quietly while the real window shows: hidden, it asks as it comes
	// back (OnFocus). Testers do not start background account requests just
	// by drawing a frame.
	hidden := c.WindowHidden()
	poll := ticking(just(30*time.Second), func() bool { return a.win != nil && a.profile != nil && !hidden.Get() })
	follow(func() [2]any {
		return [2]any{poll(), a.profile}
	}, func(_, _ [2]any) {
		if a.win != nil && a.profile != nil {
			a.pollPersonal(c.Now())
		}
	})
	a.revealFrame()

	vibrant := c.Vibrancy()
	// What an empty input asks for keeps a gray of its own, opaque: the
	// theme's muted, a wash of white, is lost over a light cover.
	c.Root().Style(s.PlaceholderColor(s.LightDark(ui.LightTheme().TextMuted, ui.DarkTheme().TextMuted)))
	c.Root().Style(s.Background(func() s.Color {
		if vibrant.Get() {
			return s.Transparent
		}
		return pal.bg
	}))
	root := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).
		OnPointerMove(func(x, y float32) { a.pointer = ui.Point{X: x, Y: y} })
	a.shortcuts(root)
	a.npStep()
	root.Children(func() {
		page := ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch), ui.LiveOpacity(now(a.npBack)),
			// Covered by Now Playing, it is not painted.
			s.Invisible(func() bool { return a.npCovers() }))
		page.Children(func() {
			a.pageBackdrop()
			win := c.Size()
			side := ui.Column().Style(s.Width(now(func() float32 { return a.sideWidth(win.Get().Width) })), s.Shrink(0),
				s.Background(now(func() s.Color { return a.sideTint(vibrant.Get()) })),
				ui.Animate(&ui.Transition{Colors: true, Animation: ui.Animation{Duration: 700 * time.Millisecond}}))
			side.Children(func() {
				a.sidebar()
				a.sidebarResizer()
			})
			main := ui.Box().Style(s.Grow(1), s.Background(now(func() s.Color {
				switch side, main := a.settings.sidebarGlass(), a.settings.mainGlass(); {
				case a.pageImageOn(), main && side:
					return s.Transparent
				case main:
					return pal.bg.Alpha(0.16)
				}
				return pal.bg
			})))
			a.pageDrawerStep()
			main.Children(func() {
				a.content()
				// The bars float over the page, which scrolls under them.
				a.pageTop()
				a.pageDrawer()
				a.playerBar()
				a.batchBar()
			})
		})
		a.coverFlightView()
		a.nowPlayingLayer()
		when(func() bool { return a.settings.PerfPane }, a.perfLayer)
		a.splash()
		follow(a.iconChoice, func(c, _ iconChoice) { a.syncAppIcon(c) })
	})
	a.dialogs()
	a.menuOverlay()
	c.SetAppMenus(a.textMenu)
	c.OnKeyFirst(func(k ui.KeyEvent) bool {
		return a.menu.open && textMenuKey(k, a.menu.text, a.menu.first, a.shutMenu)
	})
	a.paneToasts()
	c.OnHandled(func() {
		a.live.changed()
		a.settle()
	})
}

// dialogs are the dialogs the window shows, each while it is open. One opened
// over another shows over it.
func (a *app) dialogs() {
	a.songRecognitionDialog()
	a.playlistNameDialog()
	a.stylePickerDialog()
	a.deletePlaylistDialog()
	a.downloadDeleteDialog()
	a.downloadConfirmDialog()
	a.cloudDeleteDialog()
	a.cloudMatchDialog()
	a.settingsPanel()
	a.privateMessagesPanel()
	a.loginDialog()
	a.accountFlightView()
	a.globalGlassDialog()
	a.pluginDialogs()
	a.automixDownloadDialog()
	a.signOutDialog()
	a.introDialog()
	a.accentDialog()
	a.updateDialog()
	a.whatsNewDialog()
	a.supportCodeDialog()
	a.supportWallDialog()
	a.shortcutRecording()
	follow(ui.Current().FocusTakesText, func(on, _ bool) { a.typingKeys(on) })
	a.fontPickerDialog()
	a.effectsDialog()
	a.lyricDownloadDialog()
	a.lyricCardDialog()
	a.togetherDialog()
	a.downloadQueueDialog()
	a.uploadQueueDialog()
	a.askDialog()
}

// settle does what the app left to do outside its views, once the window
// handled an event or the app was redrawn: what is said, and what other
// windows and the taskbar show.
func (a *app) settle() {
	a.syncThumbs()
	a.watchPerf()
	if a.toast != "" && a.wc != nil {
		if a.toastAs != "" {
			// What it says replaces what the last of its kind said, in
			// its place, rather than stacking over it.
			a.wc.AddToast(ui.Toast{ID: a.toastAs, Title: a.toast})
		} else {
			a.wc.Toast(a.toast)
		}
		a.toast, a.toastAs = "", ""
	}
	a.syncWindows()
}

// npFore is how much the words and controls of the page show as Now Playing
// comes over it, and npBack the page itself: with the glass all over, the two
// layers of text take separate halves of the way. Followed by now: the glass
// may be turned on after the page is made.
func (a *app) npFore() float32 {
	if !a.settings.GlobalGlass {
		return 1
	}
	return 1 - easeRange(a.npAt(), 0, npTextStart)
}

func (a *app) npBack() float32 {
	if !a.settings.GlobalGlass {
		return 1
	}
	return npPageBackground(a.npAt())
}

// sideTint is what lies over the window's material, or the picture, under
// the sidebar.
func (a *app) sideTint(vibrant bool) s.Color {
	side, main := a.settings.sidebarGlass(), a.settings.mainGlass()
	switch {
	case a.pageImageOn():
		// A heavier veil than the page's, which tells it apart.
		return pal.bg.Alpha(0.34)
	case side && main:
		return s.Transparent
	case side:
		return pal.bg.Alpha(0.16)
	case a.settings.PowerSaver || !vibrant || main:
		return a.sidebarColor()
	case a.chosenAccent() != "":
		// The window's material shows through the sidebar, which has no
		// color of its own: lay the color over it, thin enough that the
		// material still shows, so the color covers the sidebar too.
		over := a.sidebarColor().Alpha(0.55)
		if m := a.flatPage(); m.known {
			return m.over(over, a.pal.dark)
		}
		return over
	}
	return s.Transparent
}

// pageBackdrop is what shows behind the page and the sidebar: the listener's
// own picture, or the colors of the cover playing (#222).
func (a *app) pageBackdrop() {
	by(func() int {
		switch {
		case a.pageImageOn():
			return 1
		case a.settings.mainGlass() || a.settings.sidebarGlass():
			return 2
		}
		return 0
	}, func(kind int) {
		back := ui.Box().PassThrough(true).Style(fills)
		switch kind {
		case 0:
			redrawn(back, func() { _, _ = a.flatPage(), a.pal.dark })
			back.Draw(func(p *ui.Painter, r ui.Rect) {
				if a.flatPage().known {
					p.Fill(r, micaFlat(a.pal.dark), 0)
				}
			})
		case 1:
			a.imagePageBackdrop(back)
		case 2:
			a.glassPageBackdrop(back)
		}
	})
}

// glassPageBackdrop shares the cached, blurred cover across both panes.
// Only the image and a tint are painted; no full-window refraction runs.
func (a *app) glassPageBackdrop(page ui.Element) {
	g := &a.pageGlass
	k := ui.NewAnimated(1, ui.Animation{Duration: backdropFade, Ease: nOutCubic, NonMotion: true})
	follow(func() *artwork {
		url := ""
		if tr := a.pl.Current(); tr != nil {
			url = tr.Album.ImageURL
		}
		if url == "" {
			return nil
		}
		// The cover of the next song shows once it is ready, faded over the
		// one before, which stays till then: a cover on its way has neither
		// colors nor a backdrop, and would show the plain page between them.
		cover := a.art.get(sizedImage(url, 600), true)
		switch {
		case cover != nil && cover.failed:
			return nil
		case cover != nil && cover.backdrop != nil:
			return cover
		}
		return g.shown
	}, func(art, _ *artwork) {
		if art == g.shown {
			return
		}
		g.before, g.shown = g.shown, art
		// The tint follows the cover now shown.
		a.redraw()
		if a.motion == motionOff {
			g.before = nil
			return
		}
		k.Jump(0)
		k.Set(1)
	})
	ui.Watch(func() bool { return k.Get() >= 1 }, func(done, _ bool) {
		if done {
			g.before = nil
		}
	})
	light := func() bool { return !a.pal.dark }
	tint := inkTo(func() s.Color {
		tint := a.pal.bg
		if g.shown != nil {
			tint = g.shown.tint
		} else if a.chosenAccent() != "" {
			tint = a.pal.accent
		}
		if light() {
			tint = liftTint(tint)
		}
		return tint
	}, ui.Animation{Duration: backdropFade})
	page.Draw(func(p *ui.Painter, r ui.Rect) {
		k, tint := ui.Untrack(k.Get), ui.Untrack(tint.Get)
		v := pageCover{tint: tint, before: backdrop(g.before), shown: backdrop(g.shown), k: k}
		if light() {
			// A dark cover would darken the light page as a whole: as
			// dark as it is, a white veil lifts it back to a pastel of
			// itself, keeping its colors.
			v.veil = coverVeil(g.shown)*k + coverVeil(g.before)*(1-k)
		}
		if m := a.flatPage(); m.known {
			v.drawFlat(p, r, m, a.pal.dark)
		} else {
			v.draw(p, r)
		}
	})
	redrawn(page, func() { k.Get(); tint.Get(); _, _ = a.flatPage(), a.pal.dark })
}

// coverLiftFrom is how light a cover may be, on the whole, before the light
// page lifts it; coverVeilMost is the most white it lays over the darkest.
const (
	coverLiftFrom = 0.6
	coverVeilMost = 0.5
)

// coverVeil is how much white lifts art, a cover the light page shows.
func coverVeil(art *artwork) float32 {
	if art == nil || art.backdrop == nil {
		return 0
	}
	d := clamp01((coverLiftFrom - art.light) / coverLiftFrom)
	return coverVeilMost * d
}

// liftTint is c, a cover's color laid over the light page, mixed with white
// until it is at least as light as a pastel: a black cover's grey would
// make the whole page dim.
func liftTint(c s.Color) s.Color {
	const least = 0.72
	l := luminance(c)
	if l >= least {
		return c
	}
	t := (least - l) / (1 - l)
	mix := func(v uint8) uint8 { return uint8(float64(v) + (255-float64(v))*t + 0.5) }
	return s.RGBA(mix(c.R), mix(c.G), mix(c.B), float32(c.A)/255)
}

// pageGlass is the cover the cover backgrounds show, and the one it fades
// from, as the song changes.
type pageGlass struct{ shown, before *artwork }

// shortcuts are the keys of the window, root what is around everything in it.
func (a *app) shortcuts(root ui.Element) {
	c := ui.Current()
	// The side buttons of a mouse, the keys of keyboards that have them
	// and swipes between pages, and the keys of Music.
	ui.Shortcut(0, ui.KeyBack, a.back)
	ui.Shortcut(0, ui.KeyForward, a.goForward)
	ui.Shortcut(ui.Cmd, ui.KeyBracketLeft, a.back)
	ui.Shortcut(ui.Cmd, ui.KeyBracketRight, a.goForward)
	// To zoom the window in and out, and back, as browsers do.
	ui.Shortcut(ui.Cmd, ui.KeyEqual, func() { a.zoomBy(0.1) })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual, func() { a.zoomBy(0.1) })
	ui.Shortcut(ui.Cmd, ui.KeyMinus, func() { a.zoomBy(-0.1) })
	ui.Shortcut(ui.Cmd, ui.Key0, func() { a.zoomBy(0) })
	// As the global key, for when those are off.
	ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyV, a.likeCurrent)
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		if a.nowPlaying && a.npPane == paneWall && a.pl.Current() != nil {
			a.openWallFind()
			return
		}
		a.nowPlaying = false
		a.searchBox.Focus()
	})
	// F11 goes in and out of full screen from any page.
	ui.Shortcut(0, ui.KeyF11, func() { a.setNpFull(!a.npFull) })
	when(func() bool { return a.escape() != nil }, func() {
		ui.Shortcut(0, ui.KeyEscape, func() {
			if out := a.escape(); out != nil {
				out()
			}
		})
	})
	// ⌘ and a number choose Now Playing's tab of that place.
	when(func() bool { return a.nowPlaying && a.pl.Current() != nil }, func() {
		for i := range 9 {
			ui.Shortcut(ui.Cmd, ui.Key1+ui.Key(i), func() {
				if tabs := a.npTabs(); i < len(tabs) {
					a.choosePane(tabs[i].pane)
				}
			})
		}
	})
	when(func() bool { return a.keys.setup.recording == "" }, func() {
		// Space plays and pauses wherever the focus is, as in Music. On
		// the container around everything, it comes before a button the
		// pointer focused, which would take Space as a click; on the
		// window, it would come after.
		root.OnShortcut(0, ui.KeySpace, func() {
			if a.keys.setup.recording == "" && !c.FocusTakesText() {
				a.pl.TogglePlay()
			}
		})
		// And where nothing has the focus, as once Now Playing covers the
		// button that had it.
		ui.Shortcut(0, ui.KeySpace, a.pl.TogglePlay)
		a.seekKeys()
	})
}

// escape is what Escape does now in the window itself, nil if nothing: the
// menus and the dialogs take it before.
func (a *app) escape() func() {
	switch {
	case a.songDrag.moving():
		// A song in the hand is let go where it was.
		return func() {
			a.songDrag.pressed = false
			a.songDrag.settle()
		}
	case a.nowPlaying && a.wallState.find.open:
		return a.closeWallFind
	case a.npFull && (a.nowPlaying || !a.batch.order):
		return func() { a.setNpFull(false) }
	case a.nowPlaying:
		return func() { a.nowPlaying = false }
	case a.naming.inSide:
		return a.leaveNaming
	case a.batch.order && !a.songDrag.moving():
		return a.cancelBatch
	case a.pageCommentsOut() && !a.batch.on:
		return func() { a.more.social.out = false }
	}
	return nil
}

// go opens a page, remembering the one before for the back button, and
// closes Now Playing over it, though it is the page open.
func (a *app) open(r route) {
	a.nowPlaying = false
	// A link in the dialog opens the page it covers.
	a.closeSongRecognition()
	if r == a.route {
		return
	}
	a.pushHistory(a.route)
	a.forward = nil
	a.keepPage()
	a.show(r)
}

// show shows the page of r.
func (a *app) show(r route) {
	if a.batch.on {
		keep := false
		switch {
		case a.batch.songs:
			keep = r == a.batch.at
		case a.batch.downloads:
			keep = r.page == pageDownloads
		default:
			keep = r.page == pagePlaylist && r.ref == a.batch.playlist
		}
		if !keep {
			a.batch = batchSelection{}
		}
	}
	// Another page does not show the comments, nor this one gone back to.
	if r != a.route {
		a.more.social.out = false
	}
	a.pageDir = pageLevel(r) - pageLevel(a.route)
	// The page left keeps its songs no longer: shownTracks shares the list
	// the page cache holds, which may go before the next page lists one.
	a.shownTracks = nil
	a.route = r
	// It starts at its top, unless it was kept where it was (restorePage).
	a.pageScroll = ui.NewScrollState()
	if r.page == pageSearch {
		a.query, a.searched = r.query, r
	}
	a.seePage(r)
	a.load(r)
	// Pages shown long ago go, and once browsing stops a while, the
	// memory the pages left took.
	a.trimPageCaches()
	a.releaseAfter(pageDelay, eventWorth)
}

// load loads what the page of r shows, unless it has.
func (a *app) load(r route) {
	switch r.page {
	case pageHome:
		a.freshenHome()
	case pagePlaylist:
		a.refreshLibrary(time.Now())
		a.loadPlaylist(r.ref, false)
	case pageSearch:
		a.loadSearch(r, false)
	case pageArtist:
		a.loadArtist(r.ref)
	case pageAlbum:
		a.loadAlbum(r.ref)
		a.loadAlbumCounts(r.ref)
	case pageUser:
		if a.ownPage(r.ref) {
			a.refreshLibrary(time.Now())
			if a.myAlbumsErr != "" {
				a.loadMyAlbums()
			}
		}
		a.loadUser(r.ref)
	case pagePodcast:
		a.loadPodcast(r.ref)
	case pagePodcasts:
		a.loadPodcastTab()
	case pageDownloads:
		a.loadDownloads(false)
	case pageRecent:
		a.recent.sure = false
	case pageWeek:
		a.syncListening(false)
		if a.week.tab == weekTabAll {
			a.loadAllListening()
		}
	case pageHistoryDaily:
		a.loadHistoryDays()
	case pageCloud:
		a.loadCloud(false)
	case pageLocal:
		a.loadLibrary(false)
	case pageStyle:
		if !a.style.loaded {
			a.loadStyle()
		}
	}
}

// back goes to the page before, as the back button of a mouse does, or
// closes Now Playing, which covers the pages.
func (a *app) back() {
	if a.nowPlaying {
		a.nowPlaying = false
		return
	}
	if _, open := a.albumOpen(); open && a.plView.route == a.route {
		a.closeAlbum()
		return
	}
	if len(a.history) == 0 {
		return
	}
	a.forward = append(a.forward, a.route)
	// Kept while the page gone back to is still in the history, which the
	// keeps of pages no longer to be gone to are dropped by.
	a.keepPage()
	r := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.flyBack(r)
	a.show(r)
	a.restorePage(r)
	a.pageDir = -1
}

// goForward goes to the page back left, as the forward button of a mouse
// does.
func (a *app) goForward() {
	if len(a.forward) == 0 {
		return
	}
	a.pushHistory(a.route)
	a.keepPage()
	r := a.forward[len(a.forward)-1]
	a.forward = a.forward[:len(a.forward)-1]
	a.nowPlaying = false
	a.show(r)
	a.restorePage(r)
	a.pageDir = 1
}

func (a *app) sidebar() {
	c := ui.Current()
	bar := c.TitleBar()
	// Where nothing in it takes the press, the sidebar moves the window, as
	// the title bar it reaches up into would.
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(4), ui.LiveOpacity(now(a.npFore)), s.Padding(func() s.Edges {
		// Under the window buttons where they sit over the sidebar, as the
		// traffic lights do; elsewhere, as close to the top as to the sides.
		top := float32(14)
		if b := bar.Get(); b.Left > 0 {
			top = stripOf(b) + 4
		}
		return s.Pad(top, 14, 14, 14)
	})).DragWindow().Children(func() {
		a.sideTop()

		// The scroll reaches into the sidebar's margin at the right, as far
		// as its bar is wide, the rows where they were: the bar, wider under
		// the pointer, lay over the rows' ends, the section heads' ＋ and
		// their hover.
		box := ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Margin(0, -14, 0, -6))
		box.Children(func() {
			at := a.navScroll
			nav := ui.ScrollView().TrackScroll(at).Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 14, 0, 6), s.Gap(4))
			fadeEdges(nav, at, 34, 16, false)
			a.mineSidebar.view = nav // where a playlist dragged scrolls on
			nav.Children(a.sideList)
		})
		// A right press where nothing of the sidebar's own takes it: to
		// edit what it shows.
		a.contextMenu(box, false, func() [][]menuAction { return a.sideMenu("") }, nil)

		// What plays, as a card at the foot of the sidebar, over who listens.
		// Not with the bar of glass, which says as much, and more, beside it.
		when(func() bool { return a.pl.Current() != nil && !a.settings.barFloats() }, a.sidebarNowPlaying)
		a.accountRow()
	})
}

func (a *app) navItem(icon *ui.SVG, label string, r route) {
	selected := now(func() bool { return a.route.page == r.page && !a.nowPlaying })
	size := now(func() sideDims { return a.side() })
	b := ui.ButtonBase().Label(label).FocusRing(false).Style(s.Height(func() float32 { return size().row }), s.Radius(8),
		s.Background(s.Transparent), s.When(func() bool { return !selected() }, s.Hover(s.Background(pal.hover))), turnColors)
	a.navRowContent(b, selected, 10, func() {
		icon := ui.Icon(icon).Style(square(func() float32 { return size().icon }), s.TextColor(func() s.Color {
			if selected() {
				return pal.accent
			}
			return pal.text
		}))
		// The icon takes its color as the pill slides to it, in step, rather
		// than before it gets there.
		icon.Style(ui.Animate(&ui.Transition{Colors: true, Animation: navMotion(a.motion)}))
		ui.Text(label).Style(s.FontSize(func() float32 { return size().navText }), s.FontWeight(500), s.TextColor(pal.text))
	})
	b.OnClick(func() { a.open(r) })
	a.contextMenu(b, false, func() [][]menuAction { return a.sideMenu(label) }, nil)
}

func (a *app) sidebarNowPlaying() {
	tr := func() *music.Track {
		if t := a.pl.Current(); t != nil {
			return t
		}
		return &music.Track{}
	}
	card := ui.ButtonBase().Label("正在播放").FocusRing(false).Style(s.Gap(10), s.Padding(8), s.Radius(14), s.Align(s.Center), s.Justify(s.Start),
		s.Background(pal.hover), s.Hover(s.Background(pal.press)), turnColors)
	card.Children(func() {
		a.trackCover(tr, 96, 40, 8).Style(s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: pal.cardShade}))
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(now(func() string { return tr().Name })).Style(s.FontSize(12.5), s.FontWeight(600), s.SingleLine(true))
			a.artistLinks(tr, pal.muted, pal.text).Style(s.FontSize(11.5), s.SingleLine(true))
		})
	})
	card.OnClick(func() { a.nowPlaying = true })
}

// playerBarHeight is the height of the player along the foot of the pages.
const playerBarHeight = 84

// pageGap is the room between the bar over a page and its content.
const pageGap = 12

// insets returns the room the bars over a page take at its top and its
// bottom: pages pad their content by it, and scroll under the bars.
func (a *app) insets() (top, bottom float32) {
	top = topBar()
	if runtime.GOOS == "darwin" {
		// The edge reaches a little below the traffic lights' strip.
		top += topEdgePad
	}
	return top, playerBarHeight
}

// pageScroller is what a page scrolls in, padded clear of the bars over it,
// which its content scrolls under, side beside it and foot under it.
func (a *app) pageScroller(side, foot float32, content func()) ui.Element {
	top, bottom := a.insets()
	return ui.ScrollView().TrackScroll(a.pageScroll).Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(top+pageGap, side, bottom+foot, side)).
		ScrollbarInsets(s.Pad(top, 0, bottom, 0)).Children(content)
}

// headGone is how far the page's header has scrolled away.
func (a *app) headGone() float32 { return a.pageScroll.Y() }

// underTop and underBottom say whether the page has content under its bars,
// which show their scroll edges then.
func (a *app) underTop() bool    { return a.pageScroll.Y() > 0.5 }
func (a *app) underBottom() bool { return a.pageScroll.MaxY()-a.pageScroll.Y() > 48 }

// topEdgePad is the room the edge over a page leaves below the strip, on
// macOS.
const topEdgePad = 6

// buttonsHeight is the height of the window buttons off macOS, which fill
// the edge over a page.
const buttonsHeight = topBarHeight + topEdgePad

// topBar returns the height of the strip along the top of the window, as
// tall as the window buttons and the room above and below them, which
// what sits in it centers on.
func topBar() float32 {
	if runtime.GOOS != "darwin" {
		return buttonsHeight
	}
	return stripOf(ui.Current().TitleBar().Peek())
}

func stripOf(b ui.TitleBar) float32 {
	if runtime.GOOS != "darwin" {
		// The whole edge, which the buttons fill: what sits in the strip
		// centers on their glyphs.
		return buttonsHeight
	}
	return max(b.Height, topBarHeight)
}

// topBarHeight is the least height of the strip along the top.
const topBarHeight = 40

// edgeAnim is how a scroll edge comes and goes.
var edgeAnim = ui.Animation{Duration: 180 * time.Millisecond}

// edgeShown shows el, a scroll edge: fully while content is under its bar,
// and not at rest, as AppKit shows its edges.
func edgeShown(el ui.Element, under func() bool) ui.Element {
	return el.Style(ui.LiveOpacity(easedOn(under, edgeAnim)))
}

// topVeilIdle is how much of the edge over the top shows at rest with
// TopVeil, over a page with a cover behind the strip (PR #40, mengzi0771).
const topVeilIdle = 0.5

// topVeilBlurRadius is the Gaussian radius, in DIPs, of the single-pass
// progressive backdrop blur along the top strip when TopVeil uses blur mode.
const (
	topVeilBlurRadius = 12
	topVeilBlurExtra  = 54
)

// topVeilBlurShader fades a single Gaussian-blurred backdrop pass from top to
// bottom with cubic smoothstep. Unlike multi-pass glass.Blur, a single pass
// avoids stacking semi-transparent vibrant window backdrops into a hard color
// cliff near the bottom edge.
var topVeilBlurShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(topVeilBlurSource)
})

const topVeilBlurSource = `package main

func Fragment(dst vec4, pos vec2) vec4 {
	t := clamp(pos.y/max(rectSize().y, 1.0), 0.0, 1.0)
	// Gentle cubic smoothstep from 1 at the top edge to 0 at the bottom edge
	// with zero slope at both ends and a low peak gradient across the strip.
	w := 1.0 - t*t*(3.0-2.0*t)
	return backdropSample(pos) * w
}
`

// topShade is how much of the scroll edge over the page shows: all of it once
// content is under the bar; at rest, with TopVeil in tint mode, a veil of it
// over a page whose cover's colors are behind the strip, where the window's
// own buttons would read against them otherwise (#35); in blur mode, only
// while content scrolls under the bar or an unblurred custom image sits behind
// it, so a pre-blurred cover backdrop stays seamless with the sidebar at rest.
func (a *app) topShade() float32 {
	switch {
	case a.underTop():
		return 1
	case a.settings.topVeilBlurs():
		if a.pageImageOn() && !a.settings.PageImageBlur {
			return 1
		}
		return 0
	case a.settings.TopVeil && a.pageArt() != "":
		return topVeilIdle
	}
	return 0
}

// pageTop is the strip over the top of a page, what scrolls under it frosted
// as macOS 26's hard scroll edge does, or, beside a bar of glass that floats,
// fading away from it, as the soft one does, with no line across the window:
// it drags the window, and holds the back button once there is a page to go
// back to.
func (a *app) pageTop() {
	c := ui.Current()
	top, _ := a.insets()
	along := s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0))
	by(func() int {
		switch {
		case a.settings.topVeilBlurs():
			return 3
		case a.settings.mainGlass() && !a.settings.TopVeil:
			// The fade lays the page's plain color over what scrolls under the
			// top, which over the cover's colors shows as a pale band: none,
			// unless the listener asked for the veil (TopVeil, PR #40).
			return 0
		case a.settings.mainGlass() || a.settings.barFloats():
			return 1
		}
		return 2
	}, func(kind int) {
		switch kind {
		case 1, 2:
			hard, h := kind == 2, top
			if !hard {
				h += 24
			}
			ui.Box().PassThrough(true).Style(along, s.Height(h), ui.LiveOpacity(eased(a.topShade, edgeAnim))).
				MaterialFunc(now(func() ui.Material { return glass.ScrollEdge{Hard: hard, Background: a.pal.bg} }))
		case 3:
			h := top + topVeilBlurExtra
			ui.Box().PassThrough(true).Style(along, s.Height(h), ui.LiveOpacity(eased(a.topShade, edgeAnim))).
				Draw(func(p *ui.Painter, r ui.Rect) {
					topVeilBlurShader().Draw(p, r, shader.Options{BackdropBlur: topVeilBlurRadius})
				})
		}
		ui.Box().Style(along, s.Height(top)).DragWindow()
	})
	// The settings, left of the window's own buttons, where apps keep them;
	// the mini window beside them, at any width (PR #11, kept in 1.3.2).
	bar := c.TitleBar()
	strip := s.Of(s.Position(s.Absolute), s.Top(0), s.Height(topBar()), s.Gap(4), s.Align(s.Center), ui.LiveOpacity(now(a.npFore)))
	ui.Row().Style(strip, s.Right(func() float32 { return bar.Get().Right + 10 })).Children(func() {
		iconButton(iconMiniWin, 17, pal.muted, "迷你窗口").OnClick(a.showMini)
		gear := iconButton(iconSettings, 17, pal.muted, "设置")
		a.mk.gear = gear
		gear.OnClick(func() {
			a.growFrom("settings", gear, 14)
			a.openSettings()
		})
	})
	when(func() bool { return len(a.history) > 0 || len(a.forward) > 0 }, func() {
		ui.Row().Style(strip, s.Left(20)).Children(func() {
			none := now(func() bool { return len(a.history) == 0 })
			iconButton(iconBack, 18, pal.muted, "返回").Disabled(none).Style(s.Disabled(s.Opacity(0.35))).OnClick(a.back)
			when(func() bool { return len(a.forward) > 0 }, func() {
				iconButton(iconForward, 18, pal.muted, "前进").OnClick(a.goForward)
			})
			a.playlistTop()
		})
	})
}

// content is the page open: made anew as another opens.
func (a *app) content() {
	c := ui.Current()
	win := c.Size()
	by(func() route { return a.route }, func(r route) {
		a.headAt, a.trackList = ui.Element{}, trackListAt{}
		room := func() float32 {
			w := win.Get().Width
			return a.pageRoomNow(w - a.sideWidth(w))
		}
		page := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Bottom(0), s.Right(now(room)))
		page.Children(func() {
			when(func() bool { return a.pageArt() != "" && !a.settings.mainGlass() }, func() { a.pageAura(room) })
			body := ui.Box().Style(fills, ui.LiveOpacity(now(a.npFore)))
			body.Children(func() {
				by(func() string { return a.missingPage(r) }, func(msg string) {
					if msg == "" {
						a.pageOf(r)
						return
					}
					top, bottom := a.insets()
					ui.Column().Style(s.Grow(1), s.Padding(top, 0, bottom, 0), centered, s.Gap(12)).Children(func() {
						ui.Text(msg).Style(s.TextColor(pal.muted), s.FontSize(13))
						a.addSourceButton()
					})
				})
			})
		})
		a.pageMotion(page)
	})
}

// pageOf makes the page of r.
func (a *app) pageOf(r route) {
	switch r.page {
	case pageHome:
		a.homePage()
	case pageDaily:
		a.dailyPage()
	case pageCharts:
		a.chartsPage()
	case pagePlaylist:
		a.playlistPage()
	case pageSearch:
		a.searchPage()
	case pageFM:
		a.fmPage()
	case pageArtist:
		a.artistPage()
	case pageAlbum:
		a.albumPage()
	case pageUser:
		a.userPage()
	case pagePodcast:
		a.podcastPage()
	case pagePodcasts:
		a.podcastsPage()
	case pageDownloads:
		a.downloadsPage()
	case pageRecent:
		a.recentPage()
	case pageCloud:
		a.cloudPage()
	case pageLocal:
		a.localPage()
	case pageStyle:
		a.stylePage()
	case pageWeek:
		a.weekPage()
	case pageHistoryDaily:
		a.historyPage()
	}
}

// centered shows a message, with a retry button if retry is set: what a
// page shows in place of what failed to load.
func (a *app) centered(err func() string, retry func()) {
	top, bottom := a.insets()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(top, 0, bottom, 0), centered, s.Gap(12)).Children(func() {
		markView(96, pal.muted.Alpha(.5))
		ui.Text(now(err)).Style(s.TextColor(pal.muted), s.FontSize(13))
		if retry != nil {
			a.retryButton("重试", retry)
		}
	})
}

// Loading what the pages show.

func (a *app) loadHome() {
	a.loadStyle()
	a.loadRadars()
	a.syncListening(false)
	a.filteredPlaylists = [len(playlistFilters)]*playlistBrowseData{}
	a.askHome()
}

// askHome asks for the playlists, the charts and the day's songs.
func (a *app) askHome() {
	a.homeLoading, a.homeErr = true, ""
	signedIn := a.profile != nil
	at := time.Now()
	a.homeGen++
	gen := a.homeGen
	go func() {
		r := fetchHome(signedIn)
		a.post(func() { a.homeAnswered(gen, at, r) })
	}()
}

// homeReply is what the home page shows, as the account's source answered,
// and err if none of it came. Of what came alone, the errs say which did not.
type homeReply struct {
	featured, charts, rec []music.Playlist
	daily                 []music.Track
	err                   error

	featuredErr, chartsErr, recErr, dailyErr error
}

// fetchHome asks the account's source for the home page; tests replace it.
var fetchHome = func(signedIn bool) homeReply {
	var r homeReply
	if id := publicSource("charts"); id != "" && id != accountSource() {
		ctx, cancel := sourceContext()
		defer cancel()
		d := sourceExtensions(music.Ref{Source: id}).Discover
		if d == nil {
			r.err = music.ErrNoSource
			return r
		}
		r.charts, r.err = d.Charts(ctx)
		return r
	}
	if _, err := sources.Of(accountRef("")); err != nil {
		r.err = err
		return r
	}
	d := accountExtensions().Discover
	if d == nil {
		r.err = music.ErrUnsupported
		return r
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	r.featured, r.featuredErr = d.Featured(ctx, 30)
	r.charts, r.chartsErr = d.Charts(ctx)
	// Daily songs come signed out too, as in 1.x.
	r.daily, r.dailyErr = d.Daily(ctx)
	music.FromSource(accountSource(), r.daily)
	if signedIn {
		r.rec, r.recErr = d.Recommended(ctx)
	}
	if r.featuredErr != nil && r.chartsErr != nil {
		r.err = r.featuredErr
	}
	return r
}

// homeAnswered shows the home page asked for at at, unless it was asked for
// again since, as another listener signed in or out.
func (a *app) homeAnswered(gen int, at time.Time, r homeReply) {
	if gen != a.homeGen {
		return
	}
	a.homeLoading = false
	if r.err != nil {
		// Loading the new day's again, what shows stays, to try
		// once more.
		a.homeLater()
		if len(a.featured) == 0 && len(a.charts) == 0 {
			a.homeErr = "无法连接" + accountSourceName() + "，请检查网络"
			if errors.Is(r.err, music.ErrNoSource) {
				a.homeErr = "还没有音源，请在首页添加音源"
				if !a.showsPlugins() {
					a.homeErr = "网易云音乐没有准备好，请在首页重试"
				}
			}
		}
		return
	}
	// What did not come stays as it was, and is asked for again: the day's
	// songs, failing once, were gone from the page for the rest of the day.
	a.homeShort = false
	came := func(err error) bool {
		if err == nil {
			return true
		}
		if !errors.Is(err, music.ErrUnsupported) && !errors.Is(err, music.ErrSignIn) {
			a.homeShort = true
			return false
		}
		return true
	}
	if came(r.featuredErr) {
		a.featured = r.featured
	}
	if came(r.chartsErr) {
		a.charts = r.charts
	}
	if came(r.dailyErr) {
		a.daily = r.daily
	}
	if came(r.recErr) {
		a.recPlaylists = r.rec
	}
	a.homeAt = at
	if a.homeShort {
		a.homeLater()
	} else {
		a.homeTries, a.homeNext = 0, time.Time{}
	}
}

// homeLater puts off asking again for what did not come of the home page,
// longer each time, to half an hour.
func (a *app) homeLater() {
	if now := time.Now(); !now.Before(a.homeNext) {
		a.homeNext = now.Add(min(30*time.Second<<a.homeTries, 30*time.Minute))
		a.homeTries = min(a.homeTries+1, 6)
	}
}

// freshenHome loads the home page again once NetEase has picked the day's
// songs anew since it last did: the app may stay open overnight. What did
// not come of it is asked for again.
func (a *app) freshenHome() {
	now := time.Now()
	if a.homeLoading || a.homeAt.IsZero() || now.Before(a.homeNext) {
		return
	}
	if dailyRenewed(a.homeAt, now) {
		a.loadHome()
		return
	}
	if a.homeShort {
		a.askHome()
	}
	if a.style.missed {
		a.loadStyle()
	}
	if a.radar.missed {
		a.loadRadars()
	}
}

// beijing is NetEase's time, without daylight saving.
var beijing = time.FixedZone("CST", 8*60*60)

// dailyRenewed reports whether NetEase has picked new daily songs between
// loaded and now. It does at 6:00, Beijing time.
func dailyRenewed(loaded, now time.Time) bool {
	b := now.In(beijing)
	six := time.Date(b.Year(), b.Month(), b.Day(), 6, 0, 0, 0, beijing)
	if b.Before(six) {
		six = six.AddDate(0, 0, -1)
	}
	return loaded.Before(six)
}

// loadPlaylist loads playlist ref, and plays it once it has if thenPlay.
func (a *app) loadPlaylist(ref music.Ref, thenPlay bool) {
	if thenPlay {
		a.playlistPlay = &playlistPlay{ref, a.requestPlay()}
		if a.playlists[ref] != nil {
			a.playWanted(ref)
			return
		}
	}
	a.askPlaylist(ref)
}

// askPlaylist asks for playlist ref, unless it is on its way or came a
// moment ago.
func (a *app) askPlaylist(ref music.Ref) {
	if ref.IsZero() {
		return
	}
	if a.isLikedPlaylist(ref) && (len(a.likeEdits) != 0 || len(a.likeBatches) != 0) && !a.wantsPlaylist(ref) {
		return
	}
	if a.playlists[ref] != nil && time.Since(a.playlistAt[ref]) < personalRefreshGap {
		return
	}
	if a.loadingPl[ref] {
		return
	}
	a.loadingPl[ref] = true
	delete(a.plErr, ref)
	gen := a.accountGen
	revision, order := a.likeRevision, a.orderRevision
	go func() {
		pl, err := fetchPlaylist(ref)
		a.post(func() {
			if gen == a.accountGen && a.playlists[ref] != nil && (order != a.orderRevision || a.orderEdits[ref] != nil) {
				// Songs moved meanwhile: what came may be from before.
				delete(a.loadingPl, ref)
				a.playWanted(ref)
				return
			}
			if gen == a.accountGen && revision != a.likeRevision && a.isLikedPlaylist(ref) {
				delete(a.loadingPl, ref)
				// Keep a local edit on screen; an initial load can ask again.
				if a.playlists[ref] == nil {
					a.askPlaylist(ref)
				} else {
					a.playWanted(ref)
				}
				return
			}
			a.playlistAnswered(gen, ref, pl, err)
		})
	}()
}

// say shows msg as a toast saying the state of what, a switch turned or a
// mode chosen: turned again, the next toast takes the place of the last
// one about it, rather than stacking over it.
func (a *app) say(what, msg string) {
	a.toast, a.toastAs = msg, "state:"+what
}

func firstPlayable(tracks []music.Track) int {
	for i := range tracks {
		if !tracks[i].Unavailable {
			return i
		}
	}
	return 0
}

// playlistAnswered applies a reply only to the login that requested it.
func (a *app) playlistAnswered(gen int, ref music.Ref, pl *music.Playlist, err error) {
	if gen != a.accountGen {
		return
	}
	delete(a.loadingPl, ref)
	if err != nil {
		if a.wantsPlaylist(ref) {
			a.playlistPlay = nil
		}
		a.plErr[ref] = "歌单加载失败"
		if errors.Is(err, music.ErrNoSource) && a.showsPlugins() {
			a.plErr[ref] = "音源" + cmp.Or(sourceStateWords(sourceStateOf(ref.Source)), "未安装")
		}
		return
	}
	// What the listener may play of its songs, as asked since.
	pl.Tracks = withPrivileges(pl.Tracks, a.privKnown)
	a.playlists[ref] = pl
	if a.playlistAt == nil {
		a.playlistAt = map[music.Ref]time.Time{}
	}
	a.playlistAt[ref] = time.Now()
	a.playWanted(ref)
}
