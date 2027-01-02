package app

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// A hover's colors take motionHover, never a time of their own.
func TestHoversTakeTheSet(t *testing.T) {
	own := regexp.MustCompile(`ui\.Transition\{Colors: true, Animation: ui\.Animation\{Duration: 1[24]0 \* time\.Millisecond`)
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		for _, m := range own.FindAllString(string(b), -1) {
			t.Errorf("%s: %s takes a time of its own", f, m)
		}
	}
}

// A pane grows from what opened it to where it opens; with nothing noted,
// from a little of itself round its middle; lite, it is where it opens.
func TestGrowPane(t *testing.T) {
	from := ui.Rect{X: 900, Y: 700, W: 32, H: 32}
	full := ui.Rect{X: 500, Y: 100, W: 400, H: 560}
	// open opens a pane noted to grow from r, and returns it.
	open := func(motion int, r ui.Rect) (*ui.Tester, ui.Element) {
		a := newTestApp()
		a.motion = motion
		on := false
		var shape ui.Element
		tt := ui.NewTester(func() {
			a.liveHere()
			a.growing("t", func() bool { return on }, growOpen, func(g *grown) {
				ui.Overlay(func() {
					shape = a.growPane(g, growSpec{full: func() ui.Rect { return full }, radius: 20}, func(body ui.Element) {
						ui.Box().Style(style.Width(style.Fill), style.Height(full.H), style.Shrink(0), style.Background(style.RGB(255, 0, 0)))
					})
				})
			})
		}, 1200, 800)
		a.growFromRect("t", r, 14)
		on = true
		a.redraw()
		tt.Frame()
		return tt, shape
	}
	tt, shape := open(motionFull, from)
	if r := shape.Bounds(); abs(r.X-from.X) > 2 || abs(r.W-from.W) > 2 {
		t.Errorf("at first it is %v, not the button %v", r, from)
	}
	tt.Advance(time.Second)
	if r := shape.Bounds(); abs(r.X-full.X) > 1 || abs(r.W-full.W) > 1 || abs(r.H-full.H) > 1 {
		t.Errorf("open it is %v, not at %v", r, full)
	}
	// Open, its corners are rounded by 20: 5 in from the corner is outside
	// them, 10 in is inside.
	img := tt.Image()
	red := func(in float32) bool {
		k := float32(img.Bounds().Dx()) / 1200
		p := img.RGBAAt(int((full.X+in)*k), int((full.Y+in)*k))
		return p.R > 220 && p.G < 40
	}
	if red(5) || !red(10) {
		t.Errorf("open, its corners are not rounded by 20: %v at 5 in, %v at 10", red(5), red(10))
	}
	_, shape = open(motionFull, ui.Rect{})
	if r := shape.Bounds(); abs(r.W-full.W*0.86) > 3 || abs(r.X+r.W/2-(full.X+full.W/2)) > 2 {
		t.Errorf("from nothing it starts at %v, not 0.86 of itself round its middle", r)
	}
	_, shape = open(motionLite, from)
	if r := shape.Bounds(); abs(r.X-full.X) > 1 || abs(r.W-full.W) > 1 {
		t.Errorf("lite, it grows from %v rather than show where it opens", r)
	}
}

// A press on a pane, between its controls, stays on it: what is under it
// must not take it, unseen.
func TestPanesTakeThePresses(t *testing.T) {
	full := ui.Rect{X: 100, Y: 100, W: 300, H: 200}
	for name, build := range map[string]func(a *app){
		"a pane": func(a *app) {
			a.pane(ui.Box(), 20, false).Style(at(just(full)))
		},
		"a grown pane": func(a *app) {
			ui.Overlay(func() {
				a.growPane(&grown{growKeep: &growKeep{}, k: ui.NewAnimated(1, ui.Animation{}), open: just(true)}, growSpec{full: just(full), solid: true}, func(ui.Element) {})
			})
		},
	} {
		a := newTestApp()
		under := 0
		tt := ui.NewTester(func() {
			a.liveHere()
			ui.ButtonBase().Style(at(just(ui.Rect{W: 500, H: 400}))).OnClick(func() { under++ })
			build(a)
		}, 500, 400)
		tt.Frame()
		tt.ClickAt(ui.Point{X: 250, Y: 200})
		if under != 0 {
			t.Errorf("a press on %s reached what is under it", name)
		}
		tt.ClickAt(ui.Point{X: 20, Y: 20})
		if under != 1 {
			t.Errorf("a press beside %s did not reach what is under it", name)
		}
	}
}

// A dialog flies out of what opened it only when that was noted as it
// opened: not out of a control used long before.
func TestGrowSourceIsFresh(t *testing.T) {
	a := newTestApp()
	a.growFromRect("settings", ui.Rect{X: 1, Y: 2, W: 30, H: 30}, 14)
	if !a.growSource("settings").use {
		t.Fatal("opened just after its gear, it does not fly from it")
	}
	a.growKeep("settings").at = time.Now().Add(-2 * growFresh)
	if a.growSource("settings").use {
		t.Error("opened by a shortcut, it flew from the gear clicked long before")
	}
}

// The menu grows out of the button that opened it, takes no press while it
// still sits over that button, and goes back into it as it closes.
func TestMenuGrowsOutOfItsButton(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "宝船", Duration: 200000})})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	more, _ := tt.Find("更多")
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.menu.open {
		t.Fatal("the dots did not open the menu")
	}
	if f := a.growKeep("menu").from; abs(f.X-more.X) > 1 || abs(f.Y-more.Y) > 1 || abs(f.W-more.W) > 1 {
		t.Errorf("the menu grows from %v, not its button %v", f, more)
	}
	settle(tt)
	tt.ClickAt(ui.Point{X: 5, Y: 5})
	tt.Frame()
	if a.menu.open {
		t.Fatal("a press outside left it open")
	}
	if !tt.HasText("复制歌名") {
		t.Error("closing, the menu went at once rather than back into its button")
	}
	tt.Advance(time.Second)
	tt.Frame()
	if tt.HasText("复制歌名") {
		t.Error("the menu stayed after it closed")
	}
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// The settings fly out of the gear that opened them.
func TestSettingsFlyFromTheGear(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	// Before the settings, which go by the gear's name too.
	gear, _ := tt.Find("设置")
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settingsView.open {
		t.Fatal("the gear did not open the settings")
	}
	g := a.growKeep("settings")
	if !g.use || abs(g.from.X-gear.X) > 1 || abs(g.from.Y-gear.Y) > 1 {
		t.Errorf("the settings fly from %v (%v), not the gear at %v", g.from, g.use, gear)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("外观") && !tt.HasText("通用") {
		t.Errorf("the settings did not come in: %q", tt.Texts())
	}
}

// What comes in after its first frame starts out of sight, and shows once
// the frames after have moved it in; one there before shows at once.
func TestEnterAfterPaint(t *testing.T) {
	a := newTestApp()
	a.motion = motionFull
	tt := ui.NewTester(func() {
		a.liveHere()
		box := ui.Box().Key("in").Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0)))
		a.enters(box, came{y: 6, fade: true}, motionPush)
	}, 200, 200)
	tt.Frame()
	if px := tt.Image().RGBAAt(50, 50); px.G < 200 {
		t.Errorf("its first frame shows it at %v, not out of sight", px)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if px := tt.Image().RGBAAt(50, 50); px.R < 240 || px.G > 20 {
		t.Errorf("after a second it shows at %v, not in", px)
	}
}

// Content fades in over a skeleton only where the page showed one.
func TestLoadedInFollowsTheSkeleton(t *testing.T) {
	a := newTestApp()
	a.motion = motionFull
	a.route = route{page: pagePlaylist, ref: neteaseRef(1)}
	shown := false
	a.sawSkeleton()
	tt := ui.NewTester(func() {
		a.liveHere()
		when(func() bool { return shown }, func() {
			box := ui.Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0)))
			a.loadedIn(box, 0)
		})
	}, 200, 200)
	tt.Frame()
	shown = true
	a.redraw()
	tt.Frame()
	if px := tt.Image().RGBAAt(50, 50); px.G < 200 {
		t.Errorf("after a skeleton, the content shows at once: %v", px)
	}
	a.route = route{page: pagePlaylist, ref: neteaseRef(2)}
	tt2 := ui.NewTester(func() {
		a.liveHere()
		box := ui.Box().Key("head").Style(style.Width(100), style.Height(100), style.Background(style.RGB(255, 0, 0)))
		a.loadedIn(box, 0)
	}, 200, 200)
	tt2.Frame()
	if px := tt2.Image().RGBAAt(50, 50); px.G > 20 {
		t.Errorf("with no skeleton before, the content faded in: %v", px)
	}
}

// Its menu open, a row keeps its hover: only the row it was opened for.
func TestMenuHeld(t *testing.T) {
	a := newTestApp()
	var row, other ui.Element
	tt := ui.NewTester(func() {
		row = ui.Box().Style(style.Width(100), style.Height(40))
		other = ui.Box().Style(style.Width(100), style.Height(40))
	}, 200, 200)
	tt.Frame()
	a.menu = paneMenu{open: true, source: row}
	if !a.menuHeld(row) || a.menuHeld(other) {
		t.Errorf("held: the row %v, the other %v", a.menuHeld(row), a.menuHeld(other))
	}
	a.menu.open = false
	if a.menuHeld(row) {
		t.Error("the row kept its hover as the menu closed")
	}
}

// Held, a switch's knob is wider, toward where it would go, and its far
// side stays where it was.
func TestSwitchKnobStretches(t *testing.T) {
	r := ui.Rect{X: 0, Y: 0, W: 44, H: 26}
	off, offHeld := switchKnob(r, 2, 0, 0), switchKnob(r, 2, 0, switchStretch)
	if offHeld.W != off.W+switchStretch || offHeld.X != off.X {
		t.Errorf("off and held, the knob is %v, not %v stretched to the right", offHeld, off)
	}
	on, onHeld := switchKnob(r, 2, 1, 0), switchKnob(r, 2, 1, switchStretch)
	if onHeld.W != on.W+switchStretch || onHeld.X+onHeld.W != on.X+on.W {
		t.Errorf("on and held, the knob is %v, not %v stretched to the left", onHeld, on)
	}
}

// A dialog opened from a menu's row, a chip or a settings button, which
// note no source of their own, flies out of the control clicked just
// before; not out of one clicked long before.
func TestDialogFliesFromWhatWasPressed(t *testing.T) {
	a := newTestApp()
	a.mk.pressed = growKeep{from: ui.Rect{X: 10, Y: 20, W: 200, H: 38}, radius: 14, at: time.Now()}
	if g := a.growSource("playlist-name"); !g.use || g.from.X != 10 || g.from.W != 200 {
		t.Errorf("opened from a menu's row, it flies from %v (%v)", g.from, g.use)
	}
	a.mk.pressed.at = time.Now().Add(-2 * pressFresh)
	a.growKeep("playlist-name").at = time.Now().Add(-2 * growFresh)
	if a.growSource("playlist-name").use {
		t.Error("opened later, it flew from the row clicked before")
	}
}

// A dialog that builds nothing while closed, as the shortcut editor did,
// comes in again each time it opens, not only the first.
func TestDialogOpensAgainWithMotion(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	for round := range 3 {
		a.growFromRect("effects", ui.Rect{X: 900, Y: 400, W: 60, H: 30}, 14)
		a.openEffects()
		a.redraw()
		tt.Frame()
		g := a.growKeep("effects")
		if g.opens != round+1 || !g.use {
			t.Fatalf("round %d: it opens at once rather than fly (seen opening %d times, from its button %v)", round, g.opens, g.use)
		}
		tt.Advance(time.Second)
		tt.Frame()
		a.effects.open = false
		a.redraw()
		tt.Frame()
		if !tt.HasText("音效") {
			t.Errorf("round %d: closing, it went at once rather than fly back", round)
		}
		tt.Advance(time.Second)
		tt.Frame()
	}
}

// selectApp is the select of the quality alone in a small window, its
// column placed by st.
func selectApp(chosen *string, st ...style.Attr) (*app, *ui.Tester) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.motion = a.motionLevel()
	options := []string{"标准", "较高", "极高", "无损"}
	tt := ui.NewTester(func() {
		a.liveHere()
		a.pal = paletteFor(ui.Untrack(ui.Current().Theme))
		ui.Column().Style(style.Width(400), style.Height(400)).Style(st...).Children(func() {
			a.valueSelect(choice{label: "音质", at: func() string { return *chosen }, options: func() []string { return options }, pick: func(v string) { *chosen = v }})
		})
	}, 400, 400)
	return a, tt
}

// A select near the foot of the window, with room under it for a part of
// its list, shows its list over its button as it grows, not under it first, and its list goes back into the button as
// it closes rather than at once.
func TestSelectGrowsWhereItShowsAndGoesBack(t *testing.T) {
	chosen := "标准"
	_, tt := selectApp(&chosen, style.Justify(style.End), style.Padding(10, 10, 90, 10))
	tt.Frame()
	button, _ := tt.Find("音质")
	if err := tt.Click("音质"); err != nil {
		t.Fatal(err)
	}
	for i := range 12 {
		tt.Advance(16 * time.Millisecond)
		if last, ok := tt.Find("无损"); ok && last.Y+last.H > button.Y+1 {
			t.Fatalf("frame %d: the list's last option is at %v, under or over its button %v, rather than above it", i, last, button)
		}
	}
	settle(tt)
	last, _ := tt.Find("无损")
	if err := tt.Click("极高"); err != nil {
		t.Fatal(err)
	}
	if chosen != "极高" {
		t.Fatalf("chose %q", chosen)
	}
	if !tt.HasText("无损") {
		t.Error("closing, the list went at once rather than back into its button")
	}
	tt.ClickAt(last.Center())
	if chosen != "极高" {
		t.Error("going, the list still takes the pointer")
	}
	tt.Advance(time.Second)
	if tt.HasText("无损") {
		t.Error("the list stayed after it closed")
	}
}

// Adjacent selects in the settings (long and short lists side by side) open
// consistently downward whenever reasonable room exists below them, clamping
// their scrollable height instead of flipping up unevenly.
func TestSettingsSelectsOpenDownwardUniformly(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.motion = motionOff
	longOpts := []string{"80%", "90%", "100%", "110%", "120%", "130%", "140%", "150%", "160%", "170%", "180%", "190%", "200%"}
	shortOpts := []string{"中文", "英文", "日文"}
	fontOpts := []string{"默认", "字体一", "字体二", "字体三", "字体四", "字体五", "字体六", "更多字体"}
	z, lang, uiFont := "100%", "中文", "默认"
	tt := ui.NewTester(func() {
		a.liveHere()
		a.pal = paletteFor(ui.Untrack(ui.Current().Theme))
		ui.Column().Style(style.Width(500), style.Height(760), style.Padding(260, 20, 20, 20), style.Gap(16)).Children(func() {
			a.valueSelect(choice{label: "界面缩放", at: func() string { return z }, options: func() []string { return longOpts }, pick: func(v string) { z = v }})
			a.valueSelect(choice{label: "字体语言", at: func() string { return lang }, options: func() []string { return shortOpts }, pick: func(v string) { lang = v }})
			a.valueSelect(choice{label: "界面字体", at: func() string { return uiFont }, options: func() []string { return fontOpts }, pick: func(v string) { uiFont = v }})
		})
	}, 500, 760)
	tt.Frame()
	cases := []struct {
		label, first string
	}{
		{"界面缩放", "80%"},
		{"字体语言", "英文"},
		{"界面字体", "字体一"},
	}
	for _, c := range cases {
		btn, ok := tt.Find(c.label)
		if !ok {
			t.Fatalf("missing select %q", c.label)
		}
		if err := tt.Click(c.label); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		tt.Frame()
		item, ok := tt.Find(c.first)
		if !ok {
			t.Fatalf("%q did not open option %q", c.label, c.first)
		}
		if item.Y < btn.Y+btn.H {
			t.Errorf("%q opened upward (option at %+v, button at %+v), want consistent downward", c.label, item, btn)
		}
		// Close before opening the next one.
		tt.Key(0, ui.KeyEscape)
		tt.Advance(time.Second)
		tt.Frame()
	}

	// Near the bottom edge, adjacent long and short selects must also agree
	// (both opening upward instead of alternating up/down by option count).
	b := newTestApp()
	b.settings = defaultSettings()
	b.motion = motionOff
	ttBottom := ui.NewTester(func() {
		b.liveHere()
		ui.Column().Style(style.Grow(1), style.Justify(style.End), style.Padding(24), style.Gap(12)).Children(func() {
			b.valueSelect(choice{label: "界面缩放", at: func() string { return z }, options: func() []string { return longOpts }, pick: func(v string) { z = v }})
			b.valueSelect(choice{label: "字体语言", at: func() string { return lang }, options: func() []string { return shortOpts }, pick: func(v string) { lang = v }})
			b.valueSelect(choice{label: "界面字体", at: func() string { return uiFont }, options: func() []string { return fontOpts }, pick: func(v string) { uiFont = v }})
		})
	}, 600, 640)
	ttBottom.Frame()
	for _, c := range cases {
		btn, ok := ttBottom.Find(c.label)
		if !ok {
			t.Fatalf("bottom missing select %q", c.label)
		}
		if err := ttBottom.Click(c.label); err != nil {
			t.Fatal(err)
		}
		ttBottom.Advance(time.Second)
		ttBottom.Frame()
		item, ok := ttBottom.Find(c.first)
		if !ok {
			t.Fatalf("bottom %q did not open option %q", c.label, c.first)
		}
		if item.Y+item.H > btn.Y {
			t.Errorf("bottom %q opened downward (option at %+v, button at %+v), want consistent upward near bottom edge", c.label, item, btn)
		}
		ttBottom.Key(0, ui.KeyEscape)
		ttBottom.Advance(time.Second)
		ttBottom.Frame()
	}
}

// With NM_FRAMES set, renders adjacent settings selects closed and open in both
// themes to visually verify uniform downward chevrons and drop-down direction.
func TestSettingsSelectsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.motion = motionOff
		a.settingsView.tab = settingsAppearance
		tt := ui.NewTester(func() {
			a.liveHere()
			c := ui.Current()
			a.pal = paletteFor(c.Theme())
			a.settingsBody()
		}, 900, 760)
		tt.SetDark(dark)
		tt.Frame()
		tt.Frame()
		// Scroll down to bring the 文字 card into the upper-middle of the viewport.
		for range 12 {
			tt.Scroll(ui.Point{X: 450, Y: 380}, 0, 200)
			tt.Frame()
		}
		theme := "light"
		if dark {
			theme = "dark"
		}
		save := func(name string) {
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, tt.Image())
			f.Close()
		}
		save("selects-closed-" + theme + ".png")
		if err := tt.Click("界面缩放"); err == nil {
			tt.Advance(time.Second)
			tt.Frame()
			save("selects-open-" + theme + ".png")
		}
	}
}

// The calendar's row in the settings opens its drawer wherever it is
// clicked, not only on its chevron.
func TestSettingsRowOpensAsAWhole(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 1200, 800)
	a.openSettings()
	a.settingsView.query = "台历"
	a.redraw()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	name, ok := tt.Find("台历内容")
	if !ok {
		t.Fatal("no row of the calendar")
	}
	tt.ClickAt(ui.Point{X: name.X + 4, Y: name.Y + name.H/2})
	tt.Frame()
	if !a.deckDrawer {
		t.Fatal("a click on its name did not open the drawer")
	}
	if _, ok := tt.Find("收起台历内容"); !ok {
		t.Error("open, the row is not called 收起台历内容")
	}
}

// A highlight rises into a lens as it goes to another option, and is down
// again once there: no lens over a highlight at rest.
func TestLensLandsWithTheHighlight(t *testing.T) {
	var target *ui.Signal[float32]
	var lift func() float32
	tt := ui.NewTester(func() {
		target = ui.NewSignal(float32(0))
		pos := ui.AnimateTo(target.Get, lensSlide)
		lift = lensLift(pos, target.Get, func() bool { return false })
		ui.Box().Style(style.Width(100), style.Height(34), ui.LivePose(func() style.Transform { return style.Transform{Y: pos.Get() * 35} }),
			ui.LiveOpacity(func() float32 { return 1 - lift() }))
	}, 400, 400)
	tt.Frame()
	if lift() > 0.01 {
		t.Fatal("at rest, the highlight is a lens")
	}
	target.Set(2)
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	if lift() <= 0.01 {
		t.Error("on its way to another option, the highlight is no lens")
	}
	tt.Advance(time.Second)
	if lift() > 0.01 {
		t.Error("landed, the highlight is still a lens")
	}
}

// In the select itself, the highlight landed on another option is no lens:
// the row under it shows as before. Held there, it rises into one, larger
// than its row, which shows over the row under.
func TestSelectLensLandsWithTheHighlight(t *testing.T) {
	chosen := "标准"
	_, tt := selectApp(&chosen, style.Padding(10))
	tt.Frame()
	if err := tt.Click("音质"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	row, _ := tt.Find("较高")
	// under is the top of the row below, past where a highlight reaches.
	under := func() (out []byte) {
		img := tt.Image()
		k := float32(img.Bounds().Dx()) / 400
		for y := int((row.Y + row.H + 2) * k); y < int((row.Y+row.H+4)*k); y++ {
			p := img.RGBAAt(int((row.X+row.W/2)*k), y)
			out = append(out, p.R, p.G, p.B)
		}
		return out
	}
	rest := under()
	tt.MoveTo(row.Center())
	settle(tt)
	if !bytes.Equal(under(), rest) {
		t.Error("landed, the highlight is still a lens")
	}
	tt.Press(row.Center(), 0)
	settle(tt)
	if bytes.Equal(under(), rest) {
		t.Error("held, the highlight is no lens")
	}
}

// Risen, the lens is wider than its row and shows whole: past both ends of
// it, up to the pane's edge, nothing cuts it, on the first row as well.
func TestSelectLensIsNotCut(t *testing.T) {
	chosen := "标准"
	_, tt := selectApp(&chosen, style.Padding(10))
	tt.Frame()
	if err := tt.Click("音质"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	second, _ := tt.Find("较高")
	for name, dy := range map[string]float32{"first": -35, "second": 0, "last": 70} {
		row := second
		row.Y += dy
		mid := row.Center()
		// Within the lens, which is 3.5 wider than the row at each side and
		// taller by as much, but past the row.
		ends := map[string]ui.Point{
			"left": {X: row.X - 2, Y: mid.Y}, "right": {X: row.X + row.W + 2, Y: mid.Y},
			"top": {X: mid.X, Y: row.Y - 2}, "bottom": {X: mid.X, Y: row.Y + row.H + 2},
		}
		look := func() map[string]color.RGBA {
			img, out := tt.Image(), map[string]color.RGBA{}
			k := float32(img.Bounds().Dx()) / 400
			for end, p := range ends {
				out[end] = img.RGBAAt(int(p.X*k), int(p.Y*k))
			}
			return out
		}
		tt.MoveTo(mid)
		settle(tt)
		rest := look()
		tt.Press(mid, 0)
		settle(tt)
		for end, c := range look() {
			if c == rest[end] {
				t.Errorf("%s: the lens is cut at its %s", name, end)
			}
		}
		if dir := os.Getenv("NM_FRAMES"); dir != "" {
			f, err := os.Create(filepath.Join(dir, "lens-"+name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, tt.Image())
			f.Close()
		}
		// Let go off the list's rows, it chooses nothing.
		tt.MoveTo(ui.Point{X: 395, Y: 395})
		tt.ReleaseButton(ui.Point{X: 395, Y: 395}, 0)
		settle(tt)
	}
}

// A long list opens with what is chosen in it as far from the pane's edge as
// its first and last rows are, not against its round corners.
func TestLongSelectKeepsTheChosenFromTheEdge(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.motion = motionOff
	var options []string
	for i := range 24 {
		options = append(options, fmt.Sprintf("第 %d 项", i+1))
	}
	chosen := options[15]
	tt := ui.NewTester(func() {
		a.liveHere()
		a.pal = paletteFor(ui.Untrack(ui.Current().Theme))
		ui.Column().Style(style.Width(400), style.Height(500), style.Padding(10)).Children(func() {
			a.valueSelect(choice{label: "字体", at: func() string { return chosen }, options: func() []string { return options }, pick: func(v string) { chosen = v }})
		})
	}, 400, 500)
	tt.Frame()
	if err := tt.Click("字体"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	list, ok := tt.AccessByRole(ui.RoleList, "字体")
	row, ok2 := tt.AccessByRole(ui.RoleListItem, chosen)
	if !ok || !ok2 {
		t.Fatal("no list, or no row of what is chosen")
	}
	above, below := row.Bounds.Y-list.Bounds.Y, list.Bounds.Y+list.Bounds.H-row.Bounds.Y-row.Bounds.H
	if above < 5 || below < 5 { // 6, less what rounding to pixels takes
		t.Errorf("the chosen row is %v from the list's top and %v from its bottom, want 6", above, below)
	}
}

// At rest, the select's highlight shows on its option: drawn under the
// lens's way, its color is the hover's, not a fraction of it.
func TestSelectHighlightShowsAtRest(t *testing.T) {
	chosen := "标准"
	_, tt := selectApp(&chosen, style.Padding(10))
	tt.Frame()
	if err := tt.Click("音质"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	r, _ := tt.Find("较高")
	img := tt.Image()
	x, y := int(r.X+r.W-6), int(r.Y+r.H/2) // past its words, within its row
	lit := img.RGBAAt(x, y-35)             // 标准, chosen, under the highlight
	plain := img.RGBAAt(x, y+35)
	if int(plain.R)-int(lit.R) < 6 {
		t.Errorf("the chosen option %v is not lit against another %v", lit, plain)
	}
}
