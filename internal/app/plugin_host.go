package app

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
	"github.com/nya-owo/cloudy/internal/sessionfile"
)

type pluginSecrets struct{ plugin.Secrets }

// systemSecrets is the system's keyring (mygo.Secrets) as plugins take it.
type systemSecrets struct{}

func (systemSecrets) Get(key string) ([]byte, error) { return mygo.Secrets.Get(key) }
func (systemSecrets) Set(key string, v []byte) error { return mygo.Secrets.Set(key, v) }
func (systemSecrets) Delete(key string) error        { return mygo.Secrets.Delete(key) }

func (s pluginSecrets) Get(key string) ([]byte, error) {
	b, err := s.Secrets.Get(key)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return nil, plugin.ErrSecretNotFound
	}
	return b, err
}

func (s pluginSecrets) Delete(key string) error {
	err := s.Secrets.Delete(key)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return plugin.ErrSecretNotFound
	}
	return err
}

// memorySecrets keeps an isolated profile's plugin secrets until it quits,
// out of the OS keyring the listener's own Cloudy uses.
type memorySecrets struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (s *memorySecrets) Get(key string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if b, ok := s.m[key]; ok {
		return slices.Clone(b), nil
	}
	return nil, plugin.ErrSecretNotFound
}

func (s *memorySecrets) Set(key string, v []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string][]byte{}
	}
	s.m[key] = slices.Clone(v)
	return nil
}

func (s *memorySecrets) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.m[key]; !ok {
		return plugin.ErrSecretNotFound
	}
	delete(s.m, key)
	return nil
}

// fileSecrets keeps plugin secrets in files under dir where the built-in
// NetEase kept its session in a file: on a Linux desktop without a
// keychain, and from the start in builds the keychain would keep asking
// about after every update (inFile).
type fileSecrets struct {
	plugin.Secrets
	dir    string
	inFile bool
}

func (s fileSecrets) path(key string) string {
	return filepath.Join(s.dir, hex.EncodeToString([]byte(key)))
}

func (s fileSecrets) Get(key string) ([]byte, error) {
	if !s.inFile {
		b, err := s.Secrets.Get(key)
		if !errors.Is(err, errors.ErrUnsupported) {
			return b, err
		}
	}
	b, err := os.ReadFile(s.path(key))
	if errors.Is(err, os.ErrNotExist) {
		return nil, plugin.ErrSecretNotFound
	}
	return b, err
}

func (s fileSecrets) Set(key string, v []byte) error {
	if !s.inFile {
		if err := s.Secrets.Set(key, v); !errors.Is(err, errors.ErrUnsupported) {
			return err
		}
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(s.path(key), v, 0o600)
}

func (s fileSecrets) Delete(key string) error {
	if !s.inFile {
		if err := s.Secrets.Delete(key); !errors.Is(err, errors.ErrUnsupported) {
			return err
		}
	}
	err := os.Remove(s.path(key))
	if errors.Is(err, os.ErrNotExist) {
		return plugin.ErrSecretNotFound
	}
	return err
}

// legacySession is the login Cloudy 1.x kept, for the official plugin to
// claim; tests swap it.
var legacySession = readLegacySession

// sessionInFile reports whether this build keeps secrets in a file from the
// start, as 1.x kept its login: development builds, and macOS builds without
// a certificate signature (sessionfile).
func sessionInFile() bool { return mygo.IsDev() || sessionfile.Preferred() }

// readLegacySession reads 1.x's login where it kept it: the keychain, or the
// file "session" beside the settings where there was none to keep it in.
func readLegacySession() ([]byte, error) {
	// An isolated profile shares the keychain with the listener's Cloudy:
	// it reads only a session file of its own.
	if !sessionInFile() && !isolatedProfile {
		b, err := mygo.Secrets.Get("netease-session")
		if !errors.Is(err, errors.ErrUnsupported) {
			return b, err
		}
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(dir, "session"))
}

// Keep the original for preview rollback. A separate marker survives plugin logout.
func claimSession(s plugin.Secrets, key string, legacy func() ([]byte, error)) error {
	if _, err := s.Get(claimedMarker); !errors.Is(err, plugin.ErrSecretNotFound) {
		return err
	}
	if _, err := s.Get(key); errors.Is(err, plugin.ErrSecretNotFound) {
		b, err := legacy()
		if err != nil && !errors.Is(err, mygo.ErrSecretNotFound) && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if len(b) > 0 {
			if err = s.Set(key, b); err != nil {
				return err
			}
		}
	} else if err != nil {
		return err
	}
	return s.Set(claimedMarker, []byte("1"))
}

// claimedMarker is the secret that says the official plugin has taken 1.x's
// login over.
const claimedMarker = "cloudy-claimed-netease-v1"

type pluginManager struct {
	dir, data  string
	host       plugin.Host
	installed  map[string]*plugin.Plugin
	updates    map[string]*plugin.Release
	pending    *plugin.Pending
	busy       bool
	autoUpdate bool
	checked    time.Time // when they were last looked for updates
	err        error
	link       string
	onEvent    func(string, string, json.RawMessage)
	snapshot   atomic.Value
	stop       chan struct{}
	// writes are the settings waiting to be kept; writing says the first is
	// with its plugin.
	writes  []pluginWrite
	writing bool
	// mainSettled says the main source was settled with the plugins known;
	// mainSwitching, that its account is being read, after a switch.
	mainSettled, mainSwitching bool
}

func claimsNetEase(info music.Info, m plugin.Manifest) bool {
	return info.ID == music.NetEase && info.Official && m.Cloudy.Claims == music.NetEase
}

// claimAccount lets p take NetEase's route: only the official plugin may,
// and one that keeps secrets claims 1.x's login first, at its first load.
func claimAccount(h plugin.Host, p *plugin.Plugin) error {
	if !claimsNetEase(p.Info(), p.Manifest()) {
		return errReservedSource
	}
	if !slices.Contains(p.Manifest().Cloudy.Services, "secrets") {
		return nil
	}
	if h.Secrets == nil {
		return music.ErrUnsupported
	}
	return claimSession(h.Secrets, p.SecretKey("session"), legacySession)
}

func (a *app) startPlugins() {
	m := &a.plugins
	a.sessionWaits = !a.restored
	root, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		m.err = err
		a.bootAccount()
		return
	}
	m.dir = filepath.Join(root, "plugins", "installed")
	m.data = filepath.Join(root, "plugins", "data")
	m.updates = make(map[string]*plugin.Release)
	m.onEvent = a.pluginEvent

	m.busy = true
	for _, arg := range os.Args[1:] {
		a.pluginLink(arg)
	}

	plugin.SetAppVersion(appVersion())
	plugin.SetOpenURL(openURL)
	plugin.SetWebSignIn(a.pluginWebSignIn)
	m.host = plugin.Host{Sources: sources,
		Secrets:     fileSecrets{pluginSecrets{systemSecrets{}}, filepath.Join(root, "plugins", "secrets"), sessionInFile()},
		PlayerState: func() plugin.PlayerState { s, _ := m.snapshot.Load().(plugin.PlayerState); return s },
		Emit: func(id, topic string, b json.RawMessage) {
			a.post(func() {
				if m.onEvent != nil && m.installed[id] != nil {
					m.onEvent(id, topic, b)
				}
			})
		}}
	if isolatedProfile {
		// The profile has its own plugin directories but shares the OS
		// keyring, so its plugins keep secrets in memory: a test of the
		// plugin route never reaches the listener's account.
		m.host.Secrets = &memorySecrets{}
		plugin.SetWebSignIn(func(plugin.WebSignIn) (string, error) { return "", music.ErrUnsupported })
		plugin.SetOpenURL(func(string) error { return music.ErrUnsupported })
	}
	a.homeLoading = true
	a.publishSourceStates() // for the worker, which loads them as they are
	seen, offered := a.settings.NetEaseSeen, a.settings.NetEaseOffered
	go func() {
		seen, err := settleNetEase(m.dir, m.host.Secrets, seen, offered)
		if err != nil {
			log.Printf("plugin: the NetEase plugin Cloudy carries: %v", err)
		}
		installed, err := discoverPlugins(m.dir, m.data, m.host)
		a.post(func() {
			m.installed, m.err, m.busy = installed, err, false
			if seen {
				a.netEaseSeen()
			}
			// NetEase's route is the official plugin's alone; installed
			// now, it takes over 1.x's login as it would at startup.
			m.host.Register = a.registerPlugin
			a.publishSourceStates()
			a.offerNetEase()
			a.refreshPluginPlayer()
			a.bootAccount()
			a.consumePluginLink()
			if !isolatedProfile {
				a.checkInstalledPlugins()
			}
		})
	}()
}

// bootAccount loads the home page once the account's source is known. An
// isolated profile starts signed out, whoever is signed in to the listener's
// Cloudy; asked before, its home page would find no source when a plugin is
// to take NetEase over.
func (a *app) bootAccount() {
	if isolatedProfile {
		a.signedIn(nil)
		return
	}
	a.boot()
}

// registerPlugin says whether a plugin loaded after startup is a source:
// one the listener has on, and NetEase's only as it takes the account.
func (a *app) registerPlugin(p *plugin.Plugin) bool {
	id := p.Info().ID
	if sourceStateOf(id) != stateOn {
		return false
	}
	return id != music.NetEase || claimAccount(a.plugins.host, p) == nil
}

func pluginActive(p *plugin.Plugin) bool {
	src, _ := sources.Of(music.Ref{Source: p.Info().ID})
	return src == p
}

func discoverPlugins(dir, data string, h plugin.Host) (map[string]*plugin.Plugin, error) {
	var issue error
	installed := map[string]*plugin.Plugin{}
	h.Register = func(p *plugin.Plugin) bool {
		info := p.Info()
		if installed[info.ID] != nil || sourceStateOf(info.ID) != stateOn {
			return false
		}
		if info.ID == music.NetEase {
			if err := claimAccount(h, p); err != nil {
				if err != errReservedSource {
					issue = err
				}
				return false
			}
		}
		installed[info.ID] = p
		return true
	}
	for _, p := range plugin.Discover(dir, data, h) {
		id := p.Info().ID
		if prev := installed[id]; prev != nil && prev != p {
			p.Close()
			continue
		}
		installed[id] = p
	}
	// A broken installed plugin must not silently redirect account operations.
	if installed[music.NetEase] == nil {
		if _, err := os.Stat(filepath.Join(dir, music.NetEase)); err == nil {
			return installed, errors.New("网易云插件加载失败")
		}
	}
	return installed, issue
}

func (a *app) publishPlayer() {
	s := plugin.PlayerState{Playing: a.pl.Playing(), PositionMS: a.pl.Position().Milliseconds()}
	if t := a.pl.Current(); t != nil {
		s.Track = t.Ref()
	}
	a.plugins.snapshot.Store(s)
}

func (a *app) refreshPluginPlayer() {
	for _, p := range a.plugins.installed {
		if pluginActive(p) && slices.Contains(p.Manifest().Cloudy.Services, "playerState") {
			if a.plugins.stop == nil {
				a.plugins.stop = make(chan struct{})
				a.publishPlayer()
				go a.watchPluginPlayer(a.plugins.stop)
			}
			return
		}
	}
	if a.plugins.stop != nil {
		close(a.plugins.stop)
		a.plugins.stop = nil
	}
}

func (a *app) watchPluginPlayer(stop <-chan struct{}) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			mygo.RunOnMain(a.publishPlayer)
		}
	}
}

func (m *pluginManager) close() {
	if m.stop != nil {
		close(m.stop)
	}
	for _, p := range m.installed {
		p.Close()
	}
	if m.pending != nil {
		go m.pending.Discard()
	}
}
