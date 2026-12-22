package app

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	nui "github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
)

// Lying lyrics line up as the listener chose: by the window's left, its
// middle or its right (#173), lyrics by a screen's edge growing away from it.
func TestDeskLinesAlign(t *testing.T) {
	for _, c := range []struct{ align, want string }{{"left", "left"}, {"", "middle"}, {"right", "right"}} {
		a := deskTestApp("夜空中最亮的星")
		a.settings.DeskLyrics, a.settings.DeskAlign, a.settings.DeskStill = true, c.align, true
		tt := nui.NewTester(a.deskView, deskW, float32(a.deskLieH()))
		defer tt.Close()
		tt.Frame()
		tt.Frame()
		r := a.deskLineAt
		if r.W <= 0 {
			t.Fatalf("%q: the line is not laid out", c.align)
		}
		left, right := r.X, float32(deskW)-(r.X+r.W)
		var ok bool
		switch c.want {
		case "left":
			ok = left < 60 && right > 200
		case "right":
			ok = right < 60 && left > 200
		default:
			ok = left-right < 4 && right-left < 4
		}
		if !ok {
			t.Errorf("%q: the line is %v from the left and %v from the right", c.align, left, right)
		}
	}
}

// The line changing rises in as the one before goes (#173): over a moment,
// not at once; at once with the switch off, or no motion.
func TestDeskLineSwaps(t *testing.T) {
	a := deskTestApp("夜空中最亮的星")
	a.motion = motionFull
	now := time.Now()
	swaps := func(a *app) bool {
		m, next := a.deskLines()
		_, _, going := a.deskSwapping(now, m, next, false)
		return going
	}
	if swaps(a) {
		t.Fatal("swaps as the first line shows")
	}
	a.pl.Hold(100*time.Second + time.Millisecond)
	if !swaps(a) {
		t.Fatal("the next line came at once")
	}
	in, out := a.desk.swap.at, a.desk.swap.old.text
	if in.IsZero() || out != "夜空中最亮的星" {
		t.Fatalf("swapping from %q at %v", out, in)
	}
	now = now.Add(deskSwapIn + 20*time.Millisecond)
	if swaps(a) {
		t.Error("still swapping after it should be in")
	}

	for name, set := range map[string]func(*app){
		"switch off": func(a *app) { a.settings.DeskStill = true },
		"no motion":  func(a *app) { a.motion = motionOff },
	} {
		a := deskTestApp("夜空中最亮的星")
		a.motion = motionFull
		set(a)
		swaps(a)
		a.pl.Hold(100*time.Second + time.Millisecond)
		if swaps(a) {
			t.Errorf("%s: the line swaps", name)
		}
	}
}

// Changing, the lines are where they will be once in, but for how low they
// still are: a layer fading draws from a place of its own, and they stood a
// few pixels off until it was done.
func TestDeskSwapInPlace(t *testing.T) {
	a := deskTestApp("夜空中最亮的星")
	a.settings.DeskLyrics, a.settings.DeskStyle = true, "plain"
	a.motion = motionLite // fading only
	tt := nui.NewTester(a.deskView, deskW, float32(a.deskLieH()))
	defer tt.Close()
	tt.Frame()
	a.pl.Hold(100*time.Second + time.Millisecond)
	a.desk.live.changed()
	ink := func() image.Rectangle {
		img, r := tt.Image(), image.Rectangle{}
		for y := range img.Rect.Dy() {
			for x := range img.Rect.Dx() {
				if img.RGBAAt(x, y).A > 60 {
					r = r.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		return r
	}
	tt.Advance(deskSwapLiteIn * 8 / 10)
	if a.desk.scene.in >= 1 || a.desk.scene.in <= 0 {
		t.Fatalf("not changing: %v in", a.desk.scene.in)
	}
	going := ink()
	tt.Advance(time.Second)
	in := ink()
	if d := going.Min.Sub(in.Min); max(d.X, -d.X, d.Y, -d.Y) > 1 {
		t.Errorf("changing, the lines are at %v; once in, at %v", going, in)
	}
}

// The more panel turns on 固定在桌面 (#233) and hides the unlock button
// (#255), lines the lyrics up and makes them fainter (#173).
func TestDeskMoreOptions(t *testing.T) {
	a := deskTestApp("夜空中最亮的星")
	a.settings.DeskLyrics = true
	tt := nui.NewTester(a.deskMoreView, deskMoreW+2*deskMoreEdge, 1500)
	defer tt.Close()
	tt.Advance(time.Second)
	for _, c := range []struct {
		label string
		got   func() bool
	}{
		{"固定在桌面", func() bool { return a.settings.DeskDown }},
		{"锁定后隐藏解锁按钮", func() bool { return a.settings.DeskNoUnlock }},
		{"换句动画", func() bool { return a.settings.DeskStill }},
	} {
		if err := tt.Click(c.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !c.got() {
			t.Errorf("clicked %s: not set", c.label)
		}
	}
	if err := tt.Click("靠右"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.DeskAlign != "right" {
		t.Errorf("clicked 靠右: aligned %q", a.settings.DeskAlign)
	}
	r, ok := tt.Find("歌词不透明度")
	if !ok {
		t.Fatal("no opacity slider")
	}
	tt.ClickAt(nui.Point{X: r.X + 2, Y: r.Y + r.H/2})
	tt.Frame()
	if o := a.deskOpacity(); o != deskOpacityMin {
		t.Errorf("the slider at its start: opacity %v", o)
	}
	tt.ClickAt(nui.Point{X: r.X + r.W - 1, Y: r.Y + r.H/2})
	tt.Frame()
	if a.settings.DeskOpacity != 0 || a.deskOpacity() != 1 {
		t.Errorf("the slider at its end: opacity %v (%v)", a.deskOpacity(), a.settings.DeskOpacity)
	}
	// Standing, the lines don't line up.
	a.settings.DeskVertical = true
	a.desk.more.live.changed()
	tt.Frame()
	if tt.HasText("靠右") {
		t.Error("offers lining up standing lyrics")
	}
	for name, got := range map[string][]string{"read once": tt.Untracked(), "never run again": tt.StaticEffects(), "memos gone": tt.DisposedMemos()} {
		if len(got) > 0 {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// The panel picks one of the colors, and a color of one's own by its hex or
// its red, green and blue, whose fields show what the others made of it; and
// a font by its name.
func TestDeskMoreColorAndFont(t *testing.T) {
	a := deskTestApp("夜空中最亮的星")
	a.settings.DeskLyrics = true
	a.desk.more.h, a.desk.more.sat, a.desk.more.val = 0.92, 0.45, 1
	tt := nui.NewTester(a.deskMoreView, deskMoreW+2*deskMoreEdge, 1900)
	defer tt.Close()
	tt.Advance(time.Second)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	fill := func(field, text string) {
		t.Helper()
		// By its role: the word beside it has the same name.
		in, ok := tt.AccessByRole(nui.RoleTextField, field)
		if !ok {
			t.Fatalf("no field %s among %q", field, tt.Texts())
		}
		tt.ClickAt(in.Bounds.Center())
		tt.Command("selectAll")
		tt.Type(text)
		tt.Frame()
	}
	click("薄荷绿")
	if a.settings.DeskColor != "mint" {
		t.Errorf("clicked 薄荷绿: %q", a.settings.DeskColor)
	}
	click("自定义")
	fill("HEX", "3366CC")
	if a.settings.DeskColor != "#3366CC" {
		t.Errorf("typed 3366CC: %q", a.settings.DeskColor)
	}
	fill("R", "255")
	if a.settings.DeskColor != "#FF66CC" {
		t.Errorf("typed a red of 255: %q", a.settings.DeskColor)
	}
	click("桌面歌词字体")
	fill("搜索字体", "默认")
	click("默认")
	if a.settings.DeskFont != deskDefaultFont {
		t.Errorf("chose the default font: %q", a.settings.DeskFont)
	}
	fill("搜索字体", "没有这个字体")
	if !tt.HasText("没有找到匹配的字体") {
		t.Error("finds a font there is none of")
	}
}

// The size goes from 50% to 150%: in the settings, ten points a step, and
// with the tools' A buttons, which stop at the ends (#292).
func TestDeskScaleRange(t *testing.T) {
	labels, values := scaleChoices(int(deskScaleMin*100), int(deskScaleMax*100))
	if len(labels) != 11 || labels[0] != "50%" || labels[10] != "150%" || values[0] != 0.5 || values[10] != 1.5 {
		t.Fatalf("choices %v %v", labels, values)
	}
	a := deskTestApp("夜空中最亮的星")
	a.settings.DeskLyrics = true
	tt := nui.NewTester(a.deskView, deskW, float32(a.deskLieH()))
	tt.Frame()
	// The tools show with the pointer over the lyrics.
	tt.MoveTo(nui.Rect(a.desk.bodyAt).Center())
	tt.Advance(time.Second)
	tt.Frame()
	for range 12 {
		if err := tt.Click("歌词字号减小"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	if a.settings.DeskScale != 0.5 {
		t.Errorf("smallest %v, want 0.5", a.settings.DeskScale)
	}
	for range 12 {
		tt.Click("歌词字号增大")
		tt.Frame()
	}
	if a.settings.DeskScale != 1.5 {
		t.Errorf("largest %v, want 1.5", a.settings.DeskScale)
	}
}

// With NM_FRAMES set, saves the more panel, the lyrics lined up each way and
// fainter, and the line swapping frame by frame, for looking at them.
func TestDeskOptionsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	save := func(name string, img image.Image) {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		png.Encode(f, img)
	}
	// On a backdrop, as on a desktop.
	onDesk := func(img image.Image) image.Image {
		b := img.Bounds()
		out := image.NewRGBA(b)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				k := float64(x) / float64(b.Dx())
				out.Set(x, y, color.RGBA{uint8(40 + 60*k), uint8(70 + 40*k), uint8(110 - 30*k), 255})
			}
		}
		draw.Draw(out, b, img, b.Min, draw.Over)
		return out
	}

	a := deskTestApp("夜空中最亮的星")
	a.settings.DeskLyrics = true
	panel := nui.NewTester(a.deskMoreView, deskMoreW+2*deskMoreEdge, 1300)
	defer panel.Close()
	panel.Frame()
	panel.Advance(time.Second)
	panel.Frame()
	save("panel.png", onDesk(panel.Image()))

	for _, c := range []struct {
		name, align string
		opacity     float64
	}{{"left", "left", 0}, {"middle", "", 0}, {"right", "right", 0}, {"faint-50", "", 0.5}} {
		a := deskTestApp("夜空中最亮的星")
		a.settings.DeskLyrics, a.settings.DeskAlign, a.settings.DeskOpacity = true, c.align, c.opacity
		tt := nui.NewTester(a.deskView, deskW, float32(a.deskLieH()))
		defer tt.Close()
		tt.Frame()
		tt.Frame()
		save("lyrics-"+c.name+".png", onDesk(tt.Image()))
	}

	// The sizes at their ends and in the middle, lying with how it reads and
	// its translation, and standing (#292).
	for _, scale := range []float64{0.5, 1, 1.5} {
		for _, standing := range []bool{false, true} {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.DeskLyrics, a.settings.DeskScale, a.settings.DeskRoman, a.settings.DeskVertical = true, scale, true, standing
			a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "x", Duration: 200000})})
			a.pl.SetLyrics([]lyrics.Line{{Text: "夜に駆ける君の声", Roman: "yoru ni kakeru kimi no koe", Translation: "奔向夜晚的你的声音"}, {At: 100 * time.Second, Text: "b"}})
			w, h := a.deskSize()
			tt := nui.NewTester(a.deskView, float32(w), float32(h))
			defer tt.Close()
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			name := fmt.Sprintf("scale-%d", int(scale*100))
			if standing {
				name += "-standing"
			}
			save(name+".png", onDesk(tt.Image()))
		}
	}

	// The line swapping, every 40 ms.
	a = newTestApp()
	a.settings = defaultSettings()
	a.settings.DeskLyrics = true
	a.motion = motionFull
	a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "x", Duration: 200000})})
	a.pl.SetLyrics([]lyrics.Line{
		{Text: "夜空中最亮的星", Translation: "The brightest star in the night sky"},
		{At: 10 * time.Second, Text: "能否听清", Translation: "Can you hear"},
	})
	tt := nui.NewTester(a.deskView, deskW, float32(a.deskLieH()))
	tt.Frame()
	a.pl.Hold(10*time.Second + time.Millisecond)
	a.desk.live.changed()
	for i := range 9 {
		tt.Frame()
		save("swap-"+string(rune('0'+i))+".png", onDesk(tt.Image()))
		tt.Advance(40 * time.Millisecond)
	}
}
