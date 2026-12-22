package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

func TestAnnounce(t *testing.T) {
	tt := coreNewTester(func(c *context) {
		if coreButton(c, "Save").Clicked() {
			c.Toast("Saved")
			c.Announce("3 files saved")
		}
	}, 300, 200)
	// Assistive technology gets them with the tree, once.
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	tt.Click("Save")
	tt.Frame()
	if got := tt.h.told; !slices.Equal(got, []string{"Saved", "3 files saved"}) {
		t.Errorf("the trees announce %q", got)
	}
	if got := tt.Announcements(); !slices.Equal(got, []string{"Saved", "3 files saved"}) {
		t.Errorf("announced %q", got)
	}
	tt.Frame()
	if len(tt.Announcements()) != 0 {
		t.Error("announced again")
	}
}
