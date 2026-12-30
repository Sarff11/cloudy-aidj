package app

import (
	"math"
	"slices"
	"time"
)

// As the song goes on a line, the lyrics leave one after another rather than
// as one block (逐行错开): the line just sung and those above it first, the
// one sung now a little after, and so on down; going back, from the bottom up.
//
// Each move of the offset is a step of its own, on which every line sets off
// after its own delay, and a line is held back by the sum of what the steps
// still have to go. A spring is linear, so a line caught by the next step
// halfway goes on from where it is at the speed it has. And as in each step
// the lines ahead lead, two lines draw apart on the way, never over each
// other, however fast the lines follow, or turn back (a scroll that bounces
// brings them a few DIPs nearer as it swings back).
const (
	// lyricStaggerEach is how much later than the line before it a line
	// sets off, in seconds; lyricStaggerMost, how late one does at most, for
	// the lines far down not to trail behind the song.
	lyricStaggerEach = 0.045
	lyricStaggerMost = 0.36
	// lyricStaggerOmega is the ω of the lines' springs, quicker than the
	// block's: the line sung, setting off later, is halfway as soon.
	lyricStaggerOmega = 14
	// lyricStaggerClose is how long the lines take to close up where the
	// listener takes hold of them.
	lyricStaggerClose = 0.14
)

// lyricStep is a move of the offset the lines follow one after another.
type lyricStep struct {
	lyricSpring
	start time.Time
	from  int     // the line that sets off first, with those behind it
	dir   int     // 1 as the lines go up, 0 or -1 the way round
	each  float64 // between a line and the next, in seconds
	last  float64 // when the last one sets off
}

// newLyricStep is the offset moving by by to bring line i, of n, to its place
// from where line was stood. A jump over several lines shares the delay among
// them: the lines draw apart as far as over one, and the one sung comes as
// soon.
func newLyricStep(now time.Time, by float64, bounce float32, i, was, n int) lyricStep {
	over, dir := max(1, i-was, was-i), 1
	if by < 0 {
		dir = -1
	}
	st := lyricStep{lyricSpring: newLyricSpring(-by, 0, lyricStaggerOmega, bounce), start: now,
		from: i - dir*over, dir: dir, each: lyricStaggerEach / float64(over)}
	st.last = max(st.delay(0), st.delay(n-1))
	return st
}

// delay is how long after the step begins line i sets off.
func (st *lyricStep) delay(i int) float64 {
	return min(lyricStaggerMost, float64(max(0, (i-st.from)*st.dir))*st.each)
}

// left is what a line setting off after delay has still to go at now.
func (st *lyricStep) left(now time.Time, delay float64) (left, v float64) {
	return st.at(max(0, now.Sub(st.start).Seconds()-delay))
}

// stagger has the steps where they are at now, dropping those all lines are
// through, and returns what the line sung has still to go.
func (g *lyricGlide) stagger(now time.Time) float64 {
	if len(g.steps) == 0 {
		return 0
	}
	g.stepsAt = now
	g.apart.Set(g.apart.Peek() + 1)
	if !g.closing.IsZero() {
		// The offset took what the line sung had to go.
		if now.Sub(g.closing).Seconds() >= lyricStaggerClose {
			g.steps, g.closing = nil, time.Time{}
		}
		return 0
	}
	g.steps = slices.DeleteFunc(g.steps, func(st lyricStep) bool {
		return now.Sub(st.start).Seconds() > st.last && lyricSettled(st.left(now, st.last))
	})
	g.sung = 0
	for i := range g.steps {
		left, _ := g.steps[i].left(now, lyricStaggerEach)
		g.sung += left
	}
	return g.sung
}

// noSteps drops the steps: every line is where the lines as a whole are.
func (g *lyricGlide) noSteps() {
	if len(g.steps) > 0 {
		g.steps, g.closing = nil, time.Time{}
		g.apart.Set(g.apart.Peek() + 1)
	}
}

// closeUp ends the steps, the lines closing up round the line sung: the
// listener took hold of them.
func (g *lyricGlide) closeUp() {
	if len(g.steps) > 0 && g.closing.IsZero() {
		g.closing = g.stepsAt
	}
}

// behind is how much further than the line sung line i has still to go, which
// the lag of the lines as a whole leaves out.
func (g *lyricGlide) behind(i int) float32 {
	g.apart.Get()
	at, open := g.stepsAt, 1.0
	if !g.closing.IsZero() {
		at = g.closing
		open = max(0, 1-g.stepsAt.Sub(at).Seconds()/lyricStaggerClose)
		open *= open
	}
	if len(g.steps) == 0 {
		return 0
	}
	all := -g.sung
	for k := range g.steps {
		left, _ := g.steps[k].left(at, g.steps[k].delay(i))
		all += left
	}
	return float32(all * open)
}

// lyricSettled reports whether left to go at speed v is as good as there.
func lyricSettled(left, v float64) bool { return math.Abs(left) < 0.5 && math.Abs(v) < 20 }
