package app

import (
	"testing"
	"time"
)

// Taken in or out of full screen by the system's own button, the window is
// known to be: F11 and Escape go by what it is.
func TestFullScreenBySystem(t *testing.T) {
	a := newTestApp()
	a.desk.checked = time.Now()
	a.sawFullScreen(true)
	if !a.npFull || !a.desk.checked.IsZero() {
		t.Fatalf("full %v, desktop lyrics looked at again %v", a.npFull, a.desk.checked.IsZero())
	}
	a.setNpFull(false)
	if a.npFull {
		t.Fatal("not taken out")
	}
	a.sawFullScreen(false)
	if a.npFull {
		t.Fatal("in again")
	}
}
