package app

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The strip over a scrolled playlist holds its cover, name and play button
// centred in it, and keeps its height whatever the font (#108).
func TestPlaylistTopCentresItsButton(t *testing.T) {
	a := newTestApp()
	a.motion = motionOff
	a.playlists[neteaseRef(42)] = new(fixtureList(music.Playlist{ID: "42", Name: "测试歌单"}))
	a.route = route{page: pagePlaylist, ref: neteaseRef(42)}
	tt := ui.NewTester(func() {
		a.liveHere()
		ui.Row().Style(s.Height(60), s.Align(s.Center)).Children(func() { a.playlistTop() })
		// The page under the strip, scrolled past its header.
		ui.ScrollView().TrackScroll(a.pageScroll).Style(s.Height(100)).Children(func() {
			ui.Box().Style(s.Height(2000), s.Shrink(0))
		})
	}, 600, 160)
	tt.Frame()
	a.pageScroll.ScrollTo(0, 1000)
	a.redraw()
	tt.Frame()
	a.redraw()
	tt.Advance(time.Second)
	up, ok1 := tt.Find("回到歌单开头")
	play, ok2 := tt.Find("播放")
	if !ok1 || !ok2 {
		t.Fatalf("found up=%v play=%v in %v", ok1, ok2, tt.Texts())
	}
	if d := (up.Y + up.H/2) - (play.Y + play.H/2); d > 0.5 || d < -0.5 {
		t.Fatalf("button %.1f off the strip's middle: up %+v, play %+v", d, up, play)
	}
}
