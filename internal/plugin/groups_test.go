package plugin

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	ncm "github.com/XiaoMengXinX/NeteaseCloudMusic-Audio-Recognize-Reverse"

	"github.com/nya-owo/cloudy/internal/music"
)

// The new error codes come back as Cloudy's own errors.
func TestNewErrorCodes(t *testing.T) {
	p := fixture(t, Host{})
	if _, err := p.Lyrics(t.Context(), "roomSignIn"); !errors.Is(err, music.ErrRoomEnded) || !errors.Is(err, music.ErrSignIn) {
		t.Fatal(err)
	}
	for code, want := range map[string]error{"rateLimited": music.ErrRateLimited, "sendRejected": music.ErrSendRejected,
		"roomEnded": music.ErrRoomEnded, "multiRoom": music.ErrMultiRoom, "cloudFull": music.ErrCloudFull} {
		if _, err := p.Lyrics(t.Context(), code); err != want {
			t.Errorf("%s: %v", code, err)
		}
	}
}

const groupsScript = `const seen = [];
const note = (name, a) => { seen.push(name + " " + JSON.stringify(a)); return null; };
export const cloudy = {
  membership: { importCookie({text}) { if (text !== "valid") throw {code:"signIn"}; return {id:"1"}; } },
  messages: {
    conversations: ({offset}) => ({items: [{user: {id: "7", name: "Seven"}, summary: "hi", time: 5, unread: 0}], more: true, next: offset + 1}),
    history: ({user, before}) => ({items: [{id: "m1", key: "m1", time: before - 1, from: {id: user}, to: {id: "1"}, text: "yo"}], before: before - 1, exhausted: true}),
    send({user, message}) {
      if (message.text === "busy") throw {code: "rateLimited", message: ""};
      if (message.text === "no") throw {code: "sendRejected", message: ""};
      return note("send", {user, message});
    },
    read: ({user}) => note("read", {user}),
    stickerGroups: () => [{id: "g", name: "G"}],
    stickerPage: ({group, cursor}) => ({items: [{id: "s", group, url: "https://cdn/s.png"}], cursor: cursor + "+"}),
    emoji: () => [{marker: "[a]", url: "https://cdn/a.png"}],
  },
  together: {
    status: () => ({room: {id: "r", creator: "1", users: [{id: "1", name: "Me"}]}, status: "PLAYING"}),
    create: () => ({id: "new", creator: "1", users: []}),
    parse: ({text}) => ({room: text, inviter: "2"}),
    link: ({room, inviter, song}) => room + "/" + inviter + "/" + song,
    check: ({room}) => ({joinable: true, type: room, status: "OK", text: "join"}),
    accept: ({room, inviter}) => ({id: room, creator: inviter, users: []}),
    invite: ({room, user}) => note("invite", {room, user}),
    sync: ({room}) => ({command: {user: "1", type: "PLAY", progress: 5, playing: true, song: room, clientSeq: 1, serverSeq: 2},
      list: {display: ["3", "3"], random: [], mode: "ORDER_LOOP", versions: [{user: "1", version: 4}]}}),
    heartbeat({room, song, playing, progress, signal}) {
      if (room === "gone") throw {code: "roomEnded", message: ""};
      if (room === "wait") {
        host.emit("waiting", null);
        return new Promise((_, reject) => signal.addEventListener("abort", () => reject(Error("aborted"))));
      }
      return {next: progress + 1, server: playing ? 9 : 0, song};
    },
    send: ({room, report}) => note("send", {room, report}),
    replace: ({room, list}) => note("replace", {room, list}),
    end: () => ({songs: 1, seconds: 2, allSongs: 3, allSeconds: 4}),
  },
};
export function suggest() { return seen }
export function signOut() {}
`

func groupsPlugin(t *testing.T, h Host) *Plugin {
	dir, data := write(t, `{"id":"groups","cloudy":{"api":1,"extensions":{"membership":1,"messages":1,"together":1},"services":["emit"]}}`, groupsScript)
	p, err := Load(dir, data, h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

// Each messages call reaches cloudy.messages with its arguments, and back.
func TestMessagesGroup(t *testing.T) {
	p := groupsPlugin(t, Host{})
	m, ctx := p.Ext().Messages, t.Context()
	if m == nil || p.Ext().Together == nil {
		t.Fatal(p.Info().Extensions)
	}
	inbox, err := m.Conversations(ctx, 30)
	if err != nil || inbox.Next != 31 || !inbox.More || inbox.Items[0].User.ID != "7" || inbox.Items[0].Unread == nil || *inbox.Items[0].Unread != 0 {
		t.Fatal(inbox, err)
	}
	history, err := m.History(ctx, "7", 100)
	if err != nil || history.Before != 99 || !history.Exhausted || history.Items[0].From.ID != "7" || history.Items[0].Time != 99 {
		t.Fatal(history, err)
	}
	if err = m.Send(ctx, "7", music.Outgoing{Kind: "text", Text: "hello"}); err != nil {
		t.Fatal(err)
	}
	if err = m.Send(ctx, "7", music.Outgoing{Kind: "sticker", Sticker: &music.Sticker{ID: "s", Group: "g"}}); err != nil {
		t.Fatal(err)
	}
	if err = m.Send(ctx, "7", music.Outgoing{Kind: "text", Text: "busy"}); err != music.ErrRateLimited {
		t.Fatal(err)
	}
	if err = m.Send(ctx, "7", music.Outgoing{Kind: "text", Text: "no"}); err != music.ErrSendRejected {
		t.Fatal(err)
	}
	if err = m.Read(ctx, "7"); err != nil {
		t.Fatal(err)
	}
	groups, err := m.StickerGroups(ctx)
	if err != nil || len(groups) != 1 || groups[0].Name != "G" {
		t.Fatal(groups, err)
	}
	page, err := m.StickerPage(ctx, "g", "c")
	if err != nil || page.Cursor != "c+" || page.Items[0].Group != "g" {
		t.Fatal(page, err)
	}
	emoji, err := m.Emoji(ctx)
	if err != nil || len(emoji) != 1 || emoji[0].Marker != "[a]" {
		t.Fatal(emoji, err)
	}
	seen, err := p.Suggest(ctx, "")
	want := []string{
		`send {"user":"7","message":{"kind":"text","text":"hello"}}`,
		`send {"user":"7","message":{"kind":"sticker","text":"","sticker":{"id":"s","group":"g","url":"","alternateUrl":"","name":"","width":0,"height":0,"format":""}}}`,
		`read {"user":"7"}`,
	}
	if err != nil || !slices.Equal(seen, want) {
		t.Fatalf("%v %v", seen, err)
	}
}

// Each together call reaches cloudy.together with its arguments, and back.
func TestTogetherGroup(t *testing.T) {
	p := groupsPlugin(t, Host{})
	r, ctx := p.Ext().Together, t.Context()
	state, err := r.Status(ctx)
	if err != nil || state.Room == nil || state.Room.Users[0].Name != "Me" || state.Status != "PLAYING" {
		t.Fatal(state, err)
	}
	room, err := r.Create(ctx)
	if err != nil || room.ID != "new" {
		t.Fatal(room, err)
	}
	invitation, err := r.Parse(ctx, "abc")
	if err != nil || invitation != (music.Invitation{Room: "abc", Inviter: "2"}) {
		t.Fatal(invitation, err)
	}
	link, err := r.Link(ctx, "abc", "2", "")
	if err != nil || link != "abc/2/" {
		t.Fatal(link, err)
	}
	check, err := r.Check(ctx, "abc")
	if err != nil || !check.Joinable || check.Type != "abc" || check.Text != "join" {
		t.Fatal(check, err)
	}
	if room, err = r.Accept(ctx, "abc", "2"); err != nil || room.ID != "abc" || room.Creator != "2" {
		t.Fatal(room, err)
	}
	if err = r.Invite(ctx, "abc", "3"); err != nil {
		t.Fatal(err)
	}
	snap, err := r.Sync(ctx, "10")
	if err != nil || snap.Command == nil || snap.Command.Song != "10" || !snap.Command.Playing || snap.Command.ServerSeq != 2 ||
		snap.List == nil || !slices.Equal(snap.List.Display, []string{"3", "3"}) || snap.List.Versions[0].Version != 4 {
		t.Fatal(snap, err)
	}
	beat, err := r.Heartbeat(ctx, "abc", "10", true, 1500)
	if err != nil || beat.Next != 1501 || beat.Server != 9 {
		t.Fatal(beat, err)
	}
	if _, err = r.Heartbeat(ctx, "gone", "", false, 0); err != music.ErrRoomEnded {
		t.Fatal(err)
	}
	if err = r.Send(ctx, "abc", music.RoomReport{Type: "GOTO", Song: "10", Playing: true, Progress: 3, Seq: 7}); err != nil {
		t.Fatal(err)
	}
	if err = r.Replace(ctx, "abc", music.RoomList{Display: []string{"10"}, Mode: "ORDER_LOOP"}); err != nil {
		t.Fatal(err)
	}
	totals, err := r.End(ctx, "abc")
	if err != nil || totals != (music.RoomTotals{Songs: 1, Seconds: 2, AllSongs: 3, AllSeconds: 4}) {
		t.Fatal(totals, err)
	}
	seen, err := p.Suggest(ctx, "")
	want := []string{
		`invite {"room":"abc","user":"3"}`,
		`send {"room":"abc","report":{"type":"GOTO","former":"","song":"10","playing":true,"progress":3,"seq":7}}`,
		`replace {"room":"abc","list":{"display":["10"],"random":null,"mode":"ORDER_LOOP","versions":null}}`,
	}
	if err != nil || !slices.Equal(seen, want) {
		t.Fatalf("%v %v", seen, err)
	}
}

// Finishing sign-in cancels the interim account a reset can install during login.
func TestSignInReleasesInterimAccount(t *testing.T) {
	p := loadTest(t, `{"id":"signin"}`, `
        export function signIn() { host.signInPrompt({text:"login"}); return {id:"1"}; }`)
	var interim context.Context
	_, err := p.SignIn(t.Context(), func(music.SignInPrompt) {
		p.mu.Lock()
		defer p.mu.Unlock()
		// Reproduce the account replacement in reset before the call finishes.
		p.account, p.cancelAccount = context.WithCancel(p.life)
		interim = p.account
	})
	if err != nil || interim == nil || interim.Err() != context.Canceled || p.account.Err() != nil {
		t.Fatalf("interim account %v, current %v, sign-in error %v", interim, p.account, err)
	}
}

// A failed import leaves a pending heartbeat alone until a successful import.
func TestImportCookieAccount(t *testing.T) {
	events := make(chan string, 1)
	p := groupsPlugin(t, Host{Emit: func(_, topic string, _ json.RawMessage) { events <- topic }})
	waiting := make(chan error, 1)
	go func() {
		_, err := p.Ext().Together.Heartbeat(t.Context(), "wait", "", false, 0)
		waiting <- err
	}()
	take(t, events)
	account := p.account
	if _, err := p.Ext().Membership.ImportCookie(t.Context(), "invalid"); !errors.Is(err, music.ErrSignIn) {
		t.Fatal(err)
	}
	if account.Err() != nil || p.account != account {
		t.Fatal("failed import interrupted the account")
	}
	if _, err := p.Ext().Membership.ImportCookie(t.Context(), "valid"); err != nil {
		t.Fatal(err)
	}
	if err := take(t, waiting); err != music.ErrNoSource {
		t.Fatal(err)
	}
}

// A reset cancels a queued fingerprint without cancelling its caller.
func TestFingerprintReset(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &Plugin{fingerprints: make(chan struct{})}
		p.life, p.stop = context.WithCancel(context.Background())
		defer p.reset(nil, true)
		done := make(chan error, 1)
		go func() {
			_, err := (recognize{p}).fingerprint(t.Context(), []float32{0}, 8000)
			done <- err
		}()
		synctest.Wait()
		p.reset(nil, false)
		if err := <-done; err != music.ErrNoSource {
			t.Fatal(err)
		}
	})
}

// The upload dialer rejects local destinations before connecting.
func TestUploadDial(t *testing.T) {
	dial := uploadTransport.(*http.Transport).DialContext
	for _, addr := range []string{"127.0.0.1:443", "10.0.0.1:443", "[::1]:443", "[fd00::1]:443", "[::ffff:192.168.1.1]:443"} {
		conn, err := dial(t.Context(), "tcp", addr)
		if conn != nil {
			conn.Close()
		}
		if !errors.Is(err, errUploadTarget) {
			t.Errorf("%s: %v", addr, err)
		}
	}
}

// Signing out ends a room call under way, and calls go on after a reset.
func TestAccountChange(t *testing.T) {
	events := make(chan string, 1)
	p := groupsPlugin(t, Host{Emit: func(_, topic string, _ json.RawMessage) { events <- topic }})
	r := p.Ext().Together
	waiting := make(chan error, 1)
	go func() {
		_, err := r.Heartbeat(t.Context(), "wait", "", false, 0)
		waiting <- err
	}()
	take(t, events)
	if err := p.SignOut(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := take(t, waiting); err != music.ErrNoSource {
		t.Fatal(err)
	}
	if _, err := r.Status(t.Context()); err != nil {
		t.Fatal(err)
	}
	p.reset(nil, false)
	if _, err := r.Status(t.Context()); err != nil {
		t.Fatal(err)
	}
}

const recognizeScript = `export const cloudy = {recognize: {match(a) {
  return [{track: {id: "1", name: JSON.stringify({pcm: "pcm" in a, rate: a.rate ?? null, fingerprint: a.fingerprint ?? null, duration: a.duration ?? null})}}];
}}};`

// With fingerprintNCM1 the plugin gets the fingerprint and never the samples.
func TestFingerprint(t *testing.T) {
	const rate = 8000
	pcm := make([]float32, 7*rate)
	for i := range pcm {
		x := float64(i) / rate
		pcm[i] = float32(0.4*math.Sin(2*math.Pi*440*x) + 0.3*math.Sin(2*math.Pi*1250*x*(1+x/7)))
	}
	fingerprint, info, err := ncm.FingerprintAdaptive(t.Context(), pcm, rate, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	type got struct {
		PCM         bool    `json:"pcm"`
		Rate        *int    `json:"rate"`
		Fingerprint *string `json:"fingerprint"`
		Duration    *int    `json:"duration"`
	}
	match := func(services string) got {
		p := loadTest(t, `{"id":"fp","cloudy":{"api":1,"extensions":{"recognize":1},"services":[`+services+`]}}`, recognizeScript)
		hits, err := p.Ext().Recognize.Match(t.Context(), pcm, rate)
		if err != nil {
			t.Fatal(err)
		}
		var g got
		if err = json.Unmarshal([]byte(hits[0].Track.Name), &g); err != nil {
			t.Fatal(err)
		}
		return g
	}
	g := match(`"fingerprintNCM1"`)
	if g.PCM || g.Rate != nil || g.Fingerprint == nil || *g.Fingerprint != fingerprint || g.Duration == nil || *g.Duration != info.Duration {
		t.Fatalf("%+v", g)
	}
	g = match(``)
	if !g.PCM || g.Rate == nil || *g.Rate != rate || g.Fingerprint != nil || g.Duration != nil {
		t.Fatalf("%+v", g)
	}
}

const uploadScript = `const target = "https://nosup-hz1.127.net/jd-musicrep-privatecloud-audio-public/obj/song?offset=0&complete=true&version=1.0";
let saved;
async function attempt(file, url, headers) {
  try { return String((await host.upload.post(file, {url, headers})).status) } catch (e) { return "refused" }
}
export const cloudy = {cloud: {async upload({file, meta}) {
  saved = file;
  const info = await host.upload.info(file);
  const headers = {"x-nos-token": "token", "Content-MD5": info.md5, "Content-Type": "audio/mpeg"};
  switch (meta.title) {
  case "refuse": return [
    await attempt(file, target.replace("https:", "http:"), headers),
    await attempt(file, target.replace("127.net", "127.net:8443"), headers),
    await attempt(file, target.replace("nosup-hz1.127.net", "127.0.0.1"), headers),
    await attempt(file, target.replace("audio-public", "audio-other"), headers),
    await attempt(file, target + "&x=1", headers),
    await attempt(file, target, {...headers, Cookie: "a=b"}),
    await attempt(file, target, {...headers, "Content-MD5": "0"}),
    await attempt(file, target, {"x-nos-token": "token"}),
  ].join(" ");
  case "redirect": return attempt(file, target, headers);
  case "hang": await host.upload.post(file, {url: target, headers}); return "late";
  }
  return [info.name, info.size, info.md5, await attempt(file, target, headers), await attempt(file, target, headers)].join(" ");
}}};
export async function suggest() {
  try { await host.upload.info(saved); return ["open"] } catch (e) { return ["revoked"] }
}
`

// uploadServer answers for nosup-hz1.127.net in place of NOS.
func uploadServer(t *testing.T, h http.HandlerFunc) {
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	old := uploadTransport
	t.Cleanup(func() { uploadTransport = old })
	uploadTransport = &http.Transport{
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if address != uploadHost+":443" {
				return nil, errors.New("dialed " + address)
			}
			return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
		},
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
}

func uploadPlugin(t *testing.T) (*Plugin, string, []byte) {
	p := loadTest(t, `{"id":"up","permissions":{"network":["nosup-hz1.127.net"]},"cloudy":{"api":1,"extensions":{"cloud":1},"services":["upload"]}}`, uploadScript)
	song := make([]byte, 700<<10)
	rand.Read(song)
	path := filepath.Join(t.TempDir(), "song.mp3")
	if err := os.WriteFile(path, song, 0o600); err != nil {
		t.Fatal(err)
	}
	return p, path, song
}

// One post streams the file with progress. The handle goes with the call.
func TestUpload(t *testing.T) {
	p, path, song := uploadPlugin(t)
	sum := md5.Sum(song)
	digest := hex.EncodeToString(sum[:])
	var mu sync.Mutex
	var bodies []string
	uploadServer(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got := md5.Sum(b)
		mu.Lock()
		bodies = append(bodies, r.Method+" "+r.URL.String()+" "+r.Header.Get("X-Nos-Token")+" "+r.Header.Get("Content-Md5")+" "+
			r.Header.Get("Content-Type")+" "+r.Header.Get("Cookie")+" "+hex.EncodeToString(got[:]))
		mu.Unlock()
	})
	var progress []int64
	id, err := p.Ext().Cloud.Upload(t.Context(), path, music.UploadMeta{}, func(sent, total int64) {
		if total != int64(len(song)) {
			t.Error(total)
		}
		progress = append(progress, sent)
	})
	if err != nil || id != "song.mp3 716800 "+digest+" 200 refused" {
		t.Fatal(id, err)
	}
	if len(progress) < 2 || progress[len(progress)-1] != int64(len(song)) || !slices.IsSorted(progress) {
		t.Fatal(progress)
	}
	want := "POST /jd-musicrep-privatecloud-audio-public/obj/song?offset=0&complete=true&version=1.0 token " + digest + " audio/mpeg  " + digest
	if len(bodies) != 1 || bodies[0] != want {
		t.Fatalf("%q", bodies)
	}
	if got, err := p.Suggest(t.Context(), ""); err != nil || !slices.Equal(got, []string{"revoked"}) {
		t.Fatal(got, err)
	}
}

// Another host, port, path or header never goes out. Nothing sent means
// the service had the file, which counts as done.
func TestUploadRefused(t *testing.T) {
	p, path, song := uploadPlugin(t)
	uploadServer(t, func(http.ResponseWriter, *http.Request) { t.Error("sent") })
	var last int64
	id, err := p.Ext().Cloud.Upload(t.Context(), path, music.UploadMeta{Title: "refuse"}, func(sent, total int64) { last = sent })
	if err != nil || id != strings.Repeat("refused ", 7)+"refused" || last != int64(len(song)) {
		t.Fatal(id, err, last)
	}
}

// A redirect comes back as a status, never followed, and no song is published.
func TestUploadRedirect(t *testing.T) {
	p, path, _ := uploadPlugin(t)
	var mu sync.Mutex
	var paths []string
	uploadServer(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		http.Redirect(w, r, "https://nosup-hz1.127.net/elsewhere", http.StatusFound)
	})
	if _, err := p.Ext().Cloud.Upload(t.Context(), path, music.UploadMeta{Title: "redirect"}, nil); err != errUploadTransfer {
		t.Fatal(err)
	}
	if len(paths) != 1 || paths[0] == "/elsewhere" {
		t.Fatal(paths)
	}
}

// Giving up on the call stops the transfer.
func TestUploadCancel(t *testing.T) {
	p, path, _ := uploadPlugin(t)
	arrived := make(chan struct{})
	gone := make(chan struct{})
	uploadServer(t, func(w http.ResponseWriter, r *http.Request) {
		close(arrived)
		io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
		close(gone)
	})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := p.Ext().Cloud.Upload(ctx, path, music.UploadMeta{Title: "hang"}, nil)
		done <- err
	}()
	take(t, arrived)
	cancel()
	if err := take(t, done); err != context.Canceled {
		t.Fatal(err)
	}
	take(t, gone)
}

// A plugin with neither upload nor files can't be given a file.
func TestUploadUndeclared(t *testing.T) {
	p := loadTest(t, `{"id":"bare","cloudy":{"api":1,"extensions":{"cloud":1}}}`, `export const cloudy = {cloud: {upload: () => "1"}}`)
	if _, err := p.Ext().Cloud.Upload(t.Context(), "song.mp3", music.UploadMeta{}, nil); err != music.ErrUnsupported {
		t.Fatal(err)
	}
}

// Companion extension routes verify and batched intros through cloudy.companion.
func TestCompanionGroup(t *testing.T) {
	const script = `export const cloudy = {
		companion: {
			verify() { return null; },
			intros({ids}) {
				return Object.fromEntries(ids.map((id) => [id, {
					audioUrl: "https://aidj.music.126.net/" + id + ".mp3",
					voice: "F793-C2",
					durationMs: 4200,
					gainDb: -4.0,
					clips: [{audioUrl: "https://aidj.music.126.net/" + id + ".mp3", durationMs: 4200, gainDb: -4.0}]
				}]));
			},
		},
	};`
	p := loadTest(t, `{"id":"comp","cloudy":{"api":1,"extensions":{"companion":1}}}`, script)
	comp := p.Ext().Companion
	if comp == nil {
		t.Fatalf("expected Companion extension, got %v", p.Info().Extensions)
	}
	if err := comp.Verify(t.Context()); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	intros, err := comp.Intros(t.Context(), []string{"101", "202"})
	if err != nil {
		t.Fatalf("Intros: %v", err)
	}
	if len(intros) != 2 || intros["101"] == nil || intros["101"].Voice != music.DouhuaTimbreKey || len(intros["101"].IntroClips()) != 1 {
		t.Fatalf("unexpected intros: %+v", intros)
	}
	tr := music.Track{ID: "101", DJIntro: intros["101"]}
	if !tr.HasDJIntro() {
		t.Fatalf("expected HasDJIntro true for %+v", intros["101"])
	}
}

// Optional end-to-end smoke check that a built cloudy-netease-aidj plugin
// bundle loads cleanly in moejs and exposes Companion + Radio + MainSource APIs.
func TestCompanionLoadBuiltBundle(t *testing.T) {
	dir := os.Getenv("CLOUDY_NETEASE_PLUGIN_DIR")
	if dir == "" {
		t.Skip("CLOUDY_NETEASE_PLUGIN_DIR not set")
	}
	p, err := Load(dir, t.TempDir(), Host{Sources: &music.Sources{}})
	if err != nil {
		t.Fatalf("Load(%q): %v", dir, err)
	}
	defer p.Close()
	info := p.Info()
	if info.ID != "netease-aidj" {
		t.Fatalf("ID = %q, want netease-aidj", info.ID)
	}
	ext := p.Ext()
	if ext == nil || ext.Companion == nil || ext.Radio == nil || ext.Library == nil {
		t.Fatalf("missing expected extensions: %+v", info.Extensions)
	}
	if !p.Can("signIn") || !p.Can("account") {
		t.Fatalf("plugin cannot serve as MainSource: signIn=%v account=%v", p.Can("signIn"), p.Can("account"))
	}
	// Signed-out Verify must fail cleanly with ErrSignIn, not a JS runtime crash.
	if err := ext.Companion.Verify(t.Context()); !errors.Is(err, music.ErrSignIn) {
		t.Fatalf("signed-out Verify err = %v, want ErrSignIn", err)
	}
}
