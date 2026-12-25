package app

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func colorNear(a, b s.Color, by int) bool {
	off := func(a, b uint8) bool { return int(a)-int(b) <= by && int(b)-int(a) <= by }
	return off(a.R, b.R) && off(a.G, b.G) && off(a.B, b.B)
}

// On an HDR display a color over the material comes out as Windows 11 shows
// it there, read off the desktop it composes.
func TestFlatMaterialAsWindowsBlends(t *testing.T) {
	hdr := flatMaterial{known: true, linear: true}
	for _, tt := range []struct{ over, want s.Color }{
		{s.RGB(0, 0, 0).Alpha(0.5), s.RGB(13, 13, 13)},
		{s.RGB(255, 255, 255).Alpha(0.5), s.RGB(147, 147, 147)},
		{s.RGB(255, 0, 0).Alpha(0.5), s.RGB(206, 17, 17)},
		{s.RGB(200, 100, 50).Alpha(0.5), s.RGB(163, 82, 44)},
		{s.RGB(180, 180, 180).Alpha(0.25), s.RGB(102, 102, 102)},
		{s.RGB(120, 120, 120).Alpha(0.75), s.RGB(112, 112, 112)},
		{s.RGB(120, 160, 220).Alpha(0.55), s.RGB(96, 128, 175)},
		{s.RGB(120, 160, 220), s.RGB(120, 160, 220)},
	} {
		if got := hdr.over(tt.over, true); !colorNear(got, tt.want, 2) {
			t.Errorf("%v over the material is %v, want %v", tt.over, got, tt.want)
		}
	}
	if got := (flatMaterial{known: true}).over(s.RGB(200, 100, 50).Alpha(0.5), true); !colorNear(got, s.RGB(116, 66, 41), 1) {
		t.Errorf("in sRGB it is %v", got)
	}
}

// Painted in one with the material under it, the page looks as its layers
// over the material do, and nothing shows through it.
func TestFlatPageAsItsLayers(t *testing.T) {
	cover := func(at func(x, y int) color.RGBA) *ui.Bitmap {
		img := image.NewRGBA(image.Rect(0, 0, 32, 32))
		for y := range 32 {
			for x := range 32 {
				img.SetRGBA(x, y, at(x, y))
			}
		}
		return ui.NewBitmap(img)
	}
	one := cover(func(x, y int) color.RGBA { return color.RGBA{uint8(x * 8), uint8(y * 8), 90, 255} })
	two := cover(func(x, y int) color.RGBA { return color.RGBA{230, uint8(255 - x*8), uint8(y * 6), 255} })
	for _, dark := range []bool{true, false} {
		for _, v := range []pageCover{
			{tint: s.RGB(180, 120, 60), k: 1},
			{tint: s.RGB(180, 120, 60), shown: one, k: 1},
			{tint: s.RGB(60, 120, 200), before: one, shown: two, k: 0.3, veil: 0.2},
		} {
			shot := func(draw func(p *ui.Painter, r ui.Rect)) *image.RGBA {
				tt := ui.NewTester(func() { ui.Box().Style(s.Width(96), s.Height(96)).Draw(draw) }, 96, 96)
				tt.Frame()
				return tt.Image()
			}
			want := shot(func(p *ui.Painter, r ui.Rect) { p.Fill(r, micaFlat(dark), 0); v.draw(p, r) })
			got := shot(func(p *ui.Painter, r ui.Rect) { v.drawFlat(p, r, flatMaterial{known: true}, dark) })
			for y := 2; y < 94; y += 7 {
				for x := 2; x < 94; x += 7 {
					w, g := want.RGBAAt(x, y), got.RGBAAt(x, y)
					if g.A != 255 || !colorNear(s.RGB(w.R, w.G, w.B), s.RGB(g.R, g.G, g.B), 3) {
						t.Fatalf("dark %v at %d,%d: %v, want %v", dark, x, y, g, w)
					}
				}
			}
		}
	}
}

// The page paints the material itself only where all of it is one color.
func TestFlatPageOnlyOverMica(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.flat = flatMaterial{known: true}
	for _, tt := range []struct {
		side, main bool
		material   mygo.Vibrancy
		want       bool
	}{
		{true, true, mygo.VibrancySidebar, true},
		{false, false, mygo.VibrancySidebar, true},
		{true, false, mygo.VibrancySidebar, false},
		{true, true, mygo.VibrancyGlassClear, false},
		{true, true, mygo.VibrancyNone, false},
	} {
		a.settings.SidebarGlass, a.settings.MainGlass, a.windowMaterial = tt.side, tt.main, tt.material
		if got := a.flatPage().known; got != tt.want {
			t.Errorf("%+v: %v", tt, got)
		}
	}
}
