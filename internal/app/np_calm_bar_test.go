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

// Dragging the lyrics scroll bar keeps scrolling even when the pointer moves
// horizontally away from the bar to the left or right, matching other Now
// Playing panes, and hides the bar again once released outside the lyrics.
func TestNowPlayingLyricsScrollbarDragHorizontalExcursion(t *testing.T) {
	for _, persp := range []bool{false, true} {
		mode := "flat"
		if persp {
			mode = "perspective"
		}
		t.Run(mode, func(t *testing.T) {
			for _, tc := range []struct {
				dx      float32
				outside bool
			}{
				{dx: 0},
				{dx: -30},
				{dx: -700, outside: true},
				{dx: 10, outside: true},
				{dx: 40, outside: true},
			} {
				t.Run(fmt.Sprintf("dx=%+.0f", tc.dx), func(t *testing.T) {
					a := newTestApp()
					a.settings = defaultSettings()
					a.settings.NpCalm = false
					a.settings.LyricPerspective = persp
					a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "x", Duration: 400000})})
					var lines []lyrics.Line
					for i := range 60 {
						lines = append(lines, lyrics.Line{At: time.Duration(i) * 5 * time.Second, Text: fmt.Sprintf("第 %d 句歌词测试内容", i)})
					}
					a.pl.SetLyrics(lines)
					a.nowPlaying = true
					tt := ui.NewTester(a.view, 1200, 800)
					step := func(d time.Duration) {
						for ; d > 0; d -= 32 * time.Millisecond {
							tt.Advance(16 * time.Millisecond)
							tt.Frame()
						}
					}

					// Hover the lyrics pane so the scroll bar appears.
					tt.MoveTo(ui.Point{X: 800, Y: 400})
					step(300 * time.Millisecond)

					// Find the vertical scroll bar thumb center from the rendered image.
					img := tt.Image()
					b := img.Bounds()
					lum := func(x, y int) int {
						c := img.RGBAAt(x, y)
						return int(c.R) + int(c.G) + int(c.B)
					}
					bestX, bestY0, bestY1, bestRun := -1, 0, 0, 0
					for x := b.Dx() * 17 / 20; x < b.Dx()-14; x++ {
						run, y0 := 0, 0
						for y := 60; y < b.Dy(); y++ {
							if v, l, r := lum(x, y), lum(x-12, y), lum(x+12, y); min(v-l, v-r) > 24 || max(v-l, v-r) < -24 {
								if run == 0 {
									y0 = y
								}
								run++
								if run > bestRun {
									bestRun, bestX, bestY0, bestY1 = run, x, y0, y
								}
							} else {
								run = 0
							}
						}
					}
					if bestRun < 20 {
						t.Fatalf("could not locate lyrics scrollbar thumb (bestRun=%d)", bestRun)
					}
					thumbX := float32(bestX)
					thumbY := float32((bestY0 + bestY1) / 2)

					// Move onto thumb and press it.
					tt.MoveTo(ui.Point{X: thumbX, Y: thumbY})
					step(100 * time.Millisecond)
					before := tt.Image()
					tt.Press(ui.Point{X: thumbX, Y: thumbY}, 0)
					step(50 * time.Millisecond)

					// First move: shift horizontally by dx and drag down 80px.
					tt.MoveTo(ui.Point{X: thumbX + tc.dx, Y: thumbY + 80})
					step(100 * time.Millisecond)
					mid := tt.Image()

					// Second move: stay at thumbX+dx and drag down another 160px.
					tt.MoveTo(ui.Point{X: thumbX + tc.dx, Y: thumbY + 240})
					step(100 * time.Millisecond)
					after := tt.Image()

					// Compare only the lyrics region (right half) so hover changes on the cover don't mask a stopped drag.
					diffMid := regionDiff(before, mid, b.Dx()/2, 60, b.Dx(), b.Dy())
					diffAfter := regionDiff(mid, after, b.Dx()/2, 60, b.Dx(), b.Dy())
					if diffMid < 1000 || diffAfter < 1000 {
						t.Fatalf("dx=%+.0f: lyrics stopped scrolling while dragging (diffMid=%d, diffAfter=%d)", tc.dx, diffMid, diffAfter)
					}
					if n := barRows(after); n < 20 {
						t.Fatalf("dx=%+.0f: scrollbar disappeared while still dragging (%d rows)", tc.dx, n)
					}

					// Release outside the lyrics pane: the scrollbar should hide again.
					tt.Release(ui.Point{X: thumbX + tc.dx, Y: thumbY + 240})
					step(100 * time.Millisecond)
					if tc.outside {
						if n := barRows(tt.Image()); n >= 20 {
							t.Fatalf("dx=%+.0f: scrollbar stayed visible after releasing outside lyrics (%d rows)", tc.dx, n)
						}
					}
				})
			}
		})
	}
}

func regionDiff(a, b *image.RGBA, x0, y0, x1, y1 int) int {
	n := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			ca, cb := a.RGBAAt(x, y), b.RGBAAt(x, y)
			if ca.R != cb.R || ca.G != cb.G || ca.B != cb.B {
				n++
			}
		}
	}
	return n
}
