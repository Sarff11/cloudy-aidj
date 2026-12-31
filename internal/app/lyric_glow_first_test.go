package app

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
)

// A line sung as the lyrics come, as a song's first is, has its glow laid out
// as the line is. Made before the line was, the glow had no width to go by,
// and stood as a column of single letters down the lyrics until the next line.
func TestFirstLineGlow(t *testing.T) {
	const text = "On my own again tonight"
	for name, words := range map[string][]lyrics.Word{"line": nil, "words": {{Text: "On my own ", End: 2 * time.Second}, {Text: "again tonight", Start: 2 * time.Second, End: 4 * time.Second}}} {
		shot := func(light bool) *image.RGBA {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.NpLight, a.settings.GlowLevel = light, 1
			a.settings.LyricPerspective = false
			a.glowColor = white
			a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "x", Duration: 60000})})
			a.pl.Hold(3900 * time.Millisecond)
			lines := []lyrics.Line{{Text: text, Timed: words != nil, Words: words, End: 4 * time.Second}}
			tt := ui.NewTester(func() {
				a.liveHere()
				ui.Current().Root().Style(style.Background(style.RGB(20, 24, 60)))
				ui.Column().Style(fills).Children(func() {
					a.timedLines(timedLines{
						lines: func() []lyrics.Line { return lines },
						pos:   a.pl.Position,
						cur:   lyrics.Index,
						seek:  func(time.Duration) {},
						style: func(pane ui.Rect) linesStyle { return a.lyricStyle(pane, 500, false) },
					})
				})
			}, 700, 500)
			settle(tt)
			settle(tt)
			return tt.Image()
		}
		lit, dark := shot(true), shot(false)
		foot := 0 // of the line's letters
		for y := range dark.Rect.Dy() {
			for x := range dark.Rect.Dx() {
				if dark.RGBAAt(x, y).G > 80 {
					foot = y
				}
			}
		}
		beside, below := 0, 0
		for y := range lit.Rect.Dy() {
			for x := range lit.Rect.Dx() {
				if d := int(lit.RGBAAt(x, y).G) - int(dark.RGBAAt(x, y).G); d < 8 && d > -8 {
					continue
				}
				if y > foot+40 {
					below++
				} else if x > 200 {
					beside++
				}
			}
		}
		if foot == 0 || below > 0 || beside == 0 {
			t.Errorf("%s: the glow lights %d pixels along the line and %d under it, want some and none", name, beside, below)
		}
	}
}
