package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The calendar's pages are drawn again only as they change: none for what
// moves over the home page, the front one alone as its record turns (#787).
func TestDeckPagesKeepTheirBitmaps(t *testing.T) {
	a := newTestApp()
	accentHome(a)
	a.settings.BarSpin = false
	a.settings.DeckHints = deckHints
	a.profile = &music.Account{ID: "1", Name: "听众"}
	a.style.loaded = true
	a.style.songs.Tracks = slices.Clone(a.daily)
	a.deck.front, a.deck.chosen = deckDaily, true
	tt := ui.NewTester(a.view, 1180, 780)
	tt.Advance(2 * time.Second)
	if n := len(a.deckPages()); n < 3 {
		t.Fatalf("%d pages in the calendar", n)
	}
	drawn := func(frames int) (layers uint64) {
		was := tt.Stats().Layers
		for range frames {
			tt.Frame()
		}
		return uint64(tt.Stats().Layers - was)
	}

	// Nor for an event handled elsewhere, after which the state is read again.
	a.redraw()
	tt.MoveTo(ui.Point{X: 600, Y: 740})
	if n := drawn(4); n != 0 {
		t.Errorf("an event elsewhere drew %d pages again", n)
	}
	// The settings going draw some layers of their own, as many as over a
	// page without a calendar.
	leave := func(p pageKind) uint64 {
		a.route = route{page: p}
		a.redraw()
		tt.Advance(2 * time.Second)
		a.growFrom("settings", a.mk.gear, 14)
		a.openSettingsAt(settingsSystem)
		tt.Advance(2 * time.Second)
		a.settingsView.open = false
		a.redraw()
		return drawn(12)
	}
	leave(pageCharts) // what loads once has
	if home, charts := leave(pageHome), leave(pageCharts); home > charts {
		t.Errorf("the settings going drew %d layers over the calendar, %d without it", home, charts)
	}
	a.route = route{page: pageHome}
	a.redraw()
	tt.Advance(2 * time.Second)

	a.pl.Cue(a.daily)
	a.pl.Hold(0)
	a.redraw()
	tt.Advance(2 * time.Second)
	was := a.dailySpin.angle
	if n := drawn(20); n > 20 {
		t.Errorf("the record turning drew %d pages in 20 frames", n)
	}
	if a.dailySpin.angle == was {
		t.Error("the record does not turn")
	}
}
