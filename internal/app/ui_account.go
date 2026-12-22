package app

import (
	"cmp"
	"context"
	"errors"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/legacy/ui"
	"rsc.io/qr"

	"github.com/nya-owo/cloudy/internal/music"
)

// loginState is a QR code login under way.
type loginState struct {
	open     bool
	gen      int    // counts logins, to stop the polls of closed ones
	pick     string // the source the window shows (ui_login_window.go)
	leaving  bool   // signing out is asked about
	code     *qr.Code
	scanned  bool // someone scanned the code, and confirms on their phone
	scanner  string
	avatar   string
	err      string
	finished bool

	// cookie is the other way in, for those with no phone app to scan
	// with: a session cookie pasted from a browser.
	cookie     bool
	cookieText string
	cookieBusy bool
	cookieErr  string
}

// boot signs in with the session in the keychain, if any, then loads the
// home page for whoever is listening.
func (a *app) boot() {
	a.homeLoading = true
	gen := a.accountGen
	go func() {
		var prof *music.Account
		if _, err := sources.Of(accountRef("")); err == nil {
			prof = accountAtBoot()
		}
		a.post(func() {
			a.plugins.mainSwitching = false
			if gen == a.accountGen {
				a.signedIn(prof)
			}
		})
	}()
}

// nextLogin ends the login so far: what was asked for it comes to nothing,
// and what it still sends stops.
func (a *app) nextLogin() {
	a.accountGen++
	if a.loginDone != nil {
		close(a.loginDone)
		a.loginDone = nil
	}
}

// loginEnds is closed once another login takes the place of this one.
func (a *app) loginEnds() <-chan struct{} {
	if a.loginDone == nil {
		a.loginDone = make(chan struct{})
	}
	return a.loginDone
}

// signedIn shows what is personal to prof, or to nobody.
func (a *app) signedIn(prof *music.Account) {
	a.nextLogin()
	a.privKnown, a.privAsked = nil, nil
	a.recent.invalidate()
	a.resetPrivateMessages()
	for _, e := range a.likeEdits {
		if e.timer != nil {
			e.timer.Stop()
		}
	}
	a.likeNext = time.Time{}
	a.trackLayout = trackRowLayout{}
	a.cancelRadioStart()
	a.profile = prof
	accountUID.Store(a.uid())
	if prof != nil {
		mainAccountID.Store(&prof.ID)
	} else {
		mainAccountID.Store(nil)
	}
	a.togetherSignedIn(prof)
	a.mineSidebar = mineSidebar{}
	a.loadMemberships(prof)
	// Playback picks up where it was left, once the session that lets
	// the listener play their songs is back.
	a.restoreSession()
	a.restoreDownloadQueue()
	a.uploadsFor(prof)
	a.mine, a.saved, a.recPlaylists, a.daily, a.liked = nil, nil, nil, nil, nil
	a.likeEdits, a.redCounts, a.playlistAt = nil, nil, nil
	a.orderEdits = nil
	a.likeRevision++
	a.likeBatches = 0
	a.librarySync = librarySync{}
	a.style = styleState{}
	a.radar = radarState{open: a.radar.open}
	a.myAlbums, a.myAlbumsErr, a.myAlbumsBusy = nil, "", false
	a.cloud = cloudState{}
	a.likedPrograms, a.askedPrograms = nil, nil
	// What the listener may play, and follows, changed: load the pages
	// again.
	a.playlists = map[music.Ref]*music.Playlist{}
	a.loadingPl = map[music.Ref]bool{}
	a.plErr = map[music.Ref]string{}
	a.artists, a.albums, a.users, a.podcasts = map[music.Ref]*artistData{}, map[music.Ref]*albumData{}, map[music.Ref]*userData{}, map[music.Ref]*podcastData{}
	a.podcastTab = &podcastTab{}
	a.searches = map[route]*searchData{}
	a.load(a.route)
	a.loadHome()
	if prof == nil {
		return
	}
	a.refreshLibrary(time.Now())
	a.loadMyAlbums()
}

func (a *app) openLogin() {
	if !installedSource(accountSource()) {
		if first := a.loginSources(); len(first) > 0 {
			a.openLoginFor(first[0].id)
			return
		}
		a.open(route{page: pageHome})
		return
	}
	if a.signsInAsPlugin(accountSource()) {
		a.openLoginFor(accountSource())
		return
	}
	a.closePrivateMessages()
	a.login = loginState{open: true, gen: a.login.gen + 1, pick: accountSource()}
	gen := a.login.gen
	ctx, cancel := context.WithCancel(context.Background())
	go a.watchLogin(ctx, cancel, gen)
	go func() {
		defer cancel()
		src, err := sources.Of(accountRef(""))
		var prof *music.Account
		if err == nil {
			prof, err = src.SignIn(ctx, func(p music.SignInPrompt) {
				var code *qr.Code
				if p.QR != "" {
					code, _ = qr.Encode(p.QR, qr.Q)
				}
				a.post(func() {
					l := &a.login
					if gen != l.gen || !l.open {
						return
					}
					switch {
					case code != nil:
						l.code = code
					case p.QR == "":
						l.scanned = true
						if p.Name != "" {
							l.scanner, l.avatar = p.Name, p.Avatar
						}
					}
				})
			})
		}
		if ctx.Err() != nil {
			return
		}
		a.post(func() {
			l := &a.login
			if gen != l.gen || !l.open {
				return
			}
			switch {
			case err == nil:
				l.finished = true
				a.signedIn(prof)
				if prof != nil {
					a.pickUp(a.uid())
				}
				if !a.loginWentThrough(music.NetEase, prof) {
					a.closeLoginSoon(gen)
				}
			case l.code == nil:
				l.err = "无法获取二维码，请检查网络"
				if why := cmp.Or(refusal(err), netTrouble(err)); why != "" {
					l.err += "（" + why + "）"
				}
			default:
				l.err = cmp.Or(refusal(err), "登录失败，请稍后再试")
			}
		})
	}()
}

// watchLogin stops the login gen once its dialog closes, or another takes
// its place, looking every two seconds as the code is polled.
func (a *app) watchLogin(ctx context.Context, cancel func(), gen int) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
		a.post(func() {
			if gen != a.login.gen || !a.login.open || a.login.pick != accountSource() {
				cancel()
			}
		})
	}
}

// closeLoginSoon closes the dialog a moment after it showed the welcome.
func (a *app) closeLoginSoon(gen int) {
	go func() {
		time.Sleep(1200 * time.Millisecond)
		a.post(func() {
			if gen == a.login.gen {
				a.login.open = false
			}
		})
	}()
}

func (a *app) signOut() {
	a.login.gen++
	// First, so that what signedIn(nil) loads is nobody's.
	if src, err := sources.Of(accountRef("")); err == nil {
		src.SignOut(context.Background())
	}
	a.signedIn(nil)
}

// askSignOut asks before signing out: next to the listener's own page in the
// account menu, it was easy to press by mistake.
func (a *app) askSignOut() {
	a.signingOut = true
	a.redraw()
}

// signOutDialog asks whether to sign out.
func (a *app) signOutDialog(c *ui.Context) {
	a.dialog(c, "sign-out", 0.35, &a.signingOut, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		panel.Width(400).TextColor(ink.text)
		name := ""
		if a.profile != nil {
			name = "“" + a.profile.Name + "”"
		}
		dialogHeader(c, ink, "退出登录", "确定退出"+accountSourceName()+"账号"+name+"吗？之后需要重新扫码或登录才能使用账号功能。", func() { a.signingOut = false })
		dialogFooter(c, func() {
			if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).AutoFocus().Clicked() {
				a.signingOut = false
			}
			if dangerButton(c.Key("ok"), "退出登录", iconSignOut, false).Clicked() {
				a.signingOut = false
				a.signOut()
			}
		})
	})
}

// neteaseLogin is NetEase's side of the login window: the QR code to scan
// with its app on a phone.
func (a *app) neteaseLogin(c *ui.Context, panel ui.Element) {
	p := a.pal
	l := &a.login
	if l.cookie && !l.finished {
		a.cookieLogin(c, panel)
		return
	}
	title, sub := "扫码登录", "打开"+accountSourceName()+" App，扫一扫登录"
	switch {
	case l.finished:
		title, sub = "登录成功", "欢迎回来，"+a.profileName()
	case l.err != "":
		sub = l.err
	case l.scanned:
		title, sub = "扫描成功", "请在手机上确认登录"
	}
	ui.Text(c, title).FontSize(20).FontWeight(700)
	ui.Text(c, sub).FontSize(13).TextColor(p.muted).TextAlign(ui.Center).Margin(0, 0, 14, 0)

	tile := ui.Box(c.Key("login-tile")).Size(212, 212).Radius(14).Background(ui.RGB(255, 255, 255)).Border(1, p.hairline).Clip()
	a.loginTilePop(c, tile)
	tile.Children(func() {
		a.loginTileMotion(c, tile, music.NetEase, l.scanned || l.finished)
		a.qrTile(c, music.NetEase, sourceName(music.NetEase), l.code, l.scanned || l.finished, l.err != "")
		ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(10).Children(func() {
			switch {
			case l.finished || l.scanned:
				a.scannedFace(c, l.avatar, l.scanner)
			case l.err != "":
				if pillButton(c.Key("refresh"), iconRefresh, "刷新二维码", p.accent, p.onAccent).Clicked() {
					a.openLogin()
				}
			}
		})
	})
	ui.Text(c, "登录后，每日推荐与歌单将根据你的口味生成").FontSize(11.5).TextColor(p.faint).Margin(16, 0, 0, 0)
	if !l.finished && textLink(c.Key("to-cookie"), "没有手机 App？使用 Cookie 登录", p.muted).Clicked() {
		l.cookie, l.cookieErr = true, ""
	}
}

// cookieLogin is the other face of the login dialog: a field for the
// MUSIC_U cookie of a browser signed in at music.163.com.
func (a *app) cookieLogin(c *ui.Context, panel ui.Element) {
	p := a.pal
	l := &a.login
	panel.AlignItems(ui.Stretch)
	ui.Text(c, "Cookie 登录").FontSize(20).FontWeight(700).TextAlign(ui.Center)
	ui.Text(c, "在浏览器登录 music.163.com，从开发者工具复制 Cookie 里的 MUSIC_U，粘贴到下面").
		FontSize(12.5).TextColor(p.muted).LineHeight(1.45).TextAlign(ui.Center).Margin(0, 0, 12, 0)
	in := ui.TextInput(c.Key("cookie"), &l.cookieText).Placeholder("MUSIC_U=… 或整段 Cookie").Label("Cookie").
		Password().FontSize(13).AutoFocus().Disabled(l.cookieBusy)
	if in.Submitted() {
		a.importCookie()
	}
	if l.cookieErr != "" {
		ui.Text(c, l.cookieErr).FontSize(12).TextColor(dangerColor).LineHeight(1.4).Margin(4, 0, 0, 0)
	}
	ui.Text(c, "Cookie 等同于账号密码，不要发给任何人。Cloudy 只把它存在本机的系统凭据里").
		FontSize(11.5).TextColor(p.faint).LineHeight(1.45).Margin(8, 0, 0, 0)
	ui.Row(c).Gap(10).AlignItems(ui.Center).Margin(16, 0, 0, 0).Children(func() {
		if textLink(c.Key("to-qr"), "返回扫码登录", p.muted).Clicked() {
			l.cookie, l.cookieErr = false, ""
		}
		ui.Box(c).Grow(1)
		label := "登录"
		if l.cookieBusy {
			label = "正在验证…"
		}
		if primaryButton(c.Key("cookie-ok"), label, nil, p, l.cookieBusy || strings.TrimSpace(l.cookieText) == "").Clicked() {
			a.importCookie()
		}
	})
}

// importCookie signs in with the cookie in the login dialog, off the frame.
func (a *app) importCookie() {
	l := &a.login
	if l.cookieBusy || strings.TrimSpace(l.cookieText) == "" {
		return
	}
	l.cookieBusy, l.cookieErr = true, ""
	gen, text := l.gen, l.cookieText
	go func() {
		prof, err := cookieSignIn(text)
		a.post(func() {
			l := &a.login
			if gen != l.gen {
				return
			}
			l.cookieBusy = false
			switch {
			case errors.Is(err, music.ErrSignIn):
				l.cookieErr = cmp.Or(refusal(err), "Cookie 无效或已过期，请重新复制 MUSIC_U")
			case prof == nil:
				l.cookieErr = "无法验证 Cookie，请检查网络"
			default:
				// Signed in, even if the keychain would not keep the session:
				// then it lasts until the app quits.
				l.cookieText, l.finished = "", true
				l.scanner, l.avatar = prof.Name, prof.ImageURL
				a.signedIn(prof)
				a.pickUp(neteaseNum(prof.ID))
				if !a.loginWentThrough(music.NetEase, prof) {
					a.closeLoginSoon(gen)
				}
			}
		})
	}()
}

// textLink is a line of small words that does something when clicked,
// underlined under the pointer.
func textLink(c *ui.Context, label string, fg ui.Color) ui.Element {
	b := ui.ButtonBase(c).Padding(4, 2).FocusRing(false).Label(label)
	underline := b.Hovered()
	b.Children(func() {
		t := ui.Text(c, label).FontSize(12).TextColor(fg)
		if underline {
			t.Underline()
		}
	})
	return b
}

// drawQR draws a QR code in r, as crisp squares on white, inside a quiet
// zone of pad.
func drawQR(p *ui.Painter, r ui.Rect, code *qr.Code, pad float32) {
	n := code.Size
	cell := (min(r.W, r.H) - 2*pad) / float32(n)
	x0 := r.X + (r.W-cell*float32(n))/2
	y0 := r.Y + (r.H-cell*float32(n))/2
	ink := ui.Hex("#141416")
	for y := range n {
		for x := range n {
			if code.Black(x, y) {
				// A hair larger, so neighbors join without seams.
				p.Fill(ui.Rect{X: x0 + float32(x)*cell, Y: y0 + float32(y)*cell, W: cell + 0.3, H: cell + 0.3}, ink, 0)
			}
		}
	}
}

// uid is the number of the listener signed in, as Cloudy's own files key
// them: NetEase's own at NetEase, one made of their ID at another main
// source (accountKey); 0 signed out.
func (a *app) uid() int64 {
	if a.profile == nil {
		return 0
	}
	if src := accountSource(); src != music.NetEase {
		return accountKey(src, a.profile.ID)
	}
	return neteaseNum(a.profile.ID)
}

func (a *app) profileName() string {
	if a.profile == nil {
		return ""
	}
	return a.profile.Name
}

// accountRow sits at the foot of the sidebar: who is signed in, with a
// dropdown to open their page or the settings or sign out, or a way to
// sign in.
func (a *app) accountRow(c *ui.Context) {
	if !installedSource(accountSource()) && len(a.loginSources()) == 0 {
		return
	}
	p := a.pal
	b := ui.ButtonBase(c.Key("account")).Height(40).PaddingX(8).Gap(10).Radius(8).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false)
	if a.profile == nil {
		if b.Hovered() {
			b.Background(p.hover)
		}
		a.accountOpen = false
		b.Label("登录").Children(func() {
			a.accountSlot(c, func() {
				ui.Box(c).Size(26, 26).Radius(13).Background(p.press).Center().Children(func() {
					ui.Icon(c, iconUser).Size(14, 14).TextColor(p.muted)
				})
			})
			label := "登录" + accountSourceName()
			if !installedSource(accountSource()) { // the plugins' accounts, in the login window
				label = "音源账号"
			}
			ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(p.muted)
		})
		if b.Clicked() {
			a.openLogin()
		}
		return
	}
	prof := a.profile
	k := a.accountMenuK(b)
	// While the menu shows, it has taken the row in as its last row, drawn
	// over it: the row itself keeps no hover under the glass.
	if b.Hovered() && k <= accountGone {
		b.Background(p.hover)
	}
	b.Label(prof.Name).Expanded(a.accountOpen).Children(func() { a.accountRowContent(c, prof) })
	if b.Clicked() {
		a.accountOpen = !a.accountOpen
	}
	a.accountMenu(c, b, k)
}

// accountRowContent is what the account row shows: the listener's avatar
// and name, and that it opens a menu.
func (a *app) accountRowContent(c *ui.Context, prof *music.Account) {
	p := a.pal
	a.accountSlot(c, func() { a.avatar(c, prof.ImageURL, 26, p.press) })
	ui.Text(c, prof.Name).FontSize(13).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
	if len(a.vip) > 0 {
		memberTag(c, a.vip[0], true)
	}
	ui.Box(c).Grow(1)
	ui.Icon(c, iconUpDown).Size(13, 13).TextColor(p.faint)
}

// accountItems are the rows of the account menu: the listener's own page,
// their messages and the settings, then signing out. Only an open menu
// takes clicks, not one going away.
func (a *app) accountItems(c *ui.Context, open bool) {
	pop := popoverColors(a.pal.dark)
	shortcut := "Ctrl+,"
	if runtime.GOOS == "darwin" {
		shortcut = "⌘,"
	}
	if a.menuItem(c, iconUser, "我的主页", "").AutoFocus().Clicked() && open {
		a.accountOpen = false
		a.open(route{page: pageUser, ref: a.ownRef()})
	}
	if accountExtensions().Messages != nil {
		if row := a.menuItem(c, iconComment, "私信", ""); row.Clicked() && open {
			a.growFrom("private-messages", row, 14)
			a.openPrivateMessages(nil)
		}
	}
	if row := a.menuItem(c, iconSettings, "设置…", shortcut); row.Clicked() && open {
		a.growFrom("settings", row, 14)
		a.accountOpen = false
		a.openSettings()
	}
	if len(a.loginSources()) > 1 {
		if row := a.menuItem(c, iconPuzzle, "音源账号…", ""); row.Clicked() && open {
			a.growFrom("login", row, 14)
			a.accountOpen = false
			a.openLoginFor(accountSource())
		}
	}
	ui.Box(c.Key("account-line")).Height(0.5).Margin(4, 8).Background(pop.edge)
	if row := a.menuItem(c, iconSignOut, "退出登录…", ""); row.Clicked() && open {
		a.growFrom("sign-out", row, 14)
		a.accountOpen = false
		a.askSignOut()
	}
}

// menuItem is an item of a dropdown: an icon, its label, and the shortcut
// that does the same, if any.
func (a *app) menuItem(c *ui.Context, icon *ui.SVG, label, shortcut string) ui.Element {
	p := a.pal
	b := ui.ButtonBase(c.Key(label)).Role(ui.RoleMenuItem).Label(label).Height(30).PaddingX(8).Gap(9).Radius(14).
		AlignItems(ui.Center).Justify(ui.Start).FocusRing(false)
	if b.Hovered() || b.FocusVisible() {
		b.Background(p.press)
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(p.muted)
		ui.Text(c, label).FontSize(13).Grow(1)
		if shortcut != "" {
			ui.Text(c, shortcut).FontSize(12).TextColor(p.faint)
		}
	})
	return b
}

// myPlaylists lists the listener's playlists under a header that opens
// and closes them: those they made, if mine, with a button to make one
// and a menu to rename them, or else with a menu to unsave them.
func (a *app) myPlaylists(c *ui.Context, title string, lists []music.Playlist, mine bool, collapsed *bool) {
	if len(lists) == 0 {
		if mine {
			a.mineSidebar.drag = ""
		}
		return
	}
	p := a.pal
	ui.Row(c.Key(title)).AlignItems(ui.Center).Margin(18, 0, 6, 0).Children(func() {
		b := ui.ButtonBase(c.Key("toggle")).Grow(1).Height(28).PaddingX(10).Gap(6).Radius(8).
			AlignItems(ui.Center).Justify(ui.Start).Role(ui.RoleDisclosure).Label(title)
		if b.Clicked() {
			*collapsed = !*collapsed
		}
		a.contextMenu(b, false, func() [][]menuAction { return a.sideMenu(title) }, nil)
		b.Expanded(!*collapsed)
		if b.Hovered() {
			b.Background(p.hover)
		}
		b.Children(func() {
			ui.Text(c, title).FontSize(a.side().title).FontWeight(600).TextColor(p.faint).Grow(1)
			turn := float32(0)
			if *collapsed {
				turn = -90
			}
			ui.Icon(c, iconDown).Size(12, 12).TextColor(p.faint).Rotate(b.AnimateTo("turn", turn, motionFast))
		})
		if mine && iconButton(c.Key("new"), iconPlus, 13, p.faint, "新建歌单").Size(26, 26).Radius(8).Clicked() {
			a.newPlaylist(nil)
		}
	})
	if *collapsed {
		if mine {
			a.mineSidebar.drag = ""
		}
	} else {
		rows := ui.Column(c.Key(title + "-rows")).Gap(sidePlaylistGap)
		if a.motion > motionOff {
			rows.Transition(ui.ElementTransition{Animation: &motionPane, Enter: &ui.Motion{Collapse: true}, Exit: &ui.Motion{Collapse: true}})
		}
		rows.Children(func() {
			if mine {
				a.minePlaylistRows(c, rows, lists)
				return
			}
			shown := a.sideShown(len(lists))
			a.playlistRows(c, lists[:shown], false)
			if shown < len(lists) {
				a.sideMore(c, len(lists), mineSaved)
			}
		})
	}
}

// playlistRows lists playlists in the sidebar.
func (a *app) playlistRows(c *ui.Context, lists []music.Playlist, mine bool) {
	for i := range lists {
		a.playlistRow(c, &lists[i], mine, false)
	}
}

func (a *app) playlistRow(c *ui.Context, pl *music.Playlist, mine, sortable bool) {
	if !sortable {
		a.playlistButton(c, pl, mine, false)
		return
	}
	ui.Box(c.Key(pl.ID)).Height(a.side().row).Children(func() {
		a.minePlaylistGrip(c, pl, a.playlistButton(c, pl, mine, true))
	})
}

// playlistButton is a playlist's row in the sidebar, room kept at its end
// for the grip of one that can be dragged (sortable).
func (a *app) playlistButton(c *ui.Context, pl *music.Playlist, mine, sortable bool) ui.Element {
	p := a.pal
	ref := listRef(pl)
	selected := a.route.page == pagePlaylist && a.route.ref == ref && !a.nowPlaying
	d := a.side()
	b := ui.ButtonBase(c.Key(pl.ID)).Height(d.row).Radius(8).FocusRing(false).Label(pl.Name)
	bg := ui.Transparent
	if (b.Hovered() || a.menuHeld(b)) && !selected {
		bg = p.hover
	}
	b.Background(b.AnimateColor("bg", bg, motionHover))
	a.navRowContent(c, b, selected, 8, func() {
		a.cover(c, a.playlistCover(ref, pl), 96, d.cover, d.coverRadius)
		label := ui.Text(c, pl.Name).FontSize(d.text).TextColor(p.text).SingleLine().Shrink(1).MinWidth(0)
		if selected {
			label.FontWeight(600)
		}
		if sortable {
			label.Margin(0, 12, 0, 0)
		}
	})
	switch {
	case mine && !pl.Fixed:
		a.contextMenu(b, false, func() [][]menuAction { return a.playlistMenu(pl) }, a.playlistDetailsHead(ref, pl))
	case !mine:
		a.contextMenu(b, false, func() [][]menuAction {
			return [][]menuAction{{{label: "取消收藏", icon: iconX, do: func() { a.toggleSaved(ref, *pl) }}, a.shareAction(pl)}}
		}, a.playlistDetailsHead(ref, pl))
	}
	if b.Clicked() {
		a.open(route{page: pagePlaylist, ref: ref})
	}
	return b
}

// bootRetries is how long, and how often, the session in the keychain is
// tried again while NetEase cannot be reached: started at login, the app
// opens before the network is up, and a first failed try showed the
// listener signed out at every boot. Tests shorten it.
var bootRetries = struct {
	every time.Duration
	tries int
}{3 * time.Second, 40}

// accountAtBoot returns who the source's session belongs to, asking again
// while the network is not up yet, or nil once the source says nobody is
// signed in or still cannot be reached after bootRetries. Only an answer
// from the source signs the listener out.
func accountAtBoot() *music.Account {
	for try := 0; ; try++ {
		p, err := accountOf()
		switch {
		case err == nil && p == nil, errors.Is(err, music.ErrSignIn):
			return nil
		case err == nil:
			return p
		case try+1 >= bootRetries.tries:
			return nil
		}
		time.Sleep(bootRetries.every)
	}
}

// accountOf asks the account's source who is signed in; tests replace it.
var accountOf = func() (*music.Account, error) {
	src, err := sources.Of(accountRef(""))
	if err != nil {
		return nil, err
	}
	ctx, cancel := sourceContext()
	defer cancel()
	return src.Account(ctx)
}

// cookieSignIn signs in with a cookie at the account's source.
func cookieSignIn(text string) (*music.Account, error) {
	m := accountExtensions().Membership
	if m == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	return m.ImportCookie(ctx, text)
}
