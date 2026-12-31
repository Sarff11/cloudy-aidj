package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// A count of the time goes on however often the state is read again, and
// waits anew where another time is asked for.
func TestTickingThroughRedraws(t *testing.T) {
	l := newLive()
	on, every := true, 30*time.Second
	tt := ui.NewTester(func() {
		livesIn(l)
		tick := ticking(func() time.Duration { return every }, func() bool { return on })
		ui.Text(func() string { return fmt.Sprintf("%d 次", tick()) })
	}, 200, 100)
	tt.Frame()
	pass := func(d time.Duration, want string) {
		t.Helper()
		for ; d > 0; d -= 7 * time.Second {
			tt.Advance(7 * time.Second)
			l.changed()
			tt.Frame()
		}
		if !tt.HasText(want) {
			t.Fatalf("%q, want %s", tt.Texts(), want)
		}
	}
	pass(630*time.Second, "21 次")
	every = 60 * time.Second
	l.changed()
	pass(630*time.Second, "31 次")
	on = false
	l.changed()
	pass(630*time.Second, "31 次")
}

// The playlist showing is asked for again as its count of songs changed, or
// after a while, not every half minute.
func TestPlaylistStale(t *testing.T) {
	a := newTestApp()
	ref, now := neteaseRef(5), time.Now()
	if !a.playlistStale(ref, now) {
		t.Fatal("one that never came is not asked for")
	}
	a.playlists[ref] = &music.Playlist{ID: ref.ID, TrackCount: 10}
	a.playlistAt = map[music.Ref]time.Time{ref: now}
	if a.playlistStale(ref, now.Add(time.Minute)) {
		t.Fatal("asked for again after a minute")
	}
	a.mine = []music.Playlist{{ID: ref.ID, TrackCount: 10}}
	if a.playlistStale(ref, now.Add(time.Minute)) {
		t.Fatal("asked for again with as many songs")
	}
	a.mine[0].TrackCount = 11
	if !a.playlistStale(ref, now.Add(time.Minute)) {
		t.Fatal("a song put in elsewhere is not noticed")
	}
	a.mine = nil
	if !a.playlistStale(ref, now.Add(playlistWhole)) {
		t.Fatal("never asked for again")
	}
}
