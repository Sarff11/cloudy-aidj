package app

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/picture"
)

// The settings' switches take the cover's color while the pane shows, its
// exit included: closing it flashed them in the listener's own color as
// the pane went (#97).
func TestSettingsKeepCoverAccentAsTheyClose(t *testing.T) {
	for _, follow := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.AccentCover = follow
		a.settings.Accent = "#e5484d"
		a.motion = motionFull
		url := "https://fixture.invalid/c"
		a.art.add(picture.Sized(url, 600)+"#backdrop", &artwork{tint: s.RGB(20, 160, 40)})
		a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "曲", Duration: 180000, Album: music.Album{ImageURL: url}})})
		a.pl.SetLyrics(nil)
		// The view runs once: the theme's accent is read as it stands.
		var win *ui.Context
		tt := ui.NewTester(func() { win = ui.Current(); a.view() }, 1200, 800)
		// The switches' color, which the theme keeps as AccentPressed.
		accent := func() s.Color { return win.Theme().AccentPressed }
		settle(tt)
		closed := accent()
		a.settingsView.open = true
		a.redraw()
		settle(tt)
		settle(tt)
		open := accent()
		if open == win.Theme().Accent && !follow {
			t.Fatalf("follow=%v: the open settings did not take the cover's color (%v)", follow, open)
		}
		a.settingsView.open = false
		for _, step := range []time.Duration{0, 30 * time.Millisecond, 60 * time.Millisecond, 120 * time.Millisecond} {
			a.redraw()
			tt.Advance(step)
			tt.Frame()
			if _, shown := tt.Find("外观"); shown && accent() != open {
				t.Errorf("follow=%v: %v into closing the pane shows %v, open it was %v", follow, step, accent(), open)
			}
		}
		for i := 0; i < 60; i++ {
			a.redraw()
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
		if _, shown := tt.Find("外观"); shown {
			t.Fatalf("follow=%v: the pane never went", follow)
		}
		a.redraw()
		tt.Frame()
		if accent() != closed {
			t.Errorf("follow=%v: closed, the accent is %v, was %v before", follow, accent(), closed)
		}
	}
}
