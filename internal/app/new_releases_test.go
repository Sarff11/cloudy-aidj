package app

import (
	"testing"

	"github.com/nya-owo/cloudy/internal/music"
)

func TestNewReleaseAreaConfigs(t *testing.T) {
	wantSongAreas := []struct {
		label string
		area  int
	}{
		{"全部", 0}, {"华语", 7}, {"欧美", 96}, {"日本", 8}, {"韩国", 16},
	}
	if len(newSongAreas) != len(wantSongAreas) {
		t.Fatalf("newSongAreas len = %d, want %d", len(newSongAreas), len(wantSongAreas))
	}
	for i, w := range wantSongAreas {
		if newSongAreas[i] != w {
			t.Fatalf("newSongAreas[%d] = %+v, want %+v", i, newSongAreas[i], w)
		}
	}

	wantAlbumAreas := []struct {
		label string
		area  string
	}{
		{"全部", "ALL"}, {"华语", "ZH"}, {"欧美", "EA"}, {"日本", "JP"}, {"韩国", "KR"},
	}
	if len(newAlbumAreas) != len(wantAlbumAreas) {
		t.Fatalf("newAlbumAreas len = %d, want %d", len(newAlbumAreas), len(wantAlbumAreas))
	}
	for i, w := range wantAlbumAreas {
		if newAlbumAreas[i] != w {
			t.Fatalf("newAlbumAreas[%d] = %+v, want %+v", i, newAlbumAreas[i], w)
		}
	}
}

func TestNewReleasesAndPlazaStateGenReset(t *testing.T) {
	a := newTestApp()
	a.newReleases = newReleasesState{
		tab:        1,
		songArea:   2,
		albumArea:  3,
		songs:      map[int]*newSongAreaData{2: {tracks: []music.Track{{ID: "1"}}, loaded: true}},
		albums:     map[int]*newAlbumAreaData{3: {albums: []music.Album{{ID: "2"}}, page: paged{loaded: true}}},
		accountGen: a.accountGen,
	}
	a.playlistPlaza = playlistPlazaState{
		open:        true,
		mode:        1,
		activeTag:   "华语",
		activeHQTag: "欧美",
		catalog:     &music.PlaylistTagCatalog{HighQualityTags: []string{"欧美"}},
		tagsLoaded:  true,
		byTag:       map[string]*plazaListData{"华语": {lists: []music.Playlist{{ID: "10"}}, page: paged{loaded: true}}},
		hqByTag:     map[string]*plazaListData{"欧美": {lists: []music.Playlist{{ID: "20"}}, page: paged{loaded: true}, lastTime: 1234}},
		accountGen:  a.accountGen,
	}

	// Same account generation retains caches.
	a.syncNewReleasesGen()
	a.syncPlaylistPlazaGen()
	if len(a.newReleases.songs) != 1 || len(a.playlistPlaza.hqByTag) != 1 {
		t.Fatal("same accountGen should preserve caches")
	}

	// Account change clears caches while preserving UI tab/area/open state.
	a.accountGen++
	a.syncNewReleasesGen()
	a.syncPlaylistPlazaGen()
	if a.newReleases.tab != 1 || a.newReleases.songArea != 2 || a.newReleases.albumArea != 3 {
		t.Fatalf("tab/area selections lost on gen reset: %+v", a.newReleases)
	}
	if len(a.newReleases.songs) != 0 || len(a.newReleases.albums) != 0 {
		t.Fatal("newReleases caches should clear on accountGen change")
	}
	if !a.playlistPlaza.open || a.playlistPlaza.mode != 1 {
		t.Fatalf("plaza open/mode lost on gen reset: %+v", a.playlistPlaza)
	}
	if a.playlistPlaza.tagsLoaded || a.playlistPlaza.catalog != nil || len(a.playlistPlaza.byTag) != 0 || len(a.playlistPlaza.hqByTag) != 0 {
		t.Fatal("playlistPlaza caches should clear on accountGen change")
	}
}

func TestLoadPlazaCategoryFallbackWithoutExtras(t *testing.T) {
	a := newTestApp()
	origCategory := categoryPlaylists
	defer func() { categoryPlaylists = origCategory }()

	done := make(chan struct{}, 1)
	categoryPlaylists = func(category string, limit int) ([]music.Playlist, error) {
		if category != "轻音乐" || limit != plazaPageLimit {
			t.Errorf("unexpected categoryPlaylists args: %q, %d", category, limit)
		}
		return []music.Playlist{{ID: "p1", Name: "Calm"}}, nil
	}
	a.postHook = func(fn func()) {
		fn()
		select {
		case done <- struct{}{}:
		default:
		}
	}

	// Regular category tags work via Discover.Category even when Extras == nil.
	a.loadPlazaCategory("轻音乐")
	<-done
	d := a.playlistPlaza.byTag["轻音乐"]
	if d == nil || !d.page.loaded || len(d.lists) != 1 || d.lists[0].ID != "p1" {
		t.Fatalf("unexpected plaza category result: %+v", d)
	}

	// Extras-only loaders cleanly no-op when Extras == nil.
	if a.newReleasesAvailable() {
		t.Fatal("expected newReleasesAvailable() == false without Extras")
	}
	a.loadNewSongs(0)
	a.loadNewAlbums(0, false)
	a.loadPlaylistTags()
	a.loadPlazaHighQuality("轻音乐", false)
	if len(a.newReleases.songs) != 0 || len(a.newReleases.albums) != 0 || a.playlistPlaza.tagsLoaded || len(a.playlistPlaza.hqByTag) != 0 {
		t.Fatal("expected no-op for Extras-only loaders when Extras == nil")
	}
}
