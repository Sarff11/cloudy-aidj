// Ported from egoist/mygo-music, internal/plugin/plugin.go (AGPL-3.0).
// Package plugin runs sources as JavaScript or TypeScript, in isolated
// runtimes inside the app. A plugin is a directory with a plugin.json:
//
//	{
//	  "id": "example", "name": "Example", "main": "index.js", "playback": "stream",
//	  "minAppVersion": "0.1.8",
//	  "permissions": {"network": ["api.example.com"], "process": ["bin/helper-*", "ffmpeg"]}
//	}
//
// and one module that exports a function for each thing it does, by the names
// of music.Source's, such as search or playlist. Each gets one object of
// parameters, and answers a value or a promise of one. What it doesn't export,
// it doesn't do. A plugin that throws an error with a code of signIn, setup,
// unavailable or unsupported says that of what was asked.
//
// A plugin reaches nothing but the JavaScript standard library, timers and the
// host global, unless it asks: fetch reaches the hosts its network permission
// names, and host.spawn, for those with the process permission that the
// listener granted, starts the programs it names, which can do anything the
// listener can.
package plugin

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MoeForge/moejs"
	"github.com/MoeForge/moejs/eventloop"
	"github.com/MoeForge/moejs/webapi"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/store"
)

const (
	// Signing in waits for the listener, in their browser.
	signInTimeout = 5 * time.Minute
	// settingTimeout is how long the plugin has to look at a setting.
	settingTimeout = 30 * time.Second
	// memoryLimit is what one runtime may keep. Passing it restarts the plugin.
	memoryLimit = 256 << 20
)

// Permissions are what a plugin asks for beyond its own sandbox.
type Permissions struct {
	// Network lists the hosts fetch can reach, *.example.com for those below
	// it, {setting:key} for those the listener names in a setting, and * for
	// any.
	Network []string `json:"network,omitempty"`
	// Process lists the programs it may start, once the listener granted it.
	Process Programs `json:"process,omitempty"`
}

// Programs are what a plugin may start: each a path from its directory or
// absolute, such as bin/helper-*, or a name looked up on PATH, such as ffmpeg,
// and * for any. A pattern matches as filepath.Match does, so * doesn't cross
// a directory. true is short for any, from before programs were named.
type Programs []string

func (ps *Programs) UnmarshalJSON(b []byte) error {
	var all bool
	if err := json.Unmarshal(b, &all); err == nil {
		*ps = nil
		if all {
			*ps = Programs{"*"}
		}
		return nil
	}
	var names []string
	if err := json.Unmarshal(b, &names); err != nil {
		return errors.New("process is a list of programs, or true for any")
	}
	*ps = names
	return nil
}

// Any reports whether it may start any program.
func (ps Programs) Any() bool { return slices.Contains(ps, "*") }

// Allows reports whether command, as host.spawn has it after resolving a path
// from dir, is one of the programs. A path only matches a path, and a name a
// name, so a program that's somewhere else, but called the same, isn't one.
func (ps Programs) Allows(dir, command string) bool {
	bare := !strings.ContainsAny(command, `/\`)
	if !bare {
		command = filepath.Clean(command)
	}
	for _, pattern := range ps {
		if pattern == "*" {
			return true
		}
		pattern = filepath.FromSlash(pattern)
		if strings.ContainsAny(pattern, `/\`) != !bare {
			continue
		}
		if !bare && !filepath.IsAbs(pattern) {
			pattern = filepath.Join(dir, pattern)
		}
		name := command
		if runtime.GOOS == "windows" {
			// Names and paths there are any case, and a program needn't say .exe.
			pattern, name = strings.ToLower(pattern), strings.ToLower(name)
			if bare && filepath.Ext(pattern) == "" {
				name = strings.TrimSuffix(name, ".exe")
			}
		}
		if ok, _ := filepath.Match(pattern, name); ok {
			return true
		}
	}
	return false
}

type Setting struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Help  string `json:"help,omitempty"`
	// Link is where to get the value.
	Link string `json:"link,omitempty"`
	// Type is text (also the default), password, boolean, select, file or
	// action. Unknown types remain editable as text, so older and newer
	// manifests can coexist. Values are still strings: boolean writes
	// "true"/"false"; select writes an option's Value; file writes the file's
	// name (SetFile); action has none (Act). No defaults or migrations are
	// applied to storage.
	Type    string          `json:"type,omitempty"`
	Options []SettingOption `json:"options,omitempty"`
	// Accept are the files a file setting is for, such as .js.
	Accept []string `json:"accept,omitempty"`
	// Button is what an action's button says.
	Button string `json:"button,omitempty"`
	// Page is the page of Cloudy's settings it shows on, under the
	// plugin's name: playback, nowPlaying, lyrics, appearance, home,
	// storage or shortcuts. Without one, or one Cloudy doesn't have, it
	// shows on the plugin's own page.
	Page string `json:"page,omitempty"`
}
type SettingOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}
type NavItem struct {
	Title string `json:"title"`
	Page  string `json:"page,omitempty"`
	// Builtin is home, liked, savedAlbums, stations or shows. One the source
	// can't do doesn't show.
	Builtin string `json:"builtin,omitempty"`
	// Icon names one of the app's: home, note, album, artist, playlist, radio,
	// podcast, chart, calendar, heart, search or star.
	Icon string `json:"icon,omitempty"`
}
type Cloudy struct {
	API        int             `json:"api"`
	MinVersion string          `json:"minVersion"`
	Extensions map[string]int  `json:"extensions"`
	Qualities  []music.Quality `json:"qualities"`
	Services   []string        `json:"services"`
	Claims     string          `json:"claims"`
	// SignInMethods are the ways to sign in the listener chooses from in the
	// login window, such as with QQ or with WeChat.
	SignInMethods []SignInMethod `json:"signInMethods"`
}

// SignInMethod is one way to sign in: signIn is told its ID, as method.
type SignInMethod struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Manifest is a plugin's plugin.json.
type Manifest struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Version    string    `json:"version"`
	Playback   string    `json:"playback"`
	Settings   []Setting `json:"settings"`
	Navigation []NavItem `json:"navigation"`
	Cloudy     Cloudy    `json:"cloudy"`
	Main       string    `json:"main,omitempty"`
	// Icon is a picture of the plugin in its folder, PNG, JPEG or WebP, which
	// the Plugins page shows: square, at least 120 pixels across.
	Icon string `json:"icon,omitempty"`
	// Color is the source's color, #rrggbb, which the login window takes
	// on as the source is picked, and its account's marks are drawn in.
	// With none they are a quiet grey.
	Color string `json:"color,omitempty"`
	// MinAppVersion is the oldest version of the app the plugin works with,
	// such as 0.1.8. An older one won't install it, or load it.
	MinAppVersion  string           `json:"minAppVersion,omitempty"`
	Permissions    Permissions      `json:"permissions"`
	RequestHeaders []RequestHeaders `json:"requestHeaders,omitempty"`
}

// appVersion is the app's version, which the app sets. With none, as when
// it's built for development, any plugin loads.
var appVersion string

// SetAppVersion says which version of the app this is.
func SetAppVersion(v string) { appVersion = v }

// NeedsNewerApp is why a plugin doesn't load: it works with a newer version of
// the app than this.
type NeedsNewerApp struct {
	Plugin  string // its name
	Version string // the oldest version it works with
}

func (e *NeedsNewerApp) Error() string {
	return fmt.Sprintf("%s needs Cloudy %s or later", e.Plugin, e.Version)
}

// Plugin is a music.Source in JavaScript. It starts on first use, and again on
// the next use after it got stuck.
type Plugin struct {
	manifest     Manifest
	dir          string // where plugin.json is
	repo         string
	localInstall string
	data         string // the plugin's own data, and ours about it
	mod          *moejs.Module
	exports      map[string]bool
	locales      map[string]map[string]string // by language, the English to what it is in it

	host           Host
	official       bool
	ext            music.Ext
	groups         map[string]int
	writes         chan struct{}
	slots          chan struct{}
	transfers      chan struct{} // uploads, so a long one holds up no other write
	roomWrites     chan struct{} // listen together, so heartbeats wait for no other write
	fingerprints   chan struct{} // one recognition clip at a time
	actions        chan struct{} // a speed test holds up no like
	playback       chan struct{}
	secretMu       sync.Mutex
	mu             sync.Mutex // guards what follows
	settings       map[string]string
	storage        map[string]json.RawMessage
	granted        bool // the listener let it start programs
	vm             *vm
	closed         bool
	starting       sync.Mutex
	shutdown       sync.WaitGroup
	signInCancel   context.CancelFunc
	events         chan event
	flights        map[string]*flight
	life           context.Context
	stop           context.CancelFunc
	account        context.Context // what calls for the account run under, ended when it changes
	cancelAccount  context.CancelFunc
	accountChanges int    // sign-ins and sign-outs under way
	accountGen     uint64 // counts the changes, so no flight outlives one
}

// Load reads and compiles the plugin in dir, keeping its data in dataDir,
// without running it. If Host.Sources is set, it also registers the plugin.
func Load(dir, dataDir string, h Host) (*Plugin, error) {
	p, err := load(dir, dataDir, verified(dir), h)
	if err == nil && p.host.Sources != nil && (h.Register == nil || h.Register(p)) {
		p.host.Sources.Set(p)
	}
	return p, err
}

func load(dir, dataDir string, official bool, h Host) (*Plugin, error) {
	b, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	if !music.ValidSource(m.ID) || m.ID == music.Local || strings.ContainsAny(m.ID[:1], "._-") || strings.HasSuffix(m.ID, ".") || !filepath.IsLocal(m.ID) {
		return nil, fmt.Errorf("%s: invalid plugin id %q", dir, m.ID)
	}
	if m.Name == "" {
		m.Name = m.ID
	}
	if m.Playback == "" {
		m.Playback = "stream"
	}
	if m.Main == "" {
		m.Main = "index.js"
	}
	for i := range m.Settings {
		m.Settings[i].Link = webAddress(m.Settings[i].Link)
	}
	if m.Cloudy.API > 1 {
		return nil, fmt.Errorf("unknown cloudy api %d", m.Cloudy.API)
	}
	if m.Cloudy.Claims != "" && !official {
		log.Printf("plugin %s: ignoring claims on an unofficial plugin", m.ID)
		m.Cloudy.Claims = ""
	}
	for _, minVersion := range []string{m.MinAppVersion, m.Cloudy.MinVersion} {
		if minVersion == "" {
			continue
		}
		if _, ok := versionNumbers(minVersion); !ok {
			return nil, fmt.Errorf("%s: minAppVersion isn't a version such as 0.1.8: %q", dir, minVersion)
		}
		if _, ok := versionNumbers(appVersion); ok && IsNewer(minVersion, appVersion) {
			return nil, &NeedsNewerApp{Plugin: m.Name, Version: minVersion}
		}
	}
	if err := checkNetwork(&m); err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	if err := checkRequestHeaders(&m); err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	if !filepath.IsLocal(m.Main) {
		return nil, fmt.Errorf("%s: main must be a file in the plugin's folder: %q", dir, m.Main)
	}
	source, err := os.ReadFile(filepath.Join(dir, m.Main))
	if err != nil {
		return nil, err
	}
	compile := moejs.Compile
	if strings.HasSuffix(m.Main, ".ts") {
		compile = moejs.CompileTS
	}
	mod, err := compile(m.Main, string(source))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	// Reinstalling the same ID from a different owner must not expose even
	// the previous owner's settings or process grant.
	var origin Origin
	readJSON(filepath.Join(dir, originFile), &origin)
	// Keep the previous keyring prefix when upgrading. Never choose a
	// namespace by the outcome of today's signature check.
	owner := fmt.Sprintf("%x", sha256.Sum256([]byte("false:"+origin.Repo)))
	legacy := fmt.Sprintf("%x", sha256.Sum256([]byte("true:"+origin.Repo)))
	if _, err := os.Stat(filepath.Join(dataDir, m.ID, legacy)); err == nil {
		owner = legacy
	}
	p := &Plugin{host: h,
		manifest:     m,
		official:     official,
		writes:       make(chan struct{}, 1),
		slots:        make(chan struct{}, 4),
		transfers:    make(chan struct{}, 1),
		roomWrites:   make(chan struct{}, 1),
		fingerprints: make(chan struct{}, 1),
		actions:      make(chan struct{}, 1),
		playback:     make(chan struct{}, 1),
		flights:      map[string]*flight{},
		dir:          dir,
		repo:         origin.Repo,
		localInstall: origin.LocalInstall,
		data:         filepath.Join(dataDir, m.ID, owner),
		mod:          mod,
		exports:      map[string]bool{},
		settings:     map[string]string{},
		storage:      map[string]json.RawMessage{},
	}
	p.initGroups()

	p.life, p.stop = context.WithCancel(context.Background())
	p.account, p.cancelAccount = context.WithCancel(p.life)
	for _, name := range mod.Exports() {
		p.exports[name] = true
	}
	if p.locales, err = readLocales(dir); err != nil {
		return nil, err
	}
	// One that cannot be read now is not written over later.
	if store.ReadJSON(filepath.Join(p.data, "settings.json"), &p.settings) != nil || p.settings == nil {
		p.settings = map[string]string{}
	}
	if store.ReadJSON(filepath.Join(p.data, "storage.json"), &p.storage) != nil || p.storage == nil {
		p.storage = map[string]json.RawMessage{}
	}
	p.checkGrant()
	if h.Emit != nil && slices.Contains(m.Cloudy.Services, "emit") {
		p.events = make(chan event, 64)
		go func() {
			for e := range p.events {
				h.Emit(m.ID, e.topic, e.data)
			}
		}()
	}
	return p, nil
}

func (p *Plugin) language() string {
	if p.host.Language != nil {
		return p.host.Language()
	}
	return "zh-CN"
}

func readLocales(dir string) (map[string]map[string]string, error) {
	locales := map[string]map[string]string{}
	entries, err := os.ReadDir(filepath.Join(dir, "locales"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		code, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok {
			continue
		}
		path := filepath.Join(dir, "locales", e.Name())
		b, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var texts map[string]string
		if err := json.Unmarshal(b, &texts); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		locales[code] = texts
	}
	return locales, nil
}

// t is the text in the listener's language, if the plugin translated it.
func (p *Plugin) t(text string) string {
	if tr := p.locales[p.language()][text]; tr != "" {
		return tr
	}
	return text
}

func readJSON(path string, into any) {
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, into)
	}
}

// writeJSON replaces the file whole, so that a crash leaves the last one.
func (p *Plugin) writeJSON(name string, v any) error {
	return store.WriteJSON(filepath.Join(p.data, name), v)
}

// Discover loads every plugin in the directories of dir. One that doesn't load
// is logged and left out: it shouldn't take the others with it.
func Discover(dir, dataDir string, h Host) []*Plugin {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var plugins []*Plugin
	for _, e := range entries {
		// A dot is what's on its way in, or anything else that's no plugin.
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		p, err := Load(filepath.Join(dir, e.Name()), dataDir, h)
		if err != nil {
			log.Printf("plugin: %v", err)
			continue
		}
		plugins = append(plugins, p)
	}
	return plugins
}

// Permissions are what plugin.json asks for.
func (p *Plugin) Permissions() Permissions { return p.manifest.Permissions }

// Granted reports whether the listener let the plugin start its programs.
func (p *Plugin) Granted() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.granted
}

// Grant lets the plugin start programs, or stops it from doing so, keeping the
// choice. The plugin starts over for it: what it can reach depends on it, and
// taking it back ends the programs it started.
func (p *Plugin) Grant(on bool) error {
	var approved processGrant
	if on && len(p.manifest.Permissions.Process) > 0 {
		digest, err := p.processDigest()
		if err != nil {
			return err
		}
		approved = processGrant{Programs: p.manifest.Permissions.Process, Digest: digest}
	}
	p.mu.Lock()
	err := p.writeJSON("granted.json", approved)
	if err == nil {
		p.granted = approved.Digest != ""
	}
	p.mu.Unlock()
	if err == nil {
		p.reset(nil, false)
	}
	return err
}

// vm is a running plugin: only its loop's goroutine touches the runtime.
type vm struct {
	rt     *moejs.Runtime
	loop   *eventloop.Loop
	api    *webapi.API
	helper moejs.Value // calls an export and reports how it went

	uploads   map[string]*uploadFile
	inFlight  int
	stopped   chan struct{}
	prompt    *loginPrompt
	hostDepth atomic.Int32

	mu       sync.Mutex // guards what follows
	programs map[*program]bool
	closed   bool
}

func (v *vm) close() {
	v.mu.Lock()
	v.closed = true
	v.mu.Unlock()
	v.killPrograms()
	v.api.Close()
	v.loop.Terminate()
}

// helperBody calls fn, whether it's sync or async, and says how it went
// through ok or bad. An error's code is read here, as Go only sees its message
// through the exception of what throws.
const helperBody = `
const fail = (e) => {
  const isObject = e !== null && typeof e === "object";
  const code = String((isObject && e.code) || "");
  bad(code, isObject ? String(e.message || "") : String(e));
};
try {
  const controller = new AbortController();
  Object.defineProperty(arg, "signal", {value: controller.signal});
  Promise.resolve(fn(arg)).then((r) => ok(r === undefined ? null : r), fail);
  return () => controller.abort();
} catch (e) {
  fail(e);
}`

var helperScript = func() *moejs.Script {
	s, err := moejs.CompileFunction("host-call", "fn, arg, ok, bad", helperBody, moejs.FunctionOptions{})
	if err != nil {
		panic(err)
	}
	return s
}()

func (p *Plugin) start(ctx context.Context) (*vm, error) {
	// host.dataDir is there for the plugin to use, and for programs it starts.
	if err := os.MkdirAll(p.data, 0o700); err != nil {
		return nil, err
	}
	rt := moejs.NewRuntime(moejs.Options{MemoryLimit: memoryLimit})
	stopped := make(chan struct{})
	loop, err := eventloop.New(rt, eventloop.Options{
		OnError: func(err error) { log.Printf("plugin %s: %v", p.manifest.ID, err) },
	})
	if err != nil {
		return nil, err
	}
	p.mu.Lock()
	web := p.webOptions()
	p.mu.Unlock()
	api, err := webapi.Install(loop, web)
	if err != nil {
		return nil, err
	}
	v := &vm{stopped: stopped, uploads: map[string]*uploadFile{}, rt: rt, loop: loop, api: api, programs: map[*program]bool{}}
	fail := func(err error) (*vm, error) {
		v.killPrograms()
		api.Close()
		return nil, err
	}
	if err := p.installHost(v); err != nil {
		return fail(err)
	}
	if v.helper, err = rt.RunScript(helperScript); err != nil {
		return fail(err)
	}
	// A top level that awaits something finishes once the loop runs.
	timer := time.NewTicker(hangLimit)
	loaded := make(chan struct{})
	go func() {
		for {
			select {
			case <-loaded:
				return
			case <-timer.C:
				if v.hostDepth.Load() == 0 {
					rt.Interrupt(music.ErrNoSource)
					return
				}
			}
		}
	}()
	defer timer.Stop()
	defer close(loaded)
	stop := context.AfterFunc(ctx, func() { rt.Interrupt(ctx.Err()) })
	defer stop()
	if err := rt.Load(p.mod); err != nil && !errors.Is(err, moejs.ErrModulePending) {
		var interrupted *moejs.InterruptedError
		if errors.As(err, &interrupted) {
			return fail(music.ErrNoSource)
		}
		return fail(err)
	}
	// alpha.11 has no OnStop. Hold the loop open while idle and observe
	// Run returning directly, including interrupts from the memory limit.
	loop.Hold()
	go func() {
		loop.Run(nil)
		close(stopped)
	}()
	return v, nil
}

// webOptions are what fetch may do: with no network permission it reaches
// nothing, and a plugin with programs reaches those on this machine, as that's
// how it talks to them. The caller holds p.mu.
func (p *Plugin) webOptions() webapi.Options {
	var local []string
	if len(p.manifest.Permissions.Process) > 0 && p.granted {
		local = []string{"127.0.0.1", "localhost"}
	}
	if len(p.manifest.Permissions.Network)+len(local) == 0 {
		return webapi.Options{}
	}
	opts := webapi.Options{Client: &http.Client{}}
	if !slices.Contains(p.manifest.Permissions.Network, "*") {
		opts.Allow = p.allow(local...)
	}
	return opts
}

type answer struct {
	json []byte
	err  error
}

// asError is the error a plugin threw, those the app acts on by what they are.
func asError(code, message string) error {
	var known error
	if code == "" {
		code = message
		for _, kind := range []error{music.ErrSignIn, music.ErrSetup, music.ErrUnsupported, music.ErrUnavailable, music.ErrNoStream} {
			if message == kind.Error() {
				return kind
			}
		}
	}
	switch code {
	case "timeout":
		if message == "" {
			return context.DeadlineExceeded
		}
		return fmt.Errorf("%s: %w", message, context.DeadlineExceeded)
	case "signIn":
		known = music.ErrSignIn
	case "setup":
		known = music.ErrSetup
	case "unsupported":
		known = music.ErrUnsupported
	case "noCopyright":
		known = music.ErrNoCopyright
	case "refused":
		known = music.ErrRefused
	case "unavailable":
		known = music.ErrUnavailable
	case "noStream":
		known = music.ErrNoStream
	case "rateLimited":
		return music.ErrRateLimited
	case "sendRejected":
		return music.ErrSendRejected
	case "roomEnded":
		return music.ErrRoomEnded
	case "roomSignIn":
		return errors.Join(music.ErrRoomEnded, music.ErrSignIn)
	case "multiRoom":
		return music.ErrMultiRoom
	case "publishPending":
		return music.ErrPublishPending
	case "cloudFull":
		return music.ErrCloudFull
	// The NetEase plugin up to 0.1.6 throws the words alone, without a code,
	// in English or as its Chinese has them.
	case "inPlaylist", "This song is already in the playlist", "歌曲已在歌单中":
		return music.ErrInPlaylist
	case "format":
		return &music.FormatError{Type: message}
	default:
		if message == "" {
			return errors.New("the plugin failed")
		}
		return errors.New(message)
	}
	if message == known.Error() {
		return known
	}
	return music.Fail(known, message)
}

// ask calls an export on the loop; the answer comes through got, once.
func (v *vm) ask(method string, params []byte, got func(answer), abort *moejs.Value) {
	rt := v.rt
	parts := strings.Split(method, ".")
	fn, ok := rt.Export(parts[0])
	if !ok {
		got(answer{err: music.ErrUnsupported})
		return
	}
	for _, part := range parts[1:] {
		if !fn.IsObject() {
			got(answer{err: music.ErrUnsupported})
			return
		}
		var err error
		fn, err = rt.Get(fn, part)
		if err != nil {
			got(answer{err: err})
			return
		}
	}
	if !fn.IsObject() {
		got(answer{err: music.ErrUnsupported})
		return
	}
	arg, err := rt.ParseJSON(params)
	if err != nil {
		got(answer{err: err})
		return
	}
	v.inFlight++
	var once sync.Once
	done := func(a answer) {
		once.Do(func() {
			v.inFlight--
			v.loop.RunOnLoop(func(rt *moejs.Runtime) {
				if v.inFlight == 0 {
					rt.ReleaseCallData()
				}
			})
			got(a)
		})
	}
	okFn := rt.Function("ok", 1, func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		out, err := rt.AppendJSON(nil, moejs.Arg(args, 0))
		done(answer{json: out, err: err})
		return moejs.Undefined(), nil
	})
	badFn := rt.Function("bad", 2, func(_ *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
		err := asError(moejs.Arg(args, 0).String(), moejs.Arg(args, 1).String())
		if method == "setSetting" {
			err = settingRejection{err}
		}
		done(answer{err: err})
		return moejs.Undefined(), nil
	})
	if *abort, err = rt.CallFunction(v.helper, moejs.Undefined(), fn, arg, okFn, badFn); err != nil {
		// Only an interrupt gets here: the helper catches what the plugin throws.
		done(answer{err: music.ErrNoSource})
	}
}

// Manifest includes translated settings and navigation.
func (p *Plugin) Manifest() Manifest {
	info := p.manifest
	if len(p.locales[p.language()]) == 0 {
		return info
	}
	info.Name = p.t(info.Name)
	info.Settings = slices.Clone(info.Settings)
	for i, st := range info.Settings {
		info.Settings[i].Label, info.Settings[i].Help = p.t(st.Label), p.t(st.Help)
		info.Settings[i].Button = p.t(st.Button)
		info.Settings[i].Options = slices.Clone(st.Options)
		for j, option := range st.Options {
			info.Settings[i].Options[j].Label = p.t(option.Label)
		}
	}
	info.Navigation = slices.Clone(info.Navigation)
	for i, n := range info.Navigation {
		info.Navigation[i].Title = p.t(n.Title)
	}
	return info
}

// Can reports whether the plugin exports the function. It's known from
// compiling it, without running anything, so the views can ask at any time.
func (p *Plugin) Can(what string) bool {
	return p.exports[what] && !(what == "stream" && p.manifest.Playback == "remote")
}

func (p *Plugin) Setting(key string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.settings[key]
}

type settingRejection struct{ error }

// SetSetting lets the plugin reject the value before it becomes visible.
func (p *Plugin) SetSetting(key, value string) error {
	if p.exports["setSetting"] {
		ctx, cancel := context.WithTimeout(context.Background(), settingTimeout)
		defer cancel()
		// A broken runtime must not prevent the listener fixing its settings.
		if rejected, ok := p.callContext(ctx, "setSetting", args{"key": key, "value": value}, nil).(settingRejection); ok {
			return rejected.error
		}
	}
	return p.keepSetting(key, value)
}

func (p *Plugin) keepSetting(key, value string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	settings := maps.Clone(p.settings)
	settings[key] = value
	if err := p.writeJSON("settings.json", settings); err != nil {
		return err
	}
	p.settings = settings
	return nil
}

var _ music.Source = (*Plugin)(nil)

// Repository returns the origin read at load time without touching disk.
func (p *Plugin) Repository() string { return p.repo }
