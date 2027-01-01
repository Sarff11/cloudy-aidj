package app

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/audio"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

func isolateSessionPath(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "session.json")
	old := sessionPath
	sessionPath = func() (string, error) { return path, nil }
	t.Cleanup(func() { sessionPath = old })
	return path
}

// Clearing the queue keeps the play mode for the next start, in both files
// the session is kept in. The mode went with the songs, and a shuffled queue
// came back in order.
func TestClearedQueueKeepsMode(t *testing.T) {
	for _, records := range []bool{false, true} {
		path := isolateSessionPath(t)
		if records {
			useRecords(t, filepath.Dir(path))
		}
		start := func(chosen player.PlayMode) *app {
			a := newTestApp()
			a.pl.SetMode(chosen)
			a.restoreSession()
			a.pl.Changed = a.keepSession
			return a
		}
		a := start(player.ModeOrder)
		a.pl.Cue([]music.Track{fixtureTrack(-1, music.Track{Name: "第一首", Duration: 200000, LocalPath: filepath.Join(t.TempDir(), "a.mp3")})})
		a.pl.SetMode(player.ModeShuffle)
		a.saveSession()
		a.pl.Clear()
		b := start(player.ModeOrder)
		if b.pl.Mode() != player.ModeShuffle || len(b.pl.Queue()) != 0 {
			t.Errorf("records %v: started with %s and %d songs", records, b.pl.Mode().Name(), len(b.pl.Queue()))
		}
		if m := start(player.ModeOne).pl.Mode(); m != player.ModeOne {
			t.Errorf("records %v: a mode chosen before gave way to %s", records, m.Name())
		}
		// Chosen with nothing queued, it is kept as the app quits.
		b.pl.SetMode(player.ModeOrder)
		b.saveSession()
		if m := start(player.ModeOrder).pl.Mode(); m != player.ModeOrder {
			t.Errorf("records %v: back in order, started with %s", records, m.Name())
		}
	}
}

// The session is kept a while after playback changes and every while as
// it plays, and paused nothing more is due. It was kept by a ticker that
// woke the app, and redrew its window, every half minute even at rest.
func TestSessionRestsWhilePaused(t *testing.T) {
	isolateSessionPath(t)
	var due []func()
	defer func(after func(time.Duration, func())) { sessionAfter = after }(sessionAfter)
	sessionAfter = func(_ time.Duration, fn func()) { due = append(due, fn) }

	a := newTestApp()
	a.pl.Changed = a.keepSession
	a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000})})
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()

	a.pl.TogglePlay()
	a.pl.TogglePlay()
	if len(due) != 1 {
		t.Fatalf("%d saves due after pausing and playing", len(due))
	}
	due[0]()
	if len(due) != 2 {
		t.Fatalf("playing, %d saves due after one, want another", len(due)-1)
	}

	a.pl.TogglePlay()
	due[1]()
	if len(due) != 2 {
		t.Errorf("paused, %d more saves due", len(due)-2)
	}
}

// Clearing the queue immediately removes the saved session on disk so a
// restart stays empty, while normal save/restore and re-queueing still work.
// Previously saveSession returned early when the player had no current song,
// leaving the old session.json behind to be restored on the next launch (#45).
func TestSessionClearInvalidatesSavedSession(t *testing.T) {
	path := isolateSessionPath(t)
	var due []func()
	oldAfter := sessionAfter
	sessionAfter = func(_ time.Duration, fn func()) { due = append(due, fn) }
	t.Cleanup(func() { sessionAfter = oldAfter })

	dir := t.TempDir()
	tracks := []music.Track{
		fixtureTrack(-1, music.Track{Name: "第一首", Duration: 200000, LocalPath: filepath.Join(dir, "a.mp3")}),
		fixtureTrack(-2, music.Track{Name: "第二首", Duration: 180000, LocalPath: filepath.Join(dir, "b.mp3")}),
	}

	// Normal save and restore keep the queued tracks across launches.
	a := newTestApp()
	a.pl.Changed = a.keepSession
	a.pl.Cue(tracks)
	a.saveSession()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("session file not written: %v", err)
	}

	b := newTestApp()
	b.pl.Changed = b.keepSession
	b.restoreSession()
	if len(b.pl.Queue()) != 2 || b.pl.Current() == nil || trackNum(b.pl.Current()) != neteaseNum(tracks[0].ID) {
		t.Fatalf("restored queue len=%d cur=%v, want 2 tracks starting at %s", len(b.pl.Queue()), b.pl.Current(), tracks[0].ID)
	}

	// Clearing only upcoming tracks keeps the current song and its session file.
	b.pl.ClearUpcoming()
	if !b.sessionDue || len(due) != 1 {
		t.Fatalf("ClearUpcoming did not schedule save: due=%v len=%d", b.sessionDue, len(due))
	}
	b.saveSession()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("ClearUpcoming removed session file: %v", err)
	}

	// Clearing the whole queue invalidates session.json immediately even while
	// a periodic save is already pending, without scheduling another timer.
	dueBefore := len(due)
	b.pl.Clear()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("session file still exists after Clear: err=%v", err)
	}
	if b.savedSession != "" {
		t.Fatalf("savedSession not cleared after remove: %q", b.savedSession)
	}
	if len(due) != dueBefore {
		t.Fatalf("Clear scheduled %d extra timer(s)", len(due)-dueBefore)
	}
	// Pending timer firing and quitting afterwards keep the session removed.
	for _, fn := range due {
		fn()
	}
	b.saveSession()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("session file reappeared after pending save/quit: err=%v", err)
	}

	// Simulated restart sees an empty queue.
	c := newTestApp()
	c.pl.Changed = c.keepSession
	c.restoreSession()
	if len(c.pl.Queue()) != 0 || c.pl.Current() != nil {
		t.Fatalf("restart restored tracks after Clear: len=%d cur=%v", len(c.pl.Queue()), c.pl.Current())
	}

	// Queueing again after Clear saves and restores normally, even for the same track.
	c.pl.Cue(tracks[:1])
	c.saveSession()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("session file not written after re-queue: %v", err)
	}
	// Clear again while no save timer is pending: removes immediately and stays idle.
	dueBefore = len(due)
	c.pl.Clear()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("session file not removed on idle Clear: err=%v", err)
	}
	if len(due) != dueBefore {
		t.Fatalf("idle Clear scheduled %d timer(s)", len(due)-dueBefore)
	}

	c.pl.Cue(tracks[:1])
	c.saveSession()
	d := newTestApp()
	t.Cleanup(func() { d.pl.Clear() })
	d.restoreSession()
	if len(d.pl.Queue()) != 1 || d.pl.Current() == nil || trackNum(d.pl.Current()) != neteaseNum(tracks[0].ID) {
		t.Fatalf("re-queued session did not restore: len=%d cur=%v", len(d.pl.Queue()), d.pl.Current())
	}
}

// Unrestored startup state and failed removals must not drop or mask a kept
// session: early saves before restoreSession keep disk state intact, and path
// or remove errors preserve savedSession so a later save retries.
func TestSessionClearGuardsAndFailureRetry(t *testing.T) {
	path := isolateSessionPath(t)
	oldAfter := sessionAfter
	sessionAfter = func(_ time.Duration, fn func()) {}
	t.Cleanup(func() { sessionAfter = oldAfter })

	tr := fixtureTrack(-3, music.Track{Name: "旧歌", Duration: 150000, LocalPath: filepath.Join(t.TempDir(), "old.mp3")})
	seed := newTestApp()
	seed.pl.Cue([]music.Track{tr})
	seed.saveSession()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("seed session missing: %v", err)
	}

	// Before restoreSession runs on boot, an empty queue must not delete disk state.
	booting := newTestApp()
	booting.keepSession()
	booting.saveSession()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("startup before restoreSession deleted session file: %v", err)
	}

	booting.restoreSession()
	if booting.pl.Current() == nil || trackNum(booting.pl.Current()) != neteaseNum(tr.ID) || booting.savedSession == "" {
		t.Fatalf("restoreSession failed after early save: cur=%v saved=%q", booting.pl.Current(), booting.savedSession)
	}

	// Path lookup failure during Clear must not clear savedSession or delete the file.
	booting.pl.Changed = booting.keepSession
	sessionPath = func() (string, error) { return "", errors.New("user data unavailable") }
	booting.pl.Clear()
	if booting.savedSession == "" {
		t.Fatal("savedSession cleared despite sessionPath error")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("session file vanished despite sessionPath error: %v", err)
	}

	// os.Remove failure (non-empty directory at path) must keep savedSession for retry.
	sessionPath = func() (string, error) { return path, nil }
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove seed file: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(path, "keep"), 0o700); err != nil {
		t.Fatalf("create blocking dir: %v", err)
	}
	booting.saveSession()
	if booting.savedSession == "" {
		t.Fatal("savedSession cleared despite os.Remove failure")
	}

	// Once the failure clears, a subsequent saveSession removes the file and resets savedSession.
	if err := os.RemoveAll(path); err != nil {
		t.Fatalf("remove blocking dir: %v", err)
	}
	if err := os.WriteFile(path, []byte("stale"), 0o600); err != nil {
		t.Fatalf("write stale session: %v", err)
	}
	booting.saveSession()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("retry did not remove session file: err=%v", err)
	}
	if booting.savedSession != "" {
		t.Fatalf("savedSession still set after successful retry: %q", booting.savedSession)
	}

	// An already-missing file (os.IsNotExist) also clears savedSession.
	booting.savedSession = "already-gone"
	booting.saveSession()
	if booting.savedSession != "" {
		t.Fatalf("savedSession not cleared for missing file: %q", booting.savedSession)
	}
}

// A song opened with Cloudy may play before the listener's session is back:
// it plays on, with the queue it was left with around it, as one opened
// after that has. The queue took its place, paused.
func TestSessionRestoredAroundOpenedSong(t *testing.T) {
	isolateSessionPath(t)
	isolateResumePath(t)
	dir := t.TempDir()
	song := func(id int64, name string) music.Track {
		return fixtureTrack(id, music.Track{Name: name, Duration: 200000, LocalPath: filepath.Join(dir, name+".mp3")})
	}
	kept := []music.Track{song(-1, "a"), song(-2, "b"), song(-3, "c")}
	names := func(a *app) (list []string) {
		order, _ := a.pl.PlayOrder()
		for _, i := range order {
			list = append(list, a.pl.Queue()[i].Name)
		}
		return list
	}
	before := newTestApp()
	before.pl.Cue(kept)
	before.pl.SetMode(player.ModeLoop)
	before.saveSession()

	for _, c := range []struct {
		name string
		play func(a *app)
		cur  string
		want []string
		mode player.PlayMode
	}{
		{"opened", func(a *app) { a.playDropped([]music.Track{song(-9, "new")}, 0) }, "new", []string{"a", "new", "b", "c"}, player.ModeLoop},
		{"one of the queue opened", func(a *app) { a.playDropped([]music.Track{song(-2, "b")}, 0) }, "b", []string{"a", "b", "c"}, player.ModeLoop},
		{"the one left opened", func(a *app) { a.playDropped([]music.Track{song(-1, "a")}, 0) }, "a", []string{"a", "b", "c"}, player.ModeLoop},
		{"a list chosen", func(a *app) { a.playList([]music.Track{song(-7, "x"), song(-8, "y")}, false) }, "x", []string{"x", "y"}, player.ModeOrder},
		{"a list chosen after", func(a *app) {
			a.playDropped([]music.Track{song(-9, "new")}, 0)
			a.playList([]music.Track{song(-7, "x"), song(-8, "y")}, false)
		}, "x", []string{"x", "y"}, player.ModeOrder},
		{"nothing", func(a *app) {}, "a", []string{"a", "b", "c"}, player.ModeLoop},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := newTestApp()
			t.Cleanup(func() { a.pl.Clear() })
			c.play(a)
			playing := a.pl.Playing()
			a.restoreSession()
			cur := a.pl.Current()
			if cur == nil || cur.Name != c.cur || a.pl.Playing() != playing {
				t.Fatalf("on %+v, playing %v, was %v", cur, a.pl.Playing(), playing)
			}
			if got := names(a); !slices.Equal(got, c.want) {
				t.Errorf("queue %v, want %v", got, c.want)
			}
			order, at := a.pl.PlayOrder()
			if a.pl.Queue()[order[at]].Name != c.cur {
				t.Errorf("at %d of %v", at, names(a))
			}
			if a.pl.Mode() != c.mode {
				t.Errorf("mode %v, want %v", a.pl.Mode(), c.mode)
			}
		})
	}
}

// Without a network the account answers after minutes. What plays until then
// is not saved over the queue of last time, which comes back around it.
func TestSessionWaitsForTheAccount(t *testing.T) {
	isolateSessionPath(t)
	isolateResumePath(t)
	dir := t.TempDir()
	song := func(id int64, name string) music.Track {
		return fixtureTrack(id, music.Track{Name: name, Duration: 200000, LocalPath: filepath.Join(dir, name+".mp3")})
	}
	before := newTestApp()
	before.pl.Cue([]music.Track{song(-1, "a"), song(-2, "b"), song(-3, "c")})
	before.saveSession()

	a := newTestApp()
	a.sessionWaits = true // as from its start
	a.playDropped([]music.Track{song(-9, "new")}, 0)
	a.saveSession() // half a minute on, or quitting
	a.restoreSession()
	if n := len(a.pl.Queue()); n != 4 {
		t.Fatalf("%d songs back, want the three kept and the new one", n)
	}
	a.saveSession()
	a.pl.Clear()
	next := newTestApp()
	next.restoreSession()
	if n := len(next.pl.Queue()); n != 4 {
		t.Errorf("%d songs at the next start, want 4", n)
	}
	next.pl.Clear()
}
