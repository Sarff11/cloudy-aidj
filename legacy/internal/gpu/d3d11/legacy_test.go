//go:build windows

package d3d11

import (
	"strings"
	"testing"
)

// TestLegacyEffectSource keeps the lines legacyEffectSource replaces in the
// shaders: were one gone, AMD's adapters would draw with the newer code.
func TestLegacyEffectSource(t *testing.T) {
	head, tail, _ := strings.Cut(effectSource, "\n// effect\n")
	s := "#define EFFECT\n" + shaderSource + "\n" + head + "\n\n" + tail
	for _, line := range []string{turnedCall, glyphNow} {
		if n := strings.Count(s, line); n != 1 {
			t.Errorf("%d times in the effect source: %q", n, line)
		}
	}
	old := legacyEffectSource(s)
	if strings.Contains(old, turnedCall) || strings.Contains(old, glyphNow) || !strings.Contains(old, glyphOld) {
		t.Error("legacyEffectSource left the newer code")
	}
}

func TestDefaultAdapterVendor(t *testing.T) {
	t.Logf("vendor %#x", defaultAdapterVendor())
}
