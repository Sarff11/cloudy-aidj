package app

import (
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// coverShot is the backdrop of img at t seconds of its flow, w×h.
func coverShot(img image.Image, w, h int, t float32) *image.RGBA {
	pic := coverPicture{ui.NewBitmap(blurImage(img)), meanLight(img), vividOf(coverPalette(img))}
	tint := dominantColor(img)
	tt := ui.NewTester(func() {
		ui.Box().Style(fills).Draw(func(p *ui.Painter, r ui.Rect) { drawCover(p, r, pic, tint, t) })
	}, float32(w), float32(h))
	return tt.Image()
}

func plainCover(at func(x, y int) color.RGBA) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 96, 96))
	for y := range 96 {
		for x := range 96 {
			img.SetRGBA(x, y, at(x, y))
		}
	}
	return img
}

// White lyrics read over any cover, and a cover of two colors keeps both.
func TestCoverBackdrop(t *testing.T) {
	light := func(img *image.RGBA) (most float64) {
		for i := 0; i < len(img.Pix); i += 4 {
			most = max(most, luminance(style.RGB(img.Pix[i], img.Pix[i+1], img.Pix[i+2])))
		}
		return
	}
	white := coverShot(plainCover(func(_, _ int) color.RGBA { return color.RGBA{255, 255, 255, 255} }), 200, 120, coverStill)
	if l := light(white); l > 0.4 || l < 0.2 {
		t.Errorf("a white cover's backdrop is %.2f light, want 0.2 to 0.4", l)
	}
	two := coverShot(plainCover(func(x, _ int) color.RGBA {
		if x < 48 {
			return color.RGBA{220, 40, 40, 255}
		}
		return color.RGBA{30, 70, 220, 255}
	}), 200, 120, coverStill)
	red, blue := 0, 0
	for i := 0; i < len(two.Pix); i += 4 {
		switch r, b := int(two.Pix[i]), int(two.Pix[i+2]); {
		case r > b+25:
			red++
		case b > r+25:
			blue++
		}
	}
	if all := 200 * 120; red < all/8 || blue < all/8 {
		t.Errorf("of %d pixels %d are red and %d blue, want both to show", all, red, blue)
	}
}

// The power saver stills the flow, and lets it go on after.
func TestCoverFlowPowerSaver(t *testing.T) {
	a := newTestApp()
	a.settings.Fog, a.settings.CoverBack = false, coverFlow
	a.setPowerSaver(true)
	if a.settings.coverFlows() || a.settings.coverBack() != coverMelt {
		t.Errorf("in the power saver the backdrop is %q", a.settings.CoverBack)
	}
	b, _ := json.Marshal(a.settings)
	back := defaultSettings()
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	a.settings = back
	a.setPowerSaver(false)
	if !a.settings.coverFlows() {
		t.Error("after the power saver the backdrop does not flow again")
	}
}

// With NM_FRAMES set, saves the backdrops of the covers in NM_COVERS, still
// and a while on, for looking at.
func TestCoverFrames(t *testing.T) {
	dir, covers := os.Getenv("NM_FRAMES"), os.Getenv("NM_COVERS")
	if dir == "" || covers == "" {
		t.Skip("set NM_FRAMES and NM_COVERS to directories to save frames")
	}
	files, _ := filepath.Glob(filepath.Join(covers, "*"))
	for _, name := range files {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		img, err := decodeImage(b)
		if err != nil {
			continue
		}
		for tag, at := range map[string]float32{"a": coverStill, "b": coverStill + 6} {
			f, err := os.Create(filepath.Join(dir, "cover-"+filepath.Base(name)+"-"+tag+".png"))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, coverShot(img, 200, 125, at))
			f.Close()
		}
	}
}
