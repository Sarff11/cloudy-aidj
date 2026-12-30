package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/memuse"
	"github.com/nya-owo/cloudy/internal/music"
)

// testPerf is a perfLog that keeps its lines, what happened without the
// numbers, on a clock and with a memory the test sets.
type testPerf struct {
	perfLog
	at    time.Time
	mb    uint64
	lines []string
}

func newTestPerf() *testPerf {
	p := &testPerf{at: time.Unix(1000, 0), mb: 200}
	p.now = func() time.Time { return p.at }
	p.read = func() memuse.Use { return memuse.Use{Private: p.mb << 20, Commit: p.mb << 20} }
	p.note = func(format string, args ...any) {
		what, _, _ := strings.Cut(fmt.Sprintf(format, args...), " | ")
		p.lines = append(p.lines, what)
	}
	return p
}

// wait looks every two seconds for d, as the app does.
func (p *testPerf) wait(d time.Duration) {
	for end := p.at.Add(d); p.at.Before(end); {
		p.at = p.at.Add(2 * time.Second)
		p.look()
	}
}

func (p *testPerf) want(t *testing.T, lines ...string) {
	t.Helper()
	if !slices.Equal(p.lines, lines) {
		t.Errorf("wrote %q, want %q", p.lines, lines)
	}
	p.lines = nil
}

// Each change has a line, and one on what it came to once it settled; the
// same again, as every frame says, has none.
func TestPerfLogChanges(t *testing.T) {
	p := newTestPerf()
	song := music.TrackKey{Ref: neteaseRef(1)}
	p.follow(perfState{page: pageHome}, 0)
	p.follow(perfState{page: pageHome}, 0)
	p.want(t, "first page home")
	p.follow(perfState{page: pagePlaylist}, 0)
	p.wait(2 * time.Second)
	p.follow(perfState{page: pagePlaylist, song: song, np: true}, 0)
	p.wait(20 * time.Second)
	p.want(t, "page home -> playlist", "song changed, now playing opened", "settled")
	p.follow(perfState{page: pagePlaylist, song: song, lyrics: true}, 0)
	p.want(t, "now playing closed, desktop lyrics opened")
}

// Memory that jumps has a line, once, also with no change before it; memory
// that grows slowly has none.
func TestPerfLogJumps(t *testing.T) {
	p := newTestPerf()
	p.wait(10 * time.Second)
	p.mb += 420
	p.wait(20 * time.Second)
	p.want(t, "jumped +420 MB in 2 s")
	for range 20 {
		p.mb += 20
		p.wait(2 * time.Second)
	}
	p.want(t)
}

// A line names the kind of page alone, whatever it shows.
func TestPerfLogNamesNothing(t *testing.T) {
	p := newTestPerf()
	var got string
	p.note = func(format string, args ...any) { got = fmt.Sprintf(format, args...) }
	p.follow(perfState{page: pageSearch, song: music.TrackKey{Ref: neteaseRef(186016)}, np: true}, 24<<20)
	if want := "first page search | 200 MB, commit 200, go 0 + 0 free, covers 24 | on search, now playing"; got != want {
		t.Errorf("wrote %q, want %q", got, want)
	}
}
