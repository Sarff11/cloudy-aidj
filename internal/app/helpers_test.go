package app

import (
	"context"
	"os"
	"reflect"
	"strconv"
	"time"
	"unsafe"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/download"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

func newTestApp() *app {
	a := &app{
		fallback:  &fallbackState{},
		playlists: map[music.Ref]*music.Playlist{}, loadingPl: map[music.Ref]bool{}, plErr: map[music.Ref]string{},
		artists: map[music.Ref]*artistData{}, albums: map[music.Ref]*albumData{}, users: map[music.Ref]*userData{},
		podcasts: map[music.Ref]*podcastData{}, podcastTab: &podcastTab{}, searches: map[route]*searchData{},
		queueAt: -1, splashed: true,
		pageScroll: ui.NewScrollState(), navScroll: ui.NewScrollState(),
		// The F11 bubble showed long ago, not to count in what tests see.
		fullHintAt: time.Unix(1, 0),
	}
	// The settings' scrolls, made as the settings first show.
	for i := range a.settingsView.scroll {
		a.settingsView.scroll[i] = *ui.NewScrollState()
	}
	a.settingsView.searchScroll = *ui.NewScrollState()
	a.art = newArtCache(func(func()) {})
	albumCounts = func(music.Ref, string) (music.Counts, error) { return music.Counts{}, os.ErrNotExist }
	// No chorus is asked of NetEase.
	songChoruses = func([]music.Ref) (map[music.Ref]songChorus, error) { return nil, os.ErrNotExist }
	a.pl = player.New(func(func()) {})
	a.pl.SetVolume(0.5)
	tagDownload = func(context.Context, download.Item) bool { return true }
	a.dl.fixed = true
	// The songs played on this computer are none, not the developer's.
	a.recent.loaded = true
	a.recognized.loaded = true
	recognizedPath = func() (string, error) { return "", os.ErrNotExist }
	// The system is not asked, as no app runs: starting at login is off,
	// and the outputs are none.
	off := false
	a.loginKnown = &off
	a.outputList.at = time.Now().Add(24 * time.Hour)
	return a
}

// liveHere has a view of a part of the app follow a.redraw, as the main
// window's view does.
func (a *app) liveHere() {
	if a.live == nil {
		a.live = newLive()
	}
	livesIn(a.live)
	if a.wc == nil {
		a.wc = ui.Current()
	}
}

// testFlight sends a cover of url off from a card at from, as flyFrom does.
func testFlight(a *app, url string, from ui.Rect) {
	a.flights0++
	a.flight = coverFlight{n: a.flights0, url: url, from: from}
}

// chooseItem clicks through the rows of the menu open, each after the last
// has shown what it opens.
// settle lets what is opening grow out of what opened it, as a menu, to
// where its rows take the pointer.
func settle(tt *ui.Tester) {
	tt.Frame()
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
}

func chooseItem(tt *ui.Tester, path ...string) error {
	for _, label := range path {
		// What the label before opened, and a menu already open, grows
		// first: its rows take no clicks on the way.
		settle(tt)
		if err := tt.Click(label); err != nil {
			return err
		}
	}
	tt.Frame()
	return nil
}

// neteaseID is NetEase's number of what r shows, 0 for another source's.
func (r route) neteaseID() int64 {
	if r.ref.Source != music.NetEase {
		return 0
	}
	return neteaseNum(r.ref.ID)
}

// strIDs are NetEase's numbers as music's IDs.
func strIDs(ids ...int64) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = strconv.FormatInt(id, 10)
	}
	return out
}

// These let a test keep a fake by NetEase's numbers for what now takes
// music's references.
func numEdit(f func(pid int64, songs ...int64) error) func(music.Ref, []music.Track) error {
	return func(list music.Ref, songs []music.Track) error {
		ids := make([]int64, len(songs))
		for i, r := range songs {
			ids[i] = neteaseNum(r.ID)
		}
		return f(neteaseNum(list.ID), ids...)
	}
}

func numRename(f func(int64, string) error) func(music.Ref, string) error {
	return func(r music.Ref, name string) error { return f(neteaseNum(r.ID), name) }
}

func numDelete(f func(int64) error) func(music.Ref) error {
	return func(r music.Ref) error { return f(neteaseNum(r.ID)) }
}

func numSave(f func(int64, bool) error) func(music.Ref, bool) error {
	return func(r music.Ref, on bool) error { return f(neteaseNum(r.ID), on) }
}

func numLists(f func(int64) ([]music.Playlist, []music.Playlist, error)) func(int64) ([]music.Playlist, []music.Playlist, error) {
	return func(uid int64) ([]music.Playlist, []music.Playlist, error) {
		made, saved, err := f(uid)
		return made, saved, err
	}
}

func numCreate(f func(string) (*music.Playlist, error)) func(string) (*music.Playlist, error) {
	return func(name string) (*music.Playlist, error) {
		pl, err := f(name)
		if pl == nil {
			return nil, err
		}
		return pl, err
	}
}

func fixtureFetch(f func(int64) (*music.Playlist, error)) func(music.Ref) (*music.Playlist, error) {
	return func(r music.Ref) (*music.Playlist, error) { return f(neteaseNum(r.ID)) }
}

// testerNow is the time on tt's clock, for a test to set what the app
// stamped with it: the Tester keeps its clock to itself.
func testerNow(tt *ui.Tester) time.Time {
	f := reflect.ValueOf(tt).Elem().FieldByName("now")
	return *(*time.Time)(unsafe.Pointer(f.UnsafeAddr()))
}
