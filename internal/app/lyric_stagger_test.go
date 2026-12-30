package app

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

// staggered is the lyrics of timedApp come to rest at line at, with what
// looks at how they move.
type staggered struct {
	*testing.T
	a     *app
	tt    *ui.Tester
	lines []lyrics.Line
}

func newStaggered(t *testing.T, at int, set func(a *app)) *staggered {
	a, tt, lines := timedApp()
	if set != nil {
		set(a)
	}
	st := &staggered{t, a, tt, lines}
	st.seek(at)
	st.rest()
	return st
}

func (st *staggered) seek(i int) {
	st.a.pl.Seek(st.lines[i].At)
	st.a.redraw()
	st.tt.Frame()
}

func (st *staggered) rest() {
	for range 6 {
		settle(st.tt)
	}
}

// at is where the lines from from to to show.
func (st *staggered) at(from, to int) []ui.Rect {
	st.Helper()
	var all []ui.Rect
	for i := from; i <= to; i++ {
		r, ok := st.tt.Find(st.lines[i].Text)
		if !ok {
			st.Fatalf("no line %d", i)
		}
		all = append(all, r)
	}
	return all
}

func mid(r ui.Rect) float32 { return r.Y + r.H/2 }

// The song going on a line, each line leaves later than the one over it, the
// ones above together; going back, each later than the one under it. They all
// come to where they go as a block.
func TestLyricLinesLeaveOneAfterAnother(t *testing.T) {
	for _, c := range []struct {
		name     string
		from, to int
		first    int // the lines looked at, in the order they leave
		dir      int
	}{{"on", 9, 10, 9, 1}, {"back", 10, 9, 10, -1}, {"back three", 12, 9, 12, -1}} {
		t.Run(c.name, func(t *testing.T) {
			block := newStaggered(t, c.from, func(a *app) { a.settings.LyricStagger = false })
			block.seek(c.to)
			block.rest()
			st := newStaggered(t, c.from, nil)
			before := st.at(8, 13)
			st.seek(c.to)
			for range 12 {
				st.tt.Frame()
			}
			gone := func(i int) float32 {
				return (mid(before[i-8]) - mid(st.at(i, i)[0])) * float32(c.dir)
			}
			for i := c.first; i+c.dir >= 8 && i+c.dir <= c.first+3 && i+c.dir <= 13; i += c.dir {
				if a, b := gone(i), gone(i+c.dir); a <= b+1 {
					t.Errorf("line %d went %v by now, line %d after it %v", i, a, i+c.dir, b)
				}
			}
			st.rest()
			want, got := block.at(8, 13), st.at(8, 13)
			for i := range want {
				if abs32(mid(want[i])-mid(got[i])) > 0.01 {
					t.Errorf("line %d rests at %v, as a block at %v", 8+i, mid(got[i]), mid(want[i]))
				}
			}
		})
	}
}

// Lines following fast, and turning back on the way, go on from where they
// are at the speed they have, and come no nearer to each other than they are
// at rest, the scroll bouncing or not.
func TestLyricLinesNeverMeet(t *testing.T) {
	for _, arc := range []bool{false, true} {
		st := newStaggered(t, 8, func(a *app) {
			a.settings.LyricPerspective, a.settings.LyricBounce = arc, 1
		})
		was := st.at(6, 16)
		least := float32(1e9)
		for i := range was[1:] {
			least = min(least, mid(was[i+1])-mid(was[i]))
		}
		moved := make([]float32, len(was))
		look := func(to int) {
			now := st.at(6, 16)
			for i := range now {
				if i > 0 && mid(now[i])-mid(now[i-1]) < least-1 {
					t.Errorf("arc %v, to %d: line %d is %v from the one before, %v at rest", arc, to, 6+i, mid(now[i])-mid(now[i-1]), least)
				}
				d := mid(now[i]) - mid(was[i])
				if abs32(d-moved[i]) > 10 {
					t.Errorf("arc %v, to %d: line %d went %v in a frame, %v the frame before", arc, to, 6+i, d, moved[i])
				}
				moved[i] = d
			}
			was = now
		}
		for _, to := range []int{9, 10, 11, 12, 11, 10, 11} {
			st.a.pl.Seek(st.lines[to].At)
			st.a.redraw()
			for range 9 {
				st.tt.Frame()
				look(to)
			}
		}
	}
}

// The lines come to rest, the glide asks for no more frames.
func TestLyricStaggerComesToRest(t *testing.T) {
	st := newStaggered(t, 9, nil)
	st.seek(10)
	st.tt.Frame()
	if !st.tt.FrameRequested() {
		t.Fatal("the lines do not move")
	}
	for range 80 {
		st.tt.Frame()
	}
	if st.tt.FrameRequested() {
		t.Error("frames are still asked for 1.3 s after")
	}
}

// Scrolled on the way, the lines stay with the wheel: they close up and none
// goes on by itself.
func TestLyricStaggerLetsGoToTheWheel(t *testing.T) {
	st := newStaggered(t, 9, nil)
	rest := []float32{mid(st.at(8, 8)[0]), mid(st.at(9, 9)[0])}
	st.seek(10)
	for range 8 {
		st.tt.Frame()
	}
	sung := mid(st.at(10, 10)[0])
	st.tt.Wheel(ui.Point{X: 200, Y: 300}, 0, -40, true, 0)
	for range 12 {
		st.tt.Frame()
	}
	was := st.at(8, 13)
	// Within the frame it went on before the wheel was seen.
	if d := mid(was[2]) - sung; abs32(d-40) > 8 {
		t.Errorf("the line sung went %v with a wheel of 40", d)
	}
	for i := range was[1:] {
		if gap := mid(was[i+1]) - mid(was[i]); abs32(gap-(rest[1]-rest[0])) > 0.1 {
			t.Errorf("line %d is %v from the one before, %v at rest", 9+i, gap, rest[1]-rest[0])
		}
	}
	for range 30 {
		st.tt.Frame()
	}
	for i, r := range st.at(8, 13) {
		if abs32(mid(r)-mid(was[i])) > 0.1 {
			t.Errorf("line %d went on from %v to %v", 8+i, mid(was[i]), mid(r))
		}
	}
}

// Switched off, with less motion, and brought far, the lines move as a block;
// laid out anew, or pushed down by the dots of a break, they do too.
func TestLyricLinesMoveAsABlock(t *testing.T) {
	for name, c := range map[string]struct {
		set func(a *app)
		do  func(st *staggered)
	}{
		"off":  {func(a *app) { a.settings.LyricStagger = false }, func(st *staggered) { st.seek(10) }},
		"lite": {func(a *app) { a.motion = motionLite }, func(st *staggered) { st.seek(10) }},
		"dots": {nil, func(st *staggered) {
			st.a.pl.Seek(st.lines[9].At + 2*time.Second)
			st.a.redraw()
			st.tt.Frame()
		}},
		"far":   {nil, func(st *staggered) { st.seek(30) }},
		"sized": {nil, func(st *staggered) { st.a.settings.LyricScale = 1.2; st.a.redraw(); st.tt.Frame() }},
	} {
		t.Run(name, func(t *testing.T) {
			st := newStaggered(t, 9, c.set)
			c.do(st)
			st.tt.Frame()
			was := st.at(11, 16)
			for range 10 {
				st.tt.Frame()
			}
			now := st.at(11, 16)
			for i := range now {
				if d := (mid(now[i]) - mid(was[i])) - (mid(now[0]) - mid(was[0])); abs32(d) > 0.1 {
					t.Errorf("line %d went %v further than line 11", 11+i, d)
				}
			}
		})
	}
}

// Settings of before the lines went one after another have them do so, and
// switched off they stay so.
func TestLyricStaggerSettingKept(t *testing.T) {
	s := defaultSettings()
	if err := json.Unmarshal([]byte(`{"lyricBlur":false}`), &s); err != nil {
		t.Fatal(err)
	}
	if !s.LyricStagger {
		t.Fatal("old settings move the lines as a block")
	}
	s.LyricStagger = false
	s.path = filepath.Join(t.TempDir(), "settings.json")
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	if loadSettingsFrom(s.path).LyricStagger {
		t.Error("switched off, it came back on")
	}
}
