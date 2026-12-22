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

// The glow round a line set large reaches past the line's padding: the
// lyrics pane clipped it at its left and top, a hard edge in the light
// (#596). With the room the pane keeps, it fades out smoothly across where
// the pane's lines begin, and the lines are where they were.
func TestLyricGlowNotCutByThePane(t *testing.T) {
	line := lyrics.Line{At: 0, End: 9 * time.Second, Text: "わたしは", Timed: true}
	for k, r := range []rune(line.Text) {
		s := time.Duration(k) * time.Second
		line.Words = append(line.Words, lyrics.Word{Text: string(r), Start: s, End: s + time.Second})
	}
	// frame draws the line in the lyrics' pane as Now Playing sets it, with
	// the room the pane keeps for the glow or without.
	frame := func(room bool) (*image.RGBA, ui.Rect) {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.NpLight, a.settings.GlowLevel, a.settings.LyricScale = true, 1, 1.6
		a.settings.LyricPerspective = false
		a.more.npPaneW = 1040
		a.glowColor = white
		a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "x", Duration: 60000})})
		a.pl.Hold(2500 * time.Millisecond)
		lines := []lyrics.Line{line}
		tt := ui.NewTester(func() {
			a.liveHere()
			c := ui.Current()
			c.Root().Style(style.Background(style.RGB(20, 24, 60)))
			ui.Column().Style(style.Position(style.Absolute), style.Left(100), style.Top(60), style.Width(500), style.Height(250)).Children(func() {
				a.timedLines(timedLines{
					lines: func() []lyrics.Line { return lines },
					pos:   a.pl.Position,
					cur:   lyrics.Index,
					seek:  func(time.Duration) {},
					style: func(pane ui.Rect) linesStyle {
						st := a.lyricStyle(pane, 360, false)
						st.edges = false // nothing faded at the top, to hide the step
						if !room {
							st.room, st.top = 0, 0
						}
						return st
					},
				})
			})
		}, 700, 360)
		settle(tt)
		settle(tt)
		at, ok := tt.Find(line.Text)
		if !ok {
			t.Fatal("no line")
		}
		return tt.Image(), at
	}
	img, at := frame(true)
	if _, was := frame(false); at.X != was.X || at.Y != was.Y {
		t.Fatalf("the room moved the line from %+v to %+v", was, at)
	}
	step := func(a, b image.Point) int {
		return absInt(int(img.RGBAAt(a.X, a.Y).R) - int(img.RGBAAt(b.X, b.Y).R))
	}
	// Across the line's left edge, where the pane began, and its top.
	x, y := int(at.X), int(at.Y+at.H/2)
	if s := step(image.Pt(x-1, y), image.Pt(x, y)); s > 2 {
		t.Errorf("the glow steps by %d across the pane's left edge", s)
	}
	x, y = int(at.X+60), int(at.Y)
	if s := step(image.Pt(x, y-1), image.Pt(x, y)); s > 2 {
		t.Errorf("the glow steps by %d across the pane's top", s)
	}
}
