package app

import (
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

func entranceTracks(n int, grouped bool) []music.Track {
	tracks := make([]music.Track, n)
	for i := range tracks {
		albumID := int64(1)
		albumName := "Album 01"
		if grouped {
			g := i/3 + 1
			albumID = int64(g)
			albumName = fmt.Sprintf("Album %02d", g)
		}
		tracks[i] = fixtureTrack(int64(i+1), music.Track{Name: fmt.Sprintf("Track %03d", i+1), Duration: 200000, Album: music.Album{ID: fixtureID(albumID), Name: albumName, Thread: "R_AL_3_" + fixtureID(albumID)}, Artists: []music.Artist{{ID: "1", Name: "Artist"}}})
	}
	return tracks
}

// songApp shows a playlist of 40 or 45 songs in a tall window.
func songApp(id int64, grouped bool, n int) (*app, []music.Track) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Smoke = false
	a.settings.BarSpin = false
	a.settings.AlbumGrid = false
	tracks := entranceTracks(n, grouped)
	a.playlists[neteaseRef(id)] = new(fixtureList(music.Playlist{ID: fixtureID(id), Name: "Tall Playlist", Tracks: tracks, TrackCount: len(tracks)}))
	a.route = route{page: pagePlaylist, ref: neteaseRef(id)}
	a.pageDir = 1
	return a, tracks
}

// rowY is where the song named shows.
func rowY(t *testing.T, tt *ui.Tester, name string) float32 {
	t.Helper()
	r, ok := tt.Find(name)
	if !ok {
		t.Fatalf("no row of %s", name)
	}
	return r.Y
}

func songName(i int) string { return fmt.Sprintf("Track %03d", i) }

// lastShown is the last of n songs whose row shows wholly in a window h tall.
func lastShown(tt *ui.Tester, n int, h float32) int {
	last := 0
	for i := 1; i <= n; i++ {
		if r, ok := tt.Find(songName(i)); ok && r.Y >= 0 && r.Y+r.H <= h {
			last = i
		}
	}
	return last
}

// inked counts the pixels of r, in a window w wide, that are not its
// corner's: how much of a name shows.
func inked(tt *ui.Tester, r ui.Rect, w int) (n int) {
	img := tt.Image()
	k := float32(img.Bounds().Dx()) / float32(w)
	at := image.Rect(int(r.X*k), int(r.Y*k), int((r.X+r.W)*k), int((r.Y+r.H)*k))
	at = at.Intersect(img.Bounds()) // a page sliding in reaches past the window
	back := img.RGBAAt(at.Min.X, at.Min.Y)
	for y := at.Min.Y; y < at.Max.Y; y++ {
		for x := at.Min.X; x < at.Max.X; x++ {
			p := img.RGBAAt(x, y)
			if abs(float32(p.R)-float32(back.R))+abs(float32(p.G)-float32(back.G))+abs(float32(p.B)-float32(back.B)) > 24 {
				n++
			}
		}
	}
	return n
}

// cameIn checks that the list just shown, its first frame drawn, brings in
// every song of n that shows in a window h tall, more than 14 of them, out
// of sight at first and one after another, and returns the last of them.
func cameIn(t *testing.T, tt *ui.Tester, n int, h float32) int {
	t.Helper()
	if !tt.Animating() {
		t.Fatal("active entrance should keep requesting frames")
	}
	came := map[int]ui.Rect{}
	for i := 1; i <= n; i++ {
		if r, ok := tt.Find(songName(i)); ok {
			came[i] = r
		}
	}
	// A row a few down: a Tester's frame moves its clock, and the first row
	// has begun to show by the time it is drawn.
	unseen := inked(tt, came[5], 1200)
	tt.Advance(150 * time.Millisecond)
	mid := map[int]float32{}
	for i := range came {
		mid[i] = rowY(t, tt, songName(i))
	}
	tt.Advance(1500 * time.Millisecond)
	last := lastShown(tt, n, h)
	if last <= 15 {
		t.Fatalf("only %d songs show", last)
	}
	if seen := inked(tt, came[5], 1200); unseen > seen/10 {
		t.Errorf("the first frame flashes the songs: %d pixels of %d", unseen, seen)
	}
	for _, i := range []int{1, 15, last} {
		if y := rowY(t, tt, songName(i)); came[i].Y <= y+1 {
			t.Fatalf("song %d did not come in: at %v, then %v", i, came[i].Y, y)
		}
	}
	if first, end := mid[1]-rowY(t, tt, songName(1)), mid[last]-rowY(t, tt, songName(last)); first >= end {
		t.Errorf("not one after another: song 1 has %v to go, song %d %v", first, last, end)
	}
	if tt.Animating() {
		t.Fatal("settled list kept requesting frames")
	}
	return last
}

// A tall track list comes in row by row, every song visible at first beyond
// 14 (including after an empty async state), and never replays on scroll,
// nor plays for the songs that were off the window.
func TestTrackVisibleEntranceLifecycle(t *testing.T) {
	fresh := rowsFresh
	defer func() { rowsFresh = fresh }()
	rowsFresh = time.Minute
	a, tracks := songApp(7, false, 40)
	tt := ui.NewTester(a.view, 1200, 1600)
	tt.Frame()
	last := cameIn(t, tt, len(tracks), 1600)
	settled := rowY(t, tt, songName(15))
	// The entrance is timed by the computer's clock, not the Tester's.
	rowsFresh = 0
	// there checks song i is where it stays as soon as it shows.
	there := func(i int) {
		t.Helper()
		at := rowY(t, tt, songName(i))
		tt.Advance(time.Second)
		if y := rowY(t, tt, songName(i)); abs(y-at) > 0.5 {
			t.Fatalf("scrolled into view, song %d moves: %v, then %v", i, at, y)
		}
	}
	off := min(last+8, len(tracks))
	a.trackList.ScrollTo(off, style.Start)
	a.redraw()
	tt.Frame()
	there(off)
	a.trackList.ScrollTo(0, style.Start)
	a.redraw()
	tt.Frame()
	there(15)
	if y := rowY(t, tt, songName(15)); abs(y-settled) > 0.5 {
		t.Fatalf("scrolling replayed the entrance: song 15 at %v, settled at %v", y, settled)
	}

	// An empty list on a new route must not spend the entrance before the
	// async tracks arrive.
	rowsFresh = time.Minute
	a.open(route{page: pagePlaylist, ref: neteaseRef(8)})
	a.playlists[neteaseRef(8)] = new(fixtureList(music.Playlist{ID: "8", Name: "Async Playlist"}))
	a.redraw()
	tt.Advance(time.Second)
	a.playlists[neteaseRef(8)].Tracks = tracks
	a.playlists[neteaseRef(8)].TrackCount = len(tracks)
	a.redraw()
	tt.Frame()
	cameIn(t, tt, len(tracks), 1600)
}

// Grouped lists bring in every visible song; ReduceMotion, motion lite and
// going back show the songs in their places at once.
func TestTrackVisibleEntranceGroupsAndOff(t *testing.T) {
	fresh := rowsFresh
	defer func() { rowsFresh = fresh }()
	rowsFresh = time.Minute
	a, tracks := songApp(11, true, 45)
	a.plView = plView{route: a.route, sort: sortAlbum}
	tt := ui.NewTester(a.view, 1200, 1800)
	tt.Frame()
	cameIn(t, tt, len(tracks), 1800)

	// still checks the songs are where they stay as soon as they show.
	still := func(why string) {
		t.Helper()
		a.redraw()
		tt.Frame()
		at := rowY(t, tt, "Track 005")
		tt.Advance(1500 * time.Millisecond)
		if y := rowY(t, tt, "Track 005"); abs(y-at) > 0.5 {
			t.Fatalf("%s should skip the entrance: song 5 at %v, then %v", why, at, y)
		}
	}
	list := func(id int64, name string) {
		a.playlists[neteaseRef(id)] = new(fixtureList(music.Playlist{ID: fixtureID(id), Name: name, Tracks: tracks, TrackCount: len(tracks)}))
		a.open(route{page: pagePlaylist, ref: neteaseRef(id)})

		a.redraw()
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	list(12, "Still Playlist")
	still("ReduceMotion")
	tt.SetPreferences(ui.Preferences{ReduceMotion: false})
	a.settings.Motion = "lite"
	a.redraw()
	list(13, "Lite Playlist")
	still("motionLite")
	// Back navigation skips the entrance even in motionFull.
	a.settings.Motion = "full"
	a.back()
	a.redraw()
	still("back navigation")
}
