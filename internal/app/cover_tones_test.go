package app

import (
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The still backdrop goes by the room a cover's colors take, not by the most
// vivid spot on it: a night in navy with some pink was wine red all over.
func TestCoverTones(t *testing.T) {
	navy, pink := color.RGBA{38, 44, 74, 255}, color.RGBA{235, 90, 130, 255}
	gray, white := color.RGBA{120, 120, 120, 255}, color.RGBA{250, 250, 250, 255}
	// of is a cover of rest with c in so many of its 96 rows.
	of := func(rows int, c, rest color.RGBA) coverTones {
		return tonesOfCover(plainCover(func(_, y int) color.RGBA {
			if y < rows {
				return c
			}
			return rest
		}))
	}
	hue := func(c style.Color) (h, s float64) {
		h, s, _ = hsv(float64(c.R)/255, float64(c.G)/255, float64(c.B)/255)
		return h, s
	}
	near := func(c style.Color, want float64) bool {
		h, s := hue(c)
		return s > 0.3 && math.Abs(hueTurn(h, want)) < 25
	}
	if got := of(6, pink, navy); !near(got[0], 230) || !near(got[5], 230) {
		t.Errorf("a navy cover with a little pink: %v, want navy", got)
	}
	got := of(30, pink, navy)
	if !near(got[0], 230) || !near(got[5], 343) {
		t.Errorf("a navy cover with much pink: %v, want navy into pink", got)
	}
	for _, c := range got {
		if _, s := hue(c); s < 0.35 {
			t.Errorf("navy into pink passes a gray, %v", c)
		}
	}
	for name, tones := range map[string]coverTones{"gray": of(48, gray, white), "a red spot on white": of(1, color.RGBA{230, 20, 20, 255}, white)} {
		for _, c := range tones {
			if _, s := hue(c); s > 0.25 {
				t.Errorf("%s: %v, want it about gray", name, c)
			}
		}
	}
	// The way from orange to blue is through colors the cover has not.
	if got := of(40, color.RGBA{40, 90, 200, 255}, color.RGBA{230, 130, 40, 255}); !near(got[0], 28) || !near(got[5], 28) {
		t.Errorf("an orange cover with blue: %v, want orange alone", got)
	}
}

// With NM_FRAMES and NM_COVERS set, saves the still backdrop of each cover
// there, to look at.
func TestCoverTonesFrames(t *testing.T) {
	dir, from := os.Getenv("NM_FRAMES"), os.Getenv("NM_COVERS")
	if dir == "" || from == "" {
		t.Skip()
	}
	files, _ := filepath.Glob(filepath.Join(from, "*.png"))
	for _, name := range files {
		f, err := os.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		art := &artwork{backdrop: ui.NewBitmap(blurImage(img)), tint: dominantColor(img), tones: tonesOfCover(img)}
		tt := ui.NewTester(func() {
			ui.Box().Style(fills).Draw(func(p *ui.Painter, r ui.Rect) { drawBackdrop(p, r, art, art.tint) })
		}, 440, 248)
		out, err := os.Create(filepath.Join(dir, "tones-"+filepath.Base(name)))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(out, tt.Image())
		out.Close()
	}
}
