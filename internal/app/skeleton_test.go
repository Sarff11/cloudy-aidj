package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/legacy/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// skeletonScenes are the views that load, as they show while they do.
var skeletonScenes = []struct {
	name string
	set  func(a *app)
}{
	{"home", func(a *app) {}},
	{"charts", func(a *app) { a.route = route{page: pageCharts} }},
	{"daily", func(a *app) { a.route = route{page: pageDaily} }},
	{"playlist", func(a *app) {
		a.route = route{page: pagePlaylist, ref: neteaseRef(7)}
		a.loadingPl[neteaseRef(7)] = true
	}},
	{"search", func(a *app) {
		a.route = route{page: pageSearch, query: "春日影", kind: music.SearchTracks}
		a.searches[a.route] = &searchData{page: paged{loading: true}}
	}},
	{"artists", func(a *app) {
		a.route = route{page: pageSearch, query: "春日影", kind: music.SearchArtists}
		a.searches[a.route] = &searchData{page: paged{loading: true}}
	}},
	{"login", func(a *app) { a.login = loginState{open: true} }},
	{"comments", func(a *app) {
		a.nowPlaying, a.npComments = true, true
		a.comments = commentState{track: neteaseKey(1), loading: true}
	}},
	{"more-comments", func(a *app) {
		a.nowPlaying, a.npComments = true, true
		a.comments = commentState{track: neteaseKey(1), loading: true, loaded: true, total: 1, latest: []music.Comment{{ID: "1", Text: "好听"}}}
	}},
	{"lyrics", func(a *app) { a.nowPlaying, a.npPane = true, paneLyrics }},
	{"stage", func(a *app) { a.nowPlaying, a.npPane = true, paneStage }},
}

func skeletonApp(set func(a *app)) *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.homeLoading = true
	a.pl.Cue([]music.Track{namedSong(1, "春日影")})
	set(a)
	return a
}

// With NM_FRAMES set, saves each skeleton in the light and the dark, the
// shimmer partway across.
func TestSkeletonFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, s := range skeletonScenes {
		for _, dark := range []bool{false, true} {
			a := skeletonApp(s.set)
			tt := ui.NewTester(a.view, 1200, 800)
			tt.SetDark(dark)
			tt.Advance(450 * time.Millisecond)
			tt.Frame()
			name := s.name
			if dark {
				name += "-dark"
			}
			f, _ := os.Create(filepath.Join(dir, "skeleton-"+name+".png"))
			png.Encode(f, tt.Image())
			f.Close()
		}
	}
}
