package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Water scenes reuse their uniform buffers, and a departed leaf leaves no stale position.
func TestWaterBackdropReusesUniformBuffers(t *testing.T) {
	var beat beatState
	var leaves leafState
	beat.drops[0] = sceneDrop{x: 0.25, y: 0.5, at: 2, hard: 1}
	leaves.leaves[0] = poolLeaf{x: 1, y: 0.5, half: 0.05, alive: true}
	var drops, shapes []float32
	if got := testing.AllocsPerRun(20, func() {
		drops, shapes = beat.uniform(), leaves.uniform(2)
	}); got != 0 {
		t.Errorf("uniforms allocate %g times per paint", got)
	}
	if drops[0] != 0.25 || drops[3] != 1 || shapes[0] != 0.5 || shapes[3] != 0.05 {
		t.Fatal("the shader uniforms lost the drop or the leaf")
	}
	leaves.leaves[0].alive = false
	if got := leaves.uniform(2); got[0] != 0 || got[3] != 0 {
		t.Fatal("the shader kept a departed leaf")
	}
}

// The static preview reuses its canvas across unrelated frames and redraws on a changed selection.
func TestStaticBackdropPreviewRefreshesOnSelection(t *testing.T) {
	a := newTestApp()
	tt := ui.NewTester(func() {
		a.liveHere()
		a.nowPlayingPreview(false)
	}, 360, 240)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	p := &a.settingsView.preview
	original := p.at
	if original.IsZero() {
		t.Fatal("the initial preview did not draw")
	}
	tt.Advance(time.Second)
	tt.Frame()
	if p.at != original {
		t.Error("an unrelated frame redrew the static background")
	}
	a.settings.Fog = true
	a.settings.FogStyle = "bokeh"
	a.redraw()
	tt.Frame()
	if p.at == original || p.shown.style != "bokeh" || p.shown.moving {
		t.Error("the preview did not paint the new scene as a still image")
	}
}

// Without a GPU the settings show the scenes as small still pictures: what
// their shaders take of the CPU, for each pixel, held the window up for
// seconds a frame.
func TestScenesWithoutGPUStaySmall(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Fog, a.settings.FogStyle = true, "bokeh"
	tt := ui.NewTester(func() {
		a.liveHere()
		ui.Column().Children(func() {
			a.nowPlayingPreview(false)
			for _, sc := range backdropScenes {
				a.sceneThumbnail(sc.id, false)
			}
		})
	}, 700, 1600)
	for range len(backdropScenes) + 3 {
		tt.Frame()
		tt.Advance(backdropFrame)
	}
	pv := &a.settingsView.preview
	if pv.shown.moving || pv.w > 100 {
		t.Errorf("the preview is %d by %d, moving %v", pv.w, pv.h, pv.shown.moving)
	}
	for key, th := range a.settingsView.thumbs {
		if w, h := th.canvas.Size(); !th.done || w*h > 1100 {
			t.Errorf("%s: %d by %d, painted %v", key, w, h, th.done)
		}
	}
	if len(a.settingsView.thumbs) != len(backdropScenes) {
		t.Errorf("%d pictures of %d scenes", len(a.settingsView.thumbs), len(backdropScenes))
	}
	if tt.FrameRequested() {
		t.Error("still pictures ask for frames")
	}

	// Made while there was a GPU, a picture is made anew at its size without.
	th := a.settingsView.thumbs["scene-bokeh"]
	if th == nil {
		t.Fatalf("no picture of 光斑: %v", a.settingsView.thumbs)
	}
	th.canvas, th.done = ui.NewCanvas(176, 96), true
	// The cover flowing is as slow to paint as a scene.
	a.settings.Fog, a.settings.CoverBack = false, coverFlow
	a.redraw()
	for range 3 {
		tt.Frame()
		tt.Advance(backdropFrame)
	}
	if w, h := th.canvas.Size(); !th.done || w*h > 1100 {
		t.Errorf("then %d by %d, painted %v", w, h, th.done)
	}
	if pv.shown.back != coverFlow || pv.shown.moving || pv.w > 100 {
		t.Errorf("the cover's preview is %d by %d, shows %+v", pv.w, pv.h, pv.shown)
	}
}
