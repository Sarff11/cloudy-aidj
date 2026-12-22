package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/legacy/ui"
	"rsc.io/qr"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
)

// A plugin that signs in has an account on its page in the settings: who is
// signed in, and the way in or out. NetEase's is at the foot of the sidebar
// instead (ui_account.go), as Cloudy's own pages are that account's. Both
// sign in in the login window (ui_login_window.go).

// pluginAccount is who is signed in to one plugin, as it last said.
type pluginAccount struct {
	p       *plugin.Plugin // asked again of another, as after an update
	prof    *music.Account
	gen     int // counts the questions, to drop answers to old ones
	asked   bool
	known   bool // it answered
	failed  bool
	leaving bool // signing out
	due     bool // it said the account changed, and is to be asked soon
}

// pluginLogin is a sign-in to a plugin under way, shown in the login window
// while open.
type pluginLogin struct {
	open     bool
	gen      int
	p        *plugin.Plugin
	name     string
	methods  []plugin.SignInMethod // the ways to sign in, where there are several
	method   int                   // which of them this is
	cancel   context.CancelFunc
	code     *qr.Code
	picture  *ui.Bitmap // the code, where the service answers a picture
	text     string
	scanned  bool
	scanner  string
	avatar   string
	err      string
	finished bool
}

const (
	// pluginLoginTime is how long a plugin may wait for the listener.
	pluginLoginTime = 10 * time.Minute
	// accountChangedEvery bounds how often a plugin's accountChanged asks it
	// again: one that says so from account itself would never stop.
	accountChangedEvery = time.Second
)

func hasPluginAccount(p *plugin.Plugin) bool {
	return p.Info().ID != accountSource() && pluginActive(p) && p.Can("signIn")
}

// signsInAsPlugin says whether the source of id signs in as plugins do, in
// the login window: all but NetEase's as the main source, which has its own
// face and the cookie.
func (a *app) signsInAsPlugin(id string) bool {
	p := a.plugins.installed[id]
	if p == nil || !pluginActive(p) || !p.Can("signIn") {
		return false
	}
	return id != accountSource() || id != music.NetEase
}

func (a *app) pluginAccountOf(p *plugin.Plugin) *pluginAccount {
	v, id := &a.pluginUI, p.Info().ID
	s := v.accounts[id]
	if s == nil || s.p != p {
		if v.accounts == nil {
			v.accounts = map[string]*pluginAccount{}
		}
		s = &pluginAccount{p: p}
		v.accounts[id] = s
	}
	return s
}

// askPluginAccount asks p who is signed in.
func (a *app) askPluginAccount(p *plugin.Plugin, then func(*pluginAccount)) {
	s := a.pluginAccountOf(p)
	s.gen++
	s.asked = true
	gen := s.gen
	go func() {
		var prof *music.Account
		var err error
		if p.Can("account") {
			ctx, cancel := sourceContext()
			defer cancel()
			prof, err = p.Account(ctx)
		}
		a.post(func() {
			if s.gen != gen {
				return
			}
			if errors.Is(err, music.ErrSignIn) {
				prof, err = nil, nil
			}
			s.failed = err != nil
			if err == nil {
				if s.known && accountID(s.prof) != accountID(prof) {
					a.forgetSource(p.Info().ID)
				}
				s.prof, s.known = prof, true
				a.mainAccountIs(p, prof)
			}
			if then != nil {
				then(s)
			}
		})
	}()
}

func accountID(prof *music.Account) string {
	if prof == nil {
		return ""
	}
	return prof.ID + "\n" + prof.Name
}

// forgetSource drops the pages of a source, which were someone else's.
func (a *app) forgetSource(id string) {
	of := func(ref music.Ref) bool { return ref.Source == id }
	maps.DeleteFunc(a.playlists, func(r music.Ref, _ *music.Playlist) bool { return of(r) })
	maps.DeleteFunc(a.loadingPl, func(r music.Ref, _ bool) bool { return of(r) })
	maps.DeleteFunc(a.plErr, func(r music.Ref, _ string) bool { return of(r) })
	maps.DeleteFunc(a.artists, func(r music.Ref, _ *artistData) bool { return of(r) })
	maps.DeleteFunc(a.albums, func(r music.Ref, _ *albumData) bool { return of(r) })
	maps.DeleteFunc(a.searches, func(r route, _ *searchData) bool { return of(r.ref) })
	if of(a.route.ref) {
		a.load(a.route)
	}
}

// pluginEvent is what a plugin said through host.emit.
func (a *app) pluginEvent(id, topic string, _ json.RawMessage) {
	p := a.plugins.installed[id]
	if topic != "accountChanged" || p == nil || !hasPluginAccount(p) {
		return
	}
	s := a.pluginAccountOf(p)
	if !s.asked || s.due {
		return // its page asks as it opens, or it is to be asked already
	}
	s.due = true
	time.AfterFunc(accountChangedEvery, func() {
		a.post(func() {
			s.due = false
			if a.pluginUI.accounts[id] == s {
				a.askPluginAccount(p, nil)
			}
		})
	})
}

// pluginAccountRow is the account on the plugin's page.
func (a *app) pluginAccountRow(k *settingsKit, p *plugin.Plugin) {
	if hasPluginAccount(p) {
		a.pluginAccountRowAs(k, p, "账号")
	}
}

// pluginAccountRowAs is that row called label.
func (a *app) pluginAccountRowAs(k *settingsKit, p *plugin.Plugin, label string) {
	id := p.Info().ID
	s := a.pluginAccountOf(p)
	if !s.asked {
		a.askPluginAccount(p, nil)
	}
	k.row(label, "", func() {
		value, c := "未登录", k.c
		switch {
		case s.prof != nil:
			value = s.prof.Name
			if value == "" {
				value = "已登录"
			}
			if s.prof.ImageURL != "" {
				a.avatar(c, s.prof.ImageURL, 24, k.ink.press)
			}
		case s.failed:
			value = "读取失败"
		case !s.known:
			value = "正在读取…"
		}
		ui.Text(c, value).FontSize(14).TextColor(k.ink.muted).SingleLine().Shrink(1).MinWidth(0).Margin(0, 6, 0, 4)
		switch {
		case s.prof != nil && p.Can("signOut"):
			k.confirm("plugin-sign-out-"+id, "退出登录", s.leaving, func() { a.pluginSignOut(p) })
		case s.prof == nil:
			if k.button("plugin-sign-in-"+id, "登录", nil, false, false).Clicked() {
				a.openLoginFor(id)
			}
		}
	})
}

func (a *app) pluginSignOut(p *plugin.Plugin) {
	s := a.pluginAccountOf(p)
	s.leaving = true
	go func() {
		ctx, cancel := sourceContext()
		defer cancel()
		err := p.SignOut(ctx)
		a.post(func() {
			if err != nil {
				s.leaving = false
				a.say("plugin", "退出登录失败："+pluginLoginError(err))
				return
			}
			a.askPluginAccount(p, func(s *pluginAccount) {
				s.leaving = false
				if s.prof != nil && !s.failed {
					// What it signs in with is in its settings, which are
					// the listener's to clear.
					a.say("plugin", "插件仍在使用设置里填写的登录信息，清空后才会退出")
				}
			})
		})
	}()
}

func (a *app) openPluginLogin(p *plugin.Plugin) {
	l := &a.pluginUI.login
	if l.cancel != nil {
		l.cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), pluginLoginTime)
	*l = pluginLogin{open: true, gen: l.gen + 1, p: p, name: p.Manifest().Name, cancel: cancel}
	method := ""
	if l.methods = p.SignInMethods(); len(l.methods) > 0 {
		last := a.settings.SignInMethods[p.Info().ID]
		l.method = max(0, slices.IndexFunc(l.methods, func(m plugin.SignInMethod) bool { return m.ID == last }))
		method = l.methods[l.method].ID
	}
	gen := l.gen
	current := func() bool { return gen == l.gen && l.open }
	go func() {
		defer cancel()
		_, err := p.SignInWith(ctx, method, func(s music.SignInPrompt) {
			// Decoded here, off the main thread, once.
			var code *qr.Code
			var picture *ui.Bitmap
			var bad error
			if s.QRImage != "" {
				picture, bad = qrPicture(s.QRImage)
			} else if s.QR != "" {
				code, bad = qr.Encode(s.QR, qr.Q)
			}
			a.post(func() {
				if current() {
					l.prompted(s, code, picture, bad)
				}
			})
		})
		a.post(func() {
			if !current() {
				return
			}
			if err != nil {
				l.err = pluginLoginError(err)
				return
			}
			a.askPluginAccount(p, func(s *pluginAccount) {
				if !current() {
					return
				}
				if s.known && s.prof == nil && p.Can("account") {
					l.err = "插件没有登录成功，请重试"
					return
				}
				l.finished = true
				if s.prof != nil {
					l.scanner, l.avatar = s.prof.Name, s.prof.ImageURL
				}
				if a.loginWentThrough(p.Info().ID, s.prof) {
					return
				}
				time.AfterFunc(1200*time.Millisecond, func() {
					a.post(func() {
						if current() {
							l.open = false
							a.login.open = false
						}
					})
				})
			})
		})
	}()
}

// pickSignInMethod starts the sign-in over in another of its ways, which is
// the one it starts with from then on.
func (a *app) pickSignInMethod(at int) {
	l := &a.pluginUI.login
	if l.finished || at == l.method {
		return
	}
	if a.settings.SignInMethods == nil {
		a.settings.SignInMethods = map[string]string{}
	}
	a.settings.SignInMethods[l.p.Info().ID] = l.methods[at].ID
	a.settings.save()
	a.openPluginLogin(l.p)
}

// prompted takes in what the plugin wants shown. A prompt with a code starts
// over; one without says how the last is going.
func (l *pluginLogin) prompted(s music.SignInPrompt, code *qr.Code, picture *ui.Bitmap, bad error) {
	if bad != nil {
		l.err = "插件给的二维码无法显示"
		return
	}
	if code != nil || picture != nil {
		l.code, l.picture, l.scanned, l.scanner, l.avatar = code, picture, false, "", ""
	}
	l.text = clampText(s.Text, 200)
	if s.Scanned || s.Name != "" {
		l.scanned = true
		l.scanner, l.avatar = s.Name, s.Avatar
	}
}

func clampText(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// pluginLoginError is why a sign-in to a plugin came to nothing.
func pluginLoginError(err error) string {
	if said := refusal(err); said != "" {
		return clampText(said, 200)
	}
	switch {
	case errors.Is(err, music.ErrSetup):
		return "请先在插件设置里填好需要的信息"
	case errors.Is(err, music.ErrSignIn):
		return "登录没有成功，请重试"
	case errors.Is(err, music.ErrUnsupported):
		return "这个插件不支持登录"
	case errors.Is(err, music.ErrNoSource):
		return "插件没有响应，请稍后再试"
	case errors.Is(err, context.DeadlineExceeded):
		return "登录超时，请重试"
	}
	return clampText(err.Error(), 200)
}

// stopPluginLogin has the plugin stop waiting once its sign-in is no longer
// shown: the window closed, or shows another source.
func (a *app) stopPluginLogin() {
	l := &a.pluginUI.login
	if l.open && (l.p == nil || !a.login.open || a.login.pick != l.p.Info().ID) {
		l.open = false
	}
	if !l.open && l.cancel != nil {
		l.cancel()
		l.cancel = nil
	}
}

// forgetPluginAccount drops what is known of p's account, and its sign-in,
// as p stops being a source.
func (a *app) forgetPluginAccount(p *plugin.Plugin) {
	delete(a.pluginUI.accounts, p.Info().ID)
	if a.pluginUI.login.p == p {
		a.pluginUI.login.open = false
		a.stopPluginLogin()
	}
}

// loginTitle is 登录 and a name: 登录示例音源, 登录 QQ 音乐.
func loginTitle(name string) string {
	if name != "" && name[0] < utf8.RuneSelf {
		return "登录 " + name
	}
	return "登录" + name
}

// pluginLoginSide shows what the plugin asks for as the listener signs in,
// in the login window: a code to scan, or a word on what it is waiting for.
func (a *app) pluginLoginSide(c *ui.Context) {
	l := &a.pluginUI.login
	p := a.pal
	title, sub := loginTitle(l.name), l.text
	switch {
	case l.finished:
		title, sub = "登录成功", l.scanner
	case l.err != "":
		sub = l.err
	case l.scanned:
		title = "扫描成功"
		if sub == "" {
			sub = "请在手机上确认登录"
		}
	case sub == "" && (l.code != nil || l.picture != nil):
		sub = "用手机扫一扫登录"
	case sub == "":
		sub = "正在等待插件…"
	}
	ui.Text(c, title).FontSize(20).FontWeight(700).TextAlign(ui.Center)
	if len(l.methods) > 1 {
		segs := make([]segment, len(l.methods))
		for i, m := range l.methods {
			segs[i] = segment{label: clampText(m.Label, 8)}
		}
		at := l.method
		ui.Box(c.Key("login-methods")).Margin(8, 0, 4, 0).Children(func() {
			a.segmentedOf(c, "登录方式", &at, segs, true, a.pickSignInMethod)
		})
	}
	// Under the switch, what changes comes in by itself.
	comes := func(el ui.Element) {
		if a.lm.within {
			a.loginRiseIn(c, el)
		}
	}
	if sub != "" {
		text := ui.Text(c, sub).FontSize(13).TextColor(p.muted).LineHeight(1.45).TextAlign(ui.Center)
		if !l.finished {
			comes(text)
		}
	}
	again := func(label string) {
		if l.err != "" && pillButton(c.Key("again"), iconRefresh, label, p.accent, p.onAccent).Clicked() {
			a.openPluginLogin(l.p)
		}
	}
	if l.code == nil && l.picture == nil && l.err != "" {
		a.lm.tiled = false
		retry := ui.Box(c).Margin(14, 0, 0, 0)
		comes(retry)
		retry.Children(func() { again("重试") })
		return
	}
	a.lm.tiled = true
	box := ui.Box(c.Key("login-tile")).Size(212, 212).Radius(14).Margin(14, 0, 0, 0).Background(white).Border(1, p.hairline).Clip()
	if !a.lm.stays {
		comes(box)
	}
	a.loginTilePop(c, box)
	if l.code == nil {
		a.loginRevealOver(c, box)
	}
	box.Children(func() {
		id := l.p.Info().ID
		a.loginTileMotion(c, box, id, l.scanned || l.finished)
		if l.code != nil || l.picture == nil {
			a.qrTile(c, id, l.name, l.code, l.scanned || l.finished, l.err != "")
		} else {
			opacity := float32(1)
			if l.scanned || l.finished || l.err != "" {
				opacity = 0.12
			}
			if a.lm.filled {
				opacity = 0
			}
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Opacity(opacity).Center().Children(func() {
				ui.Image(c, l.picture).Size(184, 184).Label("登录二维码")
			})
		}
		ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(10).Children(func() {
			if l.err != "" {
				again("刷新二维码")
				return
			}
			if !l.scanned && !l.finished {
				return
			}
			name := l.scanner
			if l.finished {
				name = ""
			}
			a.scannedFace(c, l.avatar, name)
		})
	})
}

// What a plugin's picture of a code may be.
const (
	maxQRPicture = 512 << 10
	maxQRSide    = 1024
	minQRSide    = 21 // a code's fewest modules
)

var errQRPicture = errors.New("not a picture of a QR code")

// qrPicture decodes a code a service answers as a picture: a PNG or JPEG in
// base64, as it is or in a data: URL. It is made larger by whole pixels, so
// that it stays sharp in the dialog.
func qrPicture(s string) (*ui.Bitmap, error) {
	if head, data, ok := strings.Cut(s, ","); ok {
		if !strings.HasPrefix(head, "data:image/") || !strings.HasSuffix(head, ";base64") {
			return nil, errQRPicture
		}
		s = data
	}
	if len(s) > base64.StdEncoding.EncodedLen(maxQRPicture) {
		return nil, errQRPicture
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	// Its size first: a small file can be a picture of any.
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if min(cfg.Width, cfg.Height) < minQRSide || max(cfg.Width, cfg.Height) > maxQRSide {
		return nil, errQRPicture
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return ui.NewBitmap(enlarge(img, 552)), nil // 184 at three times
}

// enlarge repeats img's pixels until its longer side is at least to, on a
// white square.
func enlarge(img image.Image, to int) image.Image {
	b := img.Bounds()
	side := max(b.Dx(), b.Dy())
	n := max(1, (to+side-1)/side)
	flat := image.NewRGBA(image.Rect(0, 0, side, side))
	draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
	at := image.Pt((side-b.Dx())/2, (side-b.Dy())/2)
	draw.Draw(flat, image.Rectangle{Min: at, Max: at.Add(b.Size())}, img, b.Min, draw.Over)
	out := image.NewRGBA(image.Rect(0, 0, side*n, side*n))
	for y := range side * n {
		for x := range side * n {
			out.SetRGBA(x, y, flat.RGBAAt(x/n, y/n))
		}
	}
	return out
}
