// Package automation drives an app's windows as a person would, for tools that operate an app on its user's behalf (an MCP
// server, a test script): it reads the controls assistive technology sees,
// and sends pointer, key and text input through the same handler as the
// system's. It works on windows out of sight too, hidden or minimized,
// drawing the frames input needs itself, and moves no real pointer. It is
// the app's to offer: nothing reaches a window but through the app calling
// Do. It drives windows of both engines: legacy/ui's, and those of the
// framework's own ui, in builds that keep its inspector (MYGO_INSPECTOR=1 for
// mygo build), for which the framework's plugins/automation is the like over
// a protocol of its own.
package automation

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/legacy/ui"
)

// Point is a point in a window's content, in DIPs.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Input is what Do does: "inspect" reads the controls; "click",
// "double_click", "right_click", "move", "drag", "scroll", "key" and "type"
// send input; "tap", "long_press" and "swipe" (along Path) are a finger on a
// touchscreen, as the window's gesture takes it; an action a control lists
// ("activate", "focus", "increment", "decrement", "set_value",
// "scroll_into_view", "expand", "collapse") performs it on Element.
type Input struct {
	Action  string   `json:"action"`
	Element string   `json:"element,omitempty"`
	Point   *Point   `json:"point,omitempty"`
	Path    []Point  `json:"path,omitempty"`
	DX      float64  `json:"dx,omitempty"`
	DY      float64  `json:"dy,omitempty"`
	Key     string   `json:"key,omitempty"`
	Mods    []string `json:"mods,omitempty"`
	Text    string   `json:"text,omitempty"`
}

// Node is a control of the window, as assistive technology sees it. Bounds
// are X, Y, width and height in content DIPs.
type Node struct {
	ID          string     `json:"id"`
	Parent      int        `json:"parent"`
	Role        string     `json:"role"`
	Label       string     `json:"label,omitempty"`
	Value       string     `json:"value,omitempty"`
	Description string     `json:"description,omitempty"`
	Bounds      [4]float64 `json:"bounds"`
	Disabled    bool       `json:"disabled,omitempty"`
	Offscreen   bool       `json:"offscreen,omitempty"`
	Selected    bool       `json:"selected,omitempty"`
	Checked     bool       `json:"checked,omitempty"`
	Actions     []string   `json:"actions,omitempty"`
}

// Result is what Do found or did.
type Result struct {
	Title  string `json:"title"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Focus  string `json:"focus,omitempty"`
	Nodes  []Node `json:"nodes,omitempty"`
	// Pointer is where the input left the pointer, in content DIPs, for
	// input that moved it.
	Pointer *Point `json:"pointer,omitempty"`
	// Background is set when the window was hidden or minimized: the input
	// reached it all the same, and frames were drawn for it.
	Background bool `json:"background,omitempty"`
}

var roles = []string{
	"group", "text", "button", "link", "checkbox", "radio", "switch", "slider", "progress",
	"text_field", "image", "list", "scroll", "dialog", "popup", "tooltip", "popup_button",
	"tab_list", "tab", "splitter", "status", "table", "row", "cell", "column_header", "tree",
	"tree_item", "list_item", "menu_button", "toolbar", "radio_group", "toggle_button",
	"combo_box", "disclosure", "meter", "stepper", "color_well", "alert_dialog", "menu",
	"menu_bar", "menu_item", "menu_checkbox", "menu_radio", "heading",
}

var actions = []struct {
	name string
	flag platform.AccessActions
	kind platform.AccessActionKind
}{
	{"activate", platform.ActionPress, platform.AccessPress},
	{"focus", platform.ActionFocus, platform.AccessFocus},
	{"increment", platform.ActionIncrement, platform.AccessIncrement},
	{"decrement", platform.ActionDecrement, platform.AccessDecrement},
	{"set_value", platform.ActionSetValue, platform.AccessSetValue},
	{"scroll_into_view", platform.ActionScrollIntoView, platform.AccessScrollIntoView},
	{"expand", platform.ActionExpand, platform.AccessExpand},
	{"collapse", platform.ActionExpand, platform.AccessCollapse},
}

// frameGap is how long input waits between batches: two frames at 60 Hz, so
// at least one frame is drawn between them.
const frameGap = 40 * time.Millisecond

var errNoContent = errors.New("window has no attached MyGo content")

// Do sends input through the same content handler as native input, or reads
// the window's controls (see Input). Coordinates are DIPs relative to the
// window's content.
//
// Pointer presses, moves and releases go in batches a few frames apart, as a
// hand's do: content that reacts to a press held over a frame, such as a
// slider that seeks once let go, sees each of them. Call it off the main
// thread, which draws those frames meanwhile.
//
// A window hidden or minimized takes input too: it keeps its size while
// minimized, and a frame is drawn after each batch, as none would come from
// the display.
func Do(w *mygo.Window, in Input) (result Result, err error) {
	var batches [][]platform.SurfaceEvent
	var content target
	err = errNoContent
	mygo.RunOnMain(func() {
		c, ok := contentOf(w)
		if !ok {
			return
		}
		content = c
		result, batches, err = prepare(w, c, in)
	})
	if err != nil {
		return
	}
	for i, batch := range batches {
		if i > 0 {
			time.Sleep(frameGap)
		}
		gone := true
		mygo.RunOnMain(func() {
			if c, ok := contentOf(w); !ok || !same(c, content) {
				return
			}
			gone = false
			for _, ev := range batch {
				content.Event(ev)
				if c, ok := contentOf(w); !ok || !same(c, content) {
					gone = true // the input closed the window
					return
				}
			}
			w.Invalidate()
			if result.Background {
				content.Frame()
			}
		})
		if gone {
			break
		}
	}
	return
}

// Capture returns the window's content as PNG, as CapturePage does, drawing
// a frame first when the window is out of sight.
func Capture(w *mygo.Window) ([]byte, error) {
	mygo.RunOnMain(func() {
		if c, ok := contentOf(w); ok && background(w) {
			c.Size() // which it keeps while minimized
			c.Frame()
		}
	})
	return w.CapturePage()
}

// Size returns the size of the window's content in DIPs.
func Size(w *mygo.Window) (width, height int) {
	mygo.RunOnMain(func() {
		if c, ok := contentOf(w); ok {
			width, height = size(c)
		}
	})
	return
}

// target is a window's content. Its methods run on the main thread.
type target interface {
	// Tree is the elements of the last frame as assistive technology reads
	// them, in the window's DIPs.
	Tree() *platform.AccessTree
	// Event gives the content an event as the window would.
	Event(platform.SurfaceEvent) bool
	// Frame draws the frame a window out of sight holds.
	Frame()
	// Size is the content's size in DIPs, which it keeps while minimized.
	Size() (width, height float32)
}

func contentOf(w *mygo.Window) (target, bool) {
	if w == nil || w.IsDestroyed() {
		return nil, false
	}
	if c, ok := ui.AutomatedContent(w); ok {
		return c, true
	}
	c, ok := contents[w]
	return c, ok
}

// same reports whether both are one content, and it still shows.
func same(a, b target) bool {
	if x, ok := a.(ui.Automated); ok {
		y, ok := b.(ui.Automated)
		return ok && x.Same(y)
	}
	return a == b
}

func size(c target) (width, height int) {
	x, y := c.Size()
	return int(math.Ceil(float64(x))), int(math.Ceil(float64(y)))
}

// background reports whether the window is out of sight.
func background(w *mygo.Window) bool { return w.IsMinimized() || !w.IsVisible() }

func prepare(w *mygo.Window, c target, in Input) (Result, [][]platform.SurfaceEvent, error) {
	out := background(w)
	width, height := size(c)
	if out {
		// What the window shows now, laid out at its own size.
		c.Frame()
	}
	result := Result{Title: w.Title(), Width: width, Height: height, Background: out}
	if in.Action == "inspect" {
		tree := c.Tree()
		result.Nodes = make([]Node, 0, len(tree.Nodes))
		if tree.Focus != 0 {
			result.Focus = strconv.FormatUint(tree.Focus, 10)
		}
		for i := range tree.Nodes {
			result.Nodes = append(result.Nodes, describe(&tree.Nodes[i]))
		}
		return result, nil, nil
	}
	var node *platform.AccessNode
	if in.Element != "" {
		id, err := strconv.ParseUint(in.Element, 10, 64)
		if err != nil || id == 0 {
			return result, nil, errors.New("element must be an ID returned by inspect")
		}
		tree := c.Tree()
		for i := range tree.Nodes {
			if tree.Nodes[i].ID == id {
				node = &tree.Nodes[i]
				break
			}
		}
		if node == nil || node.States&platform.AccessDisabled != 0 {
			return result, nil, errors.New("element is missing or disabled; inspect the current window")
		}
	}
	// A finger that lands where the window moves, as on a title bar the
	// content draws, is left to the system's mouse.
	leaves := func(p Point) bool {
		return c.Event(platform.SurfaceEvent{Kind: platform.DragRegionAt, X: p.X, Y: p.Y})
	}
	batches, err := plan(in, node, width, height, leaves)
	if err != nil {
		return result, nil, err
	}
	for _, batch := range batches {
		for _, ev := range batch {
			switch ev.Kind {
			case platform.PointerMove, platform.PointerDown, platform.PointerUp, platform.PointerScroll:
				result.Pointer = &Point{X: ev.X, Y: ev.Y}
			}
		}
	}
	return result, batches, nil
}

// plan returns the events of in, a frame or more apart from batch to batch,
// on node when in names an element of a content of width×height.
func plan(in Input, node *platform.AccessNode, width, height int, leaves func(Point) bool) ([][]platform.SurfaceEvent, error) {
	var batches [][]platform.SurfaceEvent
	var events []platform.SurfaceEvent
	// flush ends a batch: what follows comes a frame or more later.
	flush := func() {
		if len(events) > 0 {
			batches = append(batches, events)
			events = nil
		}
	}
	point := in.Point
	if node != nil {
		if point != nil {
			return nil, errors.New("specify either element or point")
		}
		b := node.Bounds
		point = &Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	}
	valid := func(p *Point) bool {
		return p != nil && p.X >= 0 && p.Y >= 0 && p.X < float64(width) && p.Y < float64(height)
	}
	pointer := func(kind platform.SurfaceEventKind, p *Point, button, clicks int) {
		events = append(events, platform.SurfaceEvent{Kind: kind, X: p.X, Y: p.Y, Button: button, Clicks: clicks})
	}
	drag := func() {
		pointer(platform.PointerMove, &in.Path[0], 0, 0)
		flush()
		pointer(platform.PointerDown, &in.Path[0], 0, 1)
		for i := 1; i < len(in.Path); i++ {
			flush()
			pointer(platform.PointerMove, &in.Path[i], 0, 0)
		}
		flush()
		pointer(platform.PointerUp, &in.Path[len(in.Path)-1], 0, 1)
	}
	switch in.Action {
	case "click", "double_click", "right_click", "move", "scroll", "tap", "long_press":
		if !valid(point) || node != nil && node.States&platform.AccessOffscreen != 0 {
			return nil, errors.New("point is outside the window or the element is offscreen")
		}
	case "drag", "swipe":
		if len(in.Path) < 2 || len(in.Path) > 64 {
			return nil, fmt.Errorf("%s requires 2 to 64 content points", in.Action)
		}
		for i := range in.Path {
			if !valid(&in.Path[i]) {
				return nil, fmt.Errorf("%s path leaves the content window", in.Action)
			}
		}
	}
	switch in.Action {
	case "move":
		pointer(platform.PointerMove, point, 0, 0)
	case "scroll":
		if !finiteWithin(in.DX, 2400) || !finiteWithin(in.DY, 2400) || in.DX == 0 && in.DY == 0 {
			return nil, errors.New("use a nonzero dx or dy within 2400 DIPs")
		}
		pointer(platform.PointerMove, point, 0, 0)
		events = append(events, platform.SurfaceEvent{Kind: platform.PointerScroll, X: point.X, Y: point.Y, DX: in.DX, DY: in.DY})
	case "click", "double_click", "right_click":
		button, count := 0, 1
		if in.Action == "right_click" {
			button = 1
		}
		if in.Action == "double_click" {
			count = 2
		}
		pointer(platform.PointerMove, point, 0, 0)
		flush()
		for i := range count {
			pointer(platform.PointerDown, point, button, i+1)
			flush()
			pointer(platform.PointerUp, point, button, i+1)
			if i+1 < count {
				flush()
			}
		}
	case "drag":
		drag()
	case "tap", "long_press":
		// A finger's tap presses and releases as it lifts; one held
		// right-clicks. Nothing hovers once it is gone.
		button := 0
		if in.Action == "long_press" {
			button = 1
		}
		pointer(platform.PointerDown, point, button, 1)
		flush()
		pointer(platform.PointerUp, point, button, 1)
		events = append(events, platform.SurfaceEvent{Kind: platform.PointerLeave})
	case "swipe":
		if leaves(in.Path[0]) {
			drag()
			break
		}
		// The content follows the finger: the other way from a scroll
		// bar's thumb.
		at := in.Path[0]
		for _, p := range in.Path[1:] {
			events = append(events, platform.SurfaceEvent{Kind: platform.PointerScroll, X: at.X, Y: at.Y, DX: at.X - p.X, DY: at.Y - p.Y, Precise: true})
			flush()
			at = p
		}
		events = append(events, platform.SurfaceEvent{Kind: platform.PointerLeave})
	case "key":
		key, mods, err := parseKey(in.Key, in.Mods)
		if err != nil {
			return nil, err
		}
		events = append(events, platform.SurfaceEvent{Kind: platform.KeyPressed, Key: key, PhysicalKey: key, Mods: mods},
			platform.SurfaceEvent{Kind: platform.KeyReleased, Key: key, PhysicalKey: key, Mods: mods},
			platform.SurfaceEvent{Kind: platform.ModifiersChanged})
	case "type":
		if in.Text == "" || utf8.RuneCountInString(in.Text) > 4096 {
			return nil, errors.New("type requires 1 to 4096 characters")
		}
		events = append(events, platform.SurfaceEvent{Kind: platform.TextInput, Text: in.Text})
	default:
		for _, a := range actions {
			if a.name == in.Action && node != nil && node.Actions&a.flag != 0 {
				events = append(events, platform.SurfaceEvent{Kind: platform.AccessAction, ID: node.ID, Action: a.kind, Text: in.Text})
				break
			}
		}
		if len(events) == 0 {
			return nil, errors.New("unknown action or action unavailable for this element")
		}
	}
	flush()
	return batches, nil
}

func describe(n *platform.AccessNode) Node {
	value := n.Value
	if n.States&platform.AccessPassword != 0 {
		value = ""
	}
	role := "unknown"
	if int(n.Role) < len(roles) {
		role = roles[n.Role]
	}
	b := n.Bounds
	out := Node{
		ID: strconv.FormatUint(n.ID, 10), Parent: n.Parent, Role: role, Label: n.Label,
		Value: value, Description: n.Description, Bounds: [4]float64{b.X, b.Y, b.W, b.H},
		Disabled: n.States&platform.AccessDisabled != 0, Offscreen: n.States&platform.AccessOffscreen != 0,
		Selected: n.States&platform.AccessSelected != 0, Checked: n.States&platform.AccessChecked != 0,
	}
	for _, a := range actions {
		if n.Actions&a.flag != 0 {
			out.Actions = append(out.Actions, a.name)
		}
	}
	return out
}

func finiteWithin(v, limit float64) bool { return !math.IsNaN(v) && math.Abs(v) <= limit }

var keyNames = map[string]platform.Key{
	"enter": platform.KeyEnter, "escape": platform.KeyEscape, "tab": platform.KeyTab, "space": platform.KeySpace,
	"backspace": platform.KeyBackspace, "delete": platform.KeyDelete, "insert": platform.KeyInsert,
	"home": platform.KeyHome, "end": platform.KeyEnd, "pageup": platform.KeyPageUp, "pagedown": platform.KeyPageDown,
	"left": platform.KeyLeft, "right": platform.KeyRight, "up": platform.KeyUp, "down": platform.KeyDown,
	"context_menu": platform.KeyContextMenu,
}

func parseKey(name string, modifiers []string) (platform.Key, platform.Modifiers, error) {
	name = strings.ToLower(name)
	key := keyNames[name]
	switch {
	case len(name) == 1:
		key = platform.KeyForRune(rune(name[0]))
	case strings.HasPrefix(name, "f"):
		if n, err := strconv.Atoi(name[1:]); err == nil && n >= 1 && n <= 12 {
			key = platform.KeyF1 + platform.Key(n-1)
		}
	}
	if key == platform.KeyUnknown {
		return key, 0, fmt.Errorf("unsupported key %q", name)
	}
	var mods platform.Modifiers
	for _, mod := range modifiers {
		switch strings.ToLower(mod) {
		case "ctrl":
			mods |= platform.ModCtrl
		case "shift":
			mods |= platform.ModShift
		case "alt":
			mods |= platform.ModAlt
		case "super":
			mods |= platform.ModSuper
		default:
			return key, 0, fmt.Errorf("unsupported modifier %q", mod)
		}
	}
	return key, mods, nil
}
