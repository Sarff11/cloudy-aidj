package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
)

// A press the system takes, as a touch that became its own gesture, ends
// without a click, whichever way it tells; the next press clicks again.
func TestPointerCancelClicksNothing(t *testing.T) {
	for name, cancel := range map[string]platform.SurfaceEvent{
		"canceled":          {Kind: platform.PointerCancel},
		"released canceled": {Kind: platform.PointerUp, X: 20, Y: 20, Clicks: 1, Canceled: true},
	} {
		t.Run(name, func(t *testing.T) {
			clicks, dragging := 0, false
			var off Point
			tt, now := motionTester(func(c *context) {
				card := coreBox(c).Size(40, 40).Draggable(&off, DraggableOptions{})
				dragging = card.Dragging()
				if card.Clicked() {
					clicks++
				}
			})
			tt.Move(20, 20)
			tt.Press(20, 20)
			tt.rt.event(cancel)
			tt.Frame()
			if clicks != 0 || tt.rt.pressed != nil {
				t.Fatalf("the canceled press made %d clicks, pressed %v", clicks, tt.rt.pressed != nil)
			}
			// One that dragged lets go where it is.
			throw(tt, now, 20, 20, 30, 10, 3)
			if !dragging {
				t.Fatal("the press after drags nothing")
			}
			tt.rt.event(cancel)
			*now = now.Add(time.Second)
			tt.Frame()
			if dragging || clicks != 0 {
				t.Fatalf("canceled, the drag goes on (%v) or clicked %d times", dragging, clicks)
			}
			x, y := 20+off.X, 20+off.Y
			tt.Move(x, y)
			tt.Press(x, y)
			tt.Release(x, y)
			if clicks != 1 {
				t.Fatalf("a press after made %d clicks, want 1", clicks)
			}
		})
	}
}
