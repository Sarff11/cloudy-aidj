package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/plugin"
)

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
