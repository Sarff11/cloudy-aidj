package app

import (
	"image"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/picture"
)

// As the song changes, the cover backgrounds keep the cover before until
// the next is ready, and fade from one to the other, rather than showing
// the plain page between them.
func TestPageGlassKeepsCoverTillNextIsReady(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.motion = motionFull
	cover := func(tint s.Color) *artwork {
		bmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 16, 16)))
		return &artwork{bmp: bmp, backdrop: bmp, tint: tint, used: time.Now(), size: 1}
	}
	first := cover(s.RGB(200, 40, 40))
	a.art.add(picture.Sized("https://example.invalid/a.jpg", 600)+"#backdrop", first)
	a.pl.Cue([]music.Track{
		fixtureTrack(1, music.Track{Name: "a", Duration: 60000, Album: music.Album{ImageURL: "https://example.invalid/a.jpg"}}),
		fixtureTrack(2, music.Track{Name: "b", Duration: 60000, Album: music.Album{ImageURL: "https://example.invalid/b.jpg"}}),
	})
	tt := ui.NewTester(func() {
		a.liveHere()
		a.glassPageBackdrop(ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)))
	}, 200, 100)
	tt.Frame()
	if a.pageGlass.shown != first {
		t.Fatal("the cover of the song playing is not shown")
	}
	a.pl.Next()
	a.redraw()
	tt.Frame()
	if a.pageGlass.shown != first {
		t.Fatal("the cover before left before the next was ready")
	}
	second := cover(s.RGB(40, 40, 200))
	a.art.add(picture.Sized("https://example.invalid/b.jpg", 600)+"#backdrop", second)
	a.redraw()
	tt.Frame()
	if a.pageGlass.shown != second || a.pageGlass.before != first {
		t.Fatalf("the next cover does not fade over the one before: %+v", a.pageGlass)
	}
}
