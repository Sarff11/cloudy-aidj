package app

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/plugin"
)

const settingsPlugin = `{"id":"server","name":"家里的音乐","version":"1.0.0","settings":[
{"key":"host","label":"服务器","type":"text","page":"playback"},
{"key":"user","label":"用户名","type":"text","page":"playback"}]}`

// settingsPluginApp shows the settings' playback page with a plugin's own on it.
func settingsPluginApp(t *testing.T) (*app, *plugin.Plugin, *ui.Tester) {
	freshStates(t)
	a := newTestApp()
	a.settings = defaultSettings()
	p := loadPlugin(t, a, settingsPlugin, `export const search = () => ({tracks: []});`)
	a.settingsView.tab = settingsPlayback
	tt := ui.NewTester(func() {
		a.liveHere()
		a.pal = paletteFor(ui.Current().Theme())
		k := &settingsKit{a: a}
		a.pluginSettingsOn(k, settingsPlayback)
	}, 900, 500)
	tt.Frame()
	return a, p, tt
}

// Settings typed while the plugin still looks at the one before are kept,
// one after another, and show meanwhile.
func TestPluginSettingsWait(t *testing.T) {
	a, p, _ := settingsPluginApp(t)
	m := &a.plugins
	m.busy = true // with something else
	for _, w := range [][2]string{{"host", "a"}, {"user", "b"}, {"host", "c"}} {
		if err := a.setPluginSetting("server", w[0], w[1]); err != nil {
			t.Fatal(err)
		}
	}
	if a.pluginSetting("server", "host") != "c" || a.pluginSetting("server", "user") != "b" || len(m.writes) != 2 {
		t.Fatalf("waiting: %+v", m.writes)
	}
	// kept waits for the plugin to have the first.
	kept := func() {
		t.Helper()
		if !m.busy || !m.writing {
			t.Fatal("not begun")
		}
		for i := 0; p.Setting(m.writes[0].key) != m.writes[0].value; i++ {
			if i > 5000 {
				t.Fatal("not kept")
			}
			time.Sleep(time.Millisecond)
		}
	}
	next := func() {
		t.Helper()
		m.busy = false
		a.writePluginSetting()
		kept()
		a.pluginSettingWritten(p, m.writes[0], nil)
	}
	m.busy = false
	a.writePluginSetting()
	kept()
	// Changed again while the plugin has it, it goes once more.
	a.setPluginSetting("server", "host", "d")
	a.setPluginSetting("server", "host", "e")
	if len(m.writes) != 3 || a.pluginSetting("server", "host") != "e" {
		t.Fatalf("changed under way: %+v", m.writes)
	}
	a.pluginSettingWritten(p, m.writes[0], nil)
	next()
	next()
	if len(m.writes) != 0 || m.writing {
		t.Fatalf("left: %+v", m.writes)
	}
	// One of a plugin gone goes nowhere.
	m.busy = true
	a.setPluginSetting("server", "user", "x")
	m.busy = false
	delete(m.installed, "server")
	a.writePluginSetting()
	if len(m.writes) != 0 || m.busy {
		t.Fatal("written to a plugin gone")
	}
}

// A file picked while the plugins are busy waits its turn as a value does,
// its name shown meanwhile, rather than being lost.
func TestPluginFileWaits(t *testing.T) {
	a, _, _ := settingsPluginApp(t)
	m := &a.plugins
	m.busy = true
	if err := a.setPluginFile("server", "host", filepath.Join("音源", "源.js")); err != nil {
		t.Fatal(err)
	}
	if got := a.pluginSetting("server", "host"); got != "源.js" || len(m.writes) != 1 || m.writes[0].file == "" {
		t.Fatalf("shows %q, waiting %+v", got, m.writes)
	}
	a.setPluginSetting("server", "host", "") // taken out again
	if len(m.writes) != 1 || m.writes[0] != (pluginWrite{id: "server", key: "host"}) {
		t.Fatalf("waiting %+v", m.writes)
	}
}

// Half a word typed is not taken for all of it as the plugins are done with
// something, and text refused stays to be put right.
func TestPluginSettingTyped(t *testing.T) {
	a, p, tt := settingsPluginApp(t)
	m := &a.plugins
	m.busy = true
	a.redraw()
	tt.Frame()
	focus := func(label string) {
		t.Helper()
		in, ok := tt.AccessByRole(ui.RoleTextField, label)
		if !ok {
			t.Fatalf("no field %s", label)
		}
		tt.ClickAt(in.Bounds.Center())
		tt.Frame()
	}
	focus("用户名")
	tt.Type("半")
	m.busy = false
	a.redraw()
	tt.Frame()
	tt.Frame()
	if got := a.pluginUI.drafts[pluginSettingKey("server", "user")]; got != "半" || len(m.writes) != 0 || !tt.Focused("用户名") {
		t.Fatalf("draft %q, written %+v, focused %v", got, m.writes, tt.Focused("用户名"))
	}
	m.busy = true
	focus("服务器")
	if len(m.writes) != 1 || m.writes[0].value != "半" {
		t.Fatalf("left the field: %+v", m.writes)
	}
	a.pluginSettingWritten(p, m.writes[0], errors.New("没有这个用户"))
	a.redraw()
	tt.Frame()
	if in, _ := tt.AccessByRole(ui.RoleTextField, "用户名"); in.Value != "半" {
		t.Errorf("refused, the field shows %q", in.Value)
	}
}
