package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
)

var (
	errWebSignInClosed = errors.New("登录已取消")
	errWebSignInBusy   = errors.New("已有一个网页登录窗口开着，请先完成或关闭它")
)

// webSignIns lets one sign-in page show at a time, as they share what
// forgetWebPages forgets.
var webSignIns sync.Mutex

// forgetWebPages forgets whoever signed in on a page before: the pages are
// all sign-ins, and share one profile on disk. Left there, a session closes
// the next page before the listener can pick another account, and goes to
// whatever plugin asks for that site next. An older WebView2 can't clear
// what isn't a cookie.
func forgetWebPages() error {
	if mygo.App.ClearBrowsingData() == nil {
		return nil
	}
	return mygo.Cookies.Clear()
}

// webSignInQuestion asks whether the plugin id may have the session of site,
// from the page of it that opens. It calls itself name, which any may take.
func webSignInQuestion(id, name, site, page string) question {
	return question{title: "允许“" + name + "”读取 " + site + " 的 Cookie？",
		detail: "插件 " + id + " 要打开 " + page + " 让你登录。登录后的会话会交给这个插件，窗口关闭后网页不再保留登录。", action: "允许"}
}

// pluginWebSignIn shows a page to sign in on, with nobody signed in, and
// answers its cookies.
func (a *app) pluginWebSignIn(o plugin.WebSignIn) (string, error) {
	if !mygo.WebViewAvailable() {
		return "", music.ErrUnsupported
	}
	site, err := url.Parse(o.CookiesOf)
	if err != nil {
		return "", err
	}
	page, err := url.Parse(o.URL)
	if err != nil {
		return "", err
	}
	if !webSignIns.TryLock() {
		return "", errWebSignInBusy
	}
	name, opened := cmp.Or(o.Name, o.Plugin), false
	defer func() {
		if !opened {
			webSignIns.Unlock()
			return
		}
		// It takes seconds, which whoever signed in need not wait for.
		go func() {
			defer webSignIns.Unlock()
			if err := forgetWebPages(); err != nil {
				log.Printf("plugin %s: forgetting its sign-in page: %v", o.Plugin, err)
			}
		}()
	}()
	if !a.confirm(webSignInQuestion(o.Plugin, name, site.Host, page.Host), o.Done) {
		return "", errWebSignInClosed
	}
	select {
	case <-o.Done:
		return "", errWebSignInClosed
	default:
	}
	if err := forgetWebPages(); err != nil {
		return "", err
	}
	opened = true
	w := mygo.NewWindow(mygo.WindowOptions{Title: name + " · 登录", URL: o.URL, Width: 520, Height: 720, Page: mygo.PageOptions{UserAgent: o.UserAgent}})
	if w == nil {
		return "", errWebSignInClosed
	}
	defer w.Destroy()
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	timeout := time.NewTimer(5 * time.Minute)
	defer timeout.Stop()
	for {
		select {
		case <-o.Done:
			return "", errWebSignInClosed
		case <-timeout.C:
			return "", fmt.Errorf("登录超时：%w", context.DeadlineExceeded)
		case <-tick.C:
			if w.IsDestroyed() {
				return "", errWebSignInClosed
			}
			cookies, err := mygo.Cookies.List(mygo.CookieFilter{URL: o.CookiesOf})
			if err != nil {
				return "", err
			}
			seen := map[string]bool{}
			var pairs []string
			for _, c := range cookies {
				seen[c.Name] = c.Value != ""
				pairs = append(pairs, c.Name+"="+c.Value)
			}
			ready := true
			for _, k := range o.Until {
				ready = ready && seen[k]
			}
			if ready {
				return strings.Join(pairs, "; "), nil
			}
		}
	}
}
