package ui

import "github.com/egoist/mygo/internal/platform"

// hosts are the contents attached to windows, by window (surface.Conn's
// Window), for package automation to find. Main thread only.
var hosts = map[any]*windowHost{}

// Automated is the content of a window as package automation drives it: it
// reads its controls and gives it input. Its methods run on the main thread.
type Automated struct{ h *windowHost }

// AutomatedContent returns the content of window, a *mygo.Window, if it
// shows a Content of this package.
func AutomatedContent(window any) (Automated, bool) {
	h := hosts[window]
	return Automated{h}, h != nil
}

// Same reports whether both are one content, and it still shows.
func (a Automated) Same(b Automated) bool { return a.h == b.h && !a.h.detached }

// Tree returns the elements of the last frame as assistive technology reads
// them, in the window's DIPs.
func (a Automated) Tree() *platform.AccessTree { return a.h.rt.windowAccess(a.h.rt.accessTree()) }

// Event gives the content an event as the window would.
func (a Automated) Event(ev platform.SurfaceEvent) bool { return a.h.event(ev) }

// Frame draws a frame now, as the display would ask for one of a window in
// sight. A window out of sight holds its frames but after input
// (engine.holdFrame), which this one counts as.
func (a Automated) Frame() {
	a.h.rt.input = true
	a.h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
}

// Size returns the content's size in DIPs. From then on the content keeps
// its size while its window is minimized, which leaves it none, so that it
// is laid out and driven out of sight.
func (a Automated) Size() (width, height float32) {
	a.h.keepSize = true
	width, height, _ = a.h.size()
	return width, height
}
