package app

import (
	"fmt"
	"time"
)

// The desktop lyrics' options of #233, #255 and #173: kept on the desktop,
// no unlock button, where the lines line up, how opaque they are, and the
// line coming in as it changes.

// deskOpacityMin is the least DeskOpacity: fainter, the lyrics are hard to
// find on the screen at all.
const deskOpacityMin = 0.3

// deskOpacity is how opaque the lyrics are.
func (a *app) deskOpacity() float32 {
	if o := a.settings.DeskOpacity; o > 0 {
		return float32(max(deskOpacityMin, min(o, 1)))
	}
	return 1
}

// deskAlign is where lying lines line up: how much of each is to the left of
// where they do, 0 for by the left.
func (a *app) deskAlign() float32 {
	switch a.settings.DeskAlign {
	case "left":
		return 0
	case "right":
		return 1
	}
	return 0.5
}

// deskAligns are DeskAlign's choices, as the panel offers them.
var deskAligns = []struct{ id, label string }{{"left", "靠左"}, {"", "居中"}, {"right", "靠右"}}

// sinkDesk puts the lyrics back under the other windows, kept on the
// desktop, their unlock button just over them: both under the others.
func (a *app) sinkDesk() {
	if !a.settings.DeskDown || a.deskWin == nil || a.deskFly.win != nil {
		return
	}
	if u := a.desk.unlockWin; u != nil && u.IsVisible() {
		sinkWindow(u.NativeHandle())
	}
	sinkWindow(a.deskWin.NativeHandle())
}

// deskSwap is the line of the lying lyrics changing: the new one rising in
// as the one before goes up and out (#173), from at; zero, none is.
type deskSwap struct {
	key      string // the line showing: when it is sung, and its words
	at       time.Time
	old      deskMain // the line before, going, and what showed under it
	oldNext  string
	oldOff   float32  // how far it had slid, too long for the room
	lastMain deskMain // the line showing, and under it, for the next swap
	lastNext string
}

// How the line changes: the new one in over deskSwapIn, rising deskSwapRise
// DIPs, the old out over deskSwapOut, rising as far; in Lite, both fade
// only, quicker.
const (
	deskSwapIn     = 320 * time.Millisecond
	deskSwapOut    = 150 * time.Millisecond
	deskSwapLiteIn = 180 * time.Millisecond
	deskSwapRise   = 8
)

// deskSwapping notes the line m, with next under it, showing at now, and
// returns how far in the new line is and how far out the old one, 1 for
// none changing, and whether they still go. The line changes at once with motion off, the switch off,
// or while it flies out of its button or back.
func (a *app) deskSwapping(now time.Time, m deskMain, next string, flying bool) (in, out float32, going bool) {
	s := &a.desk.swap
	key := fmt.Sprintf("%d\x00%s", m.at, m.text)
	if key != s.key {
		if s.key != "" && !a.settings.DeskStill && a.motion != motionOff && !flying && s.lastMain.text != "" {
			s.old, s.oldNext, s.at = s.lastMain, s.lastNext, now
			s.oldOff = 0
			if sl := &a.deskSlider; sl.line == s.old.text {
				s.oldOff = sl.off
			}
		} else {
			s.at = time.Time{}
		}
		s.key = key
	}
	s.lastMain, s.lastNext = m, next
	if s.at.IsZero() {
		return 1, 1, false
	}
	dur, outDur := deskSwapIn, deskSwapOut
	if a.motion != motionFull {
		dur, outDur = deskSwapLiteIn, deskSwapLiteIn
	}
	gone := now.Sub(s.at)
	if gone >= max(dur, outDur) {
		s.at = time.Time{}
		return 1, 1, false
	}
	return clamp01(float32(gone) / float32(dur)), clamp01(float32(gone) / float32(outDur)), true
}

// deskSwapPose is where the new line is, in, and the old one, out: faded
// and risen in Full, faded only else.
func (a *app) deskSwapPose(in, out float32) (inAlpha, inY, outAlpha, outY float32) {
	inAlpha, outAlpha = easeOutCubic(in), 1-easeOutCubic(out)
	if a.motion == motionFull {
		// Critically damped: in place without passing it.
		inY = deskSwapRise * (1 - easeOutCubic(in))
		outY = -deskSwapRise * easeOutCubic(out)
	}
	return
}
