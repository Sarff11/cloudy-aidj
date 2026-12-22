package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

func TestColorPicker(t *testing.T) {
	color := Hex("#3b82f6")
	changes := 0
	tt := coreNewTester(func(c *context) {
		if coreColorPicker(c, &color).Changed() {
			changes++
		}
	}, 400, 500)
	// A swatch.
	tt.Click("Red")
	if color != Hex("#ef4444") || changes != 1 {
		t.Fatalf("Red: %v", hexOf(color))
	}
	// The hex typed.
	tt.Click("Hex")
	tt.Key(Cmd, KeyA)
	tt.Type("#00ff0080")
	if color != Hex("#00ff0080") {
		t.Fatalf("typed: %v", hexOf(color))
	}
	// The square: its top-right corner is the hue itself; its bottom black.
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	sq := accessNode(t, tt.h.access, platform.RoleSlider, "Saturation and brightness").Bounds
	tt.ClickAt(float32(sq.X+sq.W-1), float32(sq.Y+1))
	if h := toHSVA(color); h.s < 0.98 || h.v < 0.98 || h.h < 115 || h.h > 125 {
		t.Fatalf("the top-right corner: %v (%+v)", hexOf(color), h)
	}
	// A gray keeps the hue it came from.
	tt.ClickAt(float32(sq.X+1), float32(sq.Y+sq.H/2))
	tt.Key(0, KeyRight)
	if h := toHSVA(color); h.h < 115 || h.h > 125 {
		t.Errorf("out of the grays, the hue is %v", h.h)
	}
	// The app sets another color.
	color = Hex("#ffffff")
	tt.Frame()
	if n := accessNode(t, tt.h.access, platform.RoleTextField, "Hex"); n.Value != "#ffffff" {
		t.Errorf("the hex shows %q", n.Value)
	}
	n := accessNode(t, tt.h.access, platform.RoleSlider, "Hue")
	if n.Max != 360 {
		t.Errorf("the hue: %+v", n)
	}
}

func TestColorWell(t *testing.T) {
	color := Hex("#3b82f6")
	tt := coreNewTester(func(c *context) {
		coreColorWell(c, &color).Label("Tint")
	}, 400, 500)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	if n := accessNode(t, tt.h.access, platform.RoleColorWell, "Tint"); n.Value != "#3b82f6" || n.States&platform.AccessExpanded != 0 {
		t.Fatalf("the well: %+v", n)
	}
	tt.Click("Tint")
	if !tt.HasText("Red") {
		t.Fatal("the picker did not open")
	}
	tt.Click("Green")
	if color != Hex("#22c55e") {
		t.Errorf("chose %v", hexOf(color))
	}
	if n := accessNode(t, tt.h.access, platform.RoleColorWell, "Tint"); n.Value != "#22c55e" || n.States&platform.AccessExpanded == 0 {
		t.Errorf("the well: %+v", n)
	}
	tt.Key(0, KeyEscape)
	if tt.HasText("Red") {
		t.Error("Escape left the picker open")
	}
}
