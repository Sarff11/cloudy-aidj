package app

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// As the song changes in the analysis, the cover before fades as it goes,
// rather than stay and then vanish, and the one coming is its own song's
// from its first frame, not the last one's until the backdrop's has loaded.
func TestAnalysisSleeveFadesToNext(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Fog, a.settings.LiquidGlass = false, false
	plain := func(c color.Color) *ui.Bitmap {
		img := image.NewRGBA(image.Rect(0, 0, 64, 64))
		draw.Draw(img, img.Rect, image.NewUniform(c), image.Point{}, draw.Src)
		return ui.NewBitmap(img)
	}
	red, blue, dim := plain(color.RGBA{255, 0, 0, 255}), plain(color.RGBA{0, 0, 255, 255}), plain(color.RGBA{60, 60, 60, 255})
	gray := s.RGB(90, 90, 90)
	for key, bmp := range map[string]*ui.Bitmap{"one": red, "one#backdrop": dim, "two": blue} { // the second's backdrop is still loading
		a.art.add(key, &artwork{bmp: bmp, tint: gray, used: time.Now(), size: 1})
	}
	song := func(id int64, name, art string) music.Track {
		return fixtureTrack(id, music.Track{Name: name, Album: music.Album{ImageURL: art}, Duration: 200000})
	}
	a.pl.Cue([]music.Track{song(1, "一", "one"), song(2, "二", "two")})
	a.pl.SetLyrics(nil)
	a.nowPlaying, a.npPane = true, paneAnalysis
	tt := ui.NewTester(a.view, 1000, 640)
	tt.Frame()
	tt.Advance(3 * time.Second)
	tt.Frame()

	// How red and how blue the reddest and the bluest patches of the left
	// half are, where the covers go by.
	n := 0
	look := func() (r, b int) {
		img := tt.Image()
		if dir := os.Getenv("CLOUDY_SHOTS"); dir != "" {
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("sleeve-%02d.png", n)))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, img)
			f.Close()
		}
		n++
		w := img.Bounds().Dx()
		for y := 0; y < img.Bounds().Dy(); y += 4 {
			for x := 0; x < w/2; x += 4 {
				// The least of a patch: the edges of text are colored too, a
				// pixel wide.
				pr, pb := 255, 255
				for _, d := range [...]image.Point{{}, {X: 10}, {Y: 10}, {X: 10, Y: 10}, {X: 5, Y: 5}} {
					cr, cg, cb, _ := img.At(x+d.X, y+d.Y).RGBA()
					pr = min(pr, (int(cr)-max(int(cg), int(cb)))>>8)
					pb = min(pb, (int(cb)-max(int(cg), int(cr)))>>8)
				}
				r, b = max(r, pr), max(b, pb)
			}
		}
		return r, b
	}
	if r, b := look(); r < 200 || b > 40 {
		t.Fatalf("before: red %d, blue %d, want the first song's cover", r, b)
	}
	a.pl.Next()
	a.redraw()
	tt.Frame()
	last, _ := look()
	for range 9 {
		tt.Advance(60 * time.Millisecond)
		tt.Frame()
		r, _ := look()
		if last-r > 110 {
			t.Errorf("the cover before went from %d to %d in 60 ms, rather than fade", last, r)
		}
		last = r
	}
	if last > 40 {
		t.Errorf("the cover before is still there, red %d", last)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if r, b := look(); r > 40 || b < 200 {
		t.Errorf("after: red %d, blue %d, want the second song's cover alone", r, b)
	}
}

// The tempo of the last song is not shown as the next one's.
func TestAnalysisForgetsTheTempo(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "一"}), fixtureTrack(2, music.Track{Name: "二"})})
	v := &anView{}
	now := time.Now()
	v.step(now, a.pl)
	v.bpm, v.bpmConf = 128, 0.8
	v.step(now.Add(16*time.Millisecond), a.pl)
	if v.bpm != 128 {
		t.Fatal("the song's own tempo went")
	}
	a.pl.Jump(1)
	v.step(now.Add(32*time.Millisecond), a.pl)
	if v.bpm != 0 || v.bpmConf != 0 {
		t.Fatalf("song 2 shows %v BPM of song 1", v.bpm)
	}
}

// The analysis's progress bar stands level with its buttons, and the time
// between them has its room in the smallest window too, zoomed in as well:
// the bar lay along the top of its box, and the next button over the time.
func TestAnalysisProgressRow(t *testing.T) {
	for _, size := range [][2]float32{{704, 464}, {880, 580}, {1180, 780}, {1600, 900}} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "一", Duration: 143000})})
		a.pl.SetLyrics(nil)
		a.nowPlaying, a.npPane = true, paneAnalysis
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		saveFixFrame(t, tt, fmt.Sprintf("progress-%.0f.png", size[0]))
		// The analysis's own are the last of their names: the player bar
		// under Now Playing has them too.
		own := map[string]ui.Rect{}
		for _, e := range tt.AccessAll() {
			own[e.Name] = e.Bounds
		}
		play, next, bar := own["播放/暂停"], own["下一首"], own["播放进度"]
		if play.H == 0 || play.Y > size[1]/2 {
			t.Fatalf("%v: the analysis's play button is at %v", size, play)
		}
		if d := (bar.Y + bar.H/2) - (play.Y + play.H/2); d > 1 || d < -1 {
			t.Errorf("%v: the bar's middle is %v off the buttons'", size, d)
		}
		// The time, of an hour and more, at the size it is set.
		scale, _ := analysisScale(size[0], size[1], topBar()+npTabsHeight+16)
		if room, w := bar.X-(next.X+next.W), 6*0.6*13*max(anFloor(scale), scale); room < w {
			t.Errorf("%v: %v between the next button and the bar, the time takes %v", size, room, w)
		}
	}
}
