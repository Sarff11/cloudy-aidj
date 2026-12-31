package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/store"
)

// Tests read what they saved at once.
func init() { recordWrites.now = true }

// Records are written in the order they were saved, a file saved again
// before its turn only as it was saved last, and quitting waits for them.
func TestRecordWrites(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var w recordWriter
		var mu sync.Mutex
		var wrote []string
		save := func(path string, version int) {
			w.save(path, func() {
				time.Sleep(100 * time.Millisecond) // the disk
				mu.Lock()
				wrote = append(wrote, fmt.Sprint(path, version))
				mu.Unlock()
			})
		}
		w.finish(time.Hour) // nothing to wait for
		start := time.Now()
		save("session", 1)
		synctest.Wait() // it is being written
		save("resume", 1)
		save("session", 2)
		save("resume", 2)
		save("session", 3)
		if took := time.Since(start); took != 0 {
			t.Errorf("saving took %v", took)
		}
		w.finish(time.Hour)
		if want := []string{"session1", "resume2", "session3"}; !slices.Equal(wrote, want) {
			t.Errorf("wrote %q, want %q", wrote, want)
		}
		if took := time.Since(start); took != 300*time.Millisecond {
			t.Errorf("waited %v for three writes", took)
		}
		// One begun after all were written is written too.
		save("session", 4)
		start = time.Now()
		w.finish(30 * time.Millisecond)
		if took := time.Since(start); took != 30*time.Millisecond {
			t.Errorf("a slow disk held the quit for %v", took)
		}
		w.finish(time.Hour)
		if len(wrote) != 4 || wrote[3] != "session4" {
			t.Errorf("wrote %q", wrote)
		}
	})
}

// Keeping where playback is does not wait for the disk, which every window
// would stand still for each half minute; what was kept last is written by
// the time the app has quit. A write that failed is tried again.
func TestSessionSavedOffTheMainThread(t *testing.T) {
	path := isolateSessionPath(t)
	isolateResumePath(t)
	useRecords(t, filepath.Dir(path))
	recordWrites.now = false
	defer func() { recordWrites.now = true }()
	held := make(chan struct{})
	recordWrites.save("slow", func() { <-held })

	a := newTestApp()
	a.pl.Cue([]music.Track{song(1, "a"), song(2, "b"), song(3, "c")})
	a.saveSession()
	var kept store.Session
	if store.ReadJSON(store.Path(path), &kept) == nil {
		t.Fatal("the session was written while the disk was busy")
	}
	a.pl.Cue([]music.Track{song(4, "d"), song(5, "e")})
	a.saveSession()
	close(held)
	recordWrites.finish(time.Minute)
	if err := store.ReadJSON(store.Path(path), &kept); err != nil || len(kept.Queue) != 2 {
		t.Errorf("kept %d songs, %v", len(kept.Queue), err)
	}
}

// A record that cannot be written as the app quits holds nothing up: the
// main thread waits for the writing, which must not wait for it.
func TestQuitWithARecordThatFails(t *testing.T) {
	path := isolateSessionPath(t)
	resume := isolateResumePath(t)
	useRecords(t, filepath.Dir(path))
	// Something else has the place of one record.
	if err := os.MkdirAll(filepath.Join(resume, "held"), 0o700); err != nil {
		t.Fatal(err)
	}
	recordWrites.now = false
	defer func() { recordWrites.now = true }()
	a := newTestApp()
	a.pl.Cue([]music.Track{song(1, "a"), song(2, "b")})
	a.resume.loaded = true
	a.resume.spots = map[music.Ref]listSpot{neteaseRef(5): {Song: neteaseRef(1), At: 1, When: time.Now().Unix()}}
	a.win = &mygo.Window{} // as in the app: its main thread is this one, and busy
	defer func() { a.win = nil }()
	start := time.Now()
	a.saveSession()
	recordWrites.finish(20 * time.Second)
	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("the quit took %v", took)
	}
	if _, err := os.Stat(store.Path(path)); err != nil {
		t.Error("the queue was not kept:", err)
	}
}
