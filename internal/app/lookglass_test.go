package app

import (
	"encoding/json"
	"image"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// drawOriginal draws g over stripes, as a page of words is to it.
func drawOriginal(g barGlass, w, h float32) *image.RGBA {
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(w), style.Height(h)).Draw(func(p *ui.Painter, box ui.Rect) {
			p.Fill(box, style.RGB(200, 90, 60), 0)
			for x := float32(0); x < w; x += 8 {
				p.Fill(ui.Rect{X: x, W: 4, H: h}, style.RGB(20, 60, 160), 0)
			}
			_, uniforms := g.originalUniforms(w, h, h/2)
			originalGlassShader().Draw(p, box, shader.Options{Radius: h / 2, Uniforms: uniforms})
		})
	}, w, h)
	tt.Frame()
	return tt.Image()
}

// contrastAt is how far apart the stripes are at x, along the middle.
func contrastAt(img *image.RGBA, x, w float32) int {
	b := img.Bounds()
	at, step := int(x/w*float32(b.Dx())), 8*b.Dx()/int(w)
	lo, hi := 255, 0
	for i := at; i < at+step; i++ {
		v := int(img.RGBAAt(i, b.Dy()/2).R)
		lo, hi = min(lo, v), max(hi, v)
	}
	return hi - lo
}

// The bar keeps to itself under what plays and under its buttons, in every
// look; a pane, whose words are all over it, does so nowhere.
func TestOriginalGlassKeepsBarEnds(t *testing.T) {
	const w, h = 800, 72
	for i, look := range glassLooks {
		if !look.original || look.fill > 0 { // the panel shows next to nothing anywhere
			continue
		}
		for _, dark := range []bool{false, true} {
			g := barGlass{dark: dark, style: glassStyle{i, defaultGlassTune()}}
			img := drawOriginal(g, w, h)
			left, middle, right := contrastAt(img, 80, w), contrastAt(img, 320, w), contrastAt(img, 750, w)
			if left*2 > middle || right*5 > middle*3 {
				t.Errorf("%s, dark %v: the stripes show %d and %d at the ends, %d in the middle", look.id, dark, left, right, middle)
			}
			g.surface = true
			img = drawOriginal(g, w, h)
			if left, middle := contrastAt(img, 80, w), contrastAt(img, 320, w); left != middle {
				t.Errorf("%s, dark %v, a pane: %d at the end, %d in the middle", look.id, dark, left, middle)
			}
		}
	}
}

// Every slider changes the glass, each look keeps its own, and one saved
// before a slider was there has it at its middle.
func TestGlassTune(t *testing.T) {
	var s settings
	s.GlassLook = "clear"
	s.glassTuneOf("clear").Bend = 0.9
	if s.glassStyle().tune.Bend != 0.9 {
		t.Error("the look is not as it was set")
	}
	if s.GlassLook = "regular"; s.glassStyle().tune != defaultGlassTune() {
		t.Error("one look's tune is another's")
	}
	if err := json.Unmarshal([]byte(`{"glassTunes":{"thin":{"bend":0.2}}}`), &s); err != nil || s.GlassTunes["thin"].Shine != 0.5 || s.GlassTunes["thin"].Bend != 0.2 {
		t.Errorf("read back: %+v, %v", s.GlassTunes["thin"], err)
	}
	uniforms := map[string]func(*glassTune) *float64{
		"Bend": func(t *glassTune) *float64 { return &t.Bend }, "Thick": func(t *glassTune) *float64 { return &t.Tint },
		"Colorful": func(t *glassTune) *float64 { return &t.Color }, "Shine": func(t *glassTune) *float64 { return &t.Shine },
		"Ends": func(t *glassTune) *float64 { return &t.Ends },
	}
	g := barGlass{style: glassStyle{glassLookAt("clear"), defaultGlassTune()}}
	was := drawOriginal(g, 400, 72)
	for name, of := range uniforms {
		for _, v := range []float64{0, 1} {
			at := g
			*of(&at.style.tune) = v
			if string(drawOriginal(at, 400, 72).Pix) == string(was.Pix) {
				t.Errorf("%s at %v changes nothing", name, v)
			}
		}
	}
	for i, look := range glassLooks {
		if blur, _ := (barGlass{style: glassStyle{i, defaultGlassTune()}}).originalUniforms(400, 72, 36); look.original && blur != look.blur {
			t.Errorf("%s blurs %v by default, not %v", look.id, blur, look.blur)
		}
	}
}

// Over a page that lets the window's material through, the glass shows the
// page as it looks there: what little the page paints was taken for all of it,
// and a dull teal page came out a glaring cyan under the bar.
func TestOriginalGlassOverTranslucentPage(t *testing.T) {
	const w, h = 800, 72
	for i, look := range glassLooks {
		if !look.original {
			continue
		}
		for _, dark := range []bool{false, true} {
			g := barGlass{dark: dark, style: glassStyle{i, defaultGlassTune()}}
			middle := func(base bool) [3]int {
				tt := ui.NewTester(func() {
					ui.Current().Root().Style(style.Background(style.Transparent))
					ui.Box().Style(style.Width(w), style.Height(h)).Draw(func(p *ui.Painter, box ui.Rect) {
						if base {
							p.Fill(box, micaFlat(dark), 0)
						}
						p.Fill(box, style.RGBA(10, 182, 213, 0.36), 0)
						_, uniforms := g.originalUniforms(w, h, h/2)
						originalGlassShader().Draw(p, box, shader.Options{Radius: h / 2, Uniforms: uniforms})
					})
				}, w, h)
				tt.SetDark(dark)
				tt.Frame()
				img := tt.Image()
				c := img.RGBAAt(img.Bounds().Dx()*2/5, img.Bounds().Dy()/2)
				return [3]int{int(c.R), int(c.G), int(c.B)}
			}
			got, want := middle(false), middle(true)
			for j := range got {
				if d := got[j] - want[j]; d < -4 || d > 4 {
					t.Errorf("%s, dark %v: %v over the material, %v over the same painted", look.id, dark, got, want)
					break
				}
			}
		}
	}
}
