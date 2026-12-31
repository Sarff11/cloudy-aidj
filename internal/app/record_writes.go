package app

import (
	"sync"
	"time"
)

// recordWrites writes the records saved while Cloudy is used: where
// playback is, the songs played and recognized, the ledger's weeks, the
// hearts given here, the covers chosen and the songs to download.
var recordWrites recordWriter

// A recordWriter writes files one after another off the main thread, of
// each only the latest version: a save waits for the disk several times,
// tens of milliseconds in which no window moves.
type recordWriter struct {
	mu    sync.Mutex
	files []string          // those to write, in the order they were saved
	next  map[string]func() // what writes each
	idle  chan struct{}     // closed once all are written; nil while none is to be
	now   bool              // write at once, for tests that read the file next
}

// save has write called, which writes the file at path. One saved again
// before its turn is written once, as it was saved last.
func (w *recordWriter) save(path string, write func()) {
	if w.now {
		write()
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.next == nil {
		w.next = map[string]func(){}
	}
	if w.next[path] == nil {
		w.files = append(w.files, path)
	}
	w.next[path] = write
	if w.idle == nil {
		w.idle = make(chan struct{})
		go w.run()
	}
}

func (w *recordWriter) run() {
	for {
		w.mu.Lock()
		if len(w.files) == 0 {
			close(w.idle)
			w.idle = nil
			w.mu.Unlock()
			return
		}
		path := w.files[0]
		write := w.next[path]
		w.files = w.files[1:]
		delete(w.next, path)
		w.mu.Unlock()
		write()
	}
}

// finish waits for what is saved to be written, as the app quits: up to
// wait, for a disk that takes nothing any more.
func (w *recordWriter) finish(wait time.Duration) {
	w.mu.Lock()
	idle := w.idle
	w.mu.Unlock()
	if idle == nil {
		return
	}
	select {
	case <-idle:
	case <-time.After(wait):
	}
}
