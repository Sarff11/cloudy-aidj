package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
)

type testPluginSecrets map[string][]byte

func (v testPluginSecrets) Get(k string) ([]byte, error) {
	if b, ok := v[k]; ok {
		return b, nil
	}
	return nil, mygo.ErrSecretNotFound
}

func (v testPluginSecrets) Set(k string, b []byte) error { v[k] = b; return nil }

func (v testPluginSecrets) Delete(k string) error { delete(v, k); return nil }

// Logging out of the plugin must not resurrect the old login on restart.
func TestPluginClaimOnce(t *testing.T) {
	v := testPluginSecrets{}
	old := func() ([]byte, error) { return v.Get("netease-session") }
	v["netease-session"] = []byte("MUSIC_U=sample")
	s := pluginSecrets{v}
	if err := claimSession(s, "target", old); err != nil || string(v["target"]) != "MUSIC_U=sample" {
		t.Fatal(err)
	}
	delete(v, "target")
	if err := claimSession(s, "target", old); err != nil || v["target"] != nil {
		t.Fatal("restored after logout", err)
	}
	v = testPluginSecrets{"netease-session": []byte("old"), "target": []byte("new")}
	if err := claimSession(pluginSecrets{v}, "target", old); err != nil || string(v["target"]) != "new" {
		t.Fatal("overwrote plugin login", err)
	}
}

// A login 1.x kept in its file (no keychain) is taken over,
// and a missing file is no login rather than an error.
func TestPluginClaimSessionFile(t *testing.T) {
	v := testPluginSecrets{}
	file := func() ([]byte, error) { return []byte("MUSIC_U=file"), nil }
	if err := claimSession(pluginSecrets{v}, "target", file); err != nil || string(v["target"]) != "MUSIC_U=file" {
		t.Fatal(err)
	}
	v = testPluginSecrets{}
	none := func() ([]byte, error) { return nil, os.ErrNotExist }
	if err := claimSession(pluginSecrets{v}, "target", none); err != nil || v["target"] != nil || v["cloudy-claimed-netease-v1"] == nil {
		t.Fatal("missing session file", err, v)
	}
}

type noKeychain struct{}

func (noKeychain) Get(string) ([]byte, error) { return nil, errors.ErrUnsupported }
func (noKeychain) Set(string, []byte) error   { return errors.ErrUnsupported }
func (noKeychain) Delete(string) error        { return errors.ErrUnsupported }

// Without a keychain, or in builds that keep secrets in files from the
// start, plugin secrets go to private files instead.
func TestPluginFileSecrets(t *testing.T) {
	v := testPluginSecrets{}
	for name, s := range map[string]fileSecrets{
		"no keychain": {noKeychain{}, t.TempDir(), false},
		"in file":     {pluginSecrets{v}, t.TempDir(), true},
	} {
		const key = "plugin:netease:session"
		if _, err := s.Get(key); !errors.Is(err, plugin.ErrSecretNotFound) {
			t.Fatal(name, "absent", err)
		}
		if err := s.Set(key, []byte("MUSIC_U=x")); err != nil {
			t.Fatal(name, err)
		}
		if b, err := s.Get(key); err != nil || string(b) != "MUSIC_U=x" {
			t.Fatal(name, "read back", string(b), err)
		}
		if err := s.Delete(key); err != nil {
			t.Fatal(name, err)
		}
		if err := s.Delete(key); !errors.Is(err, plugin.ErrSecretNotFound) {
			t.Fatal(name, "delete twice", err)
		}
	}
	if len(v) != 0 {
		t.Fatal("in-file build touched the keychain", v)
	}
	s := fileSecrets{pluginSecrets{v}, t.TempDir(), false}
	if err := s.Set("k", []byte("kept")); err != nil || string(v["k"]) != "kept" {
		t.Fatal("keychain not used", err)
	}
	if entries, _ := os.ReadDir(s.dir); len(entries) != 0 {
		t.Fatal("wrote a file beside a working keychain")
	}
}

// A matching ID or a signature on its own is insufficient to claim an account.
func TestPluginAccountGate(t *testing.T) {
	var m plugin.Manifest
	m.Cloudy.Claims = accountSource()
	info := music.Info{ID: accountSource(), Official: true}
	if !claimsNetEase(info, m) || claimsNetEase(info, plugin.Manifest{}) {
		t.Fatal("claim")
	}
	info.Official = false
	if claimsNetEase(info, m) {
		t.Fatal("unsigned")
	}
	info.ID, info.Official = "other", true
	if claimsNetEase(info, m) {
		t.Fatal("wrong source")
	}
}

func pluginFolder(t *testing.T, dir string) int64 {
	t.Helper()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	var size int64
	for name, s := range map[string]string{"plugin.json": `{"id":"netease","cloudy":{"claims":"netease","services":["secrets"]}}`, "index.js": "export function account(){return null}"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
		size += int64(len(s))
	}
	return size
}

// A dropped-in impostor never gets the account route or its cookie.
func TestPluginDiscoveryReserved(t *testing.T) {
	dir := t.TempDir()
	pluginFolder(t, filepath.Join(dir, accountSource()))
	v := testPluginSecrets{}
	h := plugin.Host{Sources: &music.Sources{}, Secrets: pluginSecrets{v}}
	installed, err := discoverPlugins(dir, t.TempDir(), h)
	if err != nil || installed[accountSource()] == nil {
		t.Fatal("discovery", err)
	}
	installed[accountSource()].Close()
	if src, err := h.Sources.Of(accountRef("")); err == nil || len(v) != 0 {
		t.Fatal("reserved route or keyring changed", src)
	}
}

// A broken chosen install must not send the user's next action to the built-in account.
func TestPluginBrokenAccount(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, accountSource()), 0700); err != nil {
		t.Fatal(err)
	}
	h := plugin.Host{Sources: &music.Sources{}}
	if _, err := discoverPlugins(dir, t.TempDir(), h); err == nil {
		t.Fatal("missing load error")
	}
	if _, err := h.Sources.Of(accountRef("")); !errors.Is(err, music.ErrNoSource) {
		t.Fatal(err)
	}
}

// An old dialog cannot approve a new package, and a failed trash keeps its files.
func TestPluginPendingIdentityAndTrash(t *testing.T) {
	dir, folder := t.TempDir(), t.TempDir()
	size := pluginFolder(t, folder)
	p, err := plugin.Open(folder, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Discard()
	a := &app{}
	a.plugins.installed = map[string]*plugin.Plugin{}
	a.plugins.pending = p
	if p.Size != size || a.confirmPlugin(&plugin.Pending{}, true) == nil || a.plugins.pending != p {
		t.Fatal("wrong proposal")
	}
	path := filepath.Join(dir, accountSource())
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("installed before confirmation")
	}
	if err := p.Install(dir); err != nil {
		t.Fatal(err)
	}
	loaded, err := plugin.Load(path, t.TempDir(), plugin.Host{})
	if err != nil {
		t.Fatal(err)
	}
	denied := errors.New("trash unavailable")
	if err := loaded.Remove(func(string) error { return denied }); !errors.Is(err, denied) {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(path, "plugin.json")); err != nil {
		t.Fatal(err)
	}
}

// Missing online sources still leave downloads addressable by their full reference.
func TestPluginMissingDownload(t *testing.T) {
	a := newTestApp()
	ref := neteaseRef(42)
	a.dl.files.Store(map[music.Ref][]string{ref: {"song.flac"}})
	if a.localFileFor(music.Track{Source: ref.Source, ID: ref.ID}) != "song.flac" || a.localFileFor(music.Track{Source: "other", ID: ref.ID}) != "" {
		t.Fatal("wrong local match")
	}
	a.playlistAnswered(a.accountGen, ref, nil, music.ErrNoSource)
	if a.plErr[ref] != "音源未安装" {
		t.Fatal(a.plErr[ref])
	}
}

// An isolated profile's plugins keep what they sign in with to themselves:
// each value is a copy, and a missing one is the plugin's not-found error.
func TestMemorySecrets(t *testing.T) {
	s := &memorySecrets{}
	if _, err := s.Get("cookies"); !errors.Is(err, plugin.ErrSecretNotFound) {
		t.Fatalf("empty store: %v", err)
	}
	v := []byte("a")
	if err := s.Set("cookies", v); err != nil {
		t.Fatal(err)
	}
	v[0] = 'b'
	if got, err := s.Get("cookies"); err != nil || string(got) != "a" {
		t.Fatalf("got %q, %v", got, err)
	}
	if err := s.Delete("cookies"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("cookies"); !errors.Is(err, plugin.ErrSecretNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

// Removing code keeps login by default. Explicit cleanup affects only this plugin.
func TestPluginClearLogin(t *testing.T) {
	dir, data := t.TempDir(), t.TempDir()
	pluginFolder(t, dir)
	secrets := testPluginSecrets{"other": []byte("keep")}
	p, err := plugin.Load(dir, data, plugin.Host{Secrets: secrets})
	if err != nil {
		t.Fatal(err)
	}
	key := p.SecretKey("session")
	secrets[key] = []byte("login")
	if err = p.SetSetting("theme", "light"); err != nil {
		t.Fatal(err)
	}
	if err = p.Remove(nil); err != nil {
		t.Fatal(err)
	}
	if string(secrets[key]) != "login" {
		t.Fatal("lost login on removal")
	}
	if err = p.ClearData(); err != nil {
		t.Fatal(err)
	}
	if len(secrets) != 1 || string(secrets["other"]) != "keep" {
		t.Fatal("wrong keys cleared")
	}
	if files, _ := filepath.Glob(filepath.Join(data, accountSource(), "*", "settings.json")); len(files) > 0 {
		t.Fatal("settings retained")
	}
}

// An absent source hides its slots without letting a drag overwrite them.
func TestUnavailableSideSlots(t *testing.T) {
	withSources(t)
	a := newTestApp()
	a.plugins.installed = map[string]*plugin.Plugin{}
	a.settings = defaultSettings()
	if a.missingPage(route{page: pageSearch}) == "" {
		t.Fatal("no installation route")
	}
	for _, it := range sideItems {
		want := it.id == "home" || it.id == "recent" || it.id == "downloads" || it.id == "local"
		if a.sideAvailable(it.id) != want {
			t.Errorf("unexpected availability of %s", it.id)
		}
	}
	a.sideReorder([]string{"recent", "downloads", "local", "home"})
	sources.Set(&accountStandIn{})
	// As in 1.x, FM plays signed out; the cloud is the account's.
	if !a.sideAvailable("charts") || !a.sideAvailable("fm") || a.sideAvailable("cloud") {
		t.Fatal("signed-out capabilities")
	}
	a.profile = &music.Account{ID: "1"}
	if !a.sideAvailable("cloud") || a.settings.sideOrder()[1] != "fm" {
		t.Fatal("lost personal sidebar slots")
	}
}
