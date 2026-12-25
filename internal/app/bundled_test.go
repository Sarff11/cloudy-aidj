package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
)

// A first launch, and one after an update from 1.x, has the NetEase plugin
// Cloudy carries, taking the account, 1.x's login and its updates from where
// it is released.
func TestBundledNetEase(t *testing.T) {
	old := legacySession
	legacySession = func() ([]byte, error) { return []byte("1.x's login"), nil }
	t.Cleanup(func() { legacySession = old })
	for name, c := range map[string]struct {
		offered bool
		secrets testPluginSecrets
	}{
		"first launch, or 1.x's":    {false, testPluginSecrets{}},
		"declined in a preview":     {true, testPluginSecrets{}},
		"a test build had a plugin": {false, testPluginSecrets{claimedMarker: []byte("1")}},
	} {
		t.Run(name, func(t *testing.T) {
			dir, secrets := t.TempDir(), c.secrets
			_, claimed := secrets[claimedMarker]
			h := plugin.Host{Sources: &music.Sources{}, Secrets: pluginSecrets{secrets}}
			seen, err := settleNetEase(dir, h.Secrets, false, c.offered)
			if err != nil || !seen {
				t.Fatal("not installed", seen, err)
			}
			installed, err := discoverPlugins(dir, t.TempDir(), h)
			if err != nil {
				t.Fatal(err)
			}
			p := installed[music.NetEase]
			if p == nil || !officialOrigin(p) {
				t.Fatal("not the official plugin, or without its updates")
			}
			defer p.Close()
			if src, err := h.Sources.Of(music.Ref{Source: music.NetEase}); err != nil || src != p {
				t.Fatal("it does not take the account", err)
			}
			if !claimed && string(secrets[p.SecretKey("session")]) != "1.x's login" {
				t.Fatal("it does not take 1.x's login over")
			}
		})
	}
}

// The plugin Cloudy carries replaces an earlier version of itself alone: the
// same, a later one, and one from elsewhere stay as they are.
func TestBundledNetEaseReplaces(t *testing.T) {
	bundled := installedNetEase(t, t.TempDir())
	for _, c := range []struct {
		version, repo string
		replaced      bool
	}{
		{"0.0.9", netEaseRepo, true},
		{bundled, netEaseRepo, false},
		{"99.0.0", netEaseRepo, false},
		{"99.0.0-beta", netEaseRepo, false},
		{"0.0.9", "someone/else", false},
		{"0.0.9", "", false}, // from this machine
	} {
		dir := t.TempDir()
		installedNetEase(t, dir)
		target := filepath.Join(dir, music.NetEase)
		mark := filepath.Join(target, "as it was")
		for path, v := range map[string]any{
			filepath.Join(target, ".origin.json"): plugin.Origin{Repo: c.repo, Version: c.version, Tag: "v" + c.version},
			filepath.Join(target, "plugin.json"):  map[string]string{"id": music.NetEase, "version": c.version},
			mark:                                  "",
		} {
			b, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, b, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := settleNetEase(dir, testPluginSecrets{}, true, false); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(mark); os.IsNotExist(err) != c.replaced {
			t.Errorf("%s from %q: replaced %v", c.version, c.repo, !c.replaced)
		}
	}
}

// The plugin the listener removed stays away, also removed in a preview that
// did not note it had been there.
func TestBundledNetEaseRemoved(t *testing.T) {
	for name, c := range map[string]struct {
		seen    bool
		secrets testPluginSecrets
	}{
		"noted":        {true, testPluginSecrets{}},
		"in a preview": {false, testPluginSecrets{claimedMarker: []byte("1")}},
	} {
		dir := t.TempDir()
		seen, err := settleNetEase(dir, pluginSecrets{c.secrets}, c.seen, !c.seen)
		if err != nil || !seen {
			t.Errorf("%s: seen %v, %v", name, seen, err)
		}
		if _, err := os.Stat(filepath.Join(dir, music.NetEase)); !os.IsNotExist(err) {
			t.Errorf("%s: installed again", name)
		}
	}
}

// A release says nothing of plugins, so it brings back the plugin removed in
// a preview; beside another plugin, whose page can remove it, it does not.
func TestBundledNetEaseBackInRelease(t *testing.T) {
	runsVersion(t, "1.5.5")
	for _, other := range []bool{false, true} {
		dir := t.TempDir()
		if other {
			if err := os.MkdirAll(filepath.Join(dir, "qq"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "qq", "plugin.json"), []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := settleNetEase(dir, testPluginSecrets{}, true, true); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, music.NetEase)); (err == nil) == other {
			t.Errorf("another plugin %v: installed %v", other, err == nil)
		}
	}
}

// installedNetEase installs the plugin Cloudy carries in dir, and says its
// version.
func installedNetEase(t *testing.T, dir string) string {
	t.Helper()
	if _, err := settleNetEase(dir, testPluginSecrets{}, false, false); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, music.NetEase, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m plugin.Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m.Version
}
