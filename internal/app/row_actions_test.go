package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// A song's row, under the pointer, offers its comments, which come out over
// the page, beside the songs, without playing it; the song again, or the
// page's own button, takes them away or puts the page's in their place
// (#245).
func TestRowCommentsWithoutPlaying(t *testing.T) {
	asked := make(chan string, 4)
	threadComments = func(_, thread string, offset, limit int) (*music.CommentPage, error) {
		asked <- thread
		return &music.CommentPage{Total: 3}, nil
	}
	defer func() { threadComments = realThreadComments }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.playlists[neteaseRef(42)] = new(fixtureList(music.Playlist{ID: "42", Name: "测试歌单", Tracks: []music.Track{
		fixtureTrack(7, music.Track{Name: "宝船", Artists: []music.Artist{{Name: "DOUDOU"}}, Duration: 200000}),
		fixtureTrack(8, music.Track{Name: "别回头", Duration: 190000}),
	}}))
	a.pl.Cue([]music.Track{namedSong(9999, "一张相片")})
	tt := ui.NewTester(a.view, 1200, 800)
	a.open(route{page: pagePlaylist, ref: neteaseRef(42)})
	a.redraw()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	r, ok := tt.Find("宝船")
	if !ok {
		t.Fatal("no row of 宝船")
	}
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("查看评论"); err != nil {
		t.Fatalf("%v; shows %q", err, tt.Texts())
	}
	for thread := wait(t, asked, "the comments"); thread != "R_SO_4_7"; thread = wait(t, asked, "the comments") {
		if thread != "R_SO_4_9999" {
			t.Fatalf("asked for the comments of %s", thread)
		}
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !a.songCommentsOut(neteaseKey(7)) || a.ownCommentsOut() {
		t.Fatalf("song's out %v, page's out %v", a.songCommentsOut(neteaseKey(7)), a.ownCommentsOut())
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "9999" {
		t.Error("reading its comments played the song")
	}
	if !tt.HasText("宝船 · DOUDOU") {
		t.Error("the drawer does not say whose comments they are")
	}
	// The page's own button puts the page's in their place.
	a.togglePageComments()
	if thread := wait(t, asked, "the playlist's comments"); thread != "A_PL_0_42" {
		t.Errorf("asked for the comments of %s", thread)
	}
	if !a.ownCommentsOut() || a.songCommentsOut(neteaseKey(7)) {
		t.Error("the page's comments did not take the song's place")
	}
}

// Signed out, the drawer of a song is out over a page with none of its own,
// as search results: a song's thread is enough.
func TestRowCommentsOverSearch(t *testing.T) {
	a := newTestApp()
	a.route = route{page: pageSearch, query: "宝船"}
	threadComments = func(string, string, int, int) (*music.CommentPage, error) { return &music.CommentPage{}, nil }
	defer func() { threadComments = realThreadComments }()
	a.toggleSongComments(msong(7, "宝船"))
	if !a.pageCommentsOut() || a.drawerThread() != "R_SO_4_7" {
		t.Errorf("out %v, of %q", a.pageCommentsOut(), a.drawerThread())
	}
	a.toggleSongComments(msong(7, "宝船"))
	if a.pageCommentsOut() {
		t.Error("the song's button again left them out")
	}
}

// The song's menu has 查看评论 on a page, but not for the song playing, whose
// comments have a button of their own, nor on Now Playing.
func TestSongMenuHasComments(t *testing.T) {
	a := newTestApp()
	tr := namedSong(7, "宝船")
	has := func() bool {
		for _, g := range a.songActions(&tr, music.Ref{}) {
			for _, act := range g {
				if act.label == "查看评论" {
					return true
				}
			}
		}
		return false
	}
	if !has() {
		t.Error("a page's song has no 查看评论")
	}
	a.pl.Cue([]music.Track{tr})
	if has() {
		t.Error("the song playing has 查看评论 besides its button")
	}
	a.pl.Cue([]music.Track{namedSong(8, "别回头")})
	a.nowPlaying = true
	if has() {
		t.Error("on Now Playing, another song's menu opens comments behind it")
	}
}

// With NM_FRAMES set, saves a playlist's rows with one under the pointer,
// and a song's comments out over the page, in both themes.
func TestRowActsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	threadComments = func(string, string, int, int) (*music.CommentPage, error) {
		cm := music.Comment{ID: "1", Text: "副歌一出来就起鸡皮疙瘩", Likes: 2310, Time: time.Now().Add(-time.Hour).UnixMilli()}
		cm.Author = "云村村民"
		late := music.Comment{ID: "2", Text: "今天第三遍了", Time: time.Now().Add(-time.Minute).UnixMilli()}
		late.Author = "路过"
		return &music.CommentPage{Hot: []music.Comment{cm}, Comments: []music.Comment{late}, Total: 4210}, nil
	}
	defer func() { threadComments = realThreadComments }()
	save := func(name string, tt *ui.Tester) {
		for range 20 {
			tt.Advance(50 * time.Millisecond)
			tt.Frame()
		}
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
		theme := "light"
		if dark {
			theme = "dark"
		}
		a := newTestApp()
		a.settings = defaultSettings()
		var tracks []music.Track
		for i, name := range []string{"不得不爱", "烟花落", "懒羊羊当大厨", "SPRING BREAK IN MEXICO", "2 days into college", "かたわれ時"} {
			tracks = append(tracks, fixtureTrack(int64(10+i), music.Track{Name: name, Artists: []music.Artist{{Name: "歌手"}}, Album: music.Album{ID: fixtureID(int64(90 + i)), Name: name, Thread: "R_AL_3_" + fixtureID(int64(90+i))}, Duration: 200000}))
		}
		a.playlists[neteaseRef(42)] = new(fixtureList(music.Playlist{ID: "42", Name: "喜欢的音乐", Tracks: tracks}))
		a.pl.Cue([]music.Track{namedSong(9999, "一张相片")})
		tt := ui.NewTester(a.view, 1280, 820)
		tt.SetDark(dark)
		a.open(route{page: pagePlaylist, ref: neteaseRef(42)})
		a.redraw()
		save("rowacts-none-"+theme, tt)
		r, _ := tt.Find("烟花落")
		tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		save("rowacts-hover-"+theme, tt)
		a.toggleSongComments(tracks[1])
		a.redraw()
		page, _ := threadComments("", "", 0, 30)
		cs := &a.more.social.cs
		cs.loading, cs.loaded, cs.hot, cs.latest, cs.total = false, true, page.Hot, page.Comments, page.Total
		a.redraw()
		save("rowacts-comments-"+theme, tt)
	}
}

// The bar's comments button brings the comments of the song playing out
// over the page shown, as a row's does, without opening Now Playing; again,
// it puts them away.
func TestBarCommentsOverPage(t *testing.T) {
	threadComments = func(string, string, int, int) (*music.CommentPage, error) { return &music.CommentPage{Total: 3}, nil }
	defer func() { threadComments = realThreadComments }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.playlists[neteaseRef(42)] = new(fixtureList(music.Playlist{ID: "42", Name: "测试歌单", Tracks: []music.Track{fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000})}}))
	a.pl.Cue([]music.Track{namedSong(9999, "一张相片")})
	tt := ui.NewTester(a.view, 1200, 800)
	a.open(route{page: pagePlaylist, ref: neteaseRef(42)})
	a.redraw()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	bar := func() ui.Rect {
		r, ok := tt.Find("播放栏评论")
		if !ok {
			t.Fatalf("no comments button in the bar; shows %q", tt.Texts())
		}
		return r
	}
	r := bar()
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Advance(time.Second)
	tt.Frame()
	if a.nowPlaying {
		t.Fatal("the bar's comments button opened Now Playing")
	}
	if !a.songCommentsOut(neteaseKey(9999)) {
		t.Fatalf("the playing song's comments are not out over the page (thread %q)", a.drawerThread())
	}
	r = bar()
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	if a.pageCommentsOut() {
		t.Error("the bar's button again left them out")
	}
}
