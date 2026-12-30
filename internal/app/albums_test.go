package app

import (
	"context"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/testmusic"
)

// savedAlbums are three albums the listener saved, at different times.
func savedAlbums() []music.Album {
	return []music.Album{
		fixtureAlbum(music.Album{ID: "1", Name: "Zebra", Thread: "R_AL_3_" + "1", Artists: []music.Artist{{Name: "Beta"}}, SavedAt: 300}),
		fixtureAlbum(music.Album{ID: "2", Name: "Apple", Thread: "R_AL_3_" + "2", Artists: []music.Artist{{Name: "Gamma"}}, SavedAt: 100}),
		fixtureAlbum(music.Album{ID: "3", Name: "Mango", Thread: "R_AL_3_" + "3", Artists: []music.Artist{{Name: "Alpha"}}, SavedAt: 200}),
	}
}

// The albums saved list in the order chosen: those saved last first, by
// name, or by artist; the time for settings kept before there was a choice.
func TestAlbumSorts(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.myAlbums = savedAlbums()
	ids := func() []string {
		var out []string
		for _, al := range a.sortedAlbums() {
			out = append(out, al.ID)
		}
		return out
	}
	if got := ids(); !slices.Equal(got, []string{"1", "3", "2"}) {
		t.Errorf("by time: %v", got)
	}
	a.settings.AlbumSort = "name"
	if got := ids(); !slices.Equal(got, []string{"2", "3", "1"}) {
		t.Errorf("by name: %v", got)
	}
	a.settings.AlbumSort = "artist"
	if got := ids(); !slices.Equal(got, []string{"3", "1", "2"}) {
		t.Errorf("by artist: %v", got)
	}
}

// Saving an album from its page or the sidebar's menu adds it to the list,
// unsaving takes it out, a failure keeps it as it was, and a reply to an
// earlier login changes nothing.
func TestAlbumToggled(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1"}
	a.myAlbums = savedAlbums()
	al := music.Album{ID: "9", Name: "New"}

	a.albumToggled(a.accountGen, al, false, nil)
	if !a.albumSaved(neteaseRef(9)) {
		t.Fatal("saving the album did not add it")
	}
	if a.myAlbums[0].ID != "9" || a.myAlbums[0].SavedAt == 0 {
		t.Errorf("the album saved came in as %+v", a.myAlbums[0])
	}
	a.albumToggled(a.accountGen, al, true, nil)
	if a.albumSaved(neteaseRef(9)) {
		t.Error("unsaving the album did not take it out")
	}
	a.albumToggled(a.accountGen, al, false, errors.New("offline"))
	if a.albumSaved(neteaseRef(9)) {
		t.Error("a failure added the album anyway")
	}
	gen := a.accountGen
	a.accountGen++
	a.albumToggled(gen, al, false, nil)
	if a.albumSaved(neteaseRef(9)) {
		t.Error("a reply to an earlier login added the album")
	}
}

// With NM_FRAMES set, saves the sidebar's albums and their menu, in the
// light and the dark, for looking at them.
func TestAlbumFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	save := func(name string, tt *ui.Tester) {
		tt.Advance(time.Second)
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	for _, dark := range []bool{false, true} {
		appearance := "light"
		if dark {
			appearance = "dark"
		}
		a := newTestApp()
		a.settings = defaultSettings()
		a.profile = &music.Account{ID: "1", Name: "nya_owo"}
		a.myAlbums = savedAlbums()
		tt := ui.NewTester(a.view, 1280, 820)
		tt.SetDark(dark)
		save("albums-"+appearance, tt)

		// The album's page, with the button that unsaves it.
		al := fixtureAlbum(music.Album{ID: "1", Name: "Zebra", Thread: "R_AL_3_" + "1", Artists: []music.Artist{{Name: "Beta"}}, Tracks: []music.Track{fixtureTrack(7, music.Track{Name: "First", Duration: 180000})}})
		b := newTestApp()
		b.settings = defaultSettings()
		b.profile = &music.Account{ID: "1", Name: "nya_owo"}
		b.myAlbums = []music.Album{al}
		b.albums[neteaseRef(1)] = &albumData{album: fixtureAlbumPage(al)}
		b.route = route{page: pageAlbum, ref: neteaseRef(1)}
		bt := ui.NewTester(b.view, 1280, 820)
		bt.SetDark(dark)
		save("albums-detail-"+appearance, bt)
	}
}

// pagedAlbumSource gives two pages of albums saved, the calls in fails failing.
type pagedAlbumSource struct {
	testmusic.Source
	fails map[int]error
	calls []int
}

func (s *pagedAlbumSource) SavedAlbums(_ context.Context, offset int) (*music.AlbumList, error) {
	s.calls = append(s.calls, offset)
	if err := s.fails[len(s.calls)]; err != nil {
		return nil, err
	}
	if offset == 0 {
		return &music.AlbumList{Albums: savedAlbums(), More: true}, nil
	}
	return &music.AlbumList{Albums: []music.Album{{ID: "4"}}}, nil
}

// A page of the albums saved that fails is asked for again, without those
// before it, and given up after a few times, or at once signed out (#823).
func TestSavedAlbumsAgain(t *testing.T) {
	old, again := sources, albumsAgain
	defer func() { sources, albumsAgain = old, again }()
	albumsAgain = []time.Duration{0, 0}
	busy := errors.New("busy")
	for _, c := range []struct {
		name  string
		fails map[int]error
		calls []int
		n     int
		err   error
	}{
		{"all well", nil, []int{0, 3}, 4, nil},
		{"second page fails twice", map[int]error{2: busy, 3: music.ErrNoSource}, []int{0, 3, 3, 3}, 4, nil},
		{"given up", map[int]error{1: busy, 2: busy, 3: busy}, []int{0, 0, 0}, 0, busy},
		{"signed out", map[int]error{1: music.ErrSignIn}, []int{0}, 0, music.ErrSignIn},
	} {
		src := &pagedAlbumSource{fails: c.fails}
		sources = &music.Sources{}
		sources.Set(src)
		albums, err := accountSavedAlbums()
		if len(albums) != c.n || !errors.Is(err, c.err) || !slices.Equal(src.calls, c.calls) {
			t.Errorf("%s: %d albums, %v, asked from %v", c.name, len(albums), err, src.calls)
		}
	}
}

// Albums that fail to load leave those shown, and a source that saves none
// has not failed.
func TestMyAlbumsLoaded(t *testing.T) {
	a := newTestApp()
	a.myAlbums, a.myAlbumsBusy = savedAlbums(), true
	a.myAlbumsLoaded(nil, errors.New("offline"))
	if len(a.myAlbums) != 3 || a.myAlbumsErr == "" || a.myAlbumsBusy {
		t.Errorf("failed: %d albums, %q, busy %v", len(a.myAlbums), a.myAlbumsErr, a.myAlbumsBusy)
	}
	a.myAlbumsLoaded(savedAlbums()[:1], nil)
	if len(a.myAlbums) != 1 || a.myAlbumsErr != "" {
		t.Errorf("loaded: %d albums, %q", len(a.myAlbums), a.myAlbumsErr)
	}
	a.myAlbumsLoaded(nil, music.ErrUnsupported)
	if len(a.myAlbums) != 0 || a.myAlbumsErr != "" {
		t.Errorf("unsupported: %d albums, %q", len(a.myAlbums), a.myAlbumsErr)
	}
}

// The listener's page and the sidebar say that the albums failed to load, the
// page with a button to try again, rather than leave them out (#823). With
// NM_FRAMES set, saves the page in each state.
func TestMinePageSaysAlbumsFailed(t *testing.T) {
	old := subscribedAlbums
	defer func() { subscribedAlbums = old }()
	asked := make(chan bool, 1)
	subscribedAlbums = func() ([]music.Album, error) { asked <- true; return nil, nil }
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprintf("dark=%v", dark), func(t *testing.T) { minePageSaysAlbumsFailed(t, dark, asked) })
	}
}

func minePageSaysAlbumsFailed(t *testing.T, dark bool, asked chan bool) {
	a := mineApp(t, 3)
	a.myAlbums, a.myAlbumsErr = nil, "专辑加载失败"
	a.mineView.only = onlyAlbums
	a.route = route{page: pageUser, ref: neteaseRef(1)}
	tt := ui.NewTester(a.view, 1280, 820)
	tt.SetDark(dark)
	look := func(name string) {
		for range 4 {
			tt.Advance(400 * time.Millisecond)
			tt.Frame()
		}
		dir := os.Getenv("NM_FRAMES")
		if dir == "" {
			return
		}
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("mine-albums-%s-dark=%v.png", name, dark)))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	look("failed")
	if !tt.HasText("专辑加载失败") || !tt.HasText("我的专辑") {
		t.Fatal("the albums failed to load, and nothing says so")
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		t.Fatal("trying again asked for nothing")
	}
	look("loading")
	if !a.myAlbumsBusy || tt.HasText("重试") {
		t.Error("trying again, the page still says it failed")
	}
	a.myAlbumsLoaded(nil, nil)
	a.redraw()
	look("none")
	if !tt.HasText("还没有收藏专辑") || tt.HasText("我的专辑") {
		t.Error("with no albums saved, the page does not say so")
	}
	a.myAlbumsLoaded(savedAlbums(), nil)
	a.redraw()
	look("loaded")
	if !tt.HasText("Zebra") {
		t.Error("the albums loaded do not show")
	}
}
