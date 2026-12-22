package automation

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
)

// contents are the windows whose content is of the framework's own ui, which
// hands them over as they attach. Main thread only.
var contents = map[*mygo.Window]*content{}

func init() {
	surface.Automate = func(conn *surface.Conn, c surface.Automated) {
		w, ok := conn.Window.(*mygo.Window)
		if !ok {
			return
		}
		contents[w] = &content{w, conn, c}
		w.OnClosed(func() { delete(contents, w) })
	}
}

// content is the target of a window of the framework's own ui.
type content struct {
	w    *mygo.Window
	conn *surface.Conn
	ui   surface.Automated
}

func (c *content) Tree() *platform.AccessTree {
	tree, _ := c.ui.AutomationTree()
	return tree
}

func (c *content) Event(ev platform.SurfaceEvent) bool { return c.conn.Event(ev) }

func (c *content) Frame() { c.ui.Settle() }

func (c *content) Size() (width, height float32) {
	w, h := c.w.ContentSize()
	return float32(w), float32(h)
}
