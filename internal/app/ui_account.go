package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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
		var unknown error
		if _, err := sources.Of(accountRef("")); err == nil {
			prof, unknown = accountAtBoot()
		}
		a.post(func() {
			a.plugins.mainSwitching = false
			if gen != a.accountGen {
				return
			}
			a.signedIn(prof)
			if unknown != nil {
				a.askAccountLater()
			}
		})
	}()
}

// askAccountLater goes on asking who is signed in, for a source that could
// not be reached as the app started: shown signed out, the listener is signed
// in again as the network is back. Another login meanwhile ends it.
func (a *app) askAccountLater() {
	gen, ends := a.accountGen, a.loginEnds()
	signingIn := func() (open bool) {
		if a.win != nil {
			mygo.RunOnMain(func() { open = a.login.open })
		}
		return open
	}
	go func() {
		if prof := accountLater(ends, signingIn); prof != nil {
			a.post(func() {
				if gen == a.accountGen {
					if a.login.pick == accountSource() { // not another source's sign-in
						a.login.open = false
					}
					a.signedIn(prof)
				}
			})
		}
	}()
}

// accountLater asks the source who is signed in until it answers, less and
// less often, or ends closes. Nobody is no answer yet while signingIn: the
// source has the session it kept aside then, and takes it back should the
// listener close the sign-in.
func accountLater(ends <-chan struct{}, signingIn func() bool) *music.Account {
	for wait := bootRetries.later; ; wait = min(2*wait, 4*bootRetries.later) {
		select {
		case <-ends:
			return nil
		case <-time.After(wait):
		}
		if p, err := accountOf(); (err == nil || errors.Is(err, music.ErrSignIn)) && (p != nil || !signingIn()) {
			return p
		}
	}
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
	a.signOutBusy = false
	a.privKnown, a.privAsked = nil, nil
	a.clearFallbackCache()
	a.recent.invalidate()
	a.resetPrivateMessages()
	for _, e := range a.likeEdits {
		if e.timer != nil {
			e.timer.Stop()
		}
	}
	a.likeNext = time.Time{}
	a.cancelRadioStart()
	a.resetAIDJ()
	a.profile = prof
	a.syncAIDJEnabled()
	accountUID.Store(a.uid())
	if prof != nil {
		mainAccountID.Store(&prof.ID)
	} else {
		mainAccountID.Store(nil)
	}
	a.togetherSignedIn(prof)
	a.naming.shut()
	a.mineSidebar = mineSidebar{view: a.mineSidebar.view} // built once, with the window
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
	a.likeBatches = nil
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
	ctx, cancel := context.WithCancel(context.Background())
	a.login, a.stopLoginQR = loginState{open: true, gen: a.login.gen + 1, pick: accountSource()}, cancel
	gen := a.login.gen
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

// signOut signs out of the account's source, then of Cloudy (signedOut): in
// that order, so that what is loaded next is nobody's. The source takes as
// long as its server does, so it is not waited for on the main thread.
func (a *app) signOut() {
	if a.signOutBusy {
		return
	}
	a.signOutBusy = true
	a.login.gen++
	a.uploadsFor(nil) // kept: they would fail, one after another, as the source signs out
	gen := a.accountGen
	src, err := sources.Of(accountRef(""))
	go func() {
		slow := time.AfterFunc(time.Second, func() {
			a.post(func() {
				if a.signOutBusy && gen == a.accountGen {
					a.say("account", "正在退出登录…")
				}
			})
		})
		if err == nil {
			err = signOutOf(src)
		}
		slow.Stop()
		a.post(func() {
			if errors.Is(err, errStillSignedIn) {
				a.staysSignedIn(gen, err)
				return
			}
			a.signedOut(gen)
		})
	}()
}

var errStillSignedIn = errors.New("still signed in")

// signOutOf signs out of src. One that fails to may have, or be gone, and is
// left all the same; not where it says that the listener is still signed in.
func signOutOf(src music.Source) error {
	ctx, cancel := sourceContext()
	err := src.SignOut(ctx)
	cancel()
	if err == nil {
		return nil
	}
	ctx, cancel = sourceContext()
	defer cancel()
	if prof, unknown := src.Account(ctx); unknown != nil || prof == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", errStillSignedIn, err)
}

// staysSignedIn says that the source could not sign out the account of gen,
// which would be back at the next start.
func (a *app) staysSignedIn(gen int, err error) {
	if gen != a.accountGen {
		return
	}
	a.signOutBusy = false
	a.uploadsFor(a.profile)
	reason := refusal(err)
	if reason == "" {
		reason = netTrouble(err)
	}
	a.say("account", strings.TrimSuffix("没能退出登录，请重试："+reason, "："))
	a.redraw()
}

// signedOut signs out of Cloudy the account of gen, which its source has
// signed out, unless another took its place since.
func (a *app) signedOut(gen int) {
	if gen != a.accountGen {
		return
	}
	a.signedIn(nil)
	if a.login.open && a.login.pick == accountSource() && !a.signsInAsPlugin(accountSource()) {
		// The login window is on the source left, and shows its way in.
		a.openLogin()
	}
}

// askSignOut asks before signing out: next to the listener's own page in the
// account menu, it was easy to press by mistake.
func (a *app) askSignOut() {
	a.signingOut = true
	a.redraw()
}

// signOutDialog asks whether to sign out.
func (a *app) signOutDialog() {
	a.dialog("sign-out", 0.35, &a.signingOut, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		panel.Style(s.Width(400), s.TextColor(ink.text))
		name := ""
		if a.profile != nil {
			name = "“" + a.profile.Name + "”"
		}
		dialogHeader(ink, "退出登录", "确定退出"+accountSourceName()+"账号"+name+"吗？之后需要重新扫码或登录才能使用账号功能。", func() { a.signingOut = false })
		dialogFooter(func() {
			settingButton(ink, "取消", nil, false, false).Key("cancel").AutoFocus().OnClick(func() {
				a.signingOut = false
			})
			dangerButton("退出登录", iconSignOut).Key("ok").OnClick(func() {
				a.signingOut = false
				a.signOut()
			})
		})
	})
}

// neteaseLogin is NetEase's side of the login window: the QR code to scan
// with its app on a phone.
func (a *app) neteaseLogin(panel ui.Element) {
	p := pal
	l := &a.login
	if l.cookie && !l.finished {
		a.cookieLogin(panel)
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
	ui.Text(title).Style(s.FontSize(20), s.FontWeight(700))
	ui.Text(sub).Style(s.FontSize(13), s.TextColor(p.muted), s.TextAlign(s.Center), s.Margin(0, 0, 14, 0))

	tile := ui.Box().Key("login-tile").Style(s.Width(212), s.Height(212), s.Radius(14), s.Background(s.RGB(255, 255, 255)), s.BorderWidth(1), s.BorderColor(p.hairline), s.Overflow(s.Clip))
	a.loginTilePop(tile)
	tile.Children(func() {
		a.loginTileMotion(tile, music.NetEase, l.scanned || l.finished)
		a.qrTile(music.NetEase, sourceName(music.NetEase), l.code, l.scanned || l.finished, l.err != "")
		ui.Column().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), centered).Style(s.Gap(10)).Children(func() {
			switch {
			case l.finished || l.scanned:
				a.scannedFace(l.avatar, l.scanner)
			case l.err != "":
				pillButton(iconRefresh, "刷新二维码", p.accent, p.onAccent).Key("refresh").OnClick(func() {
					a.openLogin()
				})
			}
		})
	})
	ui.Text("登录后，每日推荐与歌单将根据你的口味生成").Style(s.FontSize(11.5), s.TextColor(p.faint), s.Margin(16, 0, 0, 0))
	if l.finished {
		return
	}
	textLink("没有手机 App？使用 Cookie 登录", p.muted).Key("to-cookie").OnClick(a.showCookieLogin)
}

// showCookieLogin turns the login dialog to the cookie field. Nobody scans
// the code meanwhile, and waiting for that would hold up the cookie: a plugin
// takes one sign-in at a time.
func (a *app) showCookieLogin() {
	l := &a.login
	l.cookie, l.cookieErr = true, ""
	if a.stopLoginQR != nil {
		a.stopLoginQR()
	}
}

// showQRLogin turns the login dialog back to the QR code, a new one, as the
// last stopped being waited for.
func (a *app) showQRLogin() {
	text := a.login.cookieText
	a.login.cookie, a.login.cookieErr = false, ""
	if a.stopLoginQR != nil {
		a.openLogin()
		a.login.cookieText = text
	}
}

// cookieLogin is the other face of the login dialog: a field for the
// MUSIC_U cookie of a browser signed in at music.163.com.
func (a *app) cookieLogin(panel ui.Element) {
	p := pal
	l := &a.login
	panel.Style(s.Align(s.Stretch))
	ui.Text("Cookie 登录").Style(s.FontSize(20), s.FontWeight(700), s.TextAlign(s.Center))
	ui.Text("在浏览器登录 music.163.com，从开发者工具复制 Cookie 里的 MUSIC_U，粘贴到下面").Style(s.FontSize(12.5), s.TextColor(p.muted), s.LineHeight(1.45), s.TextAlign(s.Center), s.Margin(0, 0, 12, 0))
	fieldPill(a.inkOn(false)).Style(s.Shrink(0)).Children(func() {
		ui.TextInputBase(a.typed(func() *string { return &l.cookieText })).Password(true).Placeholder("MUSIC_U=… 或整段 Cookie").OnSubmit(a.importCookie).
			Key("cookie").Label("Cookie").Style(s.Grow(1), s.MinWidth(0), s.FontSize(14)).AutoFocus().Disabled(now(func() bool { return l.cookieBusy }))
	})
	when(func() bool { return l.cookieErr != "" }, func() {
		ui.Text(now(func() string { return l.cookieErr })).Style(s.FontSize(12), s.TextColor(dangerColor), s.LineHeight(1.4), s.Margin(4, 0, 0, 0))
	})
	ui.Text("Cookie 等同于账号密码，不要发给任何人。Cloudy 只把它存在本机的系统凭据里").Style(s.FontSize(11.5), s.TextColor(p.faint), s.LineHeight(1.45), s.Margin(8, 0, 0, 0))
	ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Margin(16, 0, 0, 0)).Children(func() {
		textLink("返回扫码登录", p.muted).Key("to-qr").OnClick(func() {
			if !l.cookieBusy {
				a.showQRLogin()
			}
		})
		ui.Box().Style(s.Grow(1))
		primaryButton(now(func() string {
			if l.cookieBusy {
				return "正在验证…"
			}
			return "登录"
		}), nil).Key("cookie-ok").Disabled(now(func() bool { return l.cookieBusy || strings.TrimSpace(l.cookieText) == "" })).OnClick(a.importCookie)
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
				if why := cmp.Or(refusal(err), netTrouble(err)); why != "" {
					l.cookieErr += "（" + why + "）"
				}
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
func textLink(label string, fg s.Color) ui.Element {
	b := ui.ButtonBase().Style(s.Padding(4, 2)).FocusRing(false).Label(label)
	hover := hovering(b)
	return b.Children(func() { ui.Text(label).Style(s.FontSize(12), s.TextColor(fg), s.When(hover.Get, s.Underline(true))) })
}

// drawQR draws a QR code in r, as crisp squares on white, inside a quiet
// zone of pad.
func drawQR(p *ui.Painter, r ui.Rect, code *qr.Code, pad float32) {
	n := code.Size
	cell := (min(r.W, r.H) - 2*pad) / float32(n)
	x0 := r.X + (r.W-cell*float32(n))/2
	y0 := r.Y + (r.H-cell*float32(n))/2
	ink := s.Hex("#141416")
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
func (a *app) accountRow() {
	when(func() bool { return installedSource(accountSource()) || len(a.loginSources()) > 0 }, func() {
		by(func() *music.Account { return a.profile }, func(prof *music.Account) {
			b := ui.ButtonBase().Key("account").Style(s.Height(40), s.Padding(0, 8), s.Gap(10), s.Radius(8), s.Align(s.Center), s.Justify(s.Start)).FocusRing(false)
			if prof == nil {
				a.accountOpen = false
				b.Style(s.Hover(s.Background(pal.hover))).Label("登录").OnClick(a.openLogin).Children(func() {
					a.accountSlot(func() {
						ui.Box().Style(square(26), s.Radius(13), s.Background(pal.press), centered).Children(func() { ui.Icon(iconUser).Style(square(14), s.TextColor(pal.muted)) })
					})
					ui.Text(now(func() string {
						if !installedSource(accountSource()) {
							return a.accountsTitle()
						}
						return "登录" + accountSourceName()
					})).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(pal.muted))
				})
				return
			}
			k := a.accountMenuK()
			hover := hovering(b)
			b.Style(s.When(func() bool { return hover.Get() && k() <= accountGone }, s.Background(pal.hover))).Label(prof.Name).Expanded(now(func() bool { return a.accountOpen })).Children(func() { a.accountRowContent(prof) })
			b.OnClick(func() { a.accountOpen = !a.accountOpen })
			a.accountMenu(b, k)
		})
	})
}

// accountRowContent is what the account row shows: the listener's avatar
// and name, and that it opens a menu.
func (a *app) accountRowContent(prof *music.Account) {
	p := pal
	a.accountSlot(func() { a.avatar(func() string { return prof.ImageURL }, 26, p.press) })
	ui.Text(prof.Name).Style(s.FontSize(13), s.FontWeight(600), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
	by(func() listID { return sliceID(a.vip) }, func(listID) {
		if len(a.vip) > 0 {
			memberTag(a.vip[0], true)
		}
	})
	ui.Box().Style(s.Grow(1))

	ui.Icon(iconUpDown).Style(s.Width(13), s.Height(13), s.TextColor(p.faint))
}

// accountItems are the rows of the account menu: the listener's own page,
// their messages and the settings, then signing out. Only an open menu
// takes clicks, not one going away.
func (a *app) accountItems() {
	shortcut := "Ctrl+,"
	if runtime.GOOS == "darwin" {
		shortcut = "⌘,"
	}
	a.menuItem(iconUser, "我的主页", "").AutoFocus().OnClick(func() {
		if a.accountOpen {
			a.accountOpen = false
			a.open(route{page: pageUser, ref: a.ownRef()})
		}
	})
	item := func(row ui.Element, key string, action func()) {
		row.OnClick(func() {
			if a.accountOpen {
				a.growFrom(key, row, 14)
				a.accountOpen = false
				action()
			}
		})
	}
	when(func() bool { return accountExtensions().Messages != nil }, func() {
		item(a.menuItem(iconComment, "私信", ""), "private-messages", func() { a.openPrivateMessages(nil) })
	})
	item(a.menuItem(iconSettings, "设置", shortcut), "settings", a.openSettings)
	// There with one source too: its window is where others are added, and
	// where the main one is chosen.
	icon := iconPuzzle
	if !a.showsPlugins() {
		icon = iconUser
	}
	item(a.menuItem(icon, a.accountsTitle(), ""), "login", func() { a.openLoginFor(accountSource()) })
	ui.Box().Key("account-line").Style(s.Height(.5), s.Margin(4, 8), s.Background(now(func() s.Color { return popoverColors(a.pal.dark).edge })))
	item(a.menuItem(iconSignOut, "退出登录", ""), "sign-out", a.askSignOut)
}

// menuItem is an item of a dropdown: an icon, its label, and the shortcut
// that does the same, if any.
func (a *app) menuItem(icon *ui.SVG, label, shortcut string) ui.Element {
	p := pal
	b := ui.ButtonBase().Key(label).Role(ui.RoleMenuItem).Label(label).Style(s.Height(30), s.Padding(0, 8), s.Gap(9), s.Radius(14), s.Align(s.Center), s.Justify(s.Start)).FocusRing(false)
	b.Style(s.Hover(s.Background(p.press)), s.FocusVisible(s.Background(p.press)))
	b.Children(func() {
		ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(p.muted))
		ui.Text(label).Style(s.FontSize(13), s.Grow(1))
		if shortcut != "" {
			ui.Text(shortcut).Style(s.FontSize(12), s.TextColor(p.faint))
		}
	})
	return b
}

// myPlaylists lists the listener's playlists under a header that opens
// and closes them: those they made, if mine, with a button to make one
// and a menu to rename them, or else with a menu to unsave them.
func (a *app) myPlaylists(title string, lists []music.Playlist, mine bool, collapsed *bool) {
	items := func() []music.Playlist {
		if mine {
			return a.mine
		}
		return a.saved
	}
	when(func() bool { return len(items()) > 0 }, func() {
		p := pal
		overPlus := just(false)
		ui.Row().Key(title).Style(s.Align(s.Center), s.Margin(18, 0, 6, 0)).Children(func() {
			b := ui.ButtonBase().Key("toggle").Style(s.Grow(1), s.Height(28), s.Padding(0, 10), s.Gap(6), s.Radius(8), s.Align(s.Center), s.Justify(s.Start)).Role(ui.RoleDisclosure).Label(title)
			b.OnClick(func() {
				*collapsed = !*collapsed
			})
			a.contextMenu(b, false, func() [][]menuAction { return a.sideMenu(title) }, nil)
			b.Expanded(now(func() bool { return !*collapsed })).Style(s.Hover(s.Background(p.hover)))
			b.Children(func() {
				ui.Text(title).Style(s.FontSize(now(func() float32 { return a.side().title })), s.FontWeight(600), s.TextColor(p.faint), s.Grow(1))
				turn := eased(func() float32 { return -90 * b2f(*collapsed) }, motionFast)
				ui.Icon(iconDown).Style(square(12), s.TextColor(p.faint), ui.LivePose(ui.AnimatedPose{Rotate: turn}))
			})
			if mine {
				plus := iconButton(iconPlus, 13, p.faint, "新建歌单").Key("new").Style(square(26), s.Radius(8)).KeepFocus().OnClick(a.newPlaylistInSide)
				overPlus = hovering(plus).Peek
			}
		})
		if mine {
			// Folded away, the list stays so: the row stands in for it.
			a.newPlaylistRow(func() bool { return *collapsed }, overPlus)
		}
		when(func() bool { return !*collapsed }, func() {
			rows := ui.Column().Key(title + "-rows").Style(s.Gap(sidePlaylistGap))
			if a.motion > motionOff {
				rows.Style(s.Enter(s.Collapse(true)), s.Exit(s.Collapse(true)), ui.Animate(&ui.Transition{Animation: motionPane}))
			}
			type state struct {
				id    listID
				side  sideDims
				shown int
			}
			var held state
			whole := func() state {
				// A row whose name is being written stays as the lists come:
				// they show once it is done.
				if d := &a.naming; !mine || !d.inSide || d.rename.IsZero() {
					held = state{sliceID(items()), a.side(), a.sideShown(len(items()))}
				}
				return held
			}
			rows.Children(func() {
				if mine {
					// The row that asks for a new one's name is under the liked
					// songs, where it will be, and not of what is made anew as
					// the lists come: it would lose the caret.
					by(whole, func(state) { a.mineFixedRows(items()) })
					a.newPlaylistRow(func() bool { return !*collapsed }, overPlus)
					by(whole, func(state) { a.minePlaylistRows(rows, items()) })
					return
				}
				by(whole, func(st state) {
					lists := items()
					a.playlistRows(lists[:st.shown], false)
					if st.shown < len(lists) {
						a.sideMore(len(lists), mineSaved)
					}
				})
			})
		})
	})
	if mine {
		follow(func() bool { return *collapsed || len(items()) == 0 }, func(clear, _ bool) {
			if clear {
				a.mineSidebar.drag = ""
			}
		})
	}
}

// playlistRows lists playlists in the sidebar.
func (a *app) playlistRows(lists []music.Playlist, mine bool) {
	for i := range lists {
		a.playlistRow(&lists[i], mine, false)
	}
}

func (a *app) playlistRow(pl *music.Playlist, mine, sortable bool) {
	if !sortable {
		a.playlistButton(pl, mine, false)
		return
	}

	ui.Box().Key(pl.ID).Style(s.Height(a.side().row)).Children(func() {
		a.minePlaylistGrip(pl, a.playlistButton(pl, mine, true), nil)
	})
}

// playlistButton is a playlist's row in the sidebar, room kept at its end
// for the grip of one that can be dragged (sortable).
func (a *app) playlistButton(pl *music.Playlist, mine, sortable bool) ui.Element {
	p := pal
	ref := listRef(pl)
	selected := now(func() bool { return a.route.page == pagePlaylist && a.route.ref == ref && !a.nowPlaying })
	d := a.side()
	b := ui.ButtonBase().Key(pl.ID).Style(s.Height(d.row), s.Radius(8)).FocusRing(false).Label(now(func() string { return pl.Name }))
	hover := hovering(b)
	b.Style(s.Background(s.Transparent), s.When(now(func() bool { return !selected() && (hover.Get() || a.menuHeld(b)) }), s.Background(p.hover)), turnColors)
	a.navRowContent(b, selected, 8, func() {
		a.cover(now(func() string { return a.playlistCover(ref, pl) }), 96, d.cover, d.coverRadius)
		label := ui.Text(now(func() string { return pl.Name })).Style(s.FontSize(d.text), s.TextColor(p.text), s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.When(selected, s.FontWeight(600)))
		if sortable {
			label.Style(s.Margin(0, 12, 0, 0))
		}
	})
	switch {
	case mine && !pl.Fixed:
		a.contextMenu(b, false, func() [][]menuAction { return a.playlistMenu(pl, true) }, a.playlistDetailsHead(ref, pl))
	case !mine:
		a.contextMenu(b, false, func() [][]menuAction {
			return [][]menuAction{{{label: "取消收藏", icon: iconX, do: func() { a.toggleSaved(ref, *pl) }}, a.shareAction(pl)}}
		}, a.playlistDetailsHead(ref, pl))
	}
	b.OnClick(func() {
		a.open(route{page: pagePlaylist, ref: ref})
	})
	return b
}

// bootRetries is how long, and how often, the session in the keychain is
// tried again while NetEase cannot be reached: started at login, the app
// opens before the network is up, and a first failed try showed the
// listener signed out at every boot. Tests shorten it.
var bootRetries = struct {
	every time.Duration
	tries int
	later time.Duration // between two tries once they are used up, at first
}{3 * time.Second, 40, 30 * time.Second}

// accountAtBoot returns who the source's session belongs to, asking again
// while the network is not up yet, or nil once the source says nobody is
// signed in. Still not reached after bootRetries, it returns why.
func accountAtBoot() (*music.Account, error) {
	for try := 0; ; try++ {
		p, err := accountOf()
		switch {
		case err == nil && p == nil, errors.Is(err, music.ErrSignIn):
			return nil, nil
		case err == nil:
			return p, nil
		case try+1 >= bootRetries.tries:
			return nil, err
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
