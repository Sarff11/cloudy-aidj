package app

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The wiki's song and playlist cards keep the one cover they asked for as
// the pane changes width, dragging the window or as Now Playing calms: a
// size of their own for each width had each card load its cover anew,
// blank meanwhile, so the covers flickered (#201).
func TestWikiCardsKeepTheirCoverAcrossWidths(t *testing.T) {
	a := newTestApp()
	song := music.WikiSong{ID: "1", Name: "相似", Artist: "某人", ImageURL: "http://127.0.0.1:9/song.jpg"}
	list := music.WikiPlaylist{ID: "2", Name: "歌单", ImageURL: "http://127.0.0.1:9/list.jpg"}
	width := float32(120)
	tt := ui.NewTester(func() {
		a.liveHere()
		a.pal = paletteFor(ui.Untrack(ui.Current().Theme))
		by(func() float32 { return width }, func(width float32) {
			ui.Row().Children(func() {
				a.wikiSong(song, just(false), width)
				a.wikiPlaylist(list, width)
			})
		})
	}, 640, 400)
	for ; width <= 260; width += 7 {
		a.redraw()
		tt.Frame()
	}
	asked := map[string]bool{}
	for key := range a.art.busy {
		asked[key] = true
	}
	for key := range a.art.art {
		asked[key] = true
	}
	if len(asked) != 2 {
		t.Fatalf("asked for %d covers across widths, want one each for the song and the playlist: %v", len(asked), asked)
	}
}

// Laid out as the wiki pane lays them, six similar songs take whole rows of
// wikiGrid's columns at any width of the pane.
func TestWikiSimilarRowsStayWhole(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) { similarRowsStayWhole(t, scale) })
	}
}

func similarRowsStayWhole(t *testing.T, scale float32) {
	a := newTestApp()
	var songs []music.WikiSong
	for i := range 6 {
		songs = append(songs, music.WikiSong{ID: strconv.Itoa(i + 1), Name: fmt.Sprintf("相似 %d", i+1), Artist: "人"})
	}
	pane := float32(300)
	tt := ui.NewTester(func() {
		a.liveHere()
		a.pal = paletteFor(ui.Untrack(ui.Current().Theme))
		by(func() float32 { return pane }, func(pane float32) {
			ui.Box().Style(style.Width(pane), style.Height(900)).Children(func() {
				ui.ScrollView().Style(style.Grow(1), style.Padding(4, 8, 48, 0)).Children(func() {
					ui.Column().Style(style.Gap(2)).Children(func() {
						_, cardW := wikiGrid(pane)
						ui.Row().Style(style.Wrap(true), style.Gap(10), style.Padding(0, 12)).Children(func() {
							for _, s := range songs {
								a.wikiSong(s, just(false), cardW)
							}
						})
					})
				})
			})
		})
	}, 1400, 900)
	tt.SetScale(scale)
	bad := 0
	for pane = 300; pane < 1300; pane += 3.71 {
		a.redraw()
		tt.Frame()
		cols, _ := wikiGrid(pane)
		ys := map[float32]bool{}
		for _, s := range songs {
			r, ok := tt.Find("播放 " + s.Name)
			if !ok {
				t.Fatalf("no card %s", s.Name)
			}
			ys[r.Y] = true
		}
		if want := (len(songs) + cols - 1) / cols; len(ys) != want {
			bad++
			if bad <= 5 {
				t.Errorf("pane %.2f wide: %d columns should make %d rows, made %d", pane, cols, want, len(ys))
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d widths wrapped a card under its row", bad)
	}
}
