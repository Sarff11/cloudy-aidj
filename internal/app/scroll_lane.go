package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A scroll bar lies over what scrolls, at its edge, and shows as the pointer
// is over it: content that reaches there is covered just as it is pointed at.
// Whatever scrolls keeps a lane clear for its bar, barLane wide, or slimLane
// where a small pane has only a narrow margin (slimBar).
const (
	barLane  = 12 // the bar's track: its thumb 6 wide, and 3 on either side
	slimLane = 8  // a slim bar's: 4 wide, and 2
)

// barBeside has the bar of scroll run in the margin at the right of what
// holds it, margin wide: scroll reaches out over the margin, and its content
// stays where it was, or as far in as the bar takes.
func barBeside(scroll ui.Element, margin float32) ui.Element {
	return scroll.Style(s.MarginRight(-margin), s.PaddingRight(max(margin, barLane)))
}

// slimBar is barBeside with a slim bar, for the list of a small pane, whose
// margin is narrow. The bar ends clear from the list's top and foot, short of
// the pane's round corners.
func slimBar(scroll ui.Element, margin, top, foot float32) ui.Element {
	return scroll.ScrollbarStyle(ui.ScrollbarStyle{ThumbWidth: 4, TrackWidth: slimLane}).
		ScrollbarInsets(s.Pad(top, 0, foot, 0)).
		Style(s.MarginRight(-margin), s.PaddingRight(max(margin, slimLane)))
}
