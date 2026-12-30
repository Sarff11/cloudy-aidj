package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
)

// timedApp is the lyrics of forty lines in a pane of their own.
func timedApp() (*app, *ui.Tester, []lyrics.Line) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LyricPerspective = false
	a.motion = motionFull
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "x", Duration: 400000})})
	var lines []lyrics.Line
	for i := range 40 {
		lines = append(lines, lyrics.Line{At: time.Duration(i) * 8 * time.Second, Text: fmt.Sprintf("第 %d 句", i)})
	}
	tt := ui.NewTester(func() {
		a.liveHere()
		// As over Now Playing open, where the lines glide.
		a.npK = ui.NewAnimated(1, npOpening)
		a.timedLines(timedLines{
			lines: func() []lyrics.Line { return lines },
			pos:   a.pl.Position,
			cur:   lyrics.Index,
			dots:  true,
			seek:  func(time.Duration) {},
			style: func(pane ui.Rect) linesStyle { return a.lyricStyle(pane, 600, false) },
		})
	}, 600, 600)
	return a, tt, lines
}

// The frame the glide jumps to the next line, the offset moves a line on and
// the lag holds the lines back as far: each line shows where it was, and fades
// at the pane's edges as it did the frame before. A line gone out at the top,
// laid out over the pane's top, stays faded out: it faded as if a line lower,
// and showed for that frame, a flash at the lyrics' top (#202).
func TestLyricEdgeHoldsAsTheOffsetJumps(t *testing.T) {
	const view, step = float32(500), float32(70) // the pane, and how far the next line is
	g := &lyricGlide{set: ui.NewSignal(float32(0)), lag: ui.NewSignal(float32(0))}
	for _, at := range []float32{-30, -10, 10, 40, 250, 470, 490} {
		// The line's middle at the pane's at, laid out so far down the lines,
		// nothing held back.
		g.set.Set(0)
		g.lag.Set(0)
		before := lineEdge(at-g.at(), view)
		// The next frame: the offset a line on, the lines held back by as much.
		g.set.Set(step)
		g.lag.Set(-step)
		jumped := lineEdge(at-g.at(), view)
		if diff := jumped - before; diff > 0.001 || diff < -0.001 {
			t.Errorf("a line %v from the pane's top fades to %.3f the frame the offset jumps, %.3f before", at, jumped, before)
		}
	}
	// Gone out at the top, it shows not at all.
	g.set.Set(step)
	g.lag.Set(-step)
	if e := lineEdge(-10-g.at(), view); e != 0 {
		t.Errorf("the line gone out at the top shows at %.3f as the offset jumps", e)
	}
}

// In the lyrics' pane too: the frame the next line begins, no line has moved
// yet, the offset gone on and the lines held back as far (#202).
func TestLyricLinesHoldAsTheOffsetJumps(t *testing.T) {
	a, tt, lines := timedApp()
	a.pl.Seek(lines[8].At)
	a.redraw()
	for range 4 {
		settle(tt)
	}
	middle := func(i int) float32 {
		r, ok := tt.Find(lines[i].Text)
		if !ok {
			t.Fatalf("no line %d", i)
		}
		return r.Y + r.H/2
	}
	before := []float32{middle(7), middle(8), middle(9)}
	a.pl.Seek(lines[9].At)
	a.redraw()
	tt.Frame()
	for k, was := range before {
		if at := middle(7 + k); abs32(at-was) > 2 {
			t.Errorf("line %d moved at once, from %v to %v", 7+k, was, at)
		}
	}
	for range 4 {
		settle(tt)
	}
	if at := middle(9); at >= before[2]-10 {
		t.Errorf("the lines did not go on to the line sung: at %v, was %v", at, before[2])
	}
}
