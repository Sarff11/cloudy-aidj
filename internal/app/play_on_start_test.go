package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// The queue of last time plays on from where it was left only when the
// listener chose so, and a song they opened before it was back stays as they
// left it, playing or paused.
func TestPlayOnStartRestoresAccordingToSetting(t *testing.T) {
	isolateSessionPath(t)
	isolateResumePath(t)
	dir := t.TempDir()
	song := func(id int64, name string) music.Track {
		return fixtureTrack(id, music.Track{Name: name, Duration: 200000, LocalPath: filepath.Join(dir, name+".mp3")})
	}
	before := newTestApp()
	before.pl.Cue([]music.Track{song(-1, "kept")})
	before.pl.Seek(23 * time.Second)
	before.saveSession()

	open := func(a *app) { a.playDropped([]music.Track{song(-9, "opened")}, 0) }
	for _, c := range []struct {
		name    string
		enabled bool
		first   func(a *app)
		cur     string
		playing bool
	}{
		{"off", false, func(a *app) {}, "kept", false},
		{"on", true, func(a *app) {}, "kept", true},
		{"on, a song opened", true, open, "opened", true},
		{"on, a song opened and paused", true, func(a *app) { open(a); a.pl.TogglePlay() }, "opened", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := newTestApp()
			t.Cleanup(func() { a.pl.Clear() })
			a.settings.PlayOnStart = c.enabled
			c.first(a)
			a.restoreSession()
			cur := a.pl.Current()
			if cur == nil || cur.Name != c.cur || a.pl.Playing() != c.playing {
				t.Fatalf("on %+v, playing %v; want %s, playing %v", cur, a.pl.Playing(), c.cur, c.playing)
			}
			if at := a.pl.Position(); c.cur == "kept" && at != 23*time.Second {
				t.Errorf("at %v, want 23s", at)
			}
		})
	}
}
