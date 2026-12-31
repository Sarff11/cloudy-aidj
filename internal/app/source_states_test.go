package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
	"github.com/nya-owo/cloudy/internal/plugin"
	"github.com/nya-owo/cloudy/internal/testmusic"
)

const matchPlugin = `{"id":"words","name":"歌词库","version":"1.0.0"}`

const matchScript = `
export const search = () => ({tracks: [
  {id: "1", name: "晴天", artists: [{id: "a", name: "周杰伦"}], duration: 269000},
  {id: "2", name: "晴天 (Live)", artists: [{id: "b", name: "某人"}], duration: 300000}]});
export const lyrics = ({id}) => ({lrc: id === "1" ? "[00:01.00]故事的小黄花" : ""});`

// loadPlugin installs a plugin of manifest and script beside a's others,
// loaded as Cloudy would after startup.
func loadPlugin(t *testing.T, a *app, manifest, script string) *plugin.Plugin {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{"plugin.json": manifest, "index.js": script} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a.plugins.data = t.TempDir()
	a.plugins.host = plugin.Host{Sources: sources, Register: a.registerPlugin}
	p, err := plugin.Load(dir, a.plugins.data, a.plugins.host)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	if a.plugins.installed == nil {
		a.plugins.installed = map[string]*plugin.Plugin{}
	}
	a.plugins.installed[p.Info().ID] = p
	return p
}

// freshStates leaves no state, nor matcher, to the next test.
func freshStates(t *testing.T) {
	t.Cleanup(func() {
		sourceStates.Store(nil)
		useLyricMatchers(nil)
	})
}

// A plugin turned off is kept, but loads as no source, and says so; turned
// on, it is one again.
func TestSourceStateOff(t *testing.T) {
	freshStates(t)
	a := newTestApp()
	p := loadDemo(t, a, accountScript)
	a.plugins.data = t.TempDir()
	a.plugins.host = plugin.Host{Sources: sources, Register: a.registerPlugin}
	a.keepSourceState("demo", stateOff)
	a.publishSourceStates()
	if a.settings.SourceStates["demo"] != "off" || sourceStateOf("demo") != stateOff {
		t.Fatal("the state wasn't kept")
	}
	p.StopAndWait()
	done, err := a.reloadPlugin("demo", p.Dir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	done()
	off := a.plugins.installed["demo"]
	if off == nil || pluginActive(off) || installedSource("demo") {
		t.Fatal("a plugin turned off is a source")
	}
	if hasPluginAccount(off) {
		t.Error("one turned off has an account to sign in to")
	}
	if got := music.MissingSongSource("demo"); got != "这首歌来自demo，它的插件已停用" {
		t.Errorf("its songs say %q", got)
	}
	a.keepSourceState("demo", stateOn)
	a.publishSourceStates()
	if _, kept := a.settings.SourceStates["demo"]; kept {
		t.Error("on is kept as a state")
	}
	off.StopAndWait()
	done, _ = a.reloadPlugin("demo", off.Dir(), nil)
	done()
	if !installedSource("demo") {
		t.Error("turned on again, it is no source")
	}
}

// The list of plugins switches each in its row, without opening its page.
func TestSourceStateInList(t *testing.T) {
	freshStates(t)
	a := newTestApp()
	loadDemo(t, a, accountScript)
	a.showPlugin("")
	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if err := tt.Click("停用"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.pluginUI.detail != "" {
		t.Error("switching it opened its page")
	}
	if a.settings.SourceStates["demo"] != "off" {
		t.Error("the switch in the list did nothing")
	}
}

// Only a plugin that searches and has lyrics may be kept for matching, and
// its page offers that as the middle of three.
func TestSourceStateChoices(t *testing.T) {
	freshStates(t)
	a := newTestApp()
	demo := loadDemo(t, a, accountScript)
	words := loadPlugin(t, a, matchPlugin, matchScript)
	if canMatch(demo) || !canMatch(words) {
		t.Fatal("who can match is wrong")
	}
	if err := a.setSourceState("demo", stateMatching); err != nil || sourceStateOf("demo") != stateOn {
		t.Error("a plugin that can't match was kept for it")
	}
	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if tt.HasText("只用于匹配") {
		t.Error("the demo's page offers matching")
	}
	for _, label := range []string{"启用", "停用"} {
		if !tt.HasText(label) {
			t.Errorf("no %q on the demo's page", label)
		}
	}
	a.showPlugin("words")
	a.redraw()
	settle(tt)
	if !tt.HasText("只用于匹配") {
		t.Error("the lyrics plugin's page doesn't offer matching")
	}
}

// A song of the listener's own with no words has them found at a plugin
// kept for matching, if it is sure of the song; and not if it isn't.
func TestLyricsMatched(t *testing.T) {
	freshStates(t)
	withSources(t)
	a := newTestApp()
	a.settings = defaultSettings()
	loadPlugin(t, a, matchPlugin, matchScript)
	a.keepSourceState("words", stateMatching)
	a.publishSourceStates()
	song := music.Track{Name: "晴天", Artists: []music.Artist{{Name: "周杰伦"}}, Duration: 269000}
	song.Source = music.Local
	lines := matchedLyrics(song)
	if len(lines) != 1 || lines[0].Text != "故事的小黄花" {
		t.Fatalf("found %+v", lines)
	}
	if !lyricMatchKnown(song) {
		t.Error("what was found isn't remembered")
	}
	stranger := music.Track{Name: "晴天", Duration: 269000} // nobody's: unsure
	stranger.Source = music.Local
	if lines := matchedLyrics(stranger); len(lines) != 0 {
		t.Errorf("an unsure match gave %+v", lines)
	}
}

// lyricMatchKnown says whether t was looked for already.
func lyricMatchKnown(t music.Track) bool {
	lyricMatch.mu.Lock()
	defer lyricMatch.mu.Unlock()
	return len(lyricMatch.found) > 0
}

// The login window lists NetEase and each plugin that signs in, and signs
// in to the one picked: picking another stops the sign-in under way.
func TestLoginWindow(t *testing.T) {
	a := newTestApp()
	p := loadDemo(t, a, accountScript)
	sources.Set(&accountStandIn{Source: testmusic.Source{ID: accountSource()}})
	answered(a, p, nil)
	a.settingsView.open = false
	ctx, cancel := context.WithCancel(t.Context())
	a.login = loginState{open: true, pick: "demo"}
	a.pluginUI.login = pluginLogin{open: true, p: p, name: "示例音源", cancel: cancel}
	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	for _, words := range []string{"音源账号", "网易云音乐", "示例音源", "登录示例音源", "添加插件…"} {
		if !tt.HasText(words) {
			t.Errorf("no %q in the window", words)
		}
	}
	if err := tt.Click("网易云音乐（主平台）：未登录"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.login.pick != accountSource() || ctx.Err() == nil {
		t.Error("picking NetEase left the plugin's sign-in waiting")
	}
	if !tt.HasText("扫码登录") {
		t.Error("NetEase's side has no code")
	}
}

// Who is signed in shows on the right, with a way out asked about first.
func TestLoginWindowAccount(t *testing.T) {
	a := newTestApp()
	p := loadDemo(t, a, accountScript)
	answered(a, p, &music.Account{ID: "1", Name: "小明"})
	a.settingsView.open = false
	a.login = loginState{open: true, pick: "demo"}
	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if !tt.HasText("已登录示例音源账号") {
		t.Fatal("no account on the right")
	}
	if err := tt.Click("退出登录…"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.login.leaving || a.pluginAccountOf(p).leaving || !tt.HasText("取消") {
		t.Error("one click signed out, or wasn't asked about")
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.login.leaving {
		t.Error("cancel didn't")
	}
}

// The cover for the media controls is asked of a plugin's source at the size
// it is shown at, or as it is there: the size's place never goes out as it is.
func TestPluginCoverSize(t *testing.T) {
	freshStates(t)
	a := newTestApp()
	loadPlugin(t, a, `{"id":"covers","name":"封面","version":"1.0.0"}`, `export const search = () => ({tracks: []});`)
	asked := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { asked <- r.URL.RequestURI() }))
	defer srv.Close()
	size := player.CoverSize.Load()
	defer player.CoverSize.Store(size)
	song := music.Track{Source: "covers", ID: "1", Album: music.Album{ImageURL: srv.URL + "/a.jpg?param={size}y{size}"}}
	for px, want := range map[int32]string{600: "/a.jpg?param=600y600", 0: "/a.jpg"} {
		player.CoverSize.Store(px)
		if _, err, ok := pluginCover(song); err != nil || !ok {
			t.Fatal(err, ok)
		}
		if got := <-asked; got != want {
			t.Errorf("at %d asked for %s, want %s", px, got, want)
		}
	}
}
