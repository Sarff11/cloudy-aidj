package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	sidebarMin = 200 // the search field and the account still fit
	sidebarMax = 380
	// pageMin is the least room the sidebar leaves the page, which a
	// narrow window keeps by narrowing the sidebar.
	pageMin = 600
)

// sideWidth is the sidebar's width in a window w wide: what the listener
// dragged it to, or its own, narrowed to leave the page its room.
func (a *app) sideWidth(w float32) float32 {
	sw := float32(a.settings.SidebarWidth)
	if sw <= 0 {
		sw = sidebarWidth
	}
	most := max(sidebarMin, min(sidebarMax, w-pageMin))
	return min(max(sw, sidebarMin), most)
}

// sidebarResizer is the sidebar's right edge, which the pointer drags to
// widen or narrow it; a double click makes it as it was.
func (a *app) sidebarResizer() {
	win := ui.Current().Size()
	wide := func() float32 { return a.sideWidth(win.Peek().Width) }
	from, at := float32(0), float32(0)
	// Inside the sidebar: over its edge, the page, drawn after it, would
	// take the press.
	edge := ui.Box().Label("调整侧边栏宽度").Style(s.Position(s.Absolute), s.Right(0), s.Top(0), s.Bottom(0), s.Width(6), s.Cursor(s.CursorResizeEW), centered)
	edge.OnPointer(func(e ui.PointerEvent) {
		switch {
		case e.Kind == ui.PointerPress && e.Button == 0 && e.Clicks == 2:
			a.settings.SidebarWidth = 0
			a.settings.save()
		case e.Kind == ui.PointerPress && e.Button == 0:
			a.sideDragging = true
			from, at = wide(), e.Window.X
		case !a.sideDragging:
		case e.Kind == ui.PointerMove:
			if e.Window.X != at || int(wide()) != int(from) {
				a.settings.SidebarWidth = int(from + e.Window.X - at)
			}
		case e.Kind == ui.PointerRelease, e.Kind == ui.PointerCancel:
			// Let go: kept for the next launch.
			a.sideDragging = false
			if w := int(wide()); w != int(from) {
				a.settings.SidebarWidth = w
				a.settings.save()
			}
		}
	})
	over := hovering(edge)
	edge.Children(func() {
		// A line along the edge shows what the pointer may drag.
		ui.Show(over.Get, func() {
			ui.Box().PassThrough(true).Style(s.Width(2), s.Grow(1), s.Radius(2/2), s.Background(pal.accent.Alpha(0.5)))
		})
	})
}

// sideDims are the sizes of the sidebar's rows, as the listener chose them.
type sideDims struct {
	row, cover, coverRadius float32 // a playlist's or an album's row
	text, navText, icon     float32
	title                   float32 // the titles of its sections
}

// sidebarSizes are the sizes the listener chooses among, in the settings.
var sidebarSizes = []struct {
	id, label string
	dims      sideDims
}{
	{"", "标准", sideDims{row: 34, cover: 22, coverRadius: 5, text: 13, navText: 13.5, icon: 17, title: 11.5}},
	{"large", "大", sideDims{row: 40, cover: 28, coverRadius: 6, text: 14.5, navText: 15, icon: 19, title: 12.5}},
	{"huge", "特大", sideDims{row: 48, cover: 36, coverRadius: 7, text: 16, navText: 16.5, icon: 21, title: 13.5}},
}

// side is the sizes of the sidebar's rows.
func (a *app) side() sideDims {
	for _, s := range sidebarSizes {
		if s.id == a.settings.SidebarSize {
			return s.dims
		}
	}
	return sidebarSizes[0].dims
}

// sidebarSizeLabel names the size chosen.
func (a *app) sidebarSizeLabel() string {
	for _, s := range sidebarSizes {
		if s.id == a.settings.SidebarSize {
			return s.label
		}
	}
	return sidebarSizes[0].label
}
