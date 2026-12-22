package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The page under Now Playing is not built while Now Playing covers it, and
// shows again where it was scrolled once Now Playing closes.
func TestCoveredPageKeepsItsPlace(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tracks := make([]music.Track, 200)
	for i := range tracks {
		tracks[i] = namedSong(int64(i+1), fmt.Sprintf("曲目%d", i+1))
	}
	a.playlists[neteaseRef(42)] = new(fixtureList(music.Playlist{ID: "42", Name: "飙升榜", Tracks: tracks}))
	for i := range 40 {
		a.charts = append(a.charts, music.Playlist{ID: fmt.Sprint(100 + i), Name: fmt.Sprintf("榜单%d", i+1)})
	}
	a.pl.Cue([]music.Track{namedSong(9999, "一张相片")})
	tt := ui.NewTester(a.view, 1200, 800)

	for _, r := range []route{{page: pagePlaylist, ref: neteaseRef(42)}, {page: pageCharts}} {
		a.open(r)
		a.redraw()
		tt.Frame()
		tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 2400)
		tt.Advance(time.Second)
		tt.Frame()
		before := shown(tt)

		a.nowPlaying = true
		a.redraw()
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		// The page is kept, not painted.
		if !a.npCovers() {
			t.Errorf("%+v: the page is painted under Now Playing", r)
		}

		a.nowPlaying = false
		a.redraw()
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		if after := shown(tt); after != before {
			t.Errorf("%+v: shows\n%s\nafter Now Playing, was\n%s", r, after, before)
		}
		if before == firstShown(a) {
			t.Errorf("%+v: the wheel did not scroll it", r)
		}
	}
}

// shown returns the texts the window shows, each where it is.
func shown(tt *ui.Tester) string {
	var s string
	for _, text := range tt.Texts() {
		if r, ok := tt.Find(text); ok {
			s += fmt.Sprintf("%s@%.0f,%.0f ", text, r.X, r.Y)
		}
	}
	return s
}

// firstShown returns what a's page shows unscrolled.
func firstShown(a *app) string {
	b := *a
	b.trackList, b.pageScroll = trackListAt{}, ui.NewScrollState()
	b.live = nil // a window of its own
	tt := ui.NewTester(b.view, 1200, 800)
	tt.Frame()
	return shown(tt)
}
