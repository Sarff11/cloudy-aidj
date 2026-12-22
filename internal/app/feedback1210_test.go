package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

// Shuffling a list starts from any of its songs that play, not always the
// first, and never from one that does not.
func TestShuffleStartsAnywhere(t *testing.T) {
	tracks := make([]music.Track, 20)
	for i := range tracks {
		tracks[i] = fixtureSong(int64(i + 1))
	}
	tracks[0] = withRights(tracks[0], 0, &fixturePrivilege{St: -200}) // taken down
	starts := map[int]bool{}
	for range 200 {
		at := randomPlayable(tracks)
		if at == 0 {
			t.Fatal("started from a song that does not play")
		}
		starts[at] = true
	}
	if len(starts) < 5 {
		t.Fatalf("started from only %v", starts)
	}
	a := newTestApp()
	a.playList(tracks, true)
	if a.pl.Mode() != player.ModeShuffle {
		t.Fatalf("shuffled play left the mode at %v", a.pl.Mode())
	}
	a.playList(tracks, false)
	if a.pl.Shuffle() {
		t.Fatal("playing in order stayed shuffled")
	}
}

// Turning the play mode over and over shows one toast, saying the mode
// chosen last, in place of the one before, not a stack of them.
func TestModeToastsReplaceEachOther(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "song", Duration: 200000}), fixtureTrack(2, music.Track{Name: "two", Duration: 200000})})
	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()
	for range 2 {
		// The button, not the toast that names the mode too.
		if err := tt.Click(a.pl.Mode().Name()); err != nil {
			t.Fatalf("no mode button for %s: %v", a.pl.Mode().Name(), err)
		}
		tt.Frame()
		tt.Frame()
	}
	// Two clicks: 列表循环, then 单曲循环. The button now says 单曲循环, and
	// so does the one toast; 列表循环 shows nowhere.
	if a.pl.Mode() != player.ModeOne {
		t.Fatalf("mode %v after two clicks", a.pl.Mode())
	}
	if _, ok := tt.Find("列表循环"); ok {
		t.Fatal("the first toast still shows beside the second")
	}
}
