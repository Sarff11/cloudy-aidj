package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/nya-owo/cloudy/internal/plugin"
)

// After an update the board says, beside what it brought, the QQ group and
// the call for sources, each once; a first install says nothing; the next
// update has the notes alone. The NetEase plugin, offered while the board
// is up, goes on it instead of a dialog of its own.
func TestBoard(t *testing.T) {
	real := fetchReleaseNotes
	fetchReleaseNotes = func(context.Context, string) (string, error) { return "- 新功能", nil }
	defer func() { fetchReleaseNotes = real }()
	var copied string
	was := copyText
	copyText = func(s string) error { copied = s; return nil }
	defer func() { copyText = was }()
	withSources(t)

	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.noteVersion("1.5.0")
	if a.whatsNew.open || a.settings.GroupNoticed || a.settings.SourcesCalled {
		t.Fatal("a first install opens the board, or marks what it says")
	}

	a = newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.LastVersion, a.settings.loaded = "1.5.2", true
	a.plugins.installed = map[string]*plugin.Plugin{}
	a.noteVersion("1.5.5")
	w := &a.whatsNew
	if !w.open || !w.group || !w.call || w.plugin {
		t.Fatalf("the update: %+v", *w)
	}
	if s := loadSettingsFrom(a.settings.path); !s.GroupNoticed || !s.SourcesCalled {
		t.Fatal("what the board says once is not kept")
	}
	a.offerNetEase()
	if !w.plugin || a.pluginUI.offer || !a.settings.NetEaseOffered {
		t.Fatalf("the plugin is not on the board: card %v, dialog %v", w.plugin, a.pluginUI.offer)
	}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	for _, text := range []string{"已更新到 1.5.5", "网易云音乐改为插件", "一起来做多音源", qqGroup} {
		if !tt.HasText(text) {
			t.Errorf("the board does not say %q", text)
		}
	}
	if tt.HasText("选择发布渠道") || tt.HasText("Cloudy 有交流群了") {
		t.Error("a dialog of its own opens beside the board")
	}
	if err := tt.Click("复制群号"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if copied != qqGroup || !tt.HasText("已复制") {
		t.Fatalf("copied %q", copied)
	}
	if err := tt.Click("以后再说"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w.plugin {
		t.Fatal("以后再说 left the plugin's card")
	}
	if err := tt.Click("知道了"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if w.open {
		t.Fatal("知道了 does not close the board")
	}

	a.noteVersion("1.5.6")
	if !w.open || w.cards() {
		t.Fatalf("the next update: %+v", *w)
	}
}
