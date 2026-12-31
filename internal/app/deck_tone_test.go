package app

import (
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The calendar's ground takes the page's hue, not its cover's: a red cover
// on a blue page made a dark red card on blue.
func TestDeckColorsFollowThePage(t *testing.T) {
	red := &artwork{tint: mygostyle.Hex("#c8445a")}
	teal := &artwork{tint: mygostyle.Hex("#2a9fb4")}
	for _, page := range []struct {
		name string
		tone mygostyle.Color
	}{
		{"blue", mygostyle.Hex("#1d5bc1")},
		{"beige", mygostyle.Hex("#efe1da")},
		{"green dark", mygostyle.Hex("#18301f")},
	} {
		_, _, ph := oklchOf(page.tone)
		for _, art := range []*artwork{red, teal} {
			deep, rich, _ := deckColors(art, page.tone)
			for _, c := range []mygostyle.Color{deep, rich} {
				if _, _, h := oklchOf(c); hueGap(h, ph) > 30 {
					t.Errorf("%s page, cover %v: hue %.0f, page's %.0f", page.name, art.tint, h, ph)
				}
			}
		}
	}
}

// White reads over the calendar on any page, and its ground is quiet.
func TestDeckColorsReadWhite(t *testing.T) {
	for _, tone := range []string{"#ffffff", "#141416", "#efe1da", "#1d5bc1", "#f3d34a", "#b02040", "#7a7a7a"} {
		for _, cover := range []string{"#c8445a", "#2a9fb4", "#dba23a", "#8b8a90"} {
			deep, rich, _ := deckColors(&artwork{tint: mygostyle.Hex(cover)}, mygostyle.Hex(tone))
			// The words are over the deep shade; the rich one is under the
			// covers at the right.
			for i, c := range []mygostyle.Color{deep, rich} {
				if r, least := contrast(white, c), []float64{4.5, 3}[i]; r < least {
					t.Errorf("page %s, cover %s: white on %v reads at %.2f", tone, cover, c, r)
				}
				if _, ch, _ := oklchOf(c); ch > 0.13 {
					t.Errorf("page %s, cover %s: chroma %.3f", tone, cover, ch)
				}
			}
		}
	}
}

// A page with no hue lends none: the ground takes the cover's, faintly; and
// the cover's own color glows.
func TestDeckColorsOnAGrayPage(t *testing.T) {
	art := &artwork{tint: mygostyle.Hex("#2a9fb4")}
	_, _, ch := oklchOf(art.tint)
	deep, _, glow := deckColors(art, mygostyle.Hex("#ffffff"))
	_, c, h := oklchOf(deep)
	if hueGap(h, ch) > 20 || c > 0.06 {
		t.Errorf("deep %v: hue %.0f chroma %.3f, cover's hue %.0f", deep, h, c, ch)
	}
	if _, _, h := oklchOf(glow); hueGap(h, ch) > 10 {
		t.Errorf("glow %v: hue %.0f, cover's %.0f", glow, h, ch)
	}
	// No cover yet: no hue to glow, and nothing to fail on.
	deckColors(nil, mygostyle.Hex("#ffffff"))
}

func TestDeckPaperAt(t *testing.T) {
	for _, s := range []float32{0, 0.5, 1} {
		if got := deckPaperAt(0, s); got != 0 {
			t.Errorf("front page at spread %v: %v", s, got)
		}
		near, far := deckPaperAt(1, s), deckPaperAt(2, s)
		if !(near > 0 && near < far && far < 1) {
			t.Errorf("spread %v: near %v far %v", s, near, far)
		}
	}
	if deckPaperAt(1, 1) >= deckPaperAt(1, 0) {
		t.Error("spread pages show no more of themselves than at rest")
	}
}

func TestMixHue(t *testing.T) {
	for _, c := range []struct{ a, b, t, want float64 }{
		{350, 10, 0.5, 0},
		{10, 350, 0.5, 0},
		{100, 200, 0.25, 125},
		{262, 14, 0.12, 275.44},
	} {
		if got := mixHue(c.a, c.b, c.t); hueGap(got, c.want) > 0.01 {
			t.Errorf("mixHue(%v, %v, %v) = %v, want %v", c.a, c.b, c.t, got, c.want)
		}
	}
}

func hueGap(a, b float64) float64 {
	d := math.Abs(math.Mod(a-b+540, 360) - 180)
	return d
}

// A page a shade lighter makes a ground a shade lighter, never a leap:
// dragging the picture's share once crossed a step from #634345 to #22080c.
func TestDeckColorsHaveNoSteps(t *testing.T) {
	art := &artwork{tint: mygostyle.Hex("#c8445a")}
	page := mygostyle.RGB(0, 0, 0)
	prev, _, _ := deckColors(art, page)
	for v := 1; v < 256; v++ {
		next := mygostyle.RGB(uint8(v), uint8(v), uint8(v))
		deep, _, _ := deckColors(art, next)
		// No more than a third of the page's own step.
		if gap := oklabGap(prev, deep); gap > oklabGap(page, next)/3+0.005 {
			t.Errorf("gray %d: ground leaps %.3f, %v to %v", v, gap, prev, deep)
		}
		prev, page = deep, next
	}
}

// With no cover, or one that failed, the ground is the page's alone, and
// nothing glows.
func TestDeckColorsWithoutACover(t *testing.T) {
	tone := mygostyle.Hex("#1d5bc1")
	deep, _, glow := deckColors(nil, tone)
	failed, _, _ := deckColors(&artwork{tint: mygostyle.Hex("#c8445a"), failed: true}, tone)
	if deep != failed {
		t.Errorf("failed cover %v, none %v", failed, deep)
	}
	if _, _, bh := oklchOf(tone); hueGap(func() float64 { _, _, h := oklchOf(deep); return h }(), bh) > 3 {
		t.Errorf("ground %v strays from the page's hue", deep)
	}
	if _, c, _ := oklchOf(glow); c > 0.001 {
		t.Errorf("glow %v has color", glow)
	}
}

// A picture with clear parts is as clear on the whole as they are, its
// color that of its painted parts.
func TestMeanColorKeepsClearness(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 16 {
			img.Set(x, y, color.RGBA{200, 40, 60, 255})
		}
	}
	m := meanColor(img)
	if a := float32(m.A) / 255; a < 0.45 || a > 0.55 {
		t.Errorf("alpha %.2f, want half", a)
	}
	if m.R < 190 || m.G > 50 {
		t.Errorf("color %v, want the painted red", m)
	}
	if meanColor(image.NewRGBA(image.Rect(0, 0, 8, 8))).A != 0 {
		t.Error("a clear picture has a color")
	}
}

// In lite motion the pages under the front one stay fanned, so the strip
// that flips them shows what it says; in full motion they close at rest.
func TestDeckLiteKeepsTheStrip(t *testing.T) {
	stripAt := func(motion string) float32 {
		a := newTestApp()
		accentHome(a)
		a.settings.Motion = motion
		a.profile = &music.Account{ID: "1", Name: "听众"}
		a.settings.DeckOff = []string{"fm", "radar", "week"}
		a.style.songs = music.StyleSongs{Picked: music.StyleCategory{ID: "1000"}, Tracks: []music.Track{namedSong(5, "x")}}
		a.style.loaded = true
		tt := ui.NewTester(a.view, 1500, 760)
		tt.Advance(time.Second)
		tt.MoveTo(ui.Point{X: 5, Y: 5})
		tt.Advance(time.Second)
		r, ok := tt.Find("风格推荐")
		if !ok {
			t.Fatalf("%s: no strip", motion)
		}
		return r.Y
	}
	full, lite := stripAt(""), stripAt("lite")
	if gap := lite - full; gap < deckPeek-deckPeekRest-1 {
		t.Errorf("strip at %.0f in lite, %.0f in full: pages not fanned", lite, full)
	}
}

func oklabGap(a, b mygostyle.Color) float64 {
	al, ac, ah := oklchOf(a)
	bl, bc, bh := oklchOf(b)
	ax, ay := ac*math.Cos(ah*math.Pi/180), ac*math.Sin(ah*math.Pi/180)
	bx, by := bc*math.Cos(bh*math.Pi/180), bc*math.Sin(bh*math.Pi/180)
	return math.Sqrt((al-bl)*(al-bl) + (ax-bx)*(ax-bx) + (ay-by)*(ay-by))
}

// With every page on, the bookmarks stay beside
// the front page: at rest the pages under it no longer reach down past
// the last (it hung below the card's foot).
func TestDeckTabsFitThePage(t *testing.T) {
	a := newTestApp()
	accentHome(a)
	a.profile = &music.Account{ID: "1", Name: "听众"}
	a.style.songs = music.StyleSongs{Picked: music.StyleCategory{ID: "1000"}, Tracks: []music.Track{namedSong(5, "x")}}
	a.style.loaded = true
	withPlays(a, playAt(fixtureTrack(5, music.Track{Name: "x", Duration: 200000}), time.Now().Add(-time.Minute), 200, ""))
	tt := ui.NewTester(a.view, 1500, 760)
	tt.Advance(time.Second)
	tt.MoveTo(ui.Point{X: 5, Y: 5})
	tt.Advance(time.Second)
	first, ok := tt.Find("翻到每日推荐")
	if !ok {
		t.Fatal("no bookmarks")
	}
	n, last := 0, first
	for _, name := range []string{"每日推荐", "风格推荐", "私人 FM", "私人雷达", "听歌周报"} {
		if r, ok := tt.Find("翻到" + name); ok {
			n++
			if r.Y > last.Y {
				last = r
			}
		}
	}
	if n < 5 {
		t.Fatalf("only %d pages on", n)
	}
	foot := first.Y - deckTabTop + dailyHeight
	if bottom := last.Y + last.H; bottom > foot+0.5 {
		t.Errorf("%d pages: the last bookmark ends at %.0f, the page at %.0f", n, bottom, foot)
	}
}

// At rest the bookmarks are behind the front page, the margin beside it
// bare; they come out as the pointer comes over the calendar, stay as it
// goes over to them, and go back as it leaves.
func TestDeckTabsComeWithThePointer(t *testing.T) {
	for _, motion := range []string{"full", "lite", "off"} {
		t.Run(motion, func(t *testing.T) {
			a := newTestApp()
			accentHome(a)
			a.settings.Motion = motion
			a.profile = &music.Account{ID: "1", Name: "听众"}
			tt := ui.NewTester(a.view, 1500, 760)
			tt.Advance(time.Second)
			away := ui.Point{X: 5, Y: 5}
			tt.MoveTo(away)
			tt.Advance(time.Second)
			var tab ui.Rect
			for _, pg := range a.deckPages() {
				if r, ok := tt.Find("翻到" + deckName(pg)); ok {
					tab = r
				}
			}
			if tab.W == 0 {
				t.Fatal("no bookmarks")
			}
			// How dark the last bookmark is, out past the page, against the
			// page beside it.
			shows := func() bool {
				img := tt.Image()
				k := float32(img.Bounds().Dx()) / 1500
				at := func(x, y float32) int {
					r, g, b, _ := img.At(int(x*k), int(y*k)).RGBA()
					return int(r+g+b) / 3 >> 8
				}
				x := tab.X + tab.W - deckTabOut - 4
				return at(x, tab.Y+tab.H+30)-at(x, tab.Y+tab.H/2) > 12
			}
			if shows() {
				t.Fatal("the bookmarks show at rest")
			}
			tt.MoveTo(ui.Point{X: tab.X - 200, Y: tab.Y})
			tt.Advance(time.Second)
			if !shows() {
				t.Fatal("the pointer over the calendar brings no bookmarks")
			}
			tt.MoveTo(ui.Point{X: tab.X + tab.W - deckTabW/2, Y: tab.Y - deckTabGap/2})
			tt.Advance(time.Second)
			if !shows() {
				t.Error("the pointer between the bookmarks sends them back")
			}
			tt.MoveTo(away)
			tt.Advance(time.Second)
			if shows() {
				t.Error("the bookmarks stay out after the pointer left")
			}
		})
	}
}
