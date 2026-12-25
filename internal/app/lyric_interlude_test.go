package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
)

// The dots show through an intro and a long interlude, a second after the
// line before ends, and not through a short pause (#428).
func TestInterludeAfterLine(t *testing.T) {
	s := time.Second
	lines := []lyrics.Line{
		{At: 8 * s, End: 10 * s, Text: "一"},
		{At: 11 * s, End: 13 * s, Text: "二"},
		{At: 20 * s, End: 22 * s, Text: "三"},
	}
	for _, c := range []struct {
		cur      int
		next     int
		from, to time.Duration
	}{
		{-1, 0, 0, 8 * s},      // the intro
		{0, -1, 0, 0},          // a pause of a second
		{1, 2, 14 * s, 20 * s}, // seven seconds: from a second after
		{2, -1, 0, 0},          // the outro: no line to come
	} {
		next, from, to := interludeAfterLine(lines, c.cur)
		if next != c.next || next >= 0 && (from != c.from || to != c.to) {
			t.Errorf("after line %d: %d %v–%v, want %d %v–%v", c.cur, next, from, to, c.next, c.from, c.to)
		}
	}
	// A short intro shows none.
	if next, _, _ := interludeAfterLine([]lyrics.Line{{At: 3 * s, End: 4 * s}}, -1); next != -1 {
		t.Errorf("a three-second intro showed the dots")
	}
}

// Through a break the dots open where the next line will come and the
// lyrics go to them; as it begins they close up, and it comes to rest
// where it would have without them, in every motion level.
func TestInterludeDotsGiveWay(t *testing.T) {
	for _, m := range []string{"", "lite", "off"} {
		// rest returns where the line after the break came to rest, and how
		// far its middle is from the middle of the line before it, through
		// the break if through is set.
		rest := func(through bool) (ui.Rect, float32) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.NpCalm = false
			a.settings.Motion = m
			a.nowPlaying = true
			a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "x", Duration: 60000})})
			// Each line lasts six seconds at most: the sixth ends at 16 s,
			// and the break runs from 17 s to 30 s, far enough down the
			// lines for them to scroll to it.
			a.pl.SetLyrics(lyrics.Build("[00:00]一\n[00:02]二\n[00:04]三\n[00:06]四\n[00:08]五\n[00:10]第六句\n[00:30]第七句\n[00:34]八\n[00:36]九\n[00:38]十", "", ""))
			tt := ui.NewTester(a.view, 1100, 760)
			tt.SetScale(0.25)
			settle := func() {
				a.redraw()
				for range 4 {
					tt.Frame()
					tt.Advance(time.Second)
				}
				tt.Frame()
			}
			// apart is the line after the break, and how far under the one
			// before it its middle is.
			apart := func() (ui.Rect, float32) {
				before, ok := tt.Find("第六句")
				line, found := tt.Find("第七句")
				if !ok || !found {
					t.Fatalf("motion %q: no line", m)
				}
				return line, line.Y + line.H/2 - before.Y - before.H/2
			}
			if through {
				a.pl.Seek(31 * time.Second)
				a.redraw()
				settle()
				_, closed := apart()
				a.pl.Seek(20 * time.Second)
				a.redraw()
				settle()
				_, open := apart()
				want := interludeHeight(linesStyle{size: 30 * a.lyricScale() * npLyricGrow(a.more.npPaneW)}) + interludeGap
				// The line before, sung until the break, is at rest in both.
				if abs32(open-closed-want) > 1 {
					t.Errorf("motion %q: the dots took %v, want %v", m, open-closed, want)
				}
			}
			a.pl.Seek(31 * time.Second)
			a.redraw()
			settle()
			return apart()
		}
		after, gap := rest(true)
		straight, plain := rest(false)
		if abs32(gap-plain) > 1 {
			t.Errorf("motion %q: the dots stayed with the line sung: %v apart, %v without", m, gap, plain)
		}
		if abs32(after.Y-straight.Y) > 1 {
			t.Errorf("motion %q: the line came to rest at %v after the dots, %v without", m, after.Y, straight.Y)
		}
	}
}
