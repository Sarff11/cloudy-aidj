package app

import (
	"context"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/store"
)

// channelApp is an app whose settings are kept in a folder of the test's,
// running version, on a system previews are made for.
func channelApp(t *testing.T, version string) *app {
	t.Helper()
	here, enabled, running := previewsHere, updatesEnabled, appVersion
	previewsHere, updatesEnabled = true, func() bool { return true }
	appVersion = func() string { return version }
	t.Cleanup(func() { previewsHere, updatesEnabled, appVersion = here, enabled, running })
	notes := fetchReleaseNotes
	fetchReleaseNotes = func(context.Context, string) (string, error) { return "- 新功能", nil }
	t.Cleanup(func() { fetchReleaseNotes = notes })
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.loaded = true
	a.updates = true
	return a
}

func TestReleaseTag(t *testing.T) {
	for version, want := range map[string]string{
		"1.4.2": "v1.4.2", "v1.4.2": "v1.4.2", "1.4.2-test.1": "v1.4.2-test.1",
		"1.5.0-preview.7": "preview-1.5.0-preview.7",
	} {
		if got := releaseTag(version); got != want {
			t.Errorf("%s: %s, want %s", version, got, want)
		}
	}
}

// Previews are made for macOS and Linux too, whose listeners choose the
// channel as on Windows: a preview installed by hand there, before
// 1.5.0-preview.2, never heard of the next.
func TestPreviewsOnEveryDesktop(t *testing.T) {
	for goos, want := range map[string]bool{
		"windows": true, "darwin": true, "linux": true, "android": false, "js": false,
	} {
		if got := previewsOn(goos); got != want {
			t.Errorf("%s: %v, want %v", goos, got, want)
		}
	}
}

// No pane asks for a channel any more: an update keeps the channel it came
// on, once, and the board opens at once; a preview keeps to the previews.
func TestChannelSettledQuietly(t *testing.T) {
	a := channelApp(t, "1.4.2")
	a.noteVersion("1.4.2")
	s := loadSettingsFrom(a.settings.path)
	if !s.ChannelAsked || s.UpdateChannel != "" || !a.whatsNew.open {
		t.Fatalf("the update of a release: asked %v, channel %q, board %v", s.ChannelAsked, s.UpdateChannel, a.whatsNew.open)
	}
	a = channelApp(t, "1.5.5-preview.4")
	a.noteVersion("1.5.5-preview.4")
	if !a.settings.ChannelAsked || !a.settings.takesPreviews() || !mygo.Updater.Prereleases() {
		t.Errorf("the update of a preview: channel %q", a.settings.UpdateChannel)
	}
	// A channel chosen stays chosen.
	a.whatsNew.open = false
	a.settings.UpdateChannel = ""
	a.noteVersion("1.5.5-preview.5")
	if a.settings.takesPreviews() || !a.whatsNew.open {
		t.Errorf("the next update: channel %q, board %v", a.settings.UpdateChannel, a.whatsNew.open)
	}
	mygo.Updater.SetPrereleases(false)
}

// A first install keeps to the channel it came from; where there are no
// previews, or no updates, nothing is settled.
func TestChannelNotAsked(t *testing.T) {
	for _, tc := range []struct{ version, channel string }{{"1.4.2", ""}, {"1.5.0-preview.3", channelPreview}} {
		a := channelApp(t, tc.version)
		a.settings.loaded = false
		a.noteVersion(tc.version)
		if a.whatsNew.open || !a.settings.ChannelAsked || a.settings.UpdateChannel != tc.channel {
			t.Errorf("a first install of %s: board %v, channel %q", tc.version, a.whatsNew.open, a.settings.UpdateChannel)
		}
	}
	a := channelApp(t, "1.4.2")
	previewsHere = false
	a.settings.UpdateChannel = channelPreview
	a.noteVersion("1.4.2")
	if !a.whatsNew.open || a.settings.takesPreviews() || a.settings.ChannelAsked {
		t.Error("settles a channel where there are no previews")
	}
	mygo.Updater.SetPrereleases(false)
}

// Only a check the listener asked for, on the releases and from a preview,
// finds an older version.
func TestOnlyTheListenerGoesBack(t *testing.T) {
	for _, tc := range []struct {
		version, channel string
		auto, any        bool
	}{
		{"1.5.0-preview.3", "", false, true},
		{"1.5.0-preview.3", "", true, false},
		{"1.5.0-preview.3", channelPreview, false, false},
		{"1.4.2", "", false, false},
		{"1.4.2-test.1", "", false, false},
	} {
		a := channelApp(t, tc.version)
		a.settings.UpdateChannel = tc.channel
		asked := make(chan bool, 1)
		one, anyOne := checkUpdate, checkAnyUpdate
		checkUpdate = func(context.Context) (*mygo.Update, error) { asked <- false; return nil, nil }
		checkAnyUpdate = func(context.Context) (*mygo.Update, error) { asked <- true; return nil, nil }
		a.startCheck(tc.auto)
		select {
		case got := <-asked:
			if got != tc.any {
				t.Errorf("%+v: looked for any version %v", tc, got)
			}
		case <-time.After(2 * time.Second):
			t.Errorf("%+v: did not check", tc)
		}
		checkUpdate, checkAnyUpdate = one, anyOne
	}
}

// A release from before MyGo 1.0 has nothing this updater can check: the pane
// says to install it by hand, not to look at the network.
func TestGoingBackToAnOldRelease(t *testing.T) {
	old := fmt.Errorf("mygo: checking for updates: the manifest of 1.5.2 has no signature2: build it with this MyGo")
	gone := fmt.Errorf("mygo: checking for updates: %w", &statusError{url: "x", status: "404 Not Found", code: 404})
	for _, err := range []error{old, gone, errors.New("no answer")} {
		a := channelApp(t, "1.5.5-preview.5")
		a.whatsNew.open = false
		a.update.open = true
		a.checkedUpdates(nil, err)
		tt := ui.NewTester(a.view, 1200, 800)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		byHand := err == old || err == gone
		// The home page has a 重试 of its own.
		if tt.HasText("去下载") != byHand || tt.HasText("没能检查更新") == byHand {
			t.Errorf("%v: %q", err, tt.Texts())
		}
	}
}

// Going back keeps a copy of the settings first, and says which it is at
// the next launch.
func TestGoingBackKeepsSettings(t *testing.T) {
	a := channelApp(t, "1.5.0-preview.3")
	a.settings.Accent = "#123456"
	a.settings.save()
	done := make(chan struct{})
	real := installUpdate
	installUpdate = func(*mygo.Update, func(int64, int64)) error { close(done); return nil }
	defer func() { installUpdate = real }()
	a.update.up = &mygo.Update{Version: "1.4.2", Notes: "- 稳", Older: true}
	a.installUpdate()
	<-done
	kept := loadSettingsFrom(filepath.Join(filepath.Dir(a.settings.path), "settings-1.5.0-preview.3.json"))
	if kept.Accent != "#123456" {
		t.Errorf("kept accent %q", kept.Accent)
	}

	// Kept in files of now, the copy is of those: all of the settings.
	dir := t.TempDir()
	useRecords(t, dir)
	c := channelApp(t, "1.5.10-preview.2")
	c.settings.path = filepath.Join(dir, "settings.json")
	song := music.Ref{Source: "qq", ID: "abc"}
	c.settings.LyricShift = map[music.Ref]int{song: 500}
	if err := c.settings.save(); err != nil {
		t.Fatal(err)
	}
	if err := c.backupSettings("1.5.10-preview.2"); err != nil {
		t.Fatal(err)
	}
	now := store.Path(c.settings.path)
	if err := os.Rename(filepath.Join(filepath.Dir(now), "settings-1.5.10-preview.2.json"), now); err != nil {
		t.Fatal(err)
	}
	if got := loadSettingsFrom(c.settings.path).LyricShift[song]; got != 500 {
		t.Errorf("put back, the copy has the song's lyrics %d off", got)
	}
	store.Use("", store.Report{})

	a.settings.ChannelAsked = true
	a.settings.LastVersion = "1.5.0-preview.3"
	a.settings.UpdateNotes = &updateNotes{Version: "1.4.2", Notes: "- 稳", Back: true}
	a.noteVersion("1.4.2")
	if !a.whatsNew.open || !a.whatsNew.back {
		t.Errorf("back on the release: %+v", a.whatsNew)
	}

	// Settings that cannot be kept, as when the folder is gone, stop it.
	b := channelApp(t, "1.5.0-preview.3")
	b.settings.path = filepath.Join(t.TempDir(), "settings.json")
	if err := os.Mkdir(b.settings.path, 0o700); err != nil {
		t.Fatal(err)
	}
	b.update.up = &mygo.Update{Version: "1.4.2", Older: true}
	b.installUpdate()
	if b.update.downloading || b.update.err == "" {
		t.Errorf("went back without a copy: %+v", b.update)
	}
}

// The settings offer the channels, and a change drops what the other one
// had found.
func TestChannelSetting(t *testing.T) {
	a := channelApp(t, "1.4.2")
	a.settingsView.tab = settingsAbout
	a.update.up = &mygo.Update{Version: "1.4.3"}
	tt := ui.NewTester(func() {
		a.liveHere()
		a.settingsBody()
	}, 560, 3000)
	tt.Frame()
	if !tt.HasText("发布渠道") {
		t.Fatal("no channel in the settings")
	}
	if err := tt.Click("预览版"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.UpdateChannel != channelPreview || a.update.up != nil || a.update.checking {
		t.Errorf("channel %q, found %v, checking %v", a.settings.UpdateChannel, a.update.up, a.update.checking)
	}
	// Without the reminder too: a check the listener asks for needs it.
	a.settings.UpdateChecks = false
	a.redraw()
	tt.Frame()
	if !tt.HasText("发布渠道") {
		t.Error("gone with the reminder")
	}
	// Fixed for a run: a fresh view, as on a system without them.
	previewsHere = false
	tt = ui.NewTester(func() {
		a.liveHere()
		a.settingsBody()
	}, 560, 3000)
	tt.Frame()
	if tt.HasText("发布渠道") {
		t.Error("offered where there are no previews")
	}
	mygo.Updater.SetPrereleases(false)
}

// With NM_FRAMES set, saves the pane, going back, and the settings' row, in
// the light and the dark.
func TestChannelFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	for _, dark := range []bool{false, true} {
		name := map[bool]string{false: "light", true: "dark"}[dark]
		save := func(shot string, opaque bool, set func(a *app)) {
			a := channelApp(t, "1.5.0-preview.3")
			accentHome(a)
			a.settings.opaque = opaque
			set(a)
			tt := ui.NewTester(a.view, 1280, 820)
			tt.SetDark(dark)
			for range 4 {
				tt.Advance(time.Second)
				tt.Frame()
			}
			f, err := os.Create(filepath.Join(dir, shot+"-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
		save("channel-back", false, func(a *app) {
			a.update = updateState{open: true, checked: true, up: &mygo.Update{Version: "1.4.2", Older: true,
				Date: time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC), Notes: "- 听歌识曲可以用麦克风\n- 新增发布渠道"}}
		})
		save("channel-settings", false, func(a *app) {
			a.openSettingsAt(settingsAbout)
			a.settingsView.query = "更新"
		})
	}
}
