package app

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/picture"
)

// halves is a cover of a over b, a taking part of the height.
func halves(a, b color.RGBA, part float64) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 96, 96))
	for y := range 96 {
		for x := range 96 {
			c := b
			if float64(y) < part*96 {
				c = a
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func hueOfRGB(c color.RGBA) float64 {
	_, _, h := oklchOf(s.RGB(c.R, c.G, c.B))
	return h
}

func TestCoverHues(t *testing.T) {
	blue, pink := color.RGBA{60, 80, 220, 255}, color.RGBA{230, 70, 150, 255}
	got := coverHues(halves(blue, pink, 0.6))
	if len(got) != 2 {
		t.Fatalf("a cover of two colors: %v", got)
	}
	for _, c := range []color.RGBA{blue, pink} {
		if h := hueOfRGB(c); hueApart(got[0].h, h) > 3 && hueApart(got[1].h, h) > 3 {
			t.Errorf("hue %.0f is not among %v", h, got)
		}
	}
	// One hue: the other is near it, and an orange's isn't olive.
	orange := color.RGBA{225, 140, 50, 255}
	got = coverHues(halves(orange, orange, 1))
	if h := hueOfRGB(orange); len(got) != 2 || hueApart(got[0].h, h) > 3 || got[1].h >= got[0].h || hueApart(got[1].h, h) > 20 {
		t.Errorf("an orange cover, hue %.0f: %v", h, got)
	}
	// Teal and orange are too far apart.
	teal := color.RGBA{40, 140, 160, 255}
	got = coverHues(halves(teal, orange, 0.9))
	if len(got) != 2 || hueApart(got[0].h, hueOfRGB(teal)) > 3 || hueApart(got[1].h, got[0].h) > 60 {
		t.Errorf("a cover of teal, hue %.0f, and orange: %v", hueOfRGB(teal), got)
	}
	gray, dark := color.RGBA{150, 150, 152, 255}, color.RGBA{20, 20, 21, 255}
	if got := coverHues(halves(gray, dark, 0.5)); got != nil {
		t.Errorf("a gray cover has hues %v", got)
	}
}

// The logo stands out from the sidebar whatever the cover, and tells a gray
// cover from none.
func TestLogoDye(t *testing.T) {
	for _, dark := range []bool{false, true} {
		ground, _, _ := oklchOf(paletteFor(&ui.Theme{Dark: dark}).sidebar)
		for h := 0.0; h < 360; h += 15 {
			for _, c := range []float64{0.04, 0.3} {
				for i, dye := range logoDye(&artwork{hues: []coverHue{{h, c}, {turnHue(h, 40), c}}}, dark, false) {
					if l, _, _ := oklchOf(dye); l-ground < 0.25 && ground-l < 0.25 {
						t.Errorf("dark %v, hue %.0f, color %d: %v is too near the sidebar", dark, h, i, dye)
					}
				}
			}
		}
		none, failed, gray := logoDye(nil, dark, false), logoDye(&artwork{failed: true}, dark, false), logoDye(&artwork{}, dark, false)
		if none != failed || none == gray {
			t.Errorf("dark %v: none %v, failed %v, gray %v", dark, none, failed, gray)
		}
	}
}

// Over glass, the cover is the ground: a light one makes the dark sidebar's
// logo lighter, a dark one the light sidebar's darker.
func TestLogoDyeOverCover(t *testing.T) {
	sky, night := color.RGBA{110, 190, 220, 255}, color.RGBA{20, 20, 60, 255}
	for _, tc := range []struct {
		dark bool
		c    color.RGBA
		sign float64
	}{{true, sky, 1}, {false, night, -1}} {
		img := halves(tc.c, tc.c, 1)
		art := &artwork{hues: coverHues(img), corner: cornerLight(img)}
		over, plain := logoDye(art, tc.dark, true), logoDye(art, tc.dark, false)
		for i := range over {
			a, _, _ := oklchOf(over[i])
			b, _, _ := oklchOf(plain[i])
			if (a-b)*tc.sign < 0.04 {
				t.Errorf("dark %v, color %d: lightness %.2f over the cover, %.2f off it", tc.dark, i, a, b)
			}
		}
	}
}

// The logo and the search field share a row, the logo over the pages' icons and
// the field to the end of their rows, at every size of the sidebar's rows and
// at the narrowest.
func TestSideTopPlace(t *testing.T) {
	for _, size := range sidebarSizes {
		for _, width := range []int{0, sidebarMin} {
			a := mineApp(t, 3)
			a.settings.SidebarSize, a.settings.SidebarWidth, a.motion = size.id, width, motionOff
			tt := ui.NewTester(a.view, 1100, 760)
			tt.Frame()
			logo, ok := tt.Find("Cloudy")
			search, found := tt.Find("搜索")
			page, there := tt.Find("为你推荐")
			if !ok || !found || !there {
				t.Fatalf("%q, %d: logo %v, search field %v, page %v", size.id, width, ok, found, there)
			}
			if d := logo.Y + logo.H/2 - search.Y - search.H/2; d < -1 || d > 1 {
				t.Errorf("%q, %d: logo %v is not level with the search field %v", size.id, width, logo, search)
			}
			if logo.X != page.X+10 || search.X < logo.X+logo.W || search.W < 60 || search.X+search.W > page.X+page.W || search.Y+search.H > page.Y {
				t.Errorf("%q, %d: logo %v, search field %v, page %v", size.id, width, logo, search, page)
			}
		}
	}
}

// With NM_FRAMES set, saves the top of the sidebar over a few covers, light
// and dark, at each size.
func TestSideLogoFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	covers := map[string]*artwork{
		"none":   nil,
		"gray":   {},
		"violet": {hues: coverHues(halves(color.RGBA{70, 70, 190, 255}, color.RGBA{220, 80, 170, 255}, 0.6))},
		"orange": {hues: coverHues(halves(color.RGBA{225, 140, 50, 255}, color.RGBA{120, 70, 20, 255}, 0.6))},
		"red":    {hues: coverHues(halves(color.RGBA{210, 40, 30, 255}, color.RGBA{80, 10, 10, 255}, 0.6))},
		"green":  {hues: coverHues(halves(color.RGBA{50, 140, 90, 255}, color.RGBA{20, 60, 40, 255}, 0.6))},
	}
	for name, art := range covers {
		for _, dark := range []bool{false, true} {
			for _, size := range sidebarSizes {
				if size.id != "" && name != "violet" {
					continue
				}
				a := mineApp(t, 3)
				a.settings.SidebarGlass, a.settings.SidebarSize, a.motion = false, size.id, motionOff
				if art != nil {
					tr := music.Track{ID: "1", Name: "歌", Album: music.Album{ImageURL: "http://p1.music.126.net/x/1.jpg"}}
					a.pl.Cue([]music.Track{tr})
					a.art.art[picture.Sized(tr.Album.ImageURL, 600)+"#backdrop"] = art
				}
				tt := ui.NewTester(a.view, 1100, 760)
				tt.SetDark(dark)
				tt.Advance(time.Second)
				tt.Frame()
				img := tt.Image()
				k := img.Bounds().Dx() / 1100
				f, err := os.Create(filepath.Join(dir, fmt.Sprintf("logo-%s-%v%s.png", name, dark, size.id)))
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(f, img.SubImage(image.Rect(0, 0, sidebarWidth*k, 170*k))); err != nil {
					t.Fatal(err)
				}
				f.Close()
			}
		}
	}
}
