package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A folder watched that goes away says so, once, and stopping its watch
// after that touches nothing.
func TestWatchedFolderLost(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "music")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	changed, lost := make(chan bool, 64), make(chan bool, 64)
	stop := watchFolder(dir, func() { changed <- true }, func() { lost <- true })
	if stop == nil {
		t.Fatal("not watched")
	}
	hears := func(what string, ch chan bool) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(10 * time.Second):
			t.Fatalf("heard nothing of the folder %s", what)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "a.mp3"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	hears("changed", changed)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	hears("gone", lost)
	stop()
	stop()
	if len(lost) != 0 {
		t.Error("told twice")
	}

	// One stopped says nothing.
	stop = watchFolder(t.TempDir(), func() {}, func() { lost <- true })
	stop()
	time.Sleep(50 * time.Millisecond)
	if len(lost) != 0 {
		t.Error("stopped, it was told lost")
	}
}
