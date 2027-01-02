package app

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/picture"
)

// topVeilTestApp opens an album page with cover art and a playing track whose
// cover tints the window backdrop, matching real cover-colored playback.
func topVeilTestApp(cover *image.RGBA, mainGlass, liquidGlass bool) *app {
	a := catalogApp()
	a.settings.MainGlass = mainGlass
	a.settings.SidebarGlass = mainGlass
	a.settings.LiquidGlass = liquidGlass
	url := "https://example.invalid/cover.jpg"
	al := a.albums[neteaseRef(8)].album
	al.Album.ImageURL = url
	for i := range al.Tracks {
		al.Tracks[i].Album.ImageURL = url
	}
	a.art.add(picture.Sized(url, 600)+"#backdrop", &artwork{
		backdrop: ui.NewBitmap(cover),
		tint:     dominantColor(cover),
		used:     time.Now(),
		size:     1,
	})
	a.art.add(picture.Sized(url, 400), &artwork{
		bmp:  ui.NewBitmap(cover),
		used: time.Now(),
		size: 1,
	})
	a.art.add(picture.Sized(url, 600), &artwork{
		bmp:  ui.NewBitmap(cover),
		used: time.Now(),
		size: 1,
	})
	// Add enough tracks so the page scrolls content underneath the top bar.
	for i := len(al.Tracks); i < 24; i++ {
		tr := al.Tracks[i%len(al.Tracks)]
		tr.ID = string(rune('a' + i))
		al.Tracks = append(al.Tracks, tr)
	}
	a.pl.Cue([]music.Track{al.Tracks[0]})
	a.open(route{page: pageAlbum, ref: neteaseRef(8)})
	return a
}

// Switching 封面上的顶部遮罩 between 关闭, 底色 and 模糊 in Appearance settings
// updates TopVeil and TopVeilBlur, persists compatibly with legacy topVeil JSON,
// and falls back from blur under PowerSaver or opaque surfaces.
func TestTopVeilSettingsControl(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open, a.settingsView.tab = true, settingsAppearance
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	if pane, ok := tt.Find("外观设置项"); ok {
		tt.Scroll(ui.Point{X: pane.X + pane.W/2, Y: pane.Y + pane.H/2}, 0, 500)
		tt.Advance(time.Second)
		tt.Frame()
	}
	_, ok := tt.Find("底色")
	_, ok2 := tt.Find("模糊")
	if !ok || !ok2 {
		t.Fatalf("could not find top veil segments: tint=%v blur=%v", ok, ok2)
	}
	clickSeg := func(label string) error {
		if label == "关闭" {
			// The settings dialog also has a "关闭" control elsewhere; click the
			// segment one pitch to the left of "底色".
			curTint, _ := tt.Find("底色")
			curBlur, _ := tt.Find("模糊")
			tt.ClickAt(ui.Point{X: curTint.Center().X - (curBlur.Center().X - curTint.Center().X), Y: curTint.Center().Y})
			return nil
		}
		return tt.Click(label)
	}

	for _, step := range []struct {
		label     string
		wantVeil  bool
		wantBlur  bool
		wantMode  int
		wantBlurs bool
	}{
		{"底色", true, false, topVeilTint, false},
		{"模糊", true, true, topVeilBlur, true},
		{"关闭", false, false, topVeilOff, false},
		{"模糊", true, true, topVeilBlur, true},
	} {
		if err := clickSeg(step.label); err != nil {
			t.Fatalf("click %q: %v", step.label, err)
		}
		tt.Advance(time.Second)
		tt.Frame()
		if !a.settingsView.open {
			t.Fatalf("clicking %q unexpectedly closed settings", step.label)
		}
		if a.settings.TopVeil != step.wantVeil || a.settings.TopVeilBlur != step.wantBlur {
			t.Fatalf("after %q: TopVeil=%v TopVeilBlur=%v, want %v/%v",
				step.label, a.settings.TopVeil, a.settings.TopVeilBlur, step.wantVeil, step.wantBlur)
		}
		if got := a.settings.topVeilMode(); got != step.wantMode {
			t.Fatalf("after %q: topVeilMode=%d, want %d", step.label, got, step.wantMode)
		}
		if got := a.settings.topVeilBlurs(); got != step.wantBlurs {
			t.Fatalf("after %q: topVeilBlurs=%v, want %v", step.label, got, step.wantBlurs)
		}
		if tt.FrameRequested() {
			t.Fatalf("settings kept requesting frames after clicking %q", step.label)
		}
	}
	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		for _, dark := range []bool{false, true} {
			tt.SetDark(dark)
			tt.Advance(time.Second)
			tt.Frame()
			name := "top-veil-settings-light.png"
			if dark {
				name = "top-veil-settings-dark.png"
			}
			out, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(out, tt.Image()); err != nil {
				out.Close()
				t.Fatal(err)
			}
			out.Close()
		}
	}

	// PowerSaver and opaque desktop mode disable the GPU blur while keeping
	// the user's TopVeilBlur choice intact for when they turn back off.
	s := a.settings
	s.PowerSaver = true
	if s.topVeilBlurs() || s.topVeilMode() != topVeilBlur {
		t.Fatalf("PowerSaver should suppress blur without losing choice: blurs=%v mode=%d", s.topVeilBlurs(), s.topVeilMode())
	}
	s.PowerSaver = false
	s.opaque = true
	if s.topVeilBlurs() || s.topVeilMode() != topVeilBlur {
		t.Fatalf("opaque should suppress blur without losing choice: blurs=%v mode=%d", s.topVeilBlurs(), s.topVeilMode())
	}

	// Legacy settings.json with only {"topVeil": true} loads as 底色.
	var legacy settings
	if err := json.Unmarshal([]byte(`{"topVeil":true}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if legacy.topVeilMode() != topVeilTint || legacy.topVeilBlurs() {
		t.Fatalf("legacy topVeil loaded as mode=%d blurs=%v, want tint/false", legacy.topVeilMode(), legacy.topVeilBlurs())
	}
}

// In blur mode over a cover-colored background, the top strip avoids the
// white tint band of 底色 at rest and blurs scrolled content passing underneath.
func TestTopVeilBlurAvoidsWhiteBandAndBlursScroll(t *testing.T) {
	cover := coverTestImage()
	render := func(veil, blur, scrolled bool) *image.RGBA {
		a := topVeilTestApp(cover, true, true)
		a.settings.TopVeil = veil
		a.settings.TopVeilBlur = blur
		tt := ui.NewTester(a.view, 1200, 800)
		tt.SetDark(false)
		tt.Advance(2 * time.Second)
		tt.Frame()
		if scrolled {
			tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 140)
			tt.Advance(time.Second)
			tt.Frame()
			tt.Frame()
		}
		if tt.FrameRequested() {
			t.Fatalf("idle album page kept requesting frames (veil=%v blur=%v scrolled=%v)", veil, blur, scrolled)
		}
		return tt.Image()
	}

	// Sample the top-center of the main area (clear of sidebar and buttons).
	topStrip := func(img *image.RGBA) []byte {
		var out bytes.Buffer
		for y := 6; y < 30; y++ {
			for x := 480; x < 720; x++ {
				i := img.PixOffset(x, y)
				out.Write(img.Pix[i : i+3])
			}
		}
		return out.Bytes()
	}
	avgLuma := func(pix []byte) float64 {
		var sum float64
		for i := 0; i < len(pix); i += 3 {
			sum += 0.2126*float64(pix[i]) + 0.7152*float64(pix[i+1]) + 0.0722*float64(pix[i+2])
		}
		return sum / float64(len(pix)/3)
	}

	offRest := topStrip(render(false, false, false))
	tintRest := topStrip(render(true, false, false))
	blurRest := topStrip(render(true, true, false))

	// 底色 noticeably lightens the colored top backdrop toward white; 模糊 stays
	// close to the cover-tinted backdrop without adding a white wash.
	offLuma, tintLuma, blurLuma := avgLuma(offRest), avgLuma(tintRest), avgLuma(blurRest)
	if tintLuma-offLuma < 4 {
		t.Fatalf("expected 底色 to lighten cover backdrop for test contrast: off=%.2f tint=%.2f", offLuma, tintLuma)
	}
	if blurLuma-offLuma > (tintLuma-offLuma)/3 {
		t.Fatalf("blur mode added a pale band at rest: off=%.2f blur=%.2f tint=%.2f", offLuma, blurLuma, tintLuma)
	}

	// When the album cover and title scroll underneath the top bar, 模糊 must
	// visibly differ from 关闭 (the scrolled pixels are blurred).
	offScrolled := topStrip(render(false, false, true))
	blurScrolled := topStrip(render(true, true, true))
	if bytes.Equal(offScrolled, blurScrolled) {
		t.Fatal("blur mode produced identical pixels to off while content scrolled under top bar")
	}
}

// compositeOver composites a premultiplied window frame over a flat backdrop
// color (such as Windows Mica), matching what DWM displays on screen.
func compositeOver(src *image.RGBA, bgR, bgG, bgB uint8) *image.RGBA {
	b := src.Bounds()
	out := image.NewRGBA(b)
	for i := 0; i < len(src.Pix); i += 4 {
		a := int(src.Pix[i+3])
		inv := 255 - a
		out.Pix[i+0] = uint8(min(255, int(src.Pix[i+0])+(int(bgR)*inv+127)/255))
		out.Pix[i+1] = uint8(min(255, int(src.Pix[i+1])+(int(bgG)*inv+127)/255))
		out.Pix[i+2] = uint8(min(255, int(src.Pix[i+2])+(int(bgB)*inv+127)/255))
		out.Pix[i+3] = 255
	}
	return out
}

// On a translucent vibrant window (Windows Mica/Acrylic), scrolling content
// under the blurred top bar must taper smoothly with no abrupt horizontal
// color cliff at the bottom of the blur strip.
func TestTopVeilBlurSmoothOnVibrantWindow(t *testing.T) {
	// Use a warm pink cover backdrop like real cover-colored playlists so any
	// alpha-stacking seam over light Mica stands out immediately.
	cover := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			i := cover.PixOffset(x, y)
			cover.Pix[i+0] = 235
			cover.Pix[i+1] = 120
			cover.Pix[i+2] = 145
			cover.Pix[i+3] = 255
		}
	}
	a := topVeilTestApp(cover, true, true)
	a.settings.TopVeil = true
	a.settings.TopVeilBlur = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.SetDark(false)
	tt.SetVibrancy(true)
	tt.Advance(2 * time.Second)
	tt.Frame()
	// Scroll past the highlighted first row so ordinary track rows pass under
	// the top strip and x=720..960 is open backdrop across y=10..120.
	tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 520)
	tt.Advance(time.Second)
	tt.Frame()
	tt.Frame()
	comp := compositeOver(tt.Image(), 243, 243, 243)

	if dir := os.Getenv("NM_FRAMES"); dir != "" {
		out, err := os.Create(filepath.Join(dir, "top-scrim-blur-vibrant-pink-scrolled.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(out, comp); err != nil {
			out.Close()
			t.Fatal(err)
		}
		out.Close()
	}

	// Measure the steepest row-to-row luminance step in the empty backdrop
	// across the entire blur strip and past its bottom edge (y=10..120).
	rowLuma := func(y int) float64 {
		var sum float64
		for x := 720; x < 960; x++ {
			i := comp.PixOffset(x, y)
			sum += 0.2126*float64(comp.Pix[i]) + 0.7152*float64(comp.Pix[i+1]) + 0.0722*float64(comp.Pix[i+2])
		}
		return sum / 240
	}
	var maxStep float64
	var maxY int
	prev := rowLuma(10)
	for y := 11; y <= 120; y++ {
		cur := rowLuma(y)
		step := cur - prev
		if step < 0 {
			step = -step
		}
		if step > maxStep {
			maxStep, maxY = step, y
		}
		prev = cur
	}
	// A hard boundary line jumps by several luma levels in 1-3 rows; a smooth
	// single-pass taper stays within ~1 8-bit quantization step per pixel row.
	if maxStep > 1.5 {
		t.Fatalf("steep horizontal seam at y=%d: row-to-row luma jump %.2f > 1.5", maxY, maxStep)
	}
}

// With NM_FRAMES set, saves an album page whose cover fills the top of the
// window, in the light and the dark, for the strip over it to be looked at:
// its scroll edge at rest and scrolled, in each of the window's looks (PR #40,
// mengzi0771). Set NM_VEIL_MODE=off|tint|blur (default: saves tint and blur).
func TestTopScrimFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	looks := []struct {
		name              string
		mainGlass, liquid bool
	}{
		{"main", true, true},
		{"liquid", false, true},
		{"plain", false, false},
	}
	modes := []struct {
		name       string
		veil, blur bool
	}{
		{"tint", true, false},
		{"blur", true, true},
	}
	switch os.Getenv("NM_VEIL_MODE") {
	case "off":
		modes = modes[:0]
		modes = append(modes, struct {
			name       string
			veil, blur bool
		}{"off", false, false})
	case "tint":
		modes = modes[:1]
	case "blur":
		modes = modes[1:]
	}
	if os.Getenv("NM_VEIL_OFF") != "" {
		modes = []struct {
			name       string
			veil, blur bool
		}{{"off", false, false}}
	}
	cover := coverTestImage()
	for _, mode := range modes {
		for _, look := range looks {
			for _, dark := range []bool{false, true} {
				for _, scrolled := range []bool{false, true} {
					appearance := "light"
					if dark {
						appearance = "dark"
					}
					state := "rest"
					if scrolled {
						state = "scrolled"
					}
					a := topVeilTestApp(cover, look.mainGlass, look.liquid)
					a.settings.TopVeil = mode.veil
					a.settings.TopVeilBlur = mode.blur
					tt := ui.NewTester(a.view, 1200, 800)
					tt.SetDark(dark)
					tt.Advance(2 * time.Second)
					tt.Frame()
					if scrolled {
						tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 140)
						tt.Advance(time.Second)
						tt.Frame()
						tt.Frame()
					}
					name := "top-scrim-" + mode.name + "-" + look.name + "-" + appearance + "-" + state + ".png"
					out, err := os.Create(filepath.Join(dir, name))
					if err != nil {
						t.Fatal(err)
					}
					if err := png.Encode(out, tt.Image()); err != nil {
						out.Close()
						t.Fatal(err)
					}
					out.Close()
				}
			}
		}
	}
}
