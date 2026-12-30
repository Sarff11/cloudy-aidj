package app

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
)

// barRows is how many rows in one go a scroll bar's thumb takes at the
// right of img: the longest run down a column brighter, or darker,
// than what is on either side of it.
func barRows(img *image.RGBA) int {
	b := img.Bounds()
	lum := func(x, y int) int {
		c := img.RGBAAt(x, y)
		return int(c.R) + int(c.G) + int(c.B)
	}
	most := 0
	for x := b.Dx() * 17 / 20; x < b.Dx()-14; x++ {
		run := 0
		for y := 60; y < b.Dy(); y++ {
			if v, l, r := lum(x, y), lum(x-12, y), lum(x+12, y); min(v-l, v-r) > 24 || max(v-l, v-r) < -24 {
				run++
				most = max(most, run)
			} else {
				run = 0
			}
		}
	}
	return most
}

// The lyrics roll on as Now Playing is calm, and their scroll bar stays
// away; the pointer moving brings it back.
func TestNowPlayingCalmHidesLyricsBar(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "x", Duration: 400000})})
	var lines []lyrics.Line
	for i := range 40 {
		lines = append(lines, lyrics.Line{At: time.Duration(i) * 8 * time.Second, Text: fmt.Sprintf("第 %d 句", i)})
	}
	a.pl.SetLyrics(lines)
	a.nowPlaying = true
	pointer := mygo.Point{X: 10, Y: 10}
	old := npCursor
	npCursor = func() mygo.Point { return pointer }
	defer func() { npCursor = old }()
	tt := ui.NewTester(a.view, 1200, 800)
	step := func(d time.Duration) {
		for ; d > 0; d -= 32 * time.Millisecond {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
	}
	shot := func(name string) int {
		img := tt.Image()
		if dir := os.Getenv("CALM_FILM"); dir != "" {
			f, err := os.Create(filepath.Join(dir, "bar-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			png.Encode(f, img)
		}
		return barRows(img)
	}
	roll := func(line int) {
		a.pl.Seek(lines[line].At)
		a.redraw()
		step(300 * time.Millisecond)
	}
	tt.MoveTo(ui.Point{X: 800, Y: 400})
	step(time.Second)
	roll(5)
	if n := shot("awake"); n < 20 {
		t.Fatalf("awake, the pointer over the lyrics, their bar takes %d rows", n)
	}
	step(npCalmStill + 3*time.Second)
	if !a.more.npCalm.calm {
		t.Fatal("not calm, left alone")
	}
	roll(12)
	if n := shot("calm"); n >= 20 {
		t.Errorf("calm, the lyrics rolling on show their bar, %d rows of it", n)
	}
	// Moved, and on: what lies over a calm view is gone by the second move.
	for i := range 2 {
		pointer.X += 10
		tt.MoveTo(ui.Point{X: 805 + float32(i)*5, Y: 400})
		step(600 * time.Millisecond)
	}
	if n := shot("woken"); n < 20 {
		t.Errorf("awake again, the bar takes %d rows", n)
	}
}

// Natural lyric auto-scrolling never flashes the scroll bar when the pointer
// is outside the lyrics, even while Now Playing is awake (or calm is off, or
// the desktop asks for always-visible scroll bars); hovering or wheel-scrolling
// still shows it.
func TestNowPlayingAutoScrollHidesLyricsBar(t *testing.T) {
	for _, always := range []bool{false, true} {
		name := "overlay"
		if always {
			name = "always"
		}
		t.Run(name, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.NpCalm = false
			a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "x", Duration: 400000})})
			var lines []lyrics.Line
			for i := range 40 {
				lines = append(lines, lyrics.Line{At: time.Duration(i) * 8 * time.Second, Text: fmt.Sprintf("第 %d 句", i)})
			}
			a.pl.SetLyrics(lines)
			a.nowPlaying = true
			tt := ui.NewTester(a.view, 1200, 800)
			tt.SetPreferences(ui.Preferences{AlwaysShowScrollbars: always})
			step := func(d time.Duration) {
				for ; d > 0; d -= 32 * time.Millisecond {
					tt.Advance(16 * time.Millisecond)
					tt.Frame()
				}
			}
			shot := func(tag string) int {
				img := tt.Image()
				if dir := os.Getenv("NM_FRAMES"); dir != "" && !always {
					os.MkdirAll(dir, 0o755)
					f, err := os.Create(filepath.Join(dir, "np-bar-"+tag+".png"))
					if err != nil {
						t.Fatal(err)
					}
					defer f.Close()
					png.Encode(f, img)
				}
				return barRows(img)
			}
			roll := func(line int) {
				a.pl.Seek(lines[line].At)
				a.redraw()
				step(300 * time.Millisecond)
			}

			// Pointer over the cover on the left: natural lyric scrolling must not show the bar.
			tt.MoveTo(ui.Point{X: 120, Y: 400})
			step(400 * time.Millisecond)
			roll(5)
			roll(12)
			if n := shot("autoscroll"); n >= 20 {
				t.Fatalf("natural auto-scroll showed the scroll bar (%d rows)", n)
			}

			// Hovering over the lyrics shows the scroll bar.
			tt.MoveTo(ui.Point{X: 800, Y: 400})
			step(200 * time.Millisecond)
			if n := shot("hover"); n < 20 {
				t.Fatalf("hovering the lyrics did not show the scroll bar (%d rows)", n)
			}

			// Leaving the lyrics hides the scroll bar again.
			tt.MoveTo(ui.Point{X: 120, Y: 400})
			step(200 * time.Millisecond)
			if n := shot("left"); n >= 20 {
				t.Fatalf("leaving the lyrics kept the scroll bar visible (%d rows)", n)
			}

			// Wheel-scrolling over the lyrics shows the scroll bar even after
			// moving the pointer back out, then hides once the wheel hold ends.
			tt.Scroll(ui.Point{X: 800, Y: 400}, 0, 180)
			tt.MoveTo(ui.Point{X: 120, Y: 400})
			step(120 * time.Millisecond)
			if n := shot("wheel"); n < 20 {
				t.Fatalf("wheel-scrolling the lyrics did not show the scroll bar (%d rows)", n)
			}
			step(1300 * time.Millisecond)
			if n := shot("wheel-settled"); n >= 20 {
				t.Fatalf("scroll bar stayed visible after wheel scroll settled (%d rows)", n)
			}

			// Subsequent natural auto-scroll after lyricHold stays bar-free.
			step(lyricHold + time.Second)
			roll(20)
			if n := shot("after-hold"); n >= 20 {
				t.Fatalf("auto-scroll after wheel hold showed the scroll bar (%d rows)", n)
			}
		})
	}
}
