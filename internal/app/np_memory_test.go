package app

import (
	"runtime"
	"testing"
	"time"
	"weak"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// Closing Now Playing used to keep its background canvas for the whole session.
func TestNowPlayingReleasesBackdrop(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "song", Duration: 200000})})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 900, 600)
	a.nowPlaying = true
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	tt.Image()
	if a.backdropCache.canvas == nil {
		t.Fatal("Now Playing did not create its backdrop")
	}
	old := weak.Make(a.backdropCache.canvas)
	a.nowPlaying = false
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	tt.Image()
	if a.backdropCache.canvas != nil || a.backdropCache.before != nil {
		t.Fatal("the closed view retained its backdrop")
	}
	runtime.GC()
	if old.Value() != nil {
		t.Fatal("the closed view's canvas is still referenced")
	}
	runtime.KeepAlive(a)
	runtime.KeepAlive(tt)
}

// An intermediate redraw must preserve the frame that settles the transition.
func TestNowPlayingSettleSurvivesRedraw(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{fixtureSong(1)})
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 900, 600)
	tt.Advance(time.Second)
	a.nowPlaying = false
	a.redraw()
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	a.redraw()
	tt.Frame()
	if a.npAt() == 0 || !tt.HasText("待播清单") {
		t.Fatal("the closing transition settled early")
	}
	tt.Advance(time.Second)
	tt.Frame()
	if a.npAt() != 0 || tt.HasText("待播清单") {
		t.Fatal("the closing transition lost its settle frame after a redraw")
	}
}
