package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
)

// The last line may begin between two readings of the clock that a redraw
// takes: the lyrics then wait for no line after it.
func TestLastLineBeginsAsLyricsRedraw(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "x", Duration: 400000})})
	a.pl.Hold(0)
	const last = 10 * time.Second
	lines := []lyrics.Line{{At: 0, Text: "a"}, {At: last, Text: "b"}}
	at, step := time.Duration(0), time.Duration(0)
	tt := ui.NewTester(func() {
		a.liveHere()
		a.npK = ui.NewAnimated(1, npOpening)
		a.timedLines(timedLines{
			lines: func() []lyrics.Line { return lines },
			pos:   func() time.Duration { at += step; return at },
			cur:   lyrics.Index,
			dots:  true,
			seek:  func(time.Duration) {},
			style: func(pane ui.Rect) linesStyle { return a.lyricStyle(pane, 600, false) },
		})
	}, 600, 600)
	tt.Frame()
	step = time.Microsecond
	for before := range 12 {
		at = last - time.Duration(before)*step
		a.redraw()
		tt.Frame()
	}
}
