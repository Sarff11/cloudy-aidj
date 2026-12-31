package app

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/picture"
)

func TestLikeFromPlayerBar(t *testing.T) {
	calls := make(chan bool, 4)
	likeSong = func(_ music.Track, like bool) error { calls <- like; return nil }
	defer func() { likeSong = sourceLike }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1", Name: "小明"}
	tr := fixtureTrack(7, music.Track{Name: "宝船", Artists: []music.Artist{{Name: "DOUDOU"}}, Duration: 200000})
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()

	if err := tt.Click("喜欢"); err != nil {
		t.Fatal(err)
	}
	if !a.liked[neteaseRef(7)] {
		t.Fatal("the heart did not fill at once")
	}
	flushTestLike(a, neteaseNum(tr.ID))
	if like := <-calls; !like {
		t.Error("asked NetEase to unlike")
	}
	a.likeAnswered(a.accountGen, tr.Ref(), true, nil)
	a.redraw()
	tt.Frame()
	if err := tt.Click("取消喜欢"); err != nil {
		t.Fatal(err)
	}
	if a.liked[neteaseRef(7)] {
		t.Error("still liked after unliking")
	}
	flushTestLike(a, trackNum(tr))
	if like := <-calls; like {
		t.Error("asked NetEase to like again")
	}
}

// The heart of an episode playing likes the episode, not its audio, once
// NetEase was asked, once, whether the listener likes it already.
func TestLikeEpisode(t *testing.T) {
	asked := make(chan []music.Ref, 4)
	programsLiked = func(ids []music.Ref) (map[music.Ref]bool, error) { asked <- ids; return nil, nil }
	type call struct {
		id   int64
		like bool
	}
	calls := make(chan call, 4)
	likeProgram = func(ref music.Ref, like bool) error { id := neteaseNum(ref.ID); calls <- call{id, like}; return nil }
	likeSong = func(music.Track, bool) error { t.Error("liked the episode's audio as a song"); return nil }
	defer func() {
		programsLiked, likeProgram, likeSong = accountEpisodesLiked, sourceLikeEpisode, sourceLike
	}()

	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1"}
	a.pl.Cue([]music.Track{fixtureTrack(13, music.Track{Name: "第一期", Duration: 600000, EpisodeID: "3", ShowID: "5"})})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	if ids := wait(t, asked, "whether the episode is liked"); !slices.Equal(ids, []music.Ref{neteaseRef(3)}) {
		t.Fatalf("asked of %v", ids)
	}
	if err := tt.Click("喜欢"); err != nil {
		t.Fatal(err)
	}
	if !a.likedPrograms[neteaseRef(3)] {
		t.Fatal("the heart did not fill at once")
	}
	if c := wait(t, calls, "the like"); c != (call{3, true}) {
		t.Errorf("asked NetEase for %+v", c)
	}
	tt.Frame()
	if err := tt.Click("取消喜欢"); err != nil {
		t.Fatal(err)
	}
	if c := wait(t, calls, "the unlike"); c != (call{3, false}) || a.likedPrograms[neteaseRef(3)] {
		t.Errorf("asked NetEase for %+v, liked %v", c, a.likedPrograms[neteaseRef(3)])
	}
	if len(asked) > 0 {
		t.Error("asked again whether the episode is liked")
	}
}

// A heart clicked while NetEase still answers whether the listener likes
// the episode keeps what the click made it; an answer for a listener
// signed out since is dropped.
func TestEpisodeLikeClickBeatsAnswer(t *testing.T) {
	programsLiked = func([]music.Ref) (map[music.Ref]bool, error) { return nil, nil }
	liked := make(chan music.Ref, 1)
	likeProgram = func(ref music.Ref, _ bool) error { liked <- ref; return nil }
	defer func() { programsLiked, likeProgram = accountEpisodesLiked, sourceLikeEpisode }()
	a := newTestApp()
	a.profile = &music.Account{ID: "1"}
	a.askProgramLikes([]music.Ref{neteaseRef(3), neteaseRef(4)})
	a.toggleLike(new(fixtureTrack(13, music.Track{EpisodeID: "3"})))
	wait(t, liked, "the like") // left to run, it would like into the next test
	a.programLikesAnswered(1, []music.Ref{neteaseRef(3), neteaseRef(4)}, map[music.Ref]bool{neteaseRef(4): true})
	if !a.likedPrograms[neteaseRef(3)] || !a.likedPrograms[neteaseRef(4)] {
		t.Fatalf("liked %v", a.likedPrograms)
	}
	a.signedIn(nil)
	a.profile = &music.Account{ID: "2"}
	a.askProgramLikes([]music.Ref{neteaseRef(5)})
	a.programLikesAnswered(1, []music.Ref{neteaseRef(5)}, map[music.Ref]bool{neteaseRef(5): true})
	if a.likedPrograms[neteaseRef(5)] {
		t.Error("took the last listener's answer")
	}
}

// On a podcast's page, a liked episode's heart shows, and another's as the
// pointer is on it, which likes that one.
func TestLikeEpisodeRow(t *testing.T) {
	programsLiked = func([]music.Ref) (map[music.Ref]bool, error) { return nil, nil }
	liked := make(chan int64, 4)
	likeProgram = func(ref music.Ref, like bool) error { id := neteaseNum(ref.ID); liked <- id; return nil }
	defer func() { programsLiked, likeProgram = accountEpisodesLiked, sourceLikeEpisode }()
	a := catalogApp()
	a.profile = &music.Account{ID: "1"}
	a.setProgramLiked(neteaseRef(40), true)
	a.open(route{page: pagePodcast, ref: neteaseRef(5)})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if _, ok := tt.Find("取消喜欢"); !ok {
		t.Fatal("the liked episode shows no heart")
	}
	if _, ok := tt.Find("喜欢"); ok {
		t.Fatal("a heart shows with the pointer on no episode")
	}
	r, _ := tt.Find(a.podcasts[neteaseRef(5)].episodes[2].Name)
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	tt.Frame()
	if err := tt.Click("喜欢"); err != nil {
		t.Fatal(err)
	}
	if id := wait(t, liked, "the like"); id != 42 || !a.likedPrograms[neteaseRef(42)] {
		t.Errorf("liked %d", id)
	}
	if a.pl.Current() != nil {
		t.Error("the heart played the episode")
	}
}

// With NM_FRAMES set to a directory, saves the like burst at moments after
// the click there, side by side, to look at.
func TestLikeBurstFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	likeSong = func(music.Track, bool) error { return nil }
	defer func() { likeSong = sourceLike }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &music.Account{ID: "1"}
	tr := fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000})
	a.pl.Cue([]music.Track{tr})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(true)
	tt.Advance(time.Second)
	tt.Frame()
	r, ok := tt.Find("喜欢")
	if !ok {
		t.Fatal("no heart")
	}
	tt.Click("喜欢")
	moments := []time.Duration{0, 60, 120, 200, 300, 420, 600}
	img := tt.Image()
	scale := float32(img.Bounds().Dx()) / 1200
	cell := int(90 * scale)
	strip := image.NewRGBA(image.Rect(0, 0, cell*len(moments), cell))
	at := time.Duration(0)
	for i, m := range moments {
		tt.Advance(m*time.Millisecond - at)
		at = m * time.Millisecond
		tt.Frame()
		img := tt.Image()
		cx, cy := int((r.X+r.W/2)*scale), int((r.Y+r.H/2)*scale)
		draw.Draw(strip, image.Rect(i*cell, 0, (i+1)*cell, cell), img, image.Pt(cx-cell/2, cy-cell/2), draw.Src)
	}
	f, _ := os.Create(filepath.Join(dir, "burst.png"))
	defer f.Close()
	png.Encode(f, strip)
}

// With NM_FRAMES set, saves the lyrics stage in each of its styles at
// moments through a line.
func TestStageFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, s := range stageStyles {
		name := "stage.png"
		if s.id != "" {
			name = "stage-" + s.id + ".png"
		}
		stageFrames(t, s.id, filepath.Join(dir, name))
	}
}

func stageFrames(t *testing.T, style, path string) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.StageStyle = style
	tr := fixtureTrack(7, music.Track{Name: "海屿你", Artists: []music.Artist{{Name: "马也_Crabbit"}}, Duration: 200000})
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(lyrics.Build("[00:13.00]我从不主动示弱\n[00:30.56]曾经的那些发生过的开心和难过",
		"[00:13.00]I never show weakness first\n[00:30.56]The joy and sorrow that once happened",
		`[13010,4780](13010,660,0)从(13670,670,0)不(14340,30,0) (14370,480,0)主(14850,610,0)动(15460,30,0) (15490,330,0)示(15820,1070,0)弱
[17790,1770](17790,170,0)我(17960,450,0)们(18410,290,0)的(18700,470,0)过(19170,390,0)去
[30560,6580](30560,220,0)曾(30780,430,0)经(31210,340,0)的(31550,350,0)那(31900,470,0)些(32370,400,0)发(32770,320,0)生(33090,470,0)过(33560,30,0) (33590,210,0)的(33800,550,0)开(34350,250,0)心(34600,360,0)和(34960,640,0)难(35600,1500,0)过`))
	a.nowPlaying, a.npPane = true, paneStage
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(true)
	tt.Advance(time.Second)
	moments := []time.Duration{12900, 13300, 13800, 14600, 15900, 17300, 17900, 18500, 26000}
	img := tt.Image()
	cw, ch := img.Bounds().Dx()/3, img.Bounds().Dy()/3
	grid := image.NewRGBA(image.Rect(0, 0, cw*3, ch*3))
	for i, m := range moments {
		a.pl.Seek(m * time.Millisecond)
		a.redraw()
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
		shot := tt.Image()
		small := image.NewRGBA(image.Rect(0, 0, cw, ch))
		for y := range ch {
			for x := range cw {
				small.Set(x, y, shot.At(x*3, y*3))
			}
		}
		draw.Draw(grid, image.Rect((i%3)*cw, (i/3)*ch, (i%3+1)*cw, (i/3+1)*ch), small, image.Point{}, draw.Src)
	}
	f, _ := os.Create(path)
	defer f.Close()
	png.Encode(f, grid)
}

// With NM_FRAMES set, saves Now Playing with a real cover, to look at its
// backdrop.
func TestBackdropFrame(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	tr := frameSong(t)
	a := newTestApp()
	a.settings = defaultSettings()
	for _, size := range []int{600, 120, 96} {
		img, err := fetchImage(picture.Sized(tr.Album.ImageURL, size))
		if err != nil {
			t.Fatal(err)
		}
		art := &artwork{bmp: ui.NewBitmap(img), tint: dominantColor(img)}
		top, foot := backdropColors(art.tint)
		t.Logf("tint %v, backdrop %v to %v", art.tint, top, foot)
		a.art.art[picture.Sized(tr.Album.ImageURL, size)] = art
		if size == 600 {
			bd := *art
			bd.backdrop = ui.NewBitmap(blurImage(img))
			a.art.art[picture.Sized(tr.Album.ImageURL, size)+"#backdrop"] = &bd
		}
	}
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(lyrics.Build("[00:00.00]作词: 織田あすか\n[00:01.00]作曲: 藤田淳平(Elements Garden)\n[00:02.00]编曲: 藤田淳平(Elements Garden)\n[00:15.00]悴んだ心 ふるえる眼差し\n[00:20.00]世界で 僕は ひとりぼっちだった\n[00:25.00]散ることしか知らない春は\n[00:30.00]毎年 冷たくあしらう",
		"[00:15.00]内心满是憔悴 眼神颤抖不止\n[00:20.00]我在这世界孤独一人\n[00:25.00]在不断凋零的春季中\n[00:30.00]每年都只感受到冰冷", ""))
	a.pl.Seek(2500 * time.Millisecond)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1000, 680)
	tt.SetDark(true)
	tt.Advance(2 * time.Second)
	tt.Frame()
	f, _ := os.Create(filepath.Join(dir, "backdrop.png"))
	defer f.Close()
	png.Encode(f, tt.Image())
}

// With NM_FRAMES set, saves the progress bar's comet at moments, in Now
// Playing and in the player bar.
func TestSmokeFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	tr := frameSong(t)
	a := newTestApp()
	a.settings = defaultSettings()
	for _, size := range []int{600, 120, 96} {
		img, err := fetchImage(picture.Sized(tr.Album.ImageURL, size))
		if err != nil {
			t.Fatal(err)
		}
		art := &artwork{bmp: ui.NewBitmap(img), tint: dominantColor(img)}
		a.art.art[picture.Sized(tr.Album.ImageURL, size)] = art
		if size == 600 {
			bd := *art
			bd.backdrop = ui.NewBitmap(blurImage(img))
			a.art.art[picture.Sized(tr.Album.ImageURL, size)+"#backdrop"] = &bd
		}
	}
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(nil)
	a.pl.Hold(75 * time.Second)
	a.settings.Smoke = true
	shots := func(name string, dark bool) {
		tt := ui.NewTester(a.view, 1000, 680)
		tt.SetDark(dark)
		tt.Advance(2 * time.Second)
		tt.Frame()
		r, ok := tt.Find("播放进度")
		if !ok {
			t.Fatal("no progress bar")
		}
		img := tt.Image()
		scale := float32(img.Bounds().Dx()) / 1000
		frac := float32(75.0 / tr.Length().Seconds())
		cx, cy := int((r.X+r.W*frac)*scale), int((r.Y+r.H/2)*scale)
		w, h := int(200*scale), int(70*scale)
		moments := 4
		strip := image.NewRGBA(image.Rect(0, 0, w, h*moments))
		for i := range moments {
			tt.Advance(170 * time.Millisecond)
			tt.Frame()
			draw.Draw(strip, image.Rect(0, i*h, w, (i+1)*h), tt.Image(), image.Pt(cx-w*3/4, cy-h*2/3), draw.Src)
		}
		f, _ := os.Create(filepath.Join(dir, name+".png"))
		png.Encode(f, strip)
		f.Close()
	}
	a.nowPlaying = true
	shots("smoke-np", true)
	a.nowPlaying = false
	shots("smoke-bar", false)
}

// With NM_FRAMES set, saves the player bar at window widths from the
// narrowest up.
func TestPlayerBarWidths(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	a := newTestApp()
	a.settings = defaultSettings()
	tr := fixtureTrack(7, music.Track{Name: "那些你很冒险的梦 (Live)", Artists: []music.Artist{{Name: "林俊杰"}, {Name: "JJ Lin"}}, Duration: 199000})
	a.pl.Cue([]music.Track{tr})
	a.pl.Seek(25 * time.Second)
	widths := []int{880, 1000, 1180}
	var strip *image.RGBA
	y := 0
	for i, w := range widths {
		tt := ui.NewTester(a.view, float32(w), 600)
		tt.Frame()
		img := tt.Image()
		s := float32(img.Bounds().Dx()) / float32(w)
		bar := image.Rect(int(float32(sidebarWidth)*s), int(float32(600-playerBarHeight)*s), img.Bounds().Dx(), img.Bounds().Dy())
		if i == 0 {
			strip = image.NewRGBA(image.Rect(0, 0, int(float32(1180-sidebarWidth)*s), bar.Dy()*len(widths)))
			draw.Draw(strip, strip.Bounds(), image.NewUniform(color.RGBA{60, 60, 60, 255}), image.Point{}, draw.Src)
		}
		draw.Draw(strip, image.Rect(0, y, bar.Dx(), y+bar.Dy()), img, bar.Min, draw.Src)
		y += bar.Dy()
	}
	f, _ := os.Create(filepath.Join(dir, "bar-widths.png"))
	defer f.Close()
	png.Encode(f, strip)
}

// With NM_FRAMES set, saves the volume popover open, light and dark.
func TestVolumePopoverFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		tr := fixtureTrack(7, music.Track{Name: "春日影", Artists: []music.Artist{{Name: "MyGO!!!!!"}}, Duration: 199000})
		a.pl.Cue([]music.Track{tr})
		a.volume = 0.63
		tt := ui.NewTester(a.view, 1000, 600)
		tt.SetDark(dark)
		tt.Frame()
		r, ok := tt.Find("音量")
		if !ok {
			t.Fatal("no volume button")
		}
		tt.Click("音量")
		tt.Advance(time.Second)
		tt.Frame()
		if !a.volumeOpen || !tt.HasText("63%") {
			t.Fatalf("popover not open: %v %q", a.volumeOpen, tt.Texts())
		}
		img := tt.Image()
		s := float32(img.Bounds().Dx()) / 1000
		cx := int((r.X + r.W/2) * s)
		crop := image.Rect(cx-int(70*s), int((r.Y-240)*s), cx+int(70*s), int((r.Y+r.H+6)*s))
		out := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
		draw.Draw(out, out.Bounds(), img, crop.Min, draw.Src)
		name := "volume-light.png"
		if dark {
			name = "volume-dark.png"
		}
		f, _ := os.Create(filepath.Join(dir, name))
		png.Encode(f, out)
		f.Close()
	}
}

// With NM_FRAMES set, saves the segmented control of the settings, light
// and dark, at twice the scale.
func TestSegmentedFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.Appearance = "light"
		a.settingsView.tab = settingsAppearance
		tt := ui.NewTester(func() {
			a.liveHere()
			a.settingsBody()
		}, 560, 640)
		tt.SetScale(2)
		tt.SetDark(dark)
		tt.Frame()
		r, ok := tt.Find("跟随系统")
		if !ok {
			t.Fatal("no segmented control")
		}
		img := tt.Image()
		crop := image.Rect(int((r.X-30)*2), int((r.Y-14)*2), int((r.X+250)*2), int((r.Y+r.H+14)*2))
		out := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
		draw.Draw(out, out.Bounds(), img, crop.Min, draw.Src)
		name := "segmented-light.png"
		if dark {
			name = "segmented-dark.png"
		}
		f, _ := os.Create(filepath.Join(dir, name))
		png.Encode(f, out)
		f.Close()
	}
}

// ⌘D likes the song playing, and again unlikes it, saying so in a toast.
func TestLikeCurrent(t *testing.T) {
	likeSong = func(music.Track, bool) error { return nil }
	defer func() { likeSong = sourceLike }()
	a := newTestApp()
	a.pl.Cue([]music.Track{namedSong(7, "宝船")})
	a.profile = &music.Account{ID: "1"}
	a.likeCurrent()
	if !a.liked[neteaseRef(7)] || a.toast != "已添加到我喜欢的音乐" {
		t.Fatalf("liked %v, toast %q", a.liked[neteaseRef(7)], a.toast)
	}
	a.likeCurrent()
	if a.liked[neteaseRef(7)] || a.toast != "已取消喜欢" {
		t.Fatalf("unliked: liked %v, toast %q", a.liked[neteaseRef(7)], a.toast)
	}
	// An episode playing: the episode, not its audio.
	likeProgram = func(music.Ref, bool) error { return nil }
	defer func() { likeProgram = sourceLikeEpisode }()
	a.pl.Cue([]music.Track{fixtureTrack(13, music.Track{Name: "第一期", EpisodeID: "3"})})
	a.likeCurrent()
	if !a.likedPrograms[neteaseRef(3)] || a.liked[neteaseRef(13)] {
		t.Fatalf("episode liked %v, its audio %v", a.likedPrograms[neteaseRef(3)], a.liked[neteaseRef(13)])
	}
}

// frameSong is the song the frame tests draw, its cover at NM_COVER: the
// address of a square cover that takes ?param=WxH, as NetEase's do.
func frameSong(t *testing.T) music.Track {
	cover := os.Getenv("NM_COVER")
	if cover == "" {
		t.Skip("set NM_COVER to a cover's address")
	}
	return music.Track{Source: music.NetEase, ID: "1", Name: "春日影", Duration: 240000, Album: music.Album{ImageURL: cover}}
}
