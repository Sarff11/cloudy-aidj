package app

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/legacy/ui"
	nui "github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/audio"
	"github.com/nya-owo/cloudy/internal/music"
)

// The notch, turned off, shows itself as the first song plays, and only
// then; its button keeps it on.
func TestNotchGreetsOnce(t *testing.T) {
	skipOffMac(t)
	a := newTestApp()
	a.settings = defaultSettings()
	n := &notch{a: a, w0: 200, h0: 32, winW: notchOpenW + 60, winH: 240}
	a.notch = n
	a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000})})
	a.syncWindows()
	if n.hello {
		t.Fatal("greeted before the song played")
	}
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	a.pl.Attach(out)
	defer out.Close()
	a.syncWindows()
	if !n.hello || !a.settings.NotchGreeted {
		t.Fatal("did not greet as the song played")
	}

	tt := nui.NewTester(n.view, n.winW, n.winH)
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("开启刘海播放器"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.Notch || n.hello {
		t.Fatalf("kept: notch %v, greeting %v", a.settings.Notch, n.hello)
	}

	// Turned off again, it does not greet the next song.
	a.settings.Notch = false
	a.pl.Cue([]music.Track{fixtureTrack(8, music.Track{Name: "下一首", Duration: 200000})})
	a.pl.Attach(out)
	a.syncWindows()
	if n.hello {
		t.Error("greeted twice")
	}
}

// The pointer resting on the greeting leaves it as it is, so its button can
// be clicked. It used to open the player, which hid the button, and leaving
// brought it back only to open again as the pointer came back to it.
func TestNotchGreetingKeptUnderPointer(t *testing.T) {
	skipOffMac(t)
	a := newTestApp()
	a.settings = defaultSettings()
	n := &notch{a: a, real: true, w0: 185, h0: 32, winW: notchOpenW + 60, winH: 240}
	a.notch = n
	a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000})})
	n.greet()
	if !n.hello {
		t.Fatal("did not greet")
	}

	defer func(f func() mygo.Point) { cursorPoint = f }(cursorPoint)
	cursorPoint = func() mygo.Point {
		return mygo.Point{X: int(n.screenX + n.winW/2 + 120), Y: int(n.screenY + n.h0 + 28)}
	}
	n.poll()
	n.enteredAt = n.lastInside.Add(-time.Second) // as if it had rested there
	n.poll()
	if n.open {
		t.Fatal("opened the player over the greeting")
	}

	tt := nui.NewTester(n.view, n.winW, n.winH)
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("开启刘海播放器"); err != nil {
		t.Fatal(err)
	}
	if !a.settings.Notch || n.hello {
		t.Fatalf("kept: notch %v, greeting %v", a.settings.Notch, n.hello)
	}
}

// With NM_FRAMES set, saves the notch as it greets, growing and grown, and
// the player bar holding a song a login picked up.
func TestFirstUseFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	save := func(name string, tt interface{ Image() *image.RGBA }) {
		f, _ := os.Create(filepath.Join(dir, name+".png"))
		png.Encode(f, tt.Image())
		f.Close()
	}
	a := newTestApp()
	a.settings = defaultSettings()
	n := &notch{a: a, real: true, w0: 185, h0: 32, winW: notchOpenW + 60, winH: 240}
	a.notch = n
	a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "NAINAINAI", Artists: []music.Artist{{Name: "ATARASHII GAKKO!"}}, Duration: 193877})})
	main := ui.NewTester(a.view, 1200, 800) // for the app's colors
	main.Frame()
	tt := nui.NewTester(n.view, n.winW, n.winH)
	tt.Frame()
	n.greet()
	for _, ms := range []int{120, 600} {
		tt.Advance(time.Duration(ms) * time.Millisecond)
		tt.Frame()
		save(fmt.Sprintf("notch-hello-%d", ms), tt)
	}

	a.picked = pickedUp{song: neteaseRef(7), heard: "3分钟前在手机上听过"}
	main.Advance(time.Second)
	main.Frame()
	save("pickup-bar", main)
}

// skipOffMac skips a test of the notch's greeting, which only greets on
// macOS (greet in ui_notch.go returns early elsewhere).
func skipOffMac(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("the notch greets only on macOS")
	}
}

// Open, the notch plays, pauses and goes on to the next song, and its bar
// goes where it is pressed; what changes elsewhere shows there.
func TestNotchPlayer(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	n := &notch{a: a, real: true, open: true, w0: 185, h0: 32, winW: notchOpenW + 60, winH: 240}
	a.notch = n
	a.pl.Cue([]music.Track{
		fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000}), fixtureTrack(8, music.Track{Name: "别回头", Duration: 200000}),
	})
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	a.pl.Attach(out)
	defer out.Close()
	tt := nui.NewTester(n.view, n.winW, n.winH)
	tt.Advance(time.Second)
	if !tt.HasText("宝船") {
		t.Fatalf("does not show the song: %q", tt.Texts())
	}
	was := a.pl.Playing()
	if err := tt.Click("播放/暂停"); err != nil {
		t.Fatal(err)
	}
	if a.pl.Playing() == was {
		t.Error("its button neither plays nor pauses")
	}
	mode := a.pl.Mode()
	if err := tt.Click(mode.Name()); err != nil {
		t.Fatal(err)
	}
	if a.pl.Mode() == mode {
		t.Error("the play mode did not change")
	}
	a.pl.Clear()
	n.live.changed()
	tt.Advance(time.Second)
	if !tt.HasText("未在播放") {
		t.Errorf("with nothing to play it shows %q", tt.Texts())
	}
	n.open = false
	n.live.changed()
	tt.Advance(2 * time.Second)
	if tt.HasText("未在播放") {
		t.Error("closed, it still shows what it opened on")
	}
}
