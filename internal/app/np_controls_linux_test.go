package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The Linux chevron follows the right-hand window buttons and still closes Now Playing.
func TestLinuxNowPlayingCaptionControls(t *testing.T) {
	a, tt, _ := coverApp(t)
	a.settings.NpCalm = false
	a.settings.UIZoom = 1.25
	for _, inset := range []float32{132, 52, 0} {
		bar := ui.TitleBar{Height: buttonsHeight, Right: inset}
		tt.SetTitleBar(bar)
		tt.MoveTo(ui.Point{X: 400, Y: 160})
		a.redraw()
		settle(tt)

		closeButton, closeOK := tt.Find("关闭")
		full, fullOK := tt.Find("全屏 (F11)")
		// The gear after it: the main window under Now Playing has its own.
		var gear ui.Rect
		gearOK, after := false, false
		for _, n := range tt.AccessAll() {
			after = after || n.Name == "全屏 (F11)"
			if after && n.Name == "设置" {
				gear, gearOK = n.Bounds, true
				break
			}
		}
		if !closeOK || !fullOK || !gearOK {
			t.Fatalf("title controls missing with right inset %.0f", inset)
		}
		if closeButton.X+closeButton.W > full.X || full.X+full.W > gear.X {
			t.Fatalf("controls do not form a row: close %+v, full %+v, settings %+v", closeButton, full, gear)
		}
		if want := 860 - inset - npTopGap*float32(a.settings.UIZoom); math.Abs(float64(gear.X+gear.W-want)) > 1 {
			t.Errorf("settings right edge %v, want %v", gear.X+gear.W, want)
		}
		if dy := gear.Y + gear.H/2 - buttonsHeight/2; math.Abs(float64(dy)) > 1 {
			t.Errorf("settings center y %v, want %v", gear.Y+gear.H/2, buttonsHeight/2)
		}
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	if a.nowPlaying {
		t.Fatal("chevron left Now Playing open")
	}
}
