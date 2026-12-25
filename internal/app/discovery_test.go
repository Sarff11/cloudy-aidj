package app

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/picture"
)

// Choosing a category requests its official source, opens its cards, and reuses its cache.
func TestPlaylistFilterNavigation(t *testing.T) {
	oldCategory, oldQuality := categoryPlaylists, qualityPlaylists
	defer func() { categoryPlaylists, qualityPlaylists = oldCategory, oldQuality }()
	called := make(chan string, 8)
	categoryPlaylists = func(cat string, limit int) ([]music.Playlist, error) { called <- cat; return nil, nil }
	qualityPlaylists = func(limit int) ([]music.Playlist, error) { called <- "精品"; return nil, nil }
	a := newTestApp()
	a.settings = defaultSettings()
	for i := range 12 {
		a.featured = append(a.featured, music.Playlist{ID: fmt.Sprint(i + 1), Name: fmt.Sprintf("推荐 %d", i)})
	}
	a.charts = []music.Playlist{{ID: "99", Name: "榜单"}}
	tt := ui.NewTester(func() {
		a.liveHere()
		c := ui.Current()
		a.pal = paletteFor(c.Theme())
		a.recommendedPlaylists()
	}, 1180, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	for i, want := range []string{"精品", "华语", "R&B/Soul", "轻音乐", "电子", "学习", "运动"} {
		filter := i + 1
		if err := tt.Click("歌单分类：" + playlistFilters[filter].label); err != nil {
			t.Fatal(err)
		}
		select {
		case got := <-called:
			if got != want {
				t.Fatalf("category %d requested %s, want %s", filter, got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("the category did not request playlists")
		}
		list := music.Playlist{ID: fmt.Sprint(100 + filter), Name: fmt.Sprintf("分类歌单 %d", filter)}
		a.playlistFilterAnswered(a.accountGen, filter, a.filteredPlaylists[filter], []music.Playlist{list}, nil)
		a.redraw()
		tt.Frame()
		if a.playlistFilter != filter {
			t.Fatal("the category selection changed while its response arrived")
		}
		a.playlists[accountRef(list.ID)] = &list
		a.redraw()
		if err := tt.Click(list.Name); err != nil {
			t.Fatal(err)
		}
		if a.route.page != pagePlaylist || a.route.ref != accountRef(list.ID) {
			t.Fatal("the category's card opened another playlist")
		}
	}
	if err := tt.Click("歌单分类：推荐"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.playlistFilter != 0 || a.featured[0].ID != "1" || a.charts[0].ID != "99" {
		t.Fatal("category browsing replaced home recommendations or charts")
	}
	if err := tt.Click("歌单分类：华语"); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-called:
		t.Fatalf("a cached category was fetched again: %s", got)
	default:
	}
}

// The category chosen sits on a soft tint, not on the accent.
func TestPlaylistFilterChosenLook(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.featured = []music.Playlist{{ID: "1", Name: "推荐"}}
	tt := ui.NewTester(func() {
		a.liveHere()
		a.pal = paletteFor(ui.Current().Theme())
		a.recommendedPlaylists()
	}, 1180, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	for range 3 {
		tt.Frame()
	}
	b, ok := tt.AccessNamed("歌单分类：推荐")
	if !ok {
		t.Fatal("no category 推荐")
	}
	got := tt.Image().RGBAAt(int(b.Bounds.X+7), int(b.Bounds.Y+b.Bounds.H/2))
	if max(got.R, got.G, got.B)-min(got.R, got.G, got.B) > 30 {
		t.Errorf("the category chosen is %v, not a soft tint", got)
	}
}

// Late category responses stay in their own cache and cannot cross a reload or login.
func TestPlaylistFilterReplyOwnership(t *testing.T) {
	a := newTestApp()
	old := &playlistBrowseData{loading: true}
	other := &playlistBrowseData{loading: true}
	a.filteredPlaylists[2], a.filteredPlaylists[3] = old, other
	a.playlistFilter = 3
	gen := a.accountGen
	a.playlistFilterAnswered(gen, 2, old, []music.Playlist{{ID: "42"}}, nil)
	if a.playlistFilter != 3 || !other.loading || old.loading || old.lists[0].ID != "42" {
		t.Fatal("a late response changed the selected category")
	}
	fresh := &playlistBrowseData{loading: true}
	a.filteredPlaylists[2] = fresh
	a.playlistFilterAnswered(gen, 2, old, nil, errors.New("old request"))
	if !fresh.loading || fresh.err != "" {
		t.Fatal("a superseded request changed its replacement")
	}
	a.accountGen++
	a.playlistFilterAnswered(gen, 2, fresh, []music.Playlist{{ID: "43"}}, nil)
	if !fresh.loading || len(fresh.lists) != 0 {
		t.Fatal("a previous login supplied the current category")
	}
}

// A failed category retries in place; an empty success does not request on every frame.
func TestPlaylistFilterRetry(t *testing.T) {
	old := categoryPlaylists
	defer func() { categoryPlaylists = old }()
	called := make(chan string, 2)
	categoryPlaylists = func(cat string, limit int) ([]music.Playlist, error) { called <- cat; return nil, nil }
	a := newTestApp()
	a.playlistFilter = 7
	a.filteredPlaylists[7] = &playlistBrowseData{err: "failed"}
	tt := ui.NewTester(func() {
		a.liveHere()
		a.recommendedPlaylists()
	}, 1180, 700)
	tt.Frame()
	if err := tt.Click("重新加载"); err != nil {
		t.Fatal(err)
	}
	select {
	case cat := <-called:
		if cat != "运动" {
			t.Fatalf("retry requested %s", cat)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("retry did not request playlists")
	}
	a.playlistFilterAnswered(a.accountGen, 7, a.filteredPlaylists[7], nil, nil)
	a.redraw()
	tt.Frame()
	tt.Frame()
	select {
	case <-called:
		t.Fatal("an empty category made a request while drawing")
	default:
	}
}

// With NM_FRAMES set, saves the category pills and cards in both appearances and widths.
func TestPlaylistFilterFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, dark := range []bool{false, true} {
		for _, width := range []int{1180, 880} {
			a := newTestApp()
			a.settings = defaultSettings()
			a.playlistFilter = 3
			var lists []music.Playlist
			for i := range 12 {
				pl := fixtureList(music.Playlist{ID: fixtureID(int64(i + 1)), Name: fmt.Sprintf("R&B / Soul · 夜晚的旋律 %d", i+1), PlayCount: 1234567, ImageURL: fmt.Sprintf("https://example.com/browse-%d", i)})
				img := image.NewRGBA(image.Rect(0, 0, 64, 64))
				for y := range 64 {
					for x := range 64 {
						img.SetRGBA(x, y, color.RGBA{uint8(55 + i*12), uint8(80 + y), uint8(110 + x), 255})
					}
				}
				a.art.add(picture.Sized(pl.ImageURL, 400), &artwork{bmp: ui.NewBitmap(img), used: time.Now(), size: 1})
				lists = append(lists, pl)
			}
			a.filteredPlaylists[3] = &playlistBrowseData{lists: lists}
			tt := ui.NewTester(func() {
				a.liveHere()
				c := ui.Current()
				a.pal = paletteFor(c.Theme())
				c.Root().Style(s.Background(a.pal.bg))
				ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(sidebarWidth), s.Right(0), s.Padding(0, pagePad)).Children(func() { a.recommendedPlaylists() })
			}, float32(width), 650)
			tt.SetDark(dark)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			tt.Advance(400 * time.Millisecond)
			tt.Frame()
			name := fmt.Sprintf("playlist-filters-%d-%t.png", width, dark)
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
	}
}
