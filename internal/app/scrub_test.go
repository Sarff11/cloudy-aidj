package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/audio"
	"github.com/nya-owo/cloudy/internal/music"
)

// Dragging the progress bar seeks once, where it is let go: not as the
// pointer moves, even off the thin bar, and not to the end, which would
// play the next song, before it is let go.
func TestScrubSeeksOnRelease(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000})
	a.pl.Cue([]music.Track{tr, namedSong(8, "下一首")})
	a.pl.SetLyrics(nil)
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	defer out.Close()
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	// As a screen reader finds it, which leaves out the player bar's, covered.
	found, ok := tt.AccessNamed("播放进度")
	if !ok {
		t.Fatal("no progress bar")
	}
	bar := found.Bounds
	y := bar.Y + bar.H/2
	at := func(f float32) float32 { return bar.X + bar.W*f }

	tt.Press(ui.Point{X: at(0.25), Y: y}, 0)
	tt.Frame()
	tt.MoveTo(ui.Point{X: at(0.6), Y: y - 40}) // off the bar, above it
	tt.Frame()
	tt.MoveTo(ui.Point{X: at(1) + 30, Y: y + 30}) // past its end, below it
	tt.Frame()
	if pos := a.pl.Position(); pos > 10*time.Second {
		t.Fatalf("seeked to %v while dragging", pos)
	}
	if a.pl.Current().ID != "7" {
		t.Fatal("went to the next song while dragging")
	}
	tt.MoveTo(ui.Point{X: at(0.6), Y: y - 40})
	tt.Frame()
	tt.Release(ui.Point{X: at(0.6), Y: y - 40})
	tt.Frame()
	tt.Frame()
	if pos := a.pl.Position(); pos < 110*time.Second || pos > 130*time.Second {
		t.Errorf("let go at 60%%, at %v", pos)
	}
}
