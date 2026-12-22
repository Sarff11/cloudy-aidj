package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The taskbar lyrics show the song, over the pointer its buttons, and
// follow the songs changing.
func TestTaskbarLyricsView(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{
		fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000}), fixtureTrack(8, music.Track{Name: "别回头", Duration: 200000}),
	})
	tt := ui.NewTester(a.tbView, tbMaxW, 48)
	defer tt.Close()
	tt.Advance(time.Second)
	if !tt.HasText("宝船") {
		t.Fatalf("does not show the song: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "下一首"); ok {
		t.Error("the buttons show with the pointer elsewhere")
	}
	if err := tt.Hover("打开 Cloudy"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("下一首"); err != nil {
		t.Fatal(err)
	}
	a.tb.live.changed()
	a.redraw()
	tt.Advance(time.Second)
	if !tt.HasText("别回头") || tt.HasText("宝船") {
		t.Errorf("after the next song it shows %q", tt.Texts())
	}
	// A right click opens the app's menu, on a button too.
	opened := 0
	tbRightClick = func(*app) { opened++ }
	t.Cleanup(func() { tbRightClick = (*app).tbMenu })
	for i, on := range []string{"别回头", "下一首"} {
		at, ok := tt.Find(on)
		if !ok {
			t.Fatalf("no %s", on)
		}
		tt.RightClickAt(at.Center())
		if opened != i+1 {
			t.Errorf("a right click on %s did not open the menu", on)
		}
	}
}
