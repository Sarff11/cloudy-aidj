package app

import (
	"runtime"

	"github.com/egoist/mygo/ui"
)

// useCompatDisplay has the windows made from now on present the older way,
// if the listener chose it. The windows of a run all present one way, so it
// is called before the first, and a change waits for the next start.
func (a *app) useCompatDisplay() {
	a.compatDisplay = a.settings.CompatDisplay
	if a.compatDisplay && runtime.GOOS == "windows" {
		ui.EnableD3DCompatibility()
	}
}
