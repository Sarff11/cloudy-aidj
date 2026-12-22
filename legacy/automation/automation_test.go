package automation

import (
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// say writes batches as their events' kinds, buttons and clicks.
func say(batches [][]platform.SurfaceEvent) string {
	names := map[platform.SurfaceEventKind]string{
		platform.PointerMove: "move", platform.PointerDown: "down", platform.PointerUp: "up", platform.PointerLeave: "leave",
		platform.PointerScroll: "scroll", platform.KeyPressed: "press", platform.KeyReleased: "release",
		platform.ModifiersChanged: "mods", platform.TextInput: "text", platform.AccessAction: "act",
	}
	var out []string
	for _, batch := range batches {
		var b []string
		for _, ev := range batch {
			s := names[ev.Kind]
			if ev.Kind == platform.PointerDown || ev.Kind == platform.PointerUp {
				s += string(rune('0'+ev.Button)) + string(rune('0'+ev.Clicks))
			}
			b = append(b, s)
		}
		out = append(out, strings.Join(b, " "))
	}
	return strings.Join(out, " | ")
}

func TestPlan(t *testing.T) {
	button := &platform.AccessNode{ID: 7, Bounds: platform.RectF{X: 10, Y: 20, W: 40, H: 20}, Actions: platform.ActionPress}
	away := &platform.AccessNode{ID: 8, Bounds: platform.RectF{X: 10, Y: 20, W: 40, H: 20}, States: platform.AccessOffscreen}
	at := &Point{X: 5, Y: 6}
	path := []Point{{X: 50, Y: 80}, {X: 50, Y: 60}, {X: 45, Y: 30}}
	for _, c := range []struct {
		name  string
		in    Input
		node  *platform.AccessNode
		title bool // the point moves the window
		want  string
		err   string
	}{
		{name: "click", in: Input{Action: "click", Point: at}, want: "move | down01 | up01"},
		{name: "click an element", in: Input{Action: "click"}, node: button, want: "move | down01 | up01"},
		{name: "right click", in: Input{Action: "right_click", Point: at}, want: "move | down11 | up11"},
		{name: "double click", in: Input{Action: "double_click", Point: at}, want: "move | down01 | up01 | down02 | up02"},
		{name: "drag", in: Input{Action: "drag", Path: path}, want: "move | down01 | move | move | up01"},
		{name: "tap", in: Input{Action: "tap", Point: at}, want: "down01 | up01 leave"},
		{name: "long press", in: Input{Action: "long_press", Point: at}, want: "down11 | up11 leave"},
		{name: "swipe", in: Input{Action: "swipe", Path: path}, want: "scroll | scroll | leave"},
		{name: "swipe a title bar", in: Input{Action: "swipe", Path: path}, title: true, want: "move | down01 | move | move | up01"},
		{name: "scroll", in: Input{Action: "scroll", Point: at, DY: 30}, want: "move scroll"},
		{name: "key", in: Input{Action: "key", Key: "escape"}, want: "press release mods"},
		{name: "type", in: Input{Action: "type", Text: "你好"}, want: "text"},
		{name: "activate", in: Input{Action: "activate"}, node: button, want: "act"},
		{name: "an action it lacks", in: Input{Action: "expand"}, node: button, err: "unavailable"},
		{name: "outside", in: Input{Action: "click", Point: &Point{X: 100, Y: 6}}, err: "outside"},
		{name: "offscreen", in: Input{Action: "click"}, node: away, err: "offscreen"},
		{name: "both", in: Input{Action: "click", Point: at}, node: button, err: "either"},
		{name: "a path out", in: Input{Action: "swipe", Path: []Point{{X: 1, Y: 1}, {X: 1, Y: 200}}}, err: "leaves"},
		{name: "no scroll", in: Input{Action: "scroll", Point: at}, err: "nonzero"},
		{name: "not a number", in: Input{Action: "scroll", Point: at, DX: math.NaN()}, err: "nonzero"},
		{name: "an unknown key", in: Input{Action: "key", Key: "hyper"}, err: "unsupported key"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := plan(c.in, c.node, 100, 100, func(Point) bool { return c.title })
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("error %v, want one with %q", err, c.err)
				}
				return
			}
			if err != nil || say(got) != c.want {
				t.Fatalf("%q, %v; want %q", say(got), err, c.want)
			}
		})
	}
}

// The content follows a finger, by all it moved.
func TestSwipeFollowsTheFinger(t *testing.T) {
	batches, err := plan(Input{Action: "swipe", Path: []Point{{X: 50, Y: 80}, {X: 50, Y: 60}, {X: 45, Y: 30}}}, nil, 100, 100, func(Point) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	var dx, dy float64
	for _, batch := range batches {
		for _, ev := range batch {
			dx, dy = dx+ev.DX, dy+ev.DY
		}
	}
	if dx != 5 || dy != 50 {
		t.Errorf("scrolled by %v, %v, want 5, 50", dx, dy)
	}
}

func TestParseKey(t *testing.T) {
	key, mods, err := parseKey("F5", []string{"Ctrl", "shift"})
	if err != nil || key != platform.KeyF1+4 || mods != platform.ModCtrl|platform.ModShift {
		t.Errorf("parseKey = %v, %v, %v", key, mods, err)
	}
	if _, _, err := parseKey("a", []string{"hyper"}); err == nil {
		t.Error("took a modifier there is not")
	}
}

// A password never leaves the window.
func TestDescribeHidesPasswords(t *testing.T) {
	n := describe(&platform.AccessNode{ID: 3, Label: "密码", Value: "secret", States: platform.AccessPassword, Actions: platform.ActionFocus | platform.ActionSetValue})
	if n.Value != "" || n.ID != "3" || !reflect.DeepEqual(n.Actions, []string{"focus", "set_value"}) {
		t.Errorf("describe = %+v", n)
	}
}
