package diag

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// A logFile is a log in the user data directory that starts again past max
// bytes, keeping the one before as name.1.
type logFile struct {
	name string
	max  int64

	mu   sync.Mutex
	path string
	f    *os.File
	size int64
}

var (
	diag = logFile{name: "cloudy.log", max: 2 << 20}
	// perf is apart from diag: a line for every page and song would push
	// the errors out of it.
	perf = logFile{name: "perf.log", max: 1 << 20}
)

// Start opens the logs, after what was kept of the last launch, and
// notes which version is running.
func Start(version string) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return
	}
	Open(dir)
	Note("start: version %s", version)
	Perf("start: version %s, %s/%s", version, runtime.GOOS, runtime.GOARCH)
}

// Open starts logging in dir and returns a function to close the logs.
func Open(dir string) func() {
	os.MkdirAll(dir, 0o700)
	closeDiag, closePerf := diag.start(dir), perf.start(dir)
	return func() {
		closeDiag()
		closePerf()
	}
}

// Path is where cloudy.log is, or "" before Start. The others are beside it.
func Path() string {
	perf.sync()
	return diag.sync()
}

// PerfPath is where perf.log is, or "" before Start.
func PerfPath() string { return perf.sync() }

// Note adds a line to cloudy.log, if it is open.
func Note(format string, args ...any) { diag.note(format, args...) }

// Perf adds a line to perf.log, if it is open: how much memory the app
// takes, and what it did then. No names of songs, playlists or people, nor
// what was searched for, go in it: listeners post it in public.
func Perf(format string, args ...any) { perf.note(format, args...) }

func (l *logFile) start(dir string) func() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil {
		return func() {}
	}
	l.path = filepath.Join(dir, l.name)
	l.open()
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.f != nil {
			l.f.Close()
		}
		l.f, l.path, l.size = nil, "", 0
	}
}

// open opens the log to add to it. The caller holds l.mu.
func (l *logFile) open() {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		l.f = nil
		return
	}
	l.f = f
	l.size = 0
	if st, err := f.Stat(); err == nil {
		l.size = st.Size()
	}
}

// sync writes the log out, and returns where it is.
func (l *logFile) sync() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil {
		l.f.Sync()
	}
	return l.path
}

func (l *logFile) note(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return
	}
	line := time.Now().Format("2006-01-02 15:04:05.000 ") + fmt.Sprintf(format, args...)
	line = strings.ReplaceAll(line, "\n", " ") + "\n"
	n, _ := l.f.WriteString(line)
	l.size += int64(n)
	if l.size > l.max {
		l.f.Close()
		// Windows renames onto no file that exists.
		os.Remove(l.path + ".1")
		os.Rename(l.path, l.path+".1")
		l.open()
	}
}
