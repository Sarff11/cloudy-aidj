package app

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A cover that loads while its place shows fades in; one ready as its
// place first shows is there at once.
func TestArtFadesIn(t *testing.T) {
	var loaded *ui.Signal[bool]
	var in *ui.Animated
	view := func(ready bool) func() {
		return func() {
			loaded = ui.NewSignal(ready)
			in = nArtIn(loaded.Get)
			ui.Box().Style(s.Width(40), s.Height(40), ui.LiveOpacity(func() float32 { return in.Get() }))
		}
	}
	tt := ui.NewTester(view(false), 100, 100)
	tt.Frame()
	if in.Get() != 0 {
		t.Fatalf("shown %v while loading", in.Get())
	}
	loaded.Set(true)
	tt.Frame()
	tt.Advance(nArtFade.Duration / 3)
	if in.Get() <= 0 || in.Get() >= 1 {
		t.Errorf("shown %v a third of the way", in.Get())
	}
	tt.Advance(nArtFade.Duration)
	if in.Get() != 1 {
		t.Errorf("shown %v once faded in", in.Get())
	}

	ready := ui.NewTester(view(true), 100, 100)
	ready.Frame()
	if in.Get() != 1 {
		t.Errorf("a cover ready at once shown %v", in.Get())
	}
}
