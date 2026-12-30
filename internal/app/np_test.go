package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

func TestNowPlayingClosesAsOneLayer(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := fixtureTrack(1, music.Track{Name: "宝船", Artists: []music.Artist{{Name: "DOUDOU"}}, Duration: 200000})
	a.pl.Cue([]music.Track{tr})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(false)
	a.nowPlaying = true
	a.redraw()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("待播清单") {
		t.Fatal("now playing did not open")
	}
	// Mid-way out, it still covers the page and the sidebar alike.
	a.nowPlaying = false
	a.redraw()
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	tt.Frame()
	img := tt.Image()
	sx, sy := img.Bounds().Dx(), img.Bounds().Dy()
	dark := func(x, y float32) bool {
		r, g, b, _ := img.At(int(x*float32(sx)/1200), int(y*float32(sy)/800)).RGBA()
		return (r+g+b)/3 < 0x9000
	}
	if !dark(900, 400) || !dark(100, 400) {
		t.Errorf("page %v, sidebar %v: the closing layer should cover both", dark(900, 400), dark(100, 400))
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if tt.HasText("待播清单") {
		t.Error("now playing still shows after closing")
	}
}

// The sidebar must be out of view before lyrics appear over the shared
// glass, and stay out until those lyrics have faded on the way back. Turned
// on in a window already open, the glass left the page there until a restart.
func TestGlobalGlassFadesPageBehindLyrics(t *testing.T) {
	t.Run("on at start", func(t *testing.T) { testGlassFadesPage(t, false) })
	t.Run("turned on later", func(t *testing.T) { testGlassFadesPage(t, true) })
}

func testGlassFadesPage(t *testing.T, later bool) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.GlobalGlass = !later
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "宝船", Duration: 200000})})
	tt := ui.NewTester(a.view, 1100, 700)
	tt.SetDark(true)
	tt.SetVibrancy(true)
	tt.Frame()
	tt.Advance(time.Second)
	if later {
		a.settings.GlobalGlass = true
		a.redraw()
		tt.Frame()
	}
	nav, ok := tt.Find("最近播放")
	if !ok {
		t.Fatal("sidebar did not appear")
	}
	visible := func() bool {
		img := tt.Image()
		s := float32(img.Bounds().Dx()) / 1100
		for y := int(nav.Y * s); y < int((nav.Y+nav.H)*s); y++ {
			for x := int(nav.X * s); x < int((nav.X+nav.W)*s); x++ {
				r, g, b, _ := img.At(x, y).RGBA()
				if r+g+b > 3*0x9000 {
					return true
				}
			}
		}
		return false
	}
	if !visible() {
		t.Fatal("sidebar text should be drawn at rest")
	}
	checkTransition := func(open bool) {
		t.Helper()
		a.nowPlaying = open
		a.redraw()
		tt.Frame()
		for elapsed := time.Duration(0); elapsed < time.Second; elapsed += 16 * time.Millisecond {
			tt.Advance(16 * time.Millisecond)
			if k := a.npAt(); k > 0.55 && k < 0.68 {
				if visible() {
					t.Fatalf("sidebar text still shows while lyrics are visible (opening: %v)", open)
				}
				return
			}
		}
		t.Fatal("playback view did not animate through the handover")
	}
	checkTransition(true)
	tt.Advance(time.Second)
	checkTransition(false)
	tt.Advance(time.Second)
	if !visible() {
		t.Fatal("sidebar text did not come back")
	}
}

// Finishing the opening animation, or starting to close, must not suddenly
// reveal or dim a second glass backdrop under the playback page.
func TestGlobalGlassNowPlayingDoesNotFlash(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.GlobalGlass = true
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "宝船", Duration: 200000})})
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1100, 700)
	tt.SetDark(true)
	tt.SetVibrancy(true)
	tt.Frame()
	a.nowPlaying = true
	a.redraw()
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	if a.npAt() != 1 {
		t.Fatalf("expected playback view at full size, got %v", a.npAt())
	}
	backdrop := func() uint8 {
		img := tt.Image()
		return img.RGBAAt(img.Bounds().Dx()*9/10, img.Bounds().Dy()*3/4).A
	}
	before := backdrop()
	tt.Advance(80 * time.Millisecond)
	after := backdrop()
	if after != before {
		t.Errorf("the backdrop jumped as opening settled: %d to %d", before, after)
	}
	a.nowPlaying = false
	a.redraw()
	tt.Frame()
	if first := backdrop(); first != after {
		t.Errorf("the backdrop jumped on the first closing frame: %d to %d", after, first)
	}
}

func TestQueueStaysAsATrackIsPlayed(t *testing.T) {
	a := newTestApp()
	var tracks []music.Track
	for i := range 12 {
		tracks = append(tracks, fixtureTrack(int64(i+1), music.Track{Name: fmt.Sprintf("歌%02d", i), Duration: 200000}))
	}
	a.pl.Cue(tracks)
	a.nowPlaying, a.npPane = true, paneQueue
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("歌05"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if got := a.pl.Current().Name; got != "歌05" {
		t.Fatalf("playing %q, want 歌05", got)
	}
	// The tracks before it are still listed, as they were.
	for _, s := range []string{"歌01", "歌04", "歌06", "歌09"} {
		if !tt.HasText(s) {
			t.Errorf("missing %q in %q", s, tt.Texts())
		}
	}
}

// The app chooses Now Playing's pane before it makes the player: it
// crashed on start when the choice asked the player what played.
func TestLyricsPaneBeforePlayer(t *testing.T) {
	a := &app{settings: settings{LyricsStage: true}}
	if pane := a.lyricsPaneChosen(); pane != paneStage {
		t.Errorf("pane %d", pane)
	}
}

// 上一首 plays the song before, however far this one has played: a few
// seconds in, it went back to this one's start, and took a second click.
func TestPrevGoesBackASong(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "一", Duration: 200000}), fixtureTrack(2, music.Track{Name: "二", Duration: 200000})})
	a.pl.SetLyrics(nil)
	a.pl.Hold(30 * time.Second)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("上一首"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if id := a.pl.Current().ID; id != "2" {
		t.Errorf("playing %v, want the one before, 2", id)
	}
}

// Now Playing holds still as the quality's badge goes, while the next song
// loads, and comes back: the row of times grew with it, moving the column.
func TestNowPlayingHoldsStillWithoutBadge(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	// Left alone it calms, which folds the column on purpose.
	a.settings.NpCalm = false
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "一", Duration: 200000})})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	var at []float32
	for _, st := range []*player.Stream{{Level: "lossless"}, nil} {
		a.pl.SetStream(st)
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		r, ok := tt.Find("专辑封面")
		if !ok {
			t.Fatal("no cover")
		}
		at = append(at, r.Y)
	}
	if at[0] != at[1] {
		t.Errorf("the cover moved from %v to %v as the badge went", at[0], at[1])
	}
}

// The quality's badge keeps to the middle of the progress bar as the times
// beside it change width: as the seconds turned, the spacers moved it by a
// few pixels, and the glyphs of its label hopped (#639).
func TestQualityBadgeKeepsItsMiddle(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.NpCalm = false
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "一", Duration: 600000})})
	a.pl.SetLyrics(nil)
	// A Hi-Res badge shows without a decoded stream to tell its rate.
	a.pl.SetStream(&player.Stream{Level: "hires"})
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	var width, height float32
	for _, size := range [][2]float32{{1200, 800}, {900, 760}, {1400, 900}} {
		tt.Resize(size[0], size[1])
		tt.Frame()
		for _, pos := range []time.Duration{0, 9 * time.Second, 10 * time.Second, 59 * time.Second, time.Minute, 61 * time.Second, 600 * time.Second} {
			a.pl.Hold(pos)
			tt.Frame()
			badge, ok := tt.Find("音质：Hi-Res")
			if !ok {
				t.Fatalf("%v in %v: no quality badge", pos, size)
			}
			bar, ok := tt.AccessByRole(ui.RoleSlider, "播放进度")
			if !ok {
				t.Fatalf("%v in %v: no progress bar", pos, size)
			}
			if got, want := badge.X+badge.W/2, bar.Bounds.X+bar.Bounds.W/2; abs32(got-want) > 0.01 {
				t.Errorf("%v in %v: the badge's middle is at %v, the progress bar's at %v", pos, size, got, want)
			}
			if width == 0 {
				width, height = badge.W, badge.H
			} else if badge.W != width || badge.H != height {
				t.Errorf("%v in %v: the badge is %vx%v, was %vx%v", pos, size, badge.W, badge.H, width, height)
			}
		}
	}
}

// ⌘ and a number choose Now Playing's tab in that place, for a song and
// for an episode, whose tabs are others: its last is the queue, wherever
// the captions it may have put it.
func TestCmdNumberChoosesTab(t *testing.T) {
	for _, c := range []struct {
		track music.Track
		keys  []int // from 1, 0 for the last tab
		panes []int
	}{
		{fixtureTrack(1, music.Track{Name: "宝船", Duration: 200000}), []int{5, 3, 2, 1}, []int{paneWall, paneAnalysis, paneStage, paneLyrics}},
		{fixtureTrack(2, music.Track{Name: "节目", Duration: 200000, EpisodeID: "9"}), []int{0, 1}, []int{paneQueue, paneProgram}},
	} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.pl.Cue([]music.Track{c.track})
		a.pl.SetLyrics(nil)
		a.nowPlaying = true
		tt := ui.NewTester(a.view, 1200, 800)
		tt.Frame()
		for i, n := range c.keys {
			if n == 0 {
				n = len(a.npTabs())
			}
			tt.Key(ui.Cmd, ui.Key1+ui.Key(n-1))
			tt.Frame()
			if a.npPane != c.panes[i] {
				t.Errorf("%s: ⌘%d chose pane %d, want %d", c.track.Name, n, a.npPane, c.panes[i])
			}
		}
	}
}

// Now Playing's tabs stay where they are going from one pane to another,
// and as the comments' count changes: the lyrics, the queue and the
// comments had them over the pane, and the stage and the wall at the top
// on the right, where a longer count pushed the others along.
func TestNowPlayingTabsStayPut(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "一", Duration: 200000})})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	settle := func() {
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
	}
	settle()
	first, ok := tt.Find("歌词")
	if !ok {
		t.Fatal("no 歌词 tab")
	}
	for _, tab := range []string{"律动", "待播清单", "选歌", "歌词"} {
		tt.Click(tab)
		settle()
		if a.npPane == paneLyrics && tab != "歌词" {
			t.Fatalf("%s was not chosen", tab)
		}
		if r, _ := tt.Find("歌词"); r.X != first.X || r.Y != first.Y {
			t.Errorf("on %s the 歌词 tab is at %v,%v, was at %v,%v", tab, r.X, r.Y, first.X, first.Y)
		}
	}
	for _, pane := range []int{paneStage, paneLyrics} {
		a.npPane = pane
		a.comments.loaded, a.comments.total = true, 0
		a.redraw()
		settle()
		a.comments.total = 12345678
		a.redraw()
		settle()
		if r, _ := tt.Find("歌词"); r.X != first.X || r.Y != first.Y {
			t.Errorf("in pane %d, with the count, the 歌词 tab is at %v,%v, was at %v,%v", pane, r.X, r.Y, first.X, first.Y)
		}
	}
}
