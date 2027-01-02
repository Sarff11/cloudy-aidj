package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
)

// A color outside sRGB had a Mac's window change its layer as the settings'
// 外观 opened, for the amber accent, and stop for a second (#787): no color
// the app works out is one.
func TestColorsStayInSRGB(t *testing.T) {
	check := func(what string, colors ...s.Color) {
		t.Helper()
		for _, c := range colors {
			if c.IsWide() {
				t.Errorf("%s: %v is outside sRGB", what, c)
			}
		}
	}
	if !s.Oklch(0.6, 0.13, 80).IsWide() {
		t.Fatal("nothing here is outside sRGB to begin with")
	}
	for _, ac := range accentColors {
		if ac.hex != "" {
			check(ac.label, accentFor(s.Hex(ac.hex), true), accentFor(s.Hex(ac.hex), false))
		}
	}
	for r := 0; r < 256; r += 51 {
		for g := 0; g < 256; g += 51 {
			for b := 0; b < 256; b += 51 {
				c := s.RGB(uint8(r), uint8(g), uint8(b))
				check("accent", accentFor(c, true), accentFor(c, false))
				tones := tonesOf(c)
				check("backdrop", tones[:]...)
				deep, rich, glow := deckColors(&artwork{tint: c}, s.Hex("#ffffff"))
				check("calendar", deep, rich, glow)
			}
		}
	}

	files, _ := filepath.Glob("*.go")
	wide := regexp.MustCompile(`\.(Oklch|P3|MixOklab)\(`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "srgb.go" {
			continue
		}
		src, _ := os.ReadFile(f)
		for _, m := range wide.FindAllString(string(src), -1) {
			t.Errorf("%s calls %s: take oklch or mixOklab of srgb.go", f, m)
		}
	}
}
