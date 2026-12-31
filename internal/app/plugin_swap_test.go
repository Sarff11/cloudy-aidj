package app

import (
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
	"github.com/nya-owo/cloudy/internal/plugin"
)

const swapPlugin = `{"id":"main","name":"另一家","version":"1.0.0","cloudy":{"api":1,"extensions":{"together":1,"messages":1,"social":1,"podcasts":1}}}`

const swapScript = `
let there = true;
export const account = () => there ? ({id: "u1", name: "小红"}) : null;
export const signIn = () => ({id: "u1", name: "小红"});
export const signOut = () => { there = host.setting("gone") !== "yes"; throw new Error("server says no") };
export const playlists = () => [{id: "p1", name: "小红的歌单"}];
export const liked = ({offset}) => ({tracks: offset ? [] : [{id: "s1", name: "歌"}]});
export const search = () => ({tracks: [{id: "1", name: "晴天", artists: [{id: "a", name: "周杰伦"}], duration: 269000}]});
export const lyrics = () => new Promise((ok) => setTimeout(() => ok({lrc: "[00:01.00]故事的小黄花"}), 50));
export const stream = () => new Promise((ok) => setTimeout(() => ok({url: "http://127.0.0.1:1/s1.mp3"}), 400));
export const cloudy = {
  messages: { conversations: () => ({items: [{user: {id: "7", name: "Seven"}, summary: "hi", time: 5}], more: false, next: 0}) },
  together: { status: () => ({status: ""}), create: () => ({id: "new", creator: "u1", users: []}) },
  social: { ranking: ({user}) => [{track: {id: "x", name: user}, plays: 1, score: 1}], listenTotal: ({user}) => ({songs: user === "u1" ? 42 : 0, days: 1}) },
  podcasts: { created: ({user}) => [{id: "c", name: user}] },
};`

// swapApp is signed in to a plugin that is the main source.
func swapApp(t *testing.T) (*app, *plugin.Plugin) {
	freshStates(t)
	freshMain(t)
	withSources(t)
	isolateSessionPath(t)
	dir, home, listen := t.TempDir(), fetchHome, listenDir
	fetchHome = func(bool) homeReply { return homeReply{err: errors.New("offline")} }
	listenDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { fetchHome, listenDir = home, listen })
	a := newTestApp()
	a.settings = defaultSettings()
	p := loadPlugin(t, a, swapPlugin, swapScript)
	if err := a.setMainSource("main"); err != nil {
		t.Fatal(err)
	}
	a.publishSourceStates()
	a.plugins.mainSwitching = false
	a.signedIn(&music.Account{ID: "u1", Name: "小红"})
	return a, p
}

// swap puts p in its own place, as an update does.
func swap(t *testing.T, a *app, p *plugin.Plugin) *plugin.Plugin {
	t.Helper()
	p.StopAndWait()
	done, err := a.reloadPlugin(p.Info().ID, p.Dir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	done()
	next := a.plugins.installed[p.Info().ID]
	t.Cleanup(next.Close)
	return next
}

// An update takes the place of the plugin wherever it was held on to: words
// for the listener's own songs, private messages, listening together.
func TestUpdatedPluginAnswers(t *testing.T) {
	a, p := swapApp(t)
	song := func(seconds int64) music.Track {
		return music.Track{Source: music.Local, Name: "晴天", Artists: []music.Artist{{Name: "周杰伦"}}, Duration: seconds * 1000}
	}
	a.dm.client = newPrivateMessageBackend()
	if n := len(matchedLyrics(song(269))); n != 1 {
		t.Fatalf("%d lines before the update", n)
	}
	swap(t, a, p)
	if a.profile == nil {
		t.Fatal("signed out by an update")
	}
	if n := len(matchedLyrics(song(270))); n != 1 {
		t.Errorf("%d lines for a song of the listener's after the update, want 1", n)
	}
	if page, err := a.dm.client.Conversations(t.Context(), 0); err != nil || len(page.Items) != 1 {
		t.Errorf("private messages: %d, %v", len(page.Items), err)
	}
	if _, err := a.together.s.Create(a.togetherLocal()); err != nil {
		t.Errorf("listening together: %v", err)
	}
}

// The main source removed and installed again is the main one at once.
func TestMainSourceInstalledAgain(t *testing.T) {
	a, p := swapApp(t)
	p.StopAndWait()
	delete(a.plugins.installed, "main")
	a.publishSourceStates()
	if accountSource() != music.NetEase {
		t.Fatal("still the main source with its plugin gone")
	}
	a.plugins.mainSwitching = false
	swap(t, a, p)
	if accountSource() != "main" {
		t.Errorf("the main source is %q", accountSource())
	}
}

// What the main source is asked for of the listener goes by its own ID of
// them, not by the number Cloudy keeps their files under.
func TestMainSourceKnowsTheListener(t *testing.T) {
	a, _ := swapApp(t)
	if ranked, err := allRanking(a.uid()); err != nil || len(ranked) != 1 || ranked[0].Track.Name != "u1" {
		t.Errorf("ranking of %+v, %v", ranked, err)
	}
	if total, err := listenTotals(a.uid()); err != nil || total.Songs != 42 {
		t.Errorf("total %+v, %v", total, err)
	}
	if shows, err := createdPodcasts(a.uid()); err != nil || len(shows) != 1 || shows[0].Name != "u1" {
		t.Errorf("podcasts of %+v, %v", shows, err)
	}
}

// Another main source's home page never lists what the one before had.
func TestHomeOfAnotherMainSource(t *testing.T) {
	a, _ := swapApp(t)
	a.featured, a.charts, a.homeAt = []music.Playlist{{ID: "p"}}, []music.Playlist{{ID: "c"}}, time.Now()
	if err := a.setMainSource(music.NetEase); err != nil {
		t.Fatal(err)
	}
	a.homeAnswered(a.homeGen, time.Now(), homeReply{err: errors.New("timeout")})
	if len(a.featured)+len(a.charts) > 0 || a.homeErr == "" {
		t.Errorf("home lists %d and %d of the source before, and says %q", len(a.featured), len(a.charts), a.homeErr)
	}
}

// A source that says it could not sign out, and that the listener is still
// signed in, is not left as if it had; one that has is, whatever it says.
func TestSignOutThatFails(t *testing.T) {
	a, p := swapApp(t)
	src, err := sources.Of(accountRef(""))
	if err != nil {
		t.Fatal(err)
	}
	err = signOutOf(src)
	if !errors.Is(err, errStillSignedIn) {
		t.Fatalf("signing out: %v", err)
	}
	a.signOutBusy = true
	a.staysSignedIn(a.accountGen, err)
	if a.profile == nil || a.signOutBusy || a.toast != "没能退出登录，请重试" {
		t.Errorf("account %+v, signing out %v, says %q", a.profile, a.signOutBusy, a.toast)
	}
	p.Close()
	if err := signOutOf(src); err != nil {
		t.Errorf("held to a plugin that is gone: %v", err)
	}
}

// The songs going up as the listener signs out are kept for them: the source,
// signing out, refuses each, which made all of the queue failed.
func TestSignOutKeepsUploads(t *testing.T) {
	a := uploadTestApp(t)
	home := fetchHome
	fetchHome = func(bool) homeReply { return homeReply{} }
	t.Cleanup(func() { fetchHome = home })
	a.queueUploads([]cloudUpload{{Path: `C:\Music\a.mp3`, Title: "甲", Size: 1}, {Path: `C:\Music\b.mp3`, Title: "乙", Size: 1}}, 0)
	a.signOut()
	if n := a.up.queue.count(); n != 0 {
		t.Errorf("%d songs still to go up as the source signs out", n)
	}
	a.signedOut(a.accountGen)
	a.uploadsFor(&music.Account{ID: "1"})
	if q := &a.up.queue; q.running == nil || len(q.waiting) != 1 || len(q.failed) != 0 {
		t.Errorf("signed in again: running %v, %d waiting, %d failed", q.running != nil, len(q.waiting), len(q.failed))
	}
	a.up.queue.stop()
}

// The official plugin's update waits for the login window to close: the code
// on screen is the plugin's that is there.
func TestUpdateWaitsForLogin(t *testing.T) {
	a := newTestApp()
	a.plugins.installed = map[string]*plugin.Plugin{}
	a.plugins.autoUpdate = true
	a.login.open = true
	a.tryOfficialUpdate()
	a.stopPluginLogin()
	if !a.plugins.autoUpdate {
		t.Error("updated with the login window open")
	}
	a.login.open = false
	a.stopPluginLogin()
	if a.plugins.autoUpdate {
		t.Error("not updated once it closed")
	}
}

// A song whose address is asked for as its plugin is replaced plays from the
// new one, rather than stop as one of a source that isn't there.
func TestSongAskedForDuringUpdate(t *testing.T) {
	a, p := swapApp(t)
	var mu sync.Mutex
	var posted []func()
	pl := player.New(func(f func()) { mu.Lock(); posted = append(posted, f); mu.Unlock() })
	pl.Media, pl.ForPlayback = sources, plugin.ForPlayback
	t.Cleanup(pl.Clear)
	pl.PlayQueue([]music.Track{{ID: "1", Source: "main", Name: "一", Duration: 200000}}, 0)
	time.Sleep(100 * time.Millisecond)
	swap(t, a, p)
	for end := time.Now().Add(400 * time.Millisecond); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		mu.Lock()
		now := posted
		posted = nil
		mu.Unlock()
		for _, f := range now {
			f()
		}
		if pl.Err() != "" || !pl.Playing() {
			t.Fatalf("stopped: %q", pl.Err())
		}
	}
}

// The days of past recommendations are asked for again once there is a new
// one, with the one picked and the list there until it comes.
func TestHistoryDaysNextDay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newTestApp()
		a.profile = &music.Account{ID: "1", Name: "x"}
		old := historyDates
		defer func() { historyDates = old }()
		asked := 0
		historyDates = func() (*music.HistoryDays, error) { asked++; return &music.HistoryDays{}, nil }
		a.loadHistoryDays()
		synctest.Wait()
		a.hist.days, a.hist.date = []string{"2026-12-30"}, "2026-12-30"
		a.loadHistoryDays()
		synctest.Wait()
		if asked != 1 {
			t.Fatalf("asked %d times in a minute", asked)
		}
		time.Sleep(25 * time.Hour)
		a.loadHistoryDays()
		synctest.Wait()
		if asked != 2 || len(a.hist.days) != 1 || a.hist.date != "2026-12-30" {
			t.Errorf("a day later: asked %d times, shows %v, %q picked", asked, a.hist.days, a.hist.date)
		}
	})
}
