package app

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/plugin"
)

// A listener of 1.x for whom the NetEase plugin did not install is offered it
// once; a new listener, one with NetEase installed, or one who removed it, is
// not.
func TestNetEaseOfferedOnce(t *testing.T) {
	withSources(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.plugins.installed = map[string]*plugin.Plugin{}
	a.offerNetEase()
	if a.pluginUI.offer {
		t.Fatal("a new listener was offered NetEase")
	}
	a.settings.loaded = true
	a.offerNetEase()
	if !a.pluginUI.offer || !a.settings.NetEaseOffered {
		t.Fatal("the listener of 1.x was not offered NetEase")
	}
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("网易云插件没有装上"); !ok {
		t.Fatal("no dialog says that NetEase did not install")
	}
	if err := tt.Click("以后再说"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pluginUI.offer {
		t.Fatal("以后再说 left the dialog open")
	}
	a.offerNetEase()
	if a.pluginUI.offer {
		t.Fatal("offered twice")
	}

	c := newTestApp()
	c.settings = defaultSettings()
	c.settings.loaded, c.settings.NetEaseSeen = true, true
	c.plugins.installed = map[string]*plugin.Plugin{}
	c.offerNetEase()
	if c.pluginUI.offer {
		t.Fatal("offered NetEase to a listener who removed it")
	}

	b := newTestApp()
	b.settings = defaultSettings()
	b.settings.loaded = true
	b.plugins.installed = map[string]*plugin.Plugin{}
	withSources(t, &accountStandIn{})
	b.offerNetEase()
	if b.pluginUI.offer {
		t.Fatal("offered NetEase with NetEase installed")
	}
}

// Without a source the home page offers the NetEase plugin. One click
// unpacks it; only the official NetEase plugin installs without asking,
// anything else goes to the dialog that names it.
func TestAddSourceHome(t *testing.T) {
	withSources(t)
	fetched := make(chan struct{}, 1)
	old := fetchNetEase
	fetchNetEase = func(string) (*plugin.Pending, error) { fetched <- struct{}{}; return nil, errors.New("offline") }
	t.Cleanup(func() { fetchNetEase = old })
	a := newTestApp()
	a.settings = defaultSettings()
	a.plugins.installed = map[string]*plugin.Plugin{}
	a.open(route{page: pageHome})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if _, ok := tt.Find("添加音源"); !ok {
		t.Fatal("the home page does not offer a source")
	}
	if err := tt.Click("安装"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-fetched:
	case <-time.After(3 * time.Second):
		t.Fatal("安装 did not unpack the plugin")
	}
	tt.Frame()
	if _, ok := tt.Find("正在安装…"); !ok || !a.pluginUI.oneClick {
		t.Fatal("the install under way is not shown")
	}

	// What comes is a plugin that is not the official one.
	a.plugins.busy = false
	a.plugins.pending = &plugin.Pending{Manifest: plugin.Manifest{ID: accountSource(), Name: "Other"}}
	a.redraw()
	tt.Frame()
	tt.Frame()
	if a.pluginUI.oneClick || !a.pluginUI.confirm {
		t.Fatal("an unsigned plugin was installed without asking")
	}
}
