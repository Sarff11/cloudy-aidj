package app

import (
	"testing"
	"testing/synctest"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/plugin"
)

// Retrying a plugin install can return the very same error. Show it once per attempt.
func TestPluginRetryFeedback(t *testing.T) {
	runsVersion(t, "1.5.5-preview.6") // a release says nothing of plugins
	a := newTestApp()
	a.plugins.installed = map[string]*plugin.Plugin{}
	var l *live
	tt := ui.NewTester(func() {
		l = here()
		a.pluginDialogs()
	}, 1000, 700)
	frame := func() {
		l.changed()
		tt.Frame()
	}
	synctest.Test(t, func(t *testing.T) {
		for attempt := 1; attempt <= 2; attempt++ {
			err := a.preparePlugin("", func(string) (*plugin.Pending, error) { return nil, plugin.ErrNoRepo })
			if err != nil {
				t.Fatal(err)
			}
			frame()
			synctest.Wait()
			// Without a window the posted callback is dropped. Supply its result.
			a.plugins.busy, a.plugins.err = false, plugin.ErrNoRepo
			frame()
			if a.toast == "" {
				t.Fatalf("no error shown for attempt %d", attempt)
			}
			a.toast = ""
			frame()
			if a.toast != "" {
				t.Fatal("another frame repeated the error")
			}
		}
	})
}

// A plugin fetched from a link or the add dialog is installed only from the
// dialog that names it: cancelling it lets the proposal go and installs
// nothing.
func TestPluginInstallAsksFirst(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.plugins.installed = map[string]*plugin.Plugin{}
	tt := ui.NewTester(a.view, 1000, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	p := &plugin.Pending{Manifest: plugin.Manifest{ID: "demo", Name: "Demo", Version: "1.2.0",
		Permissions: plugin.Permissions{Network: []string{"example.com"}}}, Release: plugin.Release{Repo: "someone/demo"}}
	a.plugins.pending = p
	a.redraw()
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("安装插件"); !ok {
		t.Fatal("no dialog asks before installing")
	}
	if _, ok := tt.Find("github.com/someone/demo"); !ok {
		t.Fatal("the dialog does not say where the plugin comes from")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.plugins.pending != nil || a.pluginUI.confirm || len(a.plugins.installed) != 0 {
		t.Fatalf("cancelling left pending %v, confirm %v, installed %d", a.plugins.pending, a.pluginUI.confirm, len(a.plugins.installed))
	}
	// The same proposal is not asked about again.
	tt.Frame()
	if a.pluginUI.confirm {
		t.Fatal("the dialog came back after it was answered")
	}
}

// A search restored without its source leads back to installation in one click.
func TestMissingSearchOpensHome(t *testing.T) {
	withSources(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.plugins.installed = map[string]*plugin.Plugin{}
	a.route = route{page: pageSearch, query: "test"}
	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if err := tt.Click("添加音源"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.route.page != pageHome || !a.noSource() {
		t.Fatal("missing source action did not reach setup")
	}
}
