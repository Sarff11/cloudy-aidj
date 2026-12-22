package app

import (
	"testing"

	"github.com/egoist/mygo/legacy/ui"
	"github.com/nya-owo/cloudy/internal/music"
)

// The strip over a scrolled playlist holds its cover, name and play button
// centred in it, and keeps its height whatever the font (#108).
func TestPlaylistTopCentresItsButton(t *testing.T) {
	a := newTestApp()
	a.motion = motionOff
	a.playlists[neteaseRef(42)] = new(fixtureList(music.Playlist{ID: "42", Name: "测试歌单"}))
	a.route = route{page: pagePlaylist, ref: neteaseRef(42)}
	a.headGone = 1000
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Height(60).AlignItems(ui.Center).Children(func() { a.playlistTop(c) })
	}, 600, 60)
	tt.Frame()
	up, ok1 := tt.Find("回到歌单开头")
	play, ok2 := tt.Find("播放")
	if !ok1 || !ok2 {
		t.Fatalf("found up=%v play=%v in %v", ok1, ok2, tt.Texts())
	}
	if d := (up.Y + up.H/2) - (play.Y + play.H/2); d > 0.5 || d < -0.5 {
		t.Fatalf("button %.1f off the strip's middle: up %+v, play %+v", d, up, play)
	}
}
