package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

type vault map[string][]byte

func (v vault) Get(k string) ([]byte, error) {
	if b, ok := v[k]; ok {
		return b, nil
	}
	return nil, ErrSecretNotFound
}
func (v vault) Set(k string, b []byte) error { v[k] = b; return nil }
func (v vault) Delete(k string) error        { delete(v, k); return nil }

func fixture(t *testing.T, h Host) *Plugin {
	t.Helper()
	p, err := Load("testdata", t.TempDir(), h)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(p.Close)
	return p
}

// Background streams must not consume the current track's longer budget.
func TestPlaybackBudgets(t *testing.T) {
	ctx := t.Context()
	if callBudget(ctx, "stream") != 4*time.Second || callBudget(ForPlayback(ctx), "stream") != 6*time.Second || callBudget(ctx, "cloudy.download.stream") != 10*time.Second {
		t.Fatal("stream budgets")
	}
}

// A plugin can't pass off even a cover or a nested track as local.
func TestSource(t *testing.T) {
	var sources music.Sources
	p := fixture(t, Host{Sources: &sources})
	if !p.Can("search") || p.Can("album") || p.Ext().Radio != nil || p.Ext().Recognize == nil {
		t.Fatal(p.Info())
	}
	r, err := p.Search(t.Context(), "q", music.SearchTracks, 5, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, song := range []music.Track{r.Tracks[0], r.Playlists[0].Tracks[0]} {
		if song.Source != "fixture" || song.CoverOf.Source != "fixture" || song.LocalPath != "" {
			t.Fatal(song)
		}
	}
	hits, err := p.Ext().Recognize.Match(t.Context(), []float32{1}, 8000)
	if err != nil || hits[0].Track.Name != "AACAPw==" || hits[0].Track.Source != "fixture" || *hits[0].Start != 8000 {
		t.Fatal(hits, err)
	}
	ref := music.Ref{Source: "fixture", ID: "format"}
	var format *music.FormatError
	if _, err = sources.Lyrics(t.Context(), ref); !errors.As(err, &format) || format.Type != "opus" {
		t.Fatal(err)
	}
	for code, want := range map[string]error{"signIn": music.ErrSignIn, "setup": music.ErrSetup, "unavailable": music.ErrUnavailable, "unsupported": music.ErrUnsupported, "noStream": music.ErrNoStream, "audio": music.ErrUnsupported} {
		if _, err = p.Lyrics(t.Context(), code); !errors.Is(err, want) {
			t.Errorf("%s: %v", code, err)
		}
	}
	p.Close()
	if _, err = sources.Of(ref); !errors.Is(err, music.ErrNoSource) {
		t.Fatal(err)
	}
}

// Calls through the JS host keep secrets separate and pass the snapshot unchanged.
func TestServices(t *testing.T) {
	keys := vault{}
	events := make(chan string, 1)
	p := fixture(t, Host{Secrets: keys, PlayerState: func() PlayerState { return PlayerState{Playing: true, PositionMS: 45} }, Emit: func(id, topic string, b json.RawMessage) { events <- id + "/" + topic + string(b) }})
	a, err := p.SignIn(t.Context(), nil)
	event := take(t, events)
	if err != nil || a.ID != "cookie" || string(keys["plugin:fixture:"+filepath.Base(p.data)+":key"]) != "cookie" || event != `fixture/state{"track":"","positionMs":45,"playing":true}` {
		t.Fatal(a, err, event, keys)
	}
	if err = p.SignOut(t.Context()); err != nil || len(keys) != 0 {
		t.Fatal(err, keys)
	}
}

// A file name can't reach the host's records or follow a link out.
func TestFiles(t *testing.T) {
	p := fixture(t, Host{})
	pl, err := p.Playlist(t.Context(), "nested/song")
	if err != nil || pl.Name != "saved" {
		t.Fatal(pl, err)
	}
	outside := t.TempDir()
	for _, name := range []string{"../granted.json", "a/../b", filepath.ToSlash(filepath.Join(outside, "song"))} {
		if _, err = p.Playlist(t.Context(), name); err == nil {
			t.Error(name)
		}
	}
	link := filepath.Join(p.data, "files", "link")
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd.exe", "/c", "mklink", "/J", link, outside).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	} else if err = os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	if _, err = p.Playlist(t.Context(), "link/song"); err == nil {
		t.Fatal("escaped")
	}
}

type request struct {
	path    string
	done    <-chan struct{}
	release chan struct{}
}

func server(t *testing.T) (*Plugin, chan request) {
	requests := make(chan request, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := request{r.URL.Path, r.Context().Done(), make(chan struct{})}
		requests <- req
		select {
		case <-req.release:
			fmt.Fprint(w, "ok")
		case <-req.done:
		}
	}))
	t.Cleanup(srv.Close)
	p := fixture(t, Host{})
	if err := p.SetSetting("server", srv.URL); err != nil {
		t.Fatal(err)
	}
	return p, requests
}

func take[T any](t *testing.T, c <-chan T) T {
	t.Helper()
	select {
	case x := <-c:
		return x
	case <-time.After(5 * time.Second):
		t.Fatal("no answer")
		panic("unreachable")
	}
}

func stream(p *Plugin, ctx context.Context, id string) chan error {
	ch := make(chan error, 1)
	go func() {
		s, err := p.Stream(ctx, id, "")
		if err == nil && s.URL != "ok" {
			err = errors.New(s.URL)
		}
		ch <- err
	}()
	return ch
}

// Cancellation reaches the HTTP server, without stopping other calls.
func TestCancel(t *testing.T) {
	p, requests := server(t)
	ctx, cancel := context.WithCancel(t.Context())
	a := stream(p, ctx, "a")
	first := take(t, requests)
	b := stream(p, t.Context(), "b")
	second := take(t, requests)
	cancel()
	if err := take(t, a); err != context.Canceled {
		t.Fatal(err)
	}
	take(t, first.done)
	close(second.release)
	if err := take(t, b); err != nil {
		t.Fatal(err)
	}
}

// A deadline releases the caller first. The hang probe then fails outstanding work.
func TestStuck(t *testing.T) {
	p := fixture(t, Host{})
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := p.Lyrics(ctx, "spin"); err != context.DeadlineExceeded {
		t.Fatal(err)
	}
	if _, err := p.Search(t.Context(), "", music.SearchTracks, 1, 0); !errors.Is(err, music.ErrNoSource) {
		t.Fatalf("hung VM: %v", err)
	}
	if _, err := p.Search(t.Context(), "", music.SearchTracks, 1, 0); err != nil {
		t.Fatal(err)
	}
}

func waitForCalls(t *testing.T, p *Plugin, n int) {
	deadline := time.After(5 * time.Second)
	for {
		p.mu.Lock()
		count := 0
		for _, f := range p.flights {
			count += f.waiting
		}
		p.mu.Unlock()
		if count == n {
			return
		}
		select {
		case <-deadline:
			t.Fatalf("got %d callers", count)
		default:
			runtime.Gosched()
		}
	}
}

// Playback promotes a queued read even with all four ordinary slots taken.
func TestSlots(t *testing.T) {
	p, requests := server(t)
	ctx := t.Context()
	var running []request
	var calls []chan error
	for i := range 4 {
		calls = append(calls, stream(p, ctx, fmt.Sprint(i)))
		running = append(running, take(t, requests))
	}
	calls = append(calls, stream(p, ctx, "queued"))
	waitForCalls(t, p, 5)
	calls = append(calls, stream(p, ctx, "playing"))
	waitForCalls(t, p, 6)
	calls = append(calls, stream(p, ForPlayback(ctx), "playing"))
	next := take(t, requests)
	if next.path != "/playing" {
		t.Fatal(next.path)
	}
	close(next.release)
	for _, r := range running {
		close(r.release)
	}
	close(take(t, requests).release)
	for _, c := range calls {
		if err := take(t, c); err != nil {
			t.Fatal(err)
		}
	}
}

// The second reader keeps the shared request alive, while each like goes out.
func TestSharing(t *testing.T) {
	p, requests := server(t)
	ctx, cancel := context.WithCancel(t.Context())
	a := stream(p, ctx, "read")
	req := take(t, requests)
	b := stream(p, t.Context(), "read")
	waitForCalls(t, p, 2)
	cancel()
	if err := take(t, a); err != context.Canceled {
		t.Fatal(err)
	}
	close(req.release)
	if err := take(t, b); err != nil {
		t.Fatal(err)
	}
	writes := make(chan error, 2)
	for range 2 {
		go func() { writes <- p.Like(t.Context(), "write", true) }()
	}
	close(take(t, requests).release)
	close(take(t, requests).release)
	for range 2 {
		if err := take(t, writes); err != nil {
			t.Fatal(err)
		}
	}
}

// No Cloudy service leaks into a community plugin with no services list.
func TestUndeclaredServices(t *testing.T) {
	dir, data := write(t, `{"id":"plain"}`, `export function suggest(){
 return ["files","secrets","playerState","audioClip","emit"].filter(k=> k in host)
 }`)
	p, err := Load(dir, data, Host{Secrets: vault{}, PlayerState: func() PlayerState { return PlayerState{} }, Emit: func(string, string, json.RawMessage) {}})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	got, err := p.Suggest(t.Context(), "")
	if err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}

// Closing a source ends even a request with no deadline.
func TestClose(t *testing.T) {
	p, requests := server(t)
	call := stream(p, t.Context(), "pending")
	req := take(t, requests)
	p.Close()
	if err := take(t, call); !errors.Is(err, music.ErrNoSource) {
		t.Fatal(err)
	}
	take(t, req.done)
}

// Concurrent calls and settings share module state until the plugin closes.
func TestModule(t *testing.T) {
	p := loadTest(t, `{"id":"state"}`, `
 let counter=0, release;
 export function account(){counter++;return new Promise(r=>{release=r})}
 export function setSetting({value}){if(value==="bad")throw Error("invalid");counter++}
 export function recent(){
 if(release)release({id:String(counter)});
 return [{id:String(counter)}]
 }`)
	if err := p.SetSetting("a", "good"); err != nil {
		t.Fatal(err)
	}
	if err := p.SetSetting("a", "bad"); err == nil || p.Setting("a") != "good" {
		t.Fatal(err)
	}
	ch := make(chan *music.Account, 1)
	go func() { a, _ := p.Account(t.Context()); ch <- a }()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for {
		r, err := p.Recent(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if r[0].ID == "2" {
			break
		}
	}
	if a := take(t, ch); a == nil || a.ID != "2" {
		t.Fatal(a)
	}
	p.Close()
	if _, err := p.Recent(t.Context()); !errors.Is(err, music.ErrNoSource) {
		t.Fatal(err)
	}
}

// The random bytes go only into the requested view.
func TestRandom(t *testing.T) {
	p := loadTest(t, `{"id":"random"}`, `export function recent(){
 const a=new Uint8Array(34), b=a.subarray(1,33);
 if(crypto.getRandomValues(b)!==b||a[0]||a[33]||!b.some(x=>x))throw Error("bad random view");
 return [];
 }`)
	if _, err := p.Recent(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// A stopped loop or a changed grant ends outstanding calls but permits a fresh start.
func TestLoopStop(t *testing.T) {
	p, requests := server(t)
	for _, grant := range []bool{false, true} {
		call := stream(p, t.Context(), "pending")
		req := take(t, requests)
		p.mu.Lock()
		v := p.vm
		p.mu.Unlock()
		if grant {
			if err := p.Grant(false); err != nil {
				t.Fatal(err)
			}
		} else {
			v.loop.StopNoWait()
		}
		if err := take(t, call); !errors.Is(err, music.ErrNoSource) {
			t.Fatal(err)
		}
		take(t, req.done)
		if _, err := p.Search(t.Context(), "", music.SearchTracks, 1, 0); err != nil {
			t.Fatal(err)
		}
	}
}

// English error text on its own identifies the failure without duplicating the reason.
func TestReason(t *testing.T) {
	for _, code := range []string{"", "signIn"} {
		err := asError(code, music.ErrSignIn.Error())
		if !errors.Is(err, music.ErrSignIn) || music.Reason(err) != "" {
			t.Fatal(err)
		}
	}
}

// Changing the program list revokes approval. A different owner sees no old records.
func TestOwner(t *testing.T) {
	manifest := `{"id":"owned","permissions":{"process":["a"]},"cloudy":{"services":["secrets"]}}`
	dir, data := write(t, manifest, `export function account(){return {id:host.secrets.get("x")||""}}
 export function signOut(){host.secrets.set("x","private")}`)
	keys := vault{}
	open := func() *Plugin {
		p, err := Load(dir, data, Host{Secrets: keys})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := open()
	if err := p.SetSetting("a", "private"); err != nil {
		t.Fatal(err)
	}
	if err := p.SignOut(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := p.Grant(true); err != nil {
		t.Fatal(err)
	}
	p.Close()
	p = open()
	if !p.Granted() {
		t.Fatal("lost unchanged grant")
	}
	p.Close()
	save(t, filepath.Join(dir, "plugin.json"), []byte(strings.Replace(manifest, `["a"]`, `["b"]`, 1)))
	p = open()
	if p.Granted() {
		t.Fatal("changed programs inherited grant")
	}
	if err := p.Grant(true); err != nil {
		t.Fatal(err)
	}
	p.Close()
	save(t, filepath.Join(dir, originFile), []byte(`{"repo":"other/repo"}`))
	p = open()
	defer p.Close()
	a, err := p.Account(t.Context())
	if err != nil || a.ID != "" || p.Granted() || p.Setting("a") != "" {
		t.Fatal(a, err)
	}
}

// A broken replacement leaves the current source reachable.
func TestReloadFailure(t *testing.T) {
	dir, data := write(t, `{"id":"reload"}`, `export function recent(){return []}`)
	var sources music.Sources
	p, err := Load(dir, data, Host{Sources: &sources})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	save(t, filepath.Join(dir, "index.js"), []byte("export ???"))
	if _, err := p.Reloaded(data); err == nil {
		t.Fatal("accepted invalid module")
	}
	if src, _ := sources.Of(music.Ref{Source: "reload"}); src != p {
		t.Fatal("removed working source")
	}
}

// An abandoned promise must not discard module state or a later call's result.
func TestCancelKeepsState(t *testing.T) {
	entered := make(chan struct{}, 1)
	dir, data := write(t, `{"id":"shared","cloudy":{"services":["emit"]}}`, `
 let count=0, finish;
 export function account(){
 count++;
 host.emit("entered",count);
 return new Promise(resolve=>{finish=resolve});
 }
 export function recent(){
 finish({id:"late"});
 return [{id:String(count)}];
 }`)
	p, err := Load(dir, data, Host{Emit: func(string, string, json.RawMessage) { entered <- struct{}{} }})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { _, err := p.Account(ctx); done <- err }()
	take(t, entered)
	cancel()
	if err := take(t, done); err != context.Canceled {
		t.Fatal(err)
	}
	songs, err := p.Recent(t.Context())
	if err != nil || songs[0].ID != "1" {
		t.Fatal(songs, err)
	}
}

// A later login supersedes the first even if the first promise never settles.
func TestSignInReplacesPrompt(t *testing.T) {
	p := loadTest(t, `{"id":"signin"}`, `
 let n=0;
 export function signIn(){
 host.signInPrompt({text:String(++n)});
 if(n===1)return new Promise(()=>{});
 return {id:"2"};
 }`)
	prompts := make(chan string, 2)
	first := make(chan error, 1)
	go func() {
		_, err := p.SignIn(t.Context(), func(m music.SignInPrompt) { prompts <- m.Text })
		first <- err
	}()
	if take(t, prompts) != "1" {
		t.Fatal("first prompt")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	a, err := p.SignIn(ctx, func(m music.SignInPrompt) { prompts <- m.Text })
	if err != nil || a.ID != "2" || take(t, prompts) != "2" || take(t, first) != context.Canceled {
		t.Fatal(a, err)
	}
}

// What an ended sign-in still says, not minding its signal, never shows as the
// next one's: the listener would scan the code of the way they left.
func TestSignInLatePrompt(t *testing.T) {
	p := loadTest(t, `{"id":"late","cloudy":{"signInMethods":[{"id":"qq","label":"QQ"},{"id":"wechat","label":"微信"}]}}`, `
 export async function signIn({method}){
 host.signInPrompt({text:method+" asks"});
 await new Promise(done=>setTimeout(done,method==="qq"?150:400));
 host.signInPrompt({qr:method});
 return {id:method};
 }`)
	first := make(chan string, 2)
	ctx, cancel := context.WithCancel(t.Context())
	go p.SignInWith(ctx, "qq", func(m music.SignInPrompt) { first <- m.Text })
	if got := take(t, first); got != "qq asks" {
		t.Fatal(got)
	}
	cancel()
	var said []string
	a, err := p.SignInWith(t.Context(), "wechat", func(m music.SignInPrompt) { said = append(said, m.Text+m.QR) })
	if err != nil || a.ID != "wechat" || !slices.Equal(said, []string{"wechat asks", "wechat"}) {
		t.Fatal(a, err, said)
	}
}

// A sign-in left takes the page it showed with it.
func TestSignInClosesWebPage(t *testing.T) {
	shown, closed := make(chan bool, 1), make(chan bool, 1)
	was := webSignIn
	t.Cleanup(func() { webSignIn = was })
	webSignIn = func(o WebSignIn) (string, error) {
		shown <- true
		<-o.Done
		closed <- true
		return "", errors.New("closed")
	}
	p := loadTest(t, `{"id":"web","permissions":{"network":["example.com"]}}`, `
 export const signIn = () => host.webSignIn({url:"https://example.com/",cookiesOf:"https://example.com/",until:["a"]});`)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go p.SignIn(ctx, func(music.SignInPrompt) {})
	take(t, shown)
	cancel()
	take(t, closed)
}

// The ways to sign in are those a plugin names, the first until one is
// picked; one that names none is told of none.
func TestSignInMethods(t *testing.T) {
	const script = `export function signIn(a){ return {id: "method" in a ? a.method : "none"}; }`
	many := loadTest(t, `{"id":"many","cloudy":{"signInMethods":[{"id":"qq","label":"QQ"},{"id":""},{"id":"qq","label":"again"},
		{"id":"wechat"},{"id":"phone","label":"手机号"},{"id":"mail","label":"邮箱"},{"id":"fifth","label":"多余"}]}}`, script)
	want := []SignInMethod{{"qq", "QQ"}, {"wechat", "wechat"}, {"phone", "手机号"}, {"mail", "邮箱"}}
	if got := many.SignInMethods(); !slices.Equal(got, want) {
		t.Errorf("methods %v", got)
	}
	none := loadTest(t, `{"id":"none"}`, script)
	for _, c := range []struct {
		p            *Plugin
		method, want string
	}{{many, "", "qq"}, {many, "wechat", "wechat"}, {many, "gone", "qq"}, {none, "", "none"}, {none, "qq", "none"}} {
		a, err := c.p.SignInWith(t.Context(), c.method, func(music.SignInPrompt) {})
		if err != nil || a.ID != c.want {
			t.Errorf("%s with %q: %v %v, want %s", c.p.manifest.ID, c.method, a, err, c.want)
		}
	}
	if a, err := many.SignIn(t.Context(), func(music.SignInPrompt) {}); err != nil || a.ID != "qq" {
		t.Error(a, err)
	}
}

// A cancelled queued write cannot slip through when the first one releases its slot.
// A plugin says which of its levels take a membership, and which the listener
// has, by IDs and colors of its own; it need not take a cookie for that.
func TestNeedsAndMemberships(t *testing.T) {
	p := loadTest(t, `{"id":"members","cloudy":{"extensions":{"membership":1},"qualities":[{"id":"lo","label":"低"},
		{"id":"hi","label":"高","needs":{"label":"绿钻","name":"豪华绿钻","color":"#31c27c","plans":["green"]}}]}}`,
		`export const cloudy = {membership: {memberships: () => [{id: "green", name: "豪华绿钻", level: 7, color: "#31c27c"}]}};`)
	qs := p.Info().Qualities
	if want := (&music.Needs{Label: "绿钻", Name: "豪华绿钻", Color: "#31c27c", Plans: []string{"green"}}); qs[0].Needs != nil || !reflect.DeepEqual(qs[1].Needs, want) {
		t.Errorf("levels %+v", qs)
	}
	got, err := p.Ext().Membership.Memberships(t.Context())
	if want := []music.MemberPlan{{ID: "green", Name: "豪华绿钻", Level: 7, Color: "#31c27c"}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("memberships %+v, %v", got, err)
	}
}

func TestQueuedWrite(t *testing.T) {
	p, requests := server(t)
	done := make(chan error, 1)
	go func() { done <- p.Like(t.Context(), "one", true) }()
	first := take(t, requests)
	ctx, cancel := context.WithCancel(t.Context())
	queued := make(chan error, 1)
	go func() { queued <- p.Like(ctx, "two", true) }()
	read := stream(p, t.Context(), "read")
	r := take(t, requests)
	if r.path != "/read" {
		t.Fatal(r.path)
	}
	cancel()
	if err := take(t, queued); err != context.Canceled {
		t.Fatal(err)
	}
	close(r.release)
	close(first.release)
	if err := take(t, done); err != nil {
		t.Fatal(err)
	}
	if err := take(t, read); err != nil {
		t.Fatal(err)
	}
}

// A slow receiver sees events in order without holding up the JS loop.
func TestEmitOrder(t *testing.T) {
	dir, data := write(t, `{"id":"events","cloudy":{"services":["emit"]}}`, `export function recent(){for(let i=0;i<10;i++)host.emit("n",i);return []}`)
	events := make(chan string)
	p, err := Load(dir, data, Host{Emit: func(_, _ string, data json.RawMessage) {
		select {
		case events <- string(data):
		case <-t.Context().Done():
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err = p.Recent(ctx); err != nil {
		t.Fatal(err)
	}
	for i := range 10 {
		if got := take(t, events); got != fmt.Sprint(i) {
			t.Fatal(i, got)
		}
	}
}

// Broken startup and a closed VM must not lock the listener out of repairing settings.
func TestSettingRecovery(t *testing.T) {
	p := loadTest(t, `{"id":"repair"}`, `throw Error("setup"); export function setSetting(){}`)
	for _, value := range []string{"one", "two"} {
		if err := p.SetSetting("server", value); err != nil || p.Setting("server") != value {
			t.Fatal(value, err)
		}
		p.Close()
	}
}

// Plugin timeouts must remain distinguishable from explicit service rejection.
func TestPluginSendTimeout(t *testing.T) {
	if !errors.Is(asError("timeout", "lost"), context.DeadlineExceeded) {
		t.Fatal("timeout lost its identity")
	}
}

// A refusal keeps the source's words for the listener.
func TestRefusedError(t *testing.T) {
	err := asError("refused", "喜欢的音乐已达上限")
	if !errors.Is(err, music.ErrRefused) || music.Reason(err) != "喜欢的音乐已达上限" || music.Reason(asError("", "NetEase /api/song/like: x (502)")) != "" {
		t.Fatal(err)
	}
}

// Unlicensed songs still use the player's ordinary unavailable path.
func TestNoCopyrightError(t *testing.T) {
	err := asError("noCopyright", "license expired")
	if !errors.Is(err, music.ErrNoCopyright) || !errors.Is(err, music.ErrUnavailable) || music.Reason(err) != "license expired" || errors.Is(asError("unavailable", "VIP"), music.ErrNoCopyright) {
		t.Fatal(err)
	}
}

// What a plugin answers names pages and pictures of the web alone: a file of
// this machine, or of another on its network, is dropped wherever it is.
func TestAnswersNameOnlyTheWeb(t *testing.T) {
	const script = `
 const bad = ["C:/Windows/win.ini", "file:///C:/x.png", "\\\\nas\\share\\x.png", "/etc/passwd", "ms-settings:display", "https:", "javascript:1"];
 const track = (url) => ({id:"1", name:"x", url, album:{id:"2", imageUrl:url, url}, artists:[{id:"3", imageUrl:url}]});
 export const playlist = ({id}) => ({id, name:"x", imageUrl:id, url:id, tracks:[track(id)]});
 export const account = () => ({id:"1", name:"x", imageUrl:bad[0]});
 export const suggest = () => bad;
 export async function signIn() { host.signInPrompt({text:"x", avatar:bad[2]}); return {id:"1"}; }`
	p := loadTest(t, `{"id":"files","settings":[{"key":"a","link":"file:///C:/x.exe"},{"key":"b","link":"https://example.com/key"}]}`, script)
	addresses := func(pl *music.Playlist) []string {
		tr := pl.Tracks[0]
		return []string{pl.ImageURL, pl.URL, tr.URL, tr.Album.ImageURL, tr.Album.URL, tr.Artists[0].ImageURL}
	}
	bad, err := p.Suggest(t.Context(), "")
	if err != nil || len(bad) != 7 || bad[2] != `\\nas\share\x.png` {
		t.Fatal(bad, err)
	}
	for _, address := range bad {
		pl, err := p.Playlist(t.Context(), address)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(addresses(pl), ""); got != "" {
			t.Errorf("%s: %q", address, got)
		}
	}
	for address, want := range map[string]string{
		"https://p1.example.com/x.jpg?param={size}y{size}": "https://p1.example.com/x.jpg?param={size}y{size}",
		"http://127.0.0.1:4040/cover?id=1":                 "http://127.0.0.1:4040/cover?id=1",
		"//p1.example.com/x.jpg":                           "https://p1.example.com/x.jpg",
	} {
		pl, err := p.Playlist(t.Context(), address)
		if err != nil {
			t.Fatal(err)
		}
		for i, got := range addresses(pl) {
			if got != want {
				t.Errorf("%s, address %d: %q", address, i, got)
			}
		}
	}
	if a, err := p.Account(t.Context()); err != nil || a.ImageURL != "" {
		t.Errorf("account %+v, %v", a, err)
	}
	var avatar = "none shown"
	if _, err := p.SignIn(t.Context(), func(m music.SignInPrompt) { avatar = m.Avatar }); err != nil || avatar != "" {
		t.Errorf("avatar %q, %v", avatar, err)
	}
	if s := p.manifest.Settings; s[0].Link != "" || s[1].Link != "https://example.com/key" {
		t.Errorf("settings %+v", s)
	}
}

// A sign-in left lets go of the port it waited at for the browser, for the
// next one; so does a plugin that is closed.
func TestSignInLeftFreesItsPort(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	p := loadTest(t, `{"id":"redirect","permissions":{"network":["example.com"]}}`, fmt.Sprintf(`
 export async function signIn() {
  const back = host.waitForRedirect({port:%d, path:"/cb"});
  host.signInPrompt({text:"waits"});
  return {id: (await back).code};
 }`, port))
	listens := func() bool {
		c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), time.Second)
		if err == nil {
			c.Close()
		}
		return err == nil
	}
	until := func(what string, want bool) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); listens() != want; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s: the port listens: %v", what, !want)
			}
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	first := make(chan error, 1)
	go func() {
		_, err := p.SignIn(ctx, func(music.SignInPrompt) {})
		first <- err
	}()
	until("signing in", true)
	cancel()
	if err := take(t, first); err == nil {
		t.Error("signed in")
	}
	// At once again, and through.
	second := make(chan string, 1)
	go func() {
		a, err := p.SignIn(t.Context(), func(music.SignInPrompt) {})
		if err != nil {
			second <- err.Error()
			return
		}
		second <- a.ID
	}()
	until("signing in again", true)
	for {
		res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/cb?code=me", port))
		if err == nil {
			res.Body.Close()
			break
		}
	}
	if got := take(t, second); got != "me" {
		t.Errorf("the second sign-in: %s", got)
	}
	go p.SignIn(t.Context(), func(music.SignInPrompt) {})
	until("a third time", true)
	p.Close()
	until("the plugin closed", false)
}

// A song already in the playlist is told apart from adding that failed. The
// NetEase plugin says so in words alone, which came as an unknown error (#963).
func TestSongInPlaylist(t *testing.T) {
	dir, data := write(t, `{"id":"p"}`, `export function addToPlaylist({id}) {
		if (id === "code") throw {code: "inPlaylist", message: ""};
		throw Error(host.t(id === "words" ? "This song is already in the playlist" : "Playlist name cannot be empty"));
	}`)
	if err := os.Mkdir(filepath.Join(dir, "locales"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "locales", "zh-CN.json"), []byte(`{"This song is already in the playlist": "歌曲已在歌单中"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, language := range []string{"zh-CN", "en"} {
		p, err := Load(dir, data, Host{Language: func() string { return language }})
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"code", "words"} {
			if err := p.AddToPlaylist(t.Context(), id, []string{"1"}); !errors.Is(err, music.ErrInPlaylist) {
				t.Errorf("%s, %s: %v", language, id, err)
			}
		}
		if err := p.AddToPlaylist(t.Context(), "other", []string{"1"}); err == nil || errors.Is(err, music.ErrInPlaylist) {
			t.Errorf("%s, another error: %v", language, err)
		}
		p.Close()
	}
}
