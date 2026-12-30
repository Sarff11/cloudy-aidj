package app

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestPlayerBarBlocksClicksBehindIt(t *testing.T) {
	for _, floats := range []bool{false, true} {
		a := playerBarLayoutApp()
		clicked := false
		tt := ui.NewTester(func() {
			ui.ButtonBase().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).OnClick(func() { clicked = true })
			a.playerBarIn(false, floats)
		}, 1200, 780)
		tt.Frame()
		// The padding at the right edge of the bar has no button of its own.
		tt.ClickAt(ui.Point{X: 1160, Y: 780 - playerBarHeight + 20})
		tt.Frame()
		if clicked {
			t.Errorf("floats=%v: click reached the page behind the player bar", floats)
		}
	}
}
