package app

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// NetEase's figures that did not come are not asked for over and over by the
// page showing them, nor said to be on their way.
func TestAllListeningFailed(t *testing.T) {
	asked := make(chan struct{}, 10)
	ranks, totals := allRanking, listenTotals
	defer func() { allRanking, listenTotals = ranks, totals }()
	allRanking = func(int64) ([]music.Ranked, error) { asked <- struct{}{}; return nil, errors.New("offline") }
	listenTotals = func(int64) (music.ListenTotal, error) { return music.ListenTotal{}, errors.New("offline") }
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "42"}
	withPlays(a, playAt(song(1, "a"), time.Now().Add(-time.Hour), 200, ""))
	a.week.tab, a.route = weekTabAll, route{page: pageWeek}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	wait(t, asked, "the ranking")
	if !tt.HasText("正在读取…") {
		t.Error("not said to be on its way")
	}
	off := errors.New("offline")
	for range 5 {
		a.listen.allAnswered(nil, off, music.ListenTotal{}, off)
		a.redraw()
		tt.Frame()
	}
	if len(asked) > 0 || a.listen.allLoading {
		t.Fatal("asked for again at once")
	}
	if tt.HasText("正在读取…") || !tt.HasText("没有读到") {
		t.Errorf("failed, the page says %q", tt.Texts())
	}
	a.listen.allTried = time.Now().Add(-time.Minute)
	a.redraw()
	tt.Frame()
	wait(t, asked, "the ranking, a minute later")
	a.listen.allAnswered(nil, nil, music.ListenTotal{}, nil)
	a.redraw()
	tt.Frame()
	if tt.HasText("正在读取…") || tt.HasText("没有读到") || a.listen.allAt.IsZero() {
		t.Errorf("a total of none, the page says %q", tt.Texts())
	}
}

// The latest play says the day of the hour beside it, on this computer's
// clock, and not Beijing's.
func TestLatestPlayDay(t *testing.T) {
	local := time.Local
	time.Local = time.FixedZone("PST", -8*60*60)
	defer func() { time.Local = local }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "42"}
	at := time.Date(2026, 12, 21, 23, 40, 0, 0, time.Local) // a Monday
	withPlays(a, playAt(song(1, "夜曲"), at, 200, ""))
	r := a.report(weekStartOf(at))
	tt := ui.NewTester(func() {
		a.liveHere()
		a.pal = paletteFor(ui.Current().Theme())
		a.weekFacts(r, at)
	}, 1200, 400)
	tt.Frame()
	if !tt.HasText("周一 23:40") {
		t.Errorf("%q", tt.Texts())
	}
}
