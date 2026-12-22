package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// A long playlist has, at its lower right, a button to the song playing
// while it is out of view, and above it, scrolled well down, one back to
// the top.
func TestListFloats(t *testing.T) {
	a := editTestApp()
	var tracks []music.Track
	for i := range 80 {
		tracks = append(tracks, fixtureTrack(int64(100+i), music.Track{Name: fmt.Sprintf("第%d首", i), Duration: 200000}))
	}
	a.playlists[neteaseRef(10)].Tracks = tracks
	a.pl.Cue(tracks[60:])
	tt := ui.NewTester(a.view, 1200, 800)
	settle := func() {
		for range 4 {
			tt.Advance(time.Second / 2)
			tt.Frame()
		}
	}
	settle()
	if _, ok := tt.Find("回到顶部"); ok {
		t.Fatal("at the top, the button back to it shows")
	}
	locate, ok := tt.Find("定位到正在播放")
	if !ok {
		t.Fatal("the song playing is out of view and no button goes to it")
	}
	tt.ClickAt(ui.Point{X: locate.X + locate.W/2, Y: locate.Y + locate.H/2})
	// A quarter second, by frames of which Advance and Frame make two.
	for range 7 {
		tt.Advance(time.Second / 60)
		tt.Frame()
	}
	if mid, _ := a.trackList.Visible(); mid == 0 || mid >= a.trackRow[60]-8 {
		t.Fatalf("locating jumped: first row %d a quarter second in", mid)
	}
	settle()
	if first, last := a.trackList.Visible(); a.trackRow[60] < first || a.trackRow[60] > last {
		t.Fatalf("locating left row %d out of view (%d–%d)", a.trackRow[60], first, last)
	}
	if _, ok := tt.Find("定位到正在播放"); ok {
		t.Fatal("the song in view, the locate button stays")
	}
	// By its role: it came down under the pointer, and its tooltip, over it,
	// says the same.
	button, ok := tt.AccessByRole(ui.RoleButton, "回到顶部")
	if !ok {
		t.Fatal("scrolled down, no button back to the top")
	}
	top := button.Bounds
	before, _ := a.trackList.Visible()
	tt.ClickAt(ui.Point{X: top.X + top.W/2, Y: top.Y + top.H/2})
	// It glides there: rows between show on the way.
	glides := false
	for range 60 {
		tt.Frame()
		if mid, _ := a.trackList.Visible(); mid > 0 && mid < before {
			glides = true
		}
	}
	if !glides {
		mid, _ := a.trackList.Visible()
		t.Fatalf("back to the top did not glide: row %d, then %d, at %v", before, mid, a.pageScroll.Y())
	}
	settle()
	if first, _ := a.trackList.Visible(); first != 0 {
		t.Fatalf("back to the top left the list at row %d", first)
	}
}
