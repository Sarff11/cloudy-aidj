package app

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/picture"
)

// wallApp is an app showing the wall of a queue of n songs, the at-th
// playing.
func wallApp(t *testing.T, n, at int) (*app, *ui.Tester) {
	a := newTestApp()
	a.settings = defaultSettings()
	var tracks []music.Track
	for i := range n {
		tracks = append(tracks, fixtureTrack(int64(i+1), music.Track{Name: fmt.Sprintf("歌%03d", i), Duration: 200000}))
	}
	a.pl.Cue(tracks)
	if at > 0 {
		a.pl.Jump(at)
	}
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneWall
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	return a, tt
}

// find returns where the cover of the song named s shows, failing the
// test if it is not built.
func find(t *testing.T, tt *ui.Tester, s string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("no cover of %s", s)
	}
	return r
}

// Switching into or out of the wall used to replace the whole tab strip,
// losing both the moving selection and the tab the keyboard was on.
func TestWallTabKeepsFocus(t *testing.T) {
	a, tt := wallApp(t, 4, 0)
	tt.MoveTo(ui.Point{X: 150, Y: 60})
	for _, want := range []npTab{{paneQueue, "待播清单"}, {paneWall, "选歌"}, {paneLyrics, "歌词"}} {
		if err := tt.Focus(want.label); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, ui.KeyEnter)
		tt.Frame()
		if a.npPane != want.pane || !tt.Focused(want.label) {
			t.Fatalf("chose %s: pane %d, focused %v", want.label, a.npPane, tt.Focused(want.label))
		}
	}
}

// A click on a cover plays its song; a drag that starts on one moves the
// wall and plays nothing.
func TestWallPlaysTheCoverClicked(t *testing.T) {
	a, tt := wallApp(t, 300, 0)
	r := find(t, tt, "歌003")
	drag(tt, r, -300, 200*time.Millisecond)
	if got := a.pl.Current().Name; got != "歌000" {
		t.Fatalf("a drag played %s", got)
	}
	if moved := find(t, tt, "歌003"); moved.X > r.X-280 || moved.X < r.X-320 {
		t.Fatalf("dragged by 300, the cover went from %v to %v", r.X, moved.X)
	}
	if err := tt.Click("歌005"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.pl.Current().Name; got != "歌005" {
		t.Errorf("playing %s, want 歌005", got)
	}
}

// While the song plays, the rows sway, and a click plays the cover where
// it shows, not where it would rest: near its edge, which is far from
// where its row rests.
func TestWallPlaysTheCoverSwaying(t *testing.T) {
	a, tt := wallApp(t, 300, 0)
	a.pl.Hold(0) // playing
	a.redraw()
	for range 8 {
		tt.Advance(time.Second)
		tt.Frame()
		r := find(t, tt, "歌005")
		sway := r.X - (a.wallState.shown.X + a.wallState.pan.X + 5*wallPitch)
		if sway > -12 && sway < 12 {
			continue
		}
		x := r.X + 4 // the edge its row leads with
		if sway > 0 {
			x = r.X + r.W - 4
		}
		tt.ClickAt(ui.Point{X: x, Y: r.Y + r.H/2})
		tt.Frame()
		if got := a.pl.Current().Name; got != "歌005" {
			t.Fatalf("clicked at its edge, swayed %v, played %s", sway, got)
		}
		return
	}
	t.Fatal("the rows never swayed")
}

// Thrown, the wall glides on past where the pointer let it go, and stops
// at its edge rather than leaving it.
func TestWallGlidesAndStops(t *testing.T) {
	a, tt := wallApp(t, 300, 0)
	ws := &a.wallState
	from := ws.shown.X
	r := find(t, tt, "歌003")
	drag(tt, r, -240, 0)
	tt.Advance(2 * time.Second)
	tt.Frame()
	if ws.shown.X > from-480 {
		t.Errorf("thrown 240 DIPs, the wall went from %v to %v", from, ws.shown.X)
	}
	// Thrown hard the other way, it stops with its first column in view.
	drag(tt, r, 3000, 0)
	tt.Advance(2 * time.Second)
	tt.Frame()
	// The second row's: the first song, which plays, is named over the wall too.
	if first := find(t, tt, fmt.Sprintf("歌%03d", layWall(300, 1200, 800, 0, 0).cols)); first.X < 0 || first.X > 100 {
		t.Errorf("the first column stopped at %v", first.X)
	}
}

// Two fingers on the trackpad move the wall with them, at once.
func TestWallFollowsTheTrackpad(t *testing.T) {
	_, tt := wallApp(t, 300, 0)
	r := find(t, tt, "歌003")
	tt.Scroll(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 180, 60)
	tt.Frame()
	moved := find(t, tt, "歌003")
	if dx, dy := moved.X-r.X, moved.Y-r.Y; dx > -170 || dx < -190 || dy > -50 || dy < -70 {
		t.Errorf("scrolled by (180, 60), the cover moved by (%v, %v)", dx, dy)
	}
}

// The wall opens on the song playing, however far into the queue, and
// goes to the next one played when it is out of view.
func TestWallShowsTheSongPlaying(t *testing.T) {
	a, tt := wallApp(t, 300, 250)
	in := func(s string) bool {
		r, ok := tt.Find(s)
		return ok && r.X >= 0 && r.X+r.W <= 1200 && r.Y >= 0 && r.Y+r.H <= 800
	}
	if !in("歌250") {
		t.Fatal("the wall opened away from the song playing")
	}
	a.pl.Jump(20)
	a.redraw() // as the player says it changed
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !in("歌020") {
		t.Error("the wall stayed away from the song played next")
	}
}

// The window resized, the wall goes to where it rests at that size, without
// waiting for the wheel: a short queue's to the middle, a long one's still
// up to the window's edge.
func TestWallRestsWithinTheWindowResized(t *testing.T) {
	resize := func(tt *ui.Tester, w, h float32) {
		tt.Resize(w, h)
		tt.Frame()
		tt.Advance(2 * time.Second)
		tt.Frame()
	}
	_, tt := wallApp(t, 7, 0)
	for _, w := range []float32{1900, 1100} {
		resize(tt, w, 900)
		// The fourth of seven.
		if r := find(t, tt, "歌003"); r.X+r.W/2 < w/2-1 || r.X+r.W/2 > w/2+1 {
			t.Errorf("%v wide, the middle cover is at %v, want %v", w, r.X+r.W/2, w/2)
		}
	}

	// Scrolled to its right end, the wall ends as far from the window's
	// right as before.
	_, tt = wallApp(t, 300, 299)
	last := fmt.Sprintf("歌%03d", 10*layWall(300, 1200, 800, 0, 0).cols-1)
	gap := func(w float32) float32 {
		r := find(t, tt, last)
		return w - r.X - r.W
	}
	tt.Scroll(ui.Point{X: 600, Y: 600}, 5000, 0)
	tt.Frame()
	want := gap(1200)
	resize(tt, 1900, 1000)
	if got := gap(1900); got < want-1 || got > want+1 {
		t.Errorf("wider, the last column is %v from the window's right, want %v", got, want)
	}
}

// Under the glass all over, the backdrop beside the covers lies as thin over
// the desktop in the frost and under the controls as elsewhere: painted again
// there, it showed as two dark bands across the window.
func TestWallHasNoBandsUnderGlobalGlass(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.GlobalGlass = true
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "宝船", Duration: 200000})})
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneWall
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(true)
	tt.SetVibrancy(true)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	img := tt.Image()
	least, most := uint8(255), uint8(0)
	for y := 120; y < 790; y++ {
		alpha := img.RGBAAt(8, y).A
		least, most = min(least, alpha), max(most, alpha)
	}
	if most == 0 || most == 255 || most-least > 6 {
		t.Errorf("down the window's edge, the backdrop is from %d to %d opaque, want one thinness", least, most)
	}
}

// With NM_FRAMES set, saves the wall of a long queue and a short one.
func TestWallFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for _, n := range []int{300, 7} {
		a, tt := wallApp(t, n, min(n-1, 40))
		colors := []style.Color{style.RGB(220, 120, 160), style.RGB(90, 140, 220), style.RGB(240, 200, 110), style.RGB(120, 200, 170), style.RGB(170, 120, 230)}
		for i := range a.pl.Queue() {
			url := fmt.Sprintf("art%d", i)
			a.pl.Queue()[i].Album.ImageURL = url
			a.art.art[picture.Sized(url, 240)] = &artwork{bmp: solidBitmap(colors[i%len(colors)]), tint: colors[i%len(colors)]}
		}
		tt.Advance(time.Second)
		tt.Frame()
		save := func(name string) {
			f, _ := os.Create(filepath.Join(dir, name))
			png.Encode(f, tt.Image())
			f.Close()
		}
		save(fmt.Sprintf("wall-%d.png", n))
		// Scrolled up halfway into the frost.
		tt.Scroll(ui.Point{X: 600, Y: 600}, 0, 70)
		tt.Frame()
		save(fmt.Sprintf("wall-%d-up.png", n))
	}
}

// solidBitmap is a cover of col, lighter toward its foot.
func solidBitmap(col style.Color) *ui.Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		c := col.Mix(style.RGB(255, 255, 255), float32(y)/64)
		for x := range 32 {
			i := img.PixOffset(x, y)
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
		}
	}
	return ui.NewBitmap(img)
}

// The wall's lines are those the other lyrics show, moved on as they are.
func TestWallLinesAsElsewhere(t *testing.T) {
	a, tt := wallApp(t, 4, 0)
	show := func(lines []lyrics.Line) {
		a.pl.SetLyrics(lines)
		a.redraw()
		tt.Frame()
		tt.Frame()
	}
	a.settings.HideCredits = true
	show(lyrics.Build("[00:00.00]作词：某人\n[00:10.00]第一句\n[00:20.00]第二句\n[00:30.00]第三句", "", ""))
	if tt.HasText("作词：某人") || !tt.HasText("第一句") {
		t.Errorf("credits hidden: %q", tt.Texts())
	}
	a.pl.Seek(15 * time.Second)
	a.settings.LyricShift = map[music.Ref]int{a.pl.Current().Ref(): 10000}
	a.redraw()
	tt.Frame()
	lines, _ := a.shownLyrics()
	if want, _, _ := a.lyricPair(lines); !tt.HasText(want) || tt.HasText("第一句") {
		t.Errorf("moved on 10 s: %q, elsewhere %q", tt.Texts(), want)
	}
	show(lyrics.Build("[00:00.00]纯音乐，请欣赏", "", ""))
	if tt.HasText("纯音乐，请欣赏") {
		t.Error("a piece without words shows a line sung")
	}
	show(lyrics.FromText("没有时间的一句\n又一句"))
	if tt.HasText("没有时间的一句") {
		t.Error("lyrics without times show as sung")
	}
}
