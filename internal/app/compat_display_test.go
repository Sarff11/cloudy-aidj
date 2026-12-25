package app

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 兼容显示模式 takes effect at the next start: the way to restart shows while
// the choice differs from what this run started with, and only then.
func TestCompatDisplayAsksToRestart(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows only")
	}
	for _, started := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.CompatDisplay, a.compatDisplay = started, started
		a.settingsView.tab = settingsSystem
		tt := ui.NewTester(func() {
			a.liveHere()
			a.settingsBody()
		}, 640, 3000)
		tt.Frame()
		if tt.HasText("立即重启") {
			t.Fatalf("started %v: asks to restart with nothing changed", started)
		}
		if err := clickSwitch(tt, "兼容显示模式"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.settings.CompatDisplay == started {
			t.Fatalf("started %v: the switch changed nothing", started)
		}
		restarted := false
		defer func(f func(...string)) { relaunchApp = f }(relaunchApp)
		relaunchApp = func(...string) { restarted = true }
		if err := tt.Click("立即重启"); err != nil {
			t.Fatal(err)
		}
		if !restarted {
			t.Fatalf("started %v: 立即重启 did not restart", started)
		}
		if err := clickSwitch(tt, "兼容显示模式"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if tt.HasText("立即重启") {
			t.Fatalf("started %v: still asks to restart once turned back", started)
		}
	}

	// Found by what listeners say of it.
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.query = "花屏"
	tt := ui.NewTester(func() {
		a.liveHere()
		a.settingsBody()
	}, 640, 3000)
	tt.Frame()
	if !tt.HasText("兼容显示模式") {
		t.Error("a search for 花屏 does not find it")
	}
}
