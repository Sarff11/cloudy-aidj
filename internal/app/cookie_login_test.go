package app

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// scanSource shows no code and waits to be scanned until told to stop.
type scanSource struct {
	accountStandIn
	started, stopped chan bool
}

func (s *scanSource) SignIn(ctx context.Context, _ func(music.SignInPrompt)) (*music.Account, error) {
	s.started <- true
	<-ctx.Done()
	s.stopped <- true
	return nil, ctx.Err()
}

// The cookie field stops the wait for the QR code, which would hold up the
// cookie's own sign-in until it timed out; going back asks for a new code.
func TestCookieLoginStopsQRCode(t *testing.T) {
	old, err := sources.Of(accountRef(""))
	if err != nil {
		t.Fatal(err)
	}
	src := &scanSource{started: make(chan bool, 4), stopped: make(chan bool, 4)}
	sources.Set(src)
	t.Cleanup(func() { sources.Set(old) })
	within := func(ch chan bool, what string) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(5 * time.Second):
			t.Fatal(what)
		}
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.openLogin()
	within(src.started, "no sign-in")
	tt := ui.NewTester(a.view, 1000, 700)
	click := func(label string) {
		t.Helper()
		tt.Advance(time.Second)
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
	}
	click("没有手机 App？使用 Cookie 登录")
	within(src.stopped, "the QR code is still waited for")

	// Not while a cookie is checked: it may sign in yet.
	a.login.cookieText, a.login.cookieBusy = "MUSIC_U=x", true
	click("返回扫码登录")
	if !a.login.cookie {
		t.Fatal("left while the cookie was checked")
	}
	a.login.cookieBusy = false
	click("返回扫码登录")
	within(src.started, "no new QR code")
	if a.login.cookie || a.login.cookieText != "MUSIC_U=x" {
		t.Fatalf("back at the code: %v, %q", a.login.cookie, a.login.cookieText)
	}
	click("没有手机 App？使用 Cookie 登录")
	within(src.stopped, "the second QR code is still waited for")
}
