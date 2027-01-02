package app

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

// The details of what plays open the effects; a preset turns them on with
// its bands, and moving a band makes them the listener's own.
func TestEffectsPane(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "song", Duration: 200000})})
	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()
	if err := chooseItem(tt, "歌曲详情", "音效"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !a.effects.open {
		t.Fatal("the effects did not open")
	}
	if err := tt.Click("摇滚"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	e := a.settings.Effects
	if !e.On || a.settings.EffectsPreset != "rock" || e.Bands[0] != 4 {
		t.Fatalf("rock: %+v, preset %q", e, a.settings.EffectsPreset)
	}
	if err := tt.Click("自定义"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	r, ok := tt.Find("1kHz")
	if !ok {
		t.Fatal("no 1 kHz band")
	}
	tt.Press(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0)
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + 10})
	tt.Frame()
	tt.Release(ui.Point{X: r.X + r.W/2, Y: r.Y + 10})
	tt.Frame()
	if a.settings.EffectsPreset != customPreset || a.settings.Effects.Bands[5] <= 0 {
		t.Errorf("after moving 1 kHz up: preset %q, gain %v", a.settings.EffectsPreset, a.settings.Effects.Bands[5])
	}
}

// The wheel over a band moves it a tenth of a dB a notch, up for more and
// no further than the range, and what it set is kept once it rests.
func TestEffectsBandWheel(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.effects.open = true
	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	r, ok := tt.Find("1kHz")
	if !ok {
		t.Fatal("no 1 kHz band")
	}
	wheel := func(notches int, want float64) {
		t.Helper()
		dy := float32(-100)
		if notches < 0 {
			dy, notches = 100, -notches
		}
		for range notches {
			tt.Wheel(r.Center(), 0, dy, false, 0)
		}
		tt.Frame()
		if got := a.settings.Effects.Bands[5]; got != want {
			t.Errorf("1 kHz at %v dB, want %v", got, want)
		}
	}
	wheel(3, 0.3)
	if a.settings.EffectsPreset != customPreset || !a.settings.Effects.On {
		t.Errorf("after the wheel: preset %q, on %v", a.settings.EffectsPreset, a.settings.Effects.On)
	}
	if !a.effects.dirty || loadSettingsFrom(a.settings.path).Effects.Bands[5] != 0 {
		t.Error("the wheel's band was kept before it rested")
	}
	tt.Advance(bandRest + 50*time.Millisecond)
	tt.Frame()
	if got := loadSettingsFrom(a.settings.path).Effects.Bands[5]; a.effects.dirty || got != 0.3 {
		t.Errorf("kept %v dB once the wheel rested, want 0.3", got)
	}
	wheel(-5, -0.2)
	wheel(2, 0)
	wheel(130, player.EffectRange)
}

// A drag of a band snaps to halves of a dB, and the arrow keys then move it
// by tenths.
func TestEffectsBandKeys(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.effects.open = true
	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	r, ok := tt.Find("1kHz")
	if !ok {
		t.Fatal("no 1 kHz band")
	}
	at := r.Center()
	tt.Press(at, 0)
	for range 9 {
		at.Y -= 3
		tt.MoveTo(at)
		if g := a.settings.Effects.Bands[5]; g*2 != math.Trunc(g*2) {
			t.Errorf("dragged to %v dB, not a half", g)
		}
	}
	tt.Release(at)
	tt.Frame()
	g := a.settings.Effects.Bands[5]
	if g <= 0 {
		t.Fatalf("dragged up to %v dB", g)
	}
	tenths := func(v float64) int { return int(math.Round(v * 10)) }
	for _, k := range []struct {
		key  ui.Key
		want int
	}{{ui.KeyUp, 1}, {ui.KeyUp, 2}, {ui.KeyDown, 1}, {ui.KeyDown, 0}, {ui.KeyDown, -1}} {
		tt.Key(0, k.key)
		tt.Frame()
		if got := a.settings.Effects.Bands[5]; tenths(got) != tenths(g)+k.want {
			t.Errorf("%v dB after the key, want %d tenths from %v", got, k.want, g)
		}
	}
	if !a.effects.dirty {
		t.Error("the keys' band was kept before they rested")
	}
	tt.Advance(bandRest + 50*time.Millisecond)
	tt.Frame()
	if got := loadSettingsFrom(a.settings.path).Effects.Bands[5]; tenths(got) != tenths(g)-1 {
		t.Errorf("kept %v dB, want a tenth under %v", got, g)
	}
}

// The pane, light and dark: NM_FRAMES saves them.
func TestEffectsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	for i, dark := range []bool{false, true} {
		for page := range 2 {
			a := newTestApp()
			a.settings = defaultSettings()
			a.usePreset(effectPresets[2])
			a.settings.Effects.Bands[5] = 3.5
			a.settings.EffectsPreset = customPreset
			a.effects.open = true
			if page == 0 {
				a.settings.EffectsPreset, a.auto.note = smartPreset, "已识别曲风：流行-华语流行"
				a.settings.Effects.Spatial, a.settings.Effects.Orbit = "8d", 0.5
			}
			a.settings.Effects.Treble, a.settings.Effects.Depth, a.settings.Effects.Room = -0.3, 0.4, "hall"
			tt := ui.NewTester(a.view, 1180, 780)
			tt.SetDark(dark)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("effects-%t-%d.png", dark, page)))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, tt.Image())
			f.Close()
		}
		_ = i
	}
}

// A preset chosen is the whole of its sound, as it is chosen by itself: no
// knob stays where it was. The room and where the sound comes from do.
func TestPresetSetsEveryKnob(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	for _, p := range effectPresets {
		a.settings.Effects = player.Effects{Treble: 0.6, Depth: 0.5, Bass: 0.4, Room: "room", Spatial: player.Spatial8D, Orbit: 0.3}
		a.usePreset(p)
		want := presetEffects(p)
		want.Room, want.Spatial, want.Orbit = "room", player.Spatial8D, 0.3
		if a.settings.Effects != want {
			t.Errorf("%s: %+v, want %+v", p.id, a.settings.Effects, want)
		}
	}
}
