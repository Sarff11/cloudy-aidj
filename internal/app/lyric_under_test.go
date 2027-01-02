package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
)

// 歌词字号 sizes the translation under a line with the line, at once: it kept
// its size, tiny under large lyrics (#881).
func TestTranslationSizesWithItsLine(t *testing.T) {
	for _, perspective := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.LyricPerspective, a.settings.LyricTrans, a.settings.NpCalm, a.settings.Motion = perspective, true, false, "off"
		a.nowPlaying = true
		a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "x", Duration: 60000})})
		a.pl.SetLyrics(lyrics.Build("[00:00]one\n[00:20]two", "[00:00]译文\n[00:20]次句", ""))
		tt := ui.NewTester(a.view, 1200, 800)
		tall := func() float32 {
			a.redraw()
			for range 3 {
				tt.Advance(time.Second)
				tt.Frame()
			}
			u, ok := tt.Find("译文")
			if !ok {
				t.Fatalf("no translation in %q", tt.Texts())
			}
			return u.H
		}
		plain := tall()
		for _, k := range []float64{0.7, 1.6} {
			a.settings.LyricScale = k
			if got := tall() / plain; abs32(got-float32(k)) > 0.05 {
				t.Errorf("perspective %v, at a size of %v the translation is %v as tall", perspective, k, got)
			}
		}
		tt.Close()
	}
}
