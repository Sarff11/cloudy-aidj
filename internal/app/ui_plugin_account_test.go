package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"rsc.io/qr"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
)

const accountPlugin = `{"id":"demo","name":"示例音源","version":"1.0.0",
  "permissions":{"network":["api.example.com","{setting:server}"]},
  "settings":[
    {"key":"server","label":"服务器"},
    {"key":"ping","label":"测速","type":"action","button":"开始测速"},
    {"key":"script","label":"音源脚本","type":"file","accept":[".js"]}]}`

// loadDemo installs a plugin with an account in a's settings.
func loadDemo(t *testing.T, a *app, script string) *plugin.Plugin {
	t.Helper()
	return loadDemoOf(t, a, accountPlugin, script)
}

func loadDemoOf(t *testing.T, a *app, manifest, script string) *plugin.Plugin {
	t.Helper()
	withSources(t)
	dir := t.TempDir()
	for name, text := range map[string]string{"plugin.json": manifest, "index.js": script} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := plugin.Load(dir, t.TempDir(), plugin.Host{Sources: sources})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	a.settings = defaultSettings()
	a.plugins.installed = map[string]*plugin.Plugin{"demo": p}
	a.openSettings()
	a.showPlugin("demo")
	return p
}

const accountScript = `
export const account = () => null;
export const signIn = () => null;
export const signOut = () => null;
export const action = () => "ok";
export const setSetting = () => {};`

// answered is the account's state once the plugin said prof.
func answered(a *app, p *plugin.Plugin, prof *music.Account) *pluginAccount {
	s := a.pluginAccountOf(p)
	s.asked, s.known, s.prof = true, true, prof
	return s
}

// A plugin that signs in has its account on its page: a way in while nobody
// is, and who is, with a way out that asks again first.
func TestPluginAccountRow(t *testing.T) {
	a := newTestApp()
	p := loadDemo(t, a, accountScript)
	answered(a, p, nil)
	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	for _, words := range []string{"账号", "未登录", "登录", "开始测速", "选择文件…"} {
		if _, ok := tt.Find(words); !ok {
			t.Errorf("no %q on the plugin's page", words)
		}
	}
	answered(a, p, &music.Account{ID: "1", Name: "小明"})
	settle(tt)
	if _, ok := tt.Find("小明"); !ok {
		t.Error("the page doesn't say who is signed in")
	}
	if err := tt.Click("退出登录"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.pluginAccountOf(p).leaving {
		t.Error("one click signed out")
	}
	if _, ok := tt.Find("确认退出登录"); !ok {
		t.Error("signing out isn't asked about")
	}
}

// One with no sign-in has no account, and neither has NetEase's, whose is in
// the sidebar.
func TestPluginWithoutAccount(t *testing.T) {
	a := newTestApp()
	p := loadDemo(t, a, "export const search = () => ({});")
	if hasPluginAccount(p) {
		t.Error("an account with no way in")
	}
}

// Closing the login window tells the plugin to stop waiting.
func TestPluginLoginCloses(t *testing.T) {
	a := newTestApp()
	p := loadDemo(t, a, accountScript)
	answered(a, p, nil)
	ctx, cancel := context.WithCancel(t.Context())
	a.login = loginState{open: true, pick: "demo"}
	a.pluginUI.login = pluginLogin{open: true, p: p, name: "示例音源", cancel: cancel}
	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if _, ok := tt.Find("登录示例音源"); !ok || ctx.Err() != nil {
		t.Fatal("no dialog, or it stopped by itself")
	}
	a.login.open = false
	a.redraw()
	settle(tt)
	if ctx.Err() == nil || a.pluginUI.login.open {
		t.Error("the plugin still waits")
	}
}

// A plugin with several ways to sign in has a switch between them: picking
// one starts over with it, and the next sign-in starts with it too.
func TestPluginLoginMethods(t *testing.T) {
	asked := make(chan string, 4)
	plugin.SetWebSignIn(func(o plugin.WebSignIn) (string, error) {
		asked <- o.URL
		<-o.Done
		return "", errors.New("left")
	})
	t.Cleanup(func() {
		plugin.SetWebSignIn(func(plugin.WebSignIn) (string, error) { return "", errors.New("no page here") })
	})
	starts := func(want string) {
		t.Helper()
		select {
		case got := <-asked:
			if got != "https://api.example.com/"+want {
				t.Fatalf("signs in at %s, want %s", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no sign-in with", want)
		}
	}
	a := newTestApp()
	p := loadDemoOf(t, a, strings.Replace(accountPlugin, `"version"`,
		`"cloudy":{"signInMethods":[{"id":"qq","label":"QQ"},{"id":"wechat","label":"微信"}]},"version"`, 1), `
export const account = () => null;
export const signIn = ({method}) => host.webSignIn({
  url: "https://api.example.com/" + method, cookiesOf: "https://api.example.com/", until: ["session"]});`)
	answered(a, p, nil)
	// Over the settings, as its page there opens it.
	a.login = loginState{open: true, pick: "demo"}
	a.openPluginLogin(p)
	t.Cleanup(func() { a.login.open = false; a.stopPluginLogin() })
	starts("qq")
	if len(a.settings.SignInMethods) != 0 {
		t.Error("nobody picked yet", a.settings.SignInMethods)
	}
	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if err := tt.Click("微信"); err != nil {
		t.Fatal(err)
	}
	starts("wechat")
	if a.settings.SignInMethods["demo"] != "wechat" {
		t.Error("not kept", a.settings.SignInMethods)
	}
	a.openPluginLogin(p) // another day
	a.redraw()
	starts("wechat")

	// Gone through, the switch does nothing more.
	a.pluginUI.login.finished = true
	gen := a.pluginUI.login.gen
	a.pickSignInMethod(0)
	if a.pluginUI.login.gen != gen || a.settings.SignInMethods["demo"] != "wechat" {
		t.Error("started over once signed in")
	}
}

// As another way to sign in is picked, the title, the switch and the code's
// tile stay as they are; the code before is blown off the tile, and the next
// waits for that.
func TestPluginLoginSwitchStays(t *testing.T) {
	a := newTestApp()
	p := loadDemoOf(t, a, strings.Replace(accountPlugin, `"version"`,
		`"cloudy":{"signInMethods":[{"id":"qq","label":"QQ"},{"id":"wechat","label":"微信"}]},"version"`, 1), `
export const account = () => null;
export const signIn = () => new Promise(() => {});`)
	answered(a, p, nil)
	a.settingsView.open = false
	a.login = loginState{open: true, pick: "demo"}
	a.openPluginLogin(p)
	t.Cleanup(func() { a.login.open = false; a.stopPluginLogin() })
	tt := ui.NewTester(a.view, 1100, 760)
	run := func(d time.Duration) {
		for end := testerNow(tt).Add(d); testerNow(tt).Before(end); {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
	}
	code := func(s string) *qr.Code {
		code, err := qr.Encode(s, qr.Q)
		if err != nil {
			t.Fatal(err)
		}
		return code
	}
	run(500 * time.Millisecond)
	a.pluginUI.login.code = code("https://example.com/qq")
	a.redraw()
	run(settleEnd + 500*time.Millisecond)
	title, ok := tt.Find("登录示例音源")
	if !ok {
		t.Fatal("no title")
	}
	// The title, and the corner of the white tile under it.
	at := image.Rect(int(title.X), int(title.Y), int(title.X+title.W), int(title.Y+title.H))
	corner := image.Pt(int(a.lm.tile.X)+8, int(a.lm.tile.Y)+8)
	look := func() (px []color.RGBA) {
		img := tt.Image()
		for y := at.Min.Y; y < at.Max.Y; y++ {
			for x := at.Min.X; x < at.Max.X; x++ {
				px = append(px, img.RGBAAt(x, y))
			}
		}
		return append(px, img.RGBAAt(corner.X, corner.Y))
	}
	before := look()
	if err := tt.Click("微信"); err != nil {
		t.Fatal(err)
	}
	for i := range 6 {
		run(48 * time.Millisecond)
		if !slices.Equal(look(), before) {
			t.Fatalf("something above the code moved, frame %d", i)
		}
	}
	q := &a.lm.qr
	if q.old == nil {
		t.Fatal("the code before is gone at once")
	}
	a.pluginUI.login.code = code("https://example.com/wechat")
	a.redraw()
	run(32 * time.Millisecond)
	if !q.at.Equal(q.oldAt.Add(blowEnd)) || !q.fromCloud || !slices.Equal(look(), before) {
		t.Error("the next code doesn't wait for the one before to go")
	}
}

func TestPluginLoginPrompts(t *testing.T) {
	code, err := qr.Encode("https://example.com", qr.M)
	if err != nil {
		t.Fatal(err)
	}
	var l pluginLogin
	l.prompted(music.SignInPrompt{Text: "扫码"}, code, nil, nil)
	l.prompted(music.SignInPrompt{Text: "请确认", Name: "小明"}, nil, nil, nil)
	if l.code != code || !l.scanned || l.scanner != "小明" || l.text != "请确认" {
		t.Errorf("scanned: %+v", l)
	}
	// The code ran out, and the plugin has another.
	l.prompted(music.SignInPrompt{QR: "x"}, code, nil, nil)
	if l.scanned || l.scanner != "" {
		t.Errorf("a new code is shown as scanned: %+v", l)
	}
	l.prompted(music.SignInPrompt{Scanned: true}, nil, nil, nil)
	if !l.scanned {
		t.Error("scanned, with nobody's name")
	}
	l.prompted(music.SignInPrompt{QRImage: "x"}, nil, nil, errQRPicture)
	if l.err == "" {
		t.Error("a code that can't show is silent")
	}
}

func TestPluginLoginError(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{music.ErrSetup, "请先在插件设置里填好需要的信息"},
		{music.Fail(music.ErrSetup, "先填服务器地址"), "先填服务器地址"},
		{context.DeadlineExceeded, "登录超时，请重试"},
		{errors.New("密码不对"), "密码不对"},
	} {
		if got := pluginLoginError(c.err); got != c.want {
			t.Errorf("%v: %q, want %q", c.err, got, c.want)
		}
	}
	if got := pluginLoginError(errors.New(strings.Repeat("长", 500))); len([]rune(got)) != 201 {
		t.Errorf("%d runes", len([]rune(got)))
	}
}

// checker is a picture of side by side pixels, black and white in turn.
func checker(side int) image.Image {
	img := image.NewGray(image.Rect(0, 0, side, side))
	for y := range side {
		for x := range side {
			if (x+y)%2 == 0 {
				img.SetGray(x, y, color.Gray{Y: 255})
			}
		}
	}
	return img
}

// A code a service answers as a picture is taken as base64 or a data: URL,
// PNG or JPEG, and anything else, or too large, isn't.
func TestQRPicture(t *testing.T) {
	enc := func(side int, jpg bool) string {
		var b bytes.Buffer
		var err error
		if jpg {
			err = jpeg.Encode(&b, checker(side), nil)
		} else {
			err = png.Encode(&b, checker(side))
		}
		if err != nil {
			t.Fatal(err)
		}
		return base64.StdEncoding.EncodeToString(b.Bytes())
	}
	small := enc(111, false)
	for name, s := range map[string]string{"png": small, "url": "data:image/png;base64," + small, "jpeg": "data:image/jpeg;base64," + enc(430, true)} {
		if bmp, err := qrPicture(s); err != nil || bmp == nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, s := range map[string]string{
		"not base64": "???", "not a picture": base64.StdEncoding.EncodeToString([]byte("hello")),
		"an address": "https://example.com/a,b", "not an image": "data:text/html;base64," + small,
		"a dot": enc(8, false), "too wide": enc(maxQRSide+1, false), "too long": strings.Repeat("A", 2*maxQRPicture),
	} {
		if _, err := qrPicture(s); err == nil {
			t.Errorf("%s was taken", name)
		}
	}
	// Whole pixels, so its edges stay edges.
	if out := enlarge(checker(111), 552); out.Bounds().Dx() != 555 || out.At(4, 0) != out.At(0, 0) || out.At(5, 0) == out.At(0, 0) {
		t.Error("the picture is blurred", out.Bounds())
	}
}

func TestPluginHosts(t *testing.T) {
	m := plugin.Manifest{Settings: []plugin.Setting{{Key: "server", Label: "服务器"}},
		Permissions: plugin.Permissions{Network: []string{"a.com", "{setting:server}"}}}
	if got := fmt.Sprint(pluginHosts(m)); got != "[a.com 你在“服务器”里填写的地址]" {
		t.Error(got)
	}
	if m.Permissions.Network[1] != "{setting:server}" {
		t.Error("the permission itself changed")
	}
}

// What a plugin says of its account is asked about only for one shown, and
// once however often it says so.
func TestAccountChangedEvent(t *testing.T) {
	a := newTestApp()
	p := loadDemo(t, a, accountScript)
	a.pluginEvent("demo", "accountChanged", nil)
	if a.pluginAccountOf(p).due {
		t.Error("asked before its page opened")
	}
	s := answered(a, p, nil)
	a.pluginEvent("demo", "other", nil)
	a.pluginEvent("gone", "accountChanged", nil)
	if s.due {
		t.Error("another event asked")
	}
	a.pluginEvent("demo", "accountChanged", nil)
	if !s.due {
		t.Error("the event asked nothing")
	}
}

// With NM_FRAMES set, saves the plugin's page and its sign-in dialog, light
// and dark.
func TestPluginAccountFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	code, _ := qr.Encode("https://example.com/login?key=0123456789abcdef", qr.M)
	picture := ui.NewBitmap(enlarge(code2image(code), 552))
	for _, dark := range []bool{false, true} {
		for name, set := range map[string]func(*app, *plugin.Plugin){
			"out": func(a *app, p *plugin.Plugin) { answered(a, p, nil) },
			"in": func(a *app, p *plugin.Plugin) {
				answered(a, p, &music.Account{ID: "1", Name: "小明"})
				p.SetSetting("script", "六音音源 v1.2.1.js")
			},
			"login-wait": func(a *app, p *plugin.Plugin) { a.pluginUI.login = pluginLogin{open: true, p: p, name: "示例音源"} },
			"login-code": func(a *app, p *plugin.Plugin) {
				a.pluginUI.login = pluginLogin{open: true, p: p, name: "示例音源", code: code, text: "打开示例 App 扫一扫"}
			},
			"login-picture": func(a *app, p *plugin.Plugin) {
				a.pluginUI.login = pluginLogin{open: true, p: p, name: "示例音源", picture: picture}
			},
			"login-scanned": func(a *app, p *plugin.Plugin) {
				a.pluginUI.login = pluginLogin{open: true, p: p, name: "示例音源", picture: picture, scanned: true, scanner: "小明"}
			},
			"login-failed": func(a *app, p *plugin.Plugin) {
				a.pluginUI.login = pluginLogin{open: true, p: p, name: "示例音源", err: "请先填写服务器地址"}
			},
			"login-expired": func(a *app, p *plugin.Plugin) {
				a.pluginUI.login = pluginLogin{open: true, p: p, name: "示例音源", code: code, err: "登录超时，请重试"}
			},
		} {
			a := newTestApp()
			p := loadDemo(t, a, accountScript)
			answered(a, p, nil)
			set(a, p)
			if a.pluginUI.login.open {
				a.login = loginState{open: true, pick: "demo"}
			}
			tt := ui.NewTester(a.view, 1100, 760)
			tt.SetDark(dark)
			tt.Frame()
			tt.Advance(2 * time.Second)
			tt.Frame()
			if dark {
				name += "-dark"
			}
			f, err := os.Create(filepath.Join(dir, "plugin-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, tt.Image())
			f.Close()
		}
	}
}

func code2image(code *qr.Code) image.Image {
	img := image.NewGray(image.Rect(0, 0, code.Size+8, code.Size+8))
	for y := range code.Size + 8 {
		for x := range code.Size + 8 {
			if !code.Black(x-4, y-4) {
				img.SetGray(x, y, color.Gray{Y: 255})
			}
		}
	}
	return img
}
