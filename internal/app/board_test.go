package app

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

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
	a.noteVersion("1.5.5-preview.6")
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
	for _, text := range []string{"已更新到 1.5.5-preview.6", "网易云插件没有装上", "一起来做多音源", qqGroup} {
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

	a.noteVersion("1.5.5-preview.7")
	if !w.open || w.cards() {
		t.Fatalf("the next update: %+v", *w)
	}
}

// The board says the kind of the version running, whichever channel is
// chosen, and shows its notes as the Markdown they are, the version's own
// heading left out.
func TestBoardNotesAndKind(t *testing.T) {
	was := previewsHere
	previewsHere = true
	defer func() { previewsHere = was }()
	for version, kind := range map[string]string{"1.5.5-preview.5": "预览版", "1.5.5": "稳定版"} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.updates = true
		a.whatsNew = whatsNewState{open: true, version: version, group: true,
			notes: "## " + version + "\r\n\r\n## 新功能\r\n\r\n- **重点**是这个\r\n\r\n![图](https://example.com/a.png)"}
		tt := ui.NewTester(a.view, 1200, 800)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		for _, text := range []string{kind + " · 本次更新内容", "新功能", "重点是这个"} {
			if !tt.HasText(text) {
				t.Errorf("%s: the board does not say %q: %q", version, text, tt.Texts())
			}
		}
		if tt.HasExactText(version) || tt.HasExactText("图") {
			t.Errorf("%s: the version again, or a picture, among %q", version, tt.Texts())
		}
	}
}

// A dialog open as the app starts comes once the start is over.
func TestBoardWaitsForTheStart(t *testing.T) {
	a := playerBarLayoutApp()
	a.splashed, a.motion = false, motionFull
	a.whatsNew = whatsNewState{open: true, version: "1.5.5", notes: "- 新功能"}
	tt := ui.NewTester(a.view, 1200, 780)
	run := func(ms int) {
		// A Tester's frame is 16 ms on its clock.
		for ; ms > 0; ms -= 16 {
			tt.Frame()
		}
	}
	run(2300)
	if tt.HasText("已更新到 1.5.5") || !a.whatsNew.open {
		t.Fatal("the board does not wait for the start")
	}
	run(800)
	if !tt.HasText("已更新到 1.5.5") {
		t.Fatalf("the board did not come after the start: %q", tt.Texts())
	}
}
