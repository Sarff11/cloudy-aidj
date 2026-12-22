package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// Closing playback must restore the home scroll and let a recommendation
// open its own playlist, even after reversing the closing animation.
func TestClosingPlaybackRestoresHomeCards(t *testing.T) {
	a := transitionPlaylist()
	a.route = route{page: pageHome}
	a.playlistAt = map[music.Ref]time.Time{}
	for i := range 30 {
		pl := fixtureList(music.Playlist{ID: fixtureID(int64(i + 100)), Name: "Recommendation " + string(rune('A'+i))})
		a.featured = append(a.featured, pl)
		a.recPlaylists = append(a.recPlaylists, pl)
		a.playlists[neteaseRef(neteaseNum(pl.ID))] = new(pl)
		a.playlistAt[neteaseRef(neteaseNum(pl.ID))] = time.Now()
	}
	a.charts = a.featured[:4]
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	a.pageScroll.ScrollTo(0, 250)
	a.redraw()
	tt.Frame()
	tt.Frame()
	y := a.pageScroll.Y()
	if y <= 0 {
		t.Fatal("home did not scroll")
	}
	a.nowPlaying = true
	a.redraw()
	tt.Frame()
	tt.Advance(time.Second)
	a.nowPlaying = false
	a.redraw()
	tt.Frame()
	tt.Advance(150 * time.Millisecond)
	a.nowPlaying = true
	a.redraw()
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Advance(time.Second)
	tt.Frame()
	if a.nowPlaying || !tt.Focused("搜索") || a.pageScroll.Y() != y {
		t.Fatalf("home restore: open=%v search=%v scroll=%v (was %v)", a.nowPlaying, tt.Focused("搜索"), a.pageScroll.Y(), y)
	}
	for _, pl := range a.recPlaylists[:8] {
		if r, ok := tt.Find(pl.Name); ok && r.Y > 60 && r.Y+r.H < 680 {
			if err := tt.Click(pl.Name); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.route != (route{page: pagePlaylist, ref: accountRef(pl.ID)}) {
				t.Fatalf("card opened %+v, want playlist %s", a.route, pl.ID)
			}
			return
		}
	}
	t.Fatal("no visible recommendation after returning home")
}
