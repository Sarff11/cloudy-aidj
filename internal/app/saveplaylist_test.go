package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

type saveCall struct {
	id   int64
	save bool
}

// nextSave waits for the playlist saved or unsaved next, failing if none
// is asked for.
func nextSave(t *testing.T, calls chan saveCall) saveCall {
	t.Helper()
	select {
	case c := <-calls:
		return c
	case <-time.After(2 * time.Second):
		t.Fatal("NetEase was not asked to save or unsave a playlist")
		return saveCall{}
	}
}

// Clicking 收藏 on someone else's playlist saves it with NetEase, and lists
// it first among the sidebar's saved playlists at once.
func TestSavePlaylist(t *testing.T) {
	calls := make(chan saveCall, 1)
	savePlaylist = numSave(func(id int64, save bool) error { calls <- saveCall{id, save}; return nil })
	defer func() { savePlaylist = saveSourcePlaylist }()

	a := editTestApp()
	pl := &music.Playlist{ID: "30", Name: "华语经典", Tracks: a.playlists[neteaseRef(10)].Tracks}
	pl.OwnerID = "2"
	a.playlists[neteaseRef(30)] = pl
	a.route = route{page: pagePlaylist, ref: neteaseRef(30)}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.Click("收藏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := nextSave(t, calls); got != (saveCall{30, true}) {
		t.Errorf("asked NetEase for %+v, want playlist 30 saved", got)
	}
	if len(a.saved) != 2 || a.saved[0].ID != "30" || a.saved[0].Tracks != nil {
		t.Errorf("saved playlists are %+v, want playlist 30 first, without its songs", a.saved)
	}
}

// The listener's own playlist offers no saving.
func TestOwnPlaylistNotSavable(t *testing.T) {
	a := editTestApp()
	a.playlists[neteaseRef(10)].OwnerID = a.myID()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.Find("收藏"); ok {
		t.Error("offered to save the listener's own playlist")
	}
}

// Choosing 取消收藏 from a saved playlist's menu in the sidebar unsaves it,
// and its page, once loaded, no longer reads saved.
func TestUnsavePlaylistFromSidebar(t *testing.T) {
	calls := make(chan saveCall, 1)
	savePlaylist = numSave(func(id int64, save bool) error { calls <- saveCall{id, save}; return nil })
	defer func() { savePlaylist = saveSourcePlaylist }()

	a := editTestApp()
	a.saved[0].Saved = true
	a.playlists[neteaseRef(20)] = new(fixtureList(music.Playlist{ID: "20", Name: "飙升榜", Saved: true}))
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("飙升榜"); err != nil {
		t.Fatal(err)
	}
	if err := chooseItem(tt, "取消收藏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := nextSave(t, calls); got != (saveCall{20, false}) {
		t.Errorf("asked NetEase for %+v, want playlist 20 unsaved", got)
	}
	if len(a.saved) != 0 || a.isSaved(neteaseRef(20), a.playlists[neteaseRef(20)]) {
		t.Errorf("playlist 20 still reads saved: %+v", a.saved)
	}
}
