package app

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A picture too small for an icon is turned away, a big enough one is cut
// into the icon's 512 square.
func TestCustomIconSize(t *testing.T) {
	write := func(w, h int) string {
		p := filepath.Join(t.TempDir(), "pic.png")
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if _, err := customIconFrom(write(400, customIconMin-1)); !errors.Is(err, errIconSmall) {
		t.Fatalf("a picture %d high: %v, want errIconSmall", customIconMin-1, err)
	}
	data, err := customIconFrom(write(600, customIconMin))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 512 || b.Dy() != 512 {
		t.Fatalf("icon is %v", b)
	}
}

// Every look but the listener's own has its picture embedded, light and
// dark, in the window and on the taskbar; the cat is one picture for both.
func TestBrandIconsEmbedded(t *testing.T) {
	for _, l := range iconLooks {
		if l.id == "custom" {
			continue
		}
		for _, dark := range []bool{false, true} {
			for _, taskbar := range []bool{false, true} {
				f := brandFile(l.id, dark, taskbar)
				if _, err := brandIcons.ReadFile(f); err != nil {
					t.Errorf("%s dark=%v taskbar=%v: %v", l.label, dark, taskbar, err)
				}
			}
		}
	}
	if a, b := brandFile("cat", false, true), brandFile("cat", true, false); a != "brand/icon-cat.png" || b != a {
		t.Errorf("cat is %s / %s", a, b)
	}
}

// The Dock's icon has its rounded square on Apple's grid, 824 of 1024, in
// the middle, whichever look it is (#636).
func TestDockIconGrid(t *testing.T) {
	for _, look := range []string{"", "solid", "cat"} {
		data, err := brandIcons.ReadFile(brandFile(look, false, false))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(dockIcon(data)))
		if err != nil {
			t.Fatal(err)
		}
		b := img.Bounds()
		left, right := b.Max.X, 0
		for x := range b.Dx() {
			if _, _, _, a := img.At(x, b.Dy()/2).RGBA(); a > 0x7fff {
				left, right = min(left, x), max(right, x+1)
			}
		}
		if w := right - left; b.Dx() != 512 || w < 408 || w > 416 || abs(float32(left+right-512)) > 2 {
			t.Errorf("%q: %d wide from %d of %d, want 412 in the middle", look, w, left, b.Dx())
		}
	}
}

// The taskbar and the notification area are given the icon again as another
// is chosen, not only as the theme turns light or dark.
func TestAppIconFollowsTheChoice(t *testing.T) {
	a := newTestApp()
	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame()
	if a.appIcon == nil {
		t.Fatal("no icon given at the start")
	}
	at := time.Unix(1, 0)
	for _, c := range []struct {
		look string
		at   time.Time
	}{{"cat", time.Time{}}, {"", time.Time{}}, {"custom", at}, {"custom", at.Add(time.Second)}} {
		a.settings.IconLook, a.customIconAt = c.look, c.at
		a.redraw()
		tt.Frame()
		if a.appIcon.look != c.look || !a.appIcon.customAt.Equal(c.at) {
			t.Errorf("chose %q at %v, given %+v", c.look, c.at, *a.appIcon)
		}
	}
}

// The notification area shows the look chosen, at the size asked for.
func TestTrayIconIsTheLookChosen(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("the menu bar's is a template")
	}
	seen := map[string]string{}
	for _, look := range []string{"", "solid", "cat"} {
		data, template := iconChoice{look: look}.trayIcon(24)
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil || template {
			t.Fatalf("%q: template %v, %v", look, template, err)
		}
		if b := img.Bounds(); b.Dx() != 24 || b.Dy() != 24 {
			t.Errorf("%q is %v", look, b)
		}
		if other, ok := seen[string(data)]; ok {
			t.Errorf("%q looks as %q", look, other)
		}
		seen[string(data)] = look
	}
}
