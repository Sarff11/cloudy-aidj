package app

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// dotRecorder is a painter that keeps the discs drawn and nothing else.
type dotRecorder struct {
	painter
	discs []ui.Rect
	boxes []ui.Rect
}

func (r *dotRecorder) Now() time.Time { return time.Unix(0, 0) }
func (*dotRecorder) FillGradient(ui.Rect, ui.LinearGradient, float32) {
}
func (r *dotRecorder) Fill(rect ui.Rect, _ style.Color, _ float32) { r.boxes = append(r.boxes, rect) }
func (*dotRecorder) Shadow(ui.Rect, float32, float32, float32, float32, float32, style.Color) {
}
func (r *dotRecorder) FillPath(path *ui.Path, _ style.Color) {
	r.discs = append(r.discs, path.Bounds())
}

// The stage's playhead used to change shape as it moved: its rounded box
// snapped to whole pixels while the radius given it did not, so a dot a few
// points wide turned from a circle to a square and back (#641).
func TestPlayheadDotIsRound(t *testing.T) {
	for _, head := range []float32{40, 40.3, 40.5, 40.75} {
		for _, bass := range []float32{0, 0.4, 1} {
			rec := &dotRecorder{}
			drawStreak(rec, ui.Rect{X: 10, Y: 10, W: head - 10, H: 4}, head, 12, 4, bass, white, white, 1)
			if len(rec.discs) != 1 {
				t.Fatalf("head %v, bass %v: drew %d discs, want one round dot", head, bass, len(rec.discs))
			}
			d := rec.discs[0]
			if math.Abs(float64(d.W-d.H)) > 0.01 {
				t.Errorf("head %v, bass %v: playhead dot is %v×%v, not round", head, bass, d.W, d.H)
			}
			if math.Abs(float64(d.X+d.W/2-head)) > 0.01 || math.Abs(float64(d.Y+d.H/2-12)) > 0.01 {
				t.Errorf("head %v, bass %v: playhead dot at %v, not over the head", head, bass, d)
			}
		}
	}
}
