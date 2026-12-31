package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// With the day's songs playing, the home page draws no frames once their card
// is scrolled away, and goes on as it is back.
func TestDailyCardRestsOutOfSight(t *testing.T) {
	a := newTestApp()
	accentHome(a)
	a.settings.BarSpin = false
	a.settings.DeckHints = deckHints
	for i := range 40 {
		a.featured = append(a.featured, music.Playlist{ID: fmt.Sprint(100 + i), Name: "单"})
	}
	a.profile = &music.Account{ID: "1", Name: "听众"}
	a.settings.DeckOff = []string{"fm", "radar", "week"}
	a.deck.front, a.deck.chosen = deckDaily, true
	a.pl.Cue(a.daily)
	a.pl.Hold(0)
	tt := ui.NewTester(a.view, 1500, 760)
	tt.Frame()
	a.pl.TogglePlay()
	a.redraw()
	at := ui.Point{X: 700, Y: 600}
	scroll := func(by float32) {
		for range 20 {
			tt.Scroll(at, 0, by)
			tt.Advance(50 * time.Millisecond)
			tt.Frame()
		}
	}
	frames := func() int {
		n := 0
		for range 5 * 60 { // for what is still moving to come to rest
			tt.Advance(time.Second / 60)
			tt.Frame()
		}
		for range 60 {
			tt.Advance(time.Second / 60)
			if tt.FrameRequested() {
				n++
				tt.Frame()
			}
		}
		return n
	}
	if n := frames(); n < 30 {
		t.Fatalf("in sight, %d frames a second: the record does not turn", n)
	}
	scroll(100)
	if n := frames(); n > 2 {
		t.Errorf("out of sight, %d frames a second", n)
	}
	scroll(-100)
	if n := frames(); n < 30 {
		t.Errorf("back in sight, %d frames a second", n)
	}
}
