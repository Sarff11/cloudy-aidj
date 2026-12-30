package app

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The search field's popup grows out of the field and goes back into it. It
// showed nothing for a while, then all of itself at once, and closed at once.
// With NM_FRAMES set, saves its frames.
func TestSuggestGrows(t *testing.T) {
	a := mineApp(t, 3)
	a.settings.SearchHistory = []string{"春日影", "学不会", "Ferrari", "晴天"}
	tt := ui.NewTester(a.view, 1100, 760)
	tt.Advance(time.Second)
	tt.Frame()
	field, _ := tt.Find("搜索")
	// How far down the popup shows, and a picture.
	frame := func(rest *image.RGBA, name string) (*image.RGBA, int) {
		img := tt.Image()
		k := img.Bounds().Dx() / 1100
		x, top, low := int(field.X+field.W/2)*k, int(field.Y+field.H+10)*k, 0
		if rest != nil {
			for y := top; y < 500*k; y++ {
				a, b := img.RGBAAt(x, y), rest.RGBAAt(x, y)
				if d := int(a.R) - int(b.R); d > 12 || d < -12 {
					low = (y - top) / k
				}
			}
		}
		if dir := os.Getenv("NM_FRAMES"); dir != "" {
			f, err := os.Create(filepath.Join(dir, name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, img.SubImage(image.Rect(0, 0, 420*k, 300*k))); err != nil {
				t.Fatal(err)
			}
		}
		return img, low
	}
	tt.SetDark(true)
	tt.Advance(time.Second)
	tt.Frame()
	rest, _ := frame(nil, "rest")
	run := func(name string) (lows []int) {
		for i := range 45 {
			_, low := frame(rest, fmt.Sprintf("%s-%02d", name, i))
			lows = append(lows, low)
			tt.Advance(16 * time.Millisecond)
		}
		return lows
	}
	if err := tt.Click("搜索"); err != nil {
		t.Fatal(err)
	}
	opened := run("open")
	tt.Key(0, ui.KeyEscape)
	closed := run("close")
	between := func(lows []int, full int) (n int) {
		for _, l := range lows {
			if l > full/10 && l < full*9/10 {
				n++
			}
		}
		return n
	}
	full := opened[len(opened)-1]
	if full < 100 || between(opened, full) < 4 {
		t.Errorf("opening, it shows down to %v", opened)
	}
	if closed[len(closed)-1] != 0 || between(closed, full) < 3 {
		t.Errorf("closing, it shows down to %v", closed)
	}
}
