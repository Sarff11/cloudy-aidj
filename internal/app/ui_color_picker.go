package app

import (
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A colorPick is a color being picked: where its hue, saturation and value
// are kept, and what goes with the pane it is picked on.
type colorPick struct {
	h, sat, val *float32
	tall        float32 // the square's height
	// The colors of its fields: their names, words, ground and line, and the
	// line of the one with the keyboard.
	label, text, field, line, lit s.Color
	// held tells of a press on the square or the rainbow, and answers
	// whether the color follows the pointer.
	held func(ev ui.PointerEvent) bool
	// picked says the color changed, by the keyboard or under the pointer.
	picked func(typed bool)
}

func (k *colorPick) color() s.Color { return deskHSV(*k.h, *k.sat, *k.val) }

// colorPicker picks a color, as the pickers everyone knows do: its
// saturation across and brightness up a square of its hue, its hue on a
// rainbow under it, and the color with its hex and its red, green and blue,
// each to type.
func colorPicker(l *live, k colorPick) {
	knob := func(p *ui.Painter, x, y, r float32, fill s.Color) {
		p.Fill(ui.Rect{X: x - r - 1, Y: y - r + 0.5, W: 2*r + 2, H: 2*r + 2}, s.RGBA(0, 0, 0, 0.28), r+1)
		at := ui.Rect{X: x - r, Y: y - r, W: 2 * r, H: 2 * r}
		p.Fill(at, fill, r)
		p.Border(at, nWhite(1), 2.5, r)
	}
	// drag has e set the color while the pointer is down on it: where it is
	// across and down it, each 0 to 1.
	drag := func(e ui.Element, set func(x, y float32)) {
		e.OnPointer(func(ev ui.PointerEvent) {
			r := e.LayoutBounds()
			if !k.held(ev) || r.W <= 0 || r.H <= 0 {
				return
			}
			set(clamp01(ev.X/r.W), clamp01(ev.Y/r.H))
			k.picked(false)
		})
	}
	// keys has the arrows move what e picks, by a hundredth.
	keys := func(e ui.Element, name string, now func() float32, by func(x, y float32) bool) {
		e.Focusable().Role(ui.RoleSlider).Label(name).Range(0, 100, from(l, func() float64 { return math.Round(float64(now()) * 100) }))
		e.OnKey(func(ev ui.KeyEvent) bool {
			d := map[ui.Key][2]float32{ui.KeyLeft: {-0.01, 0}, ui.KeyRight: {0.01, 0}, ui.KeyUp: {0, 0.01}, ui.KeyDown: {0, -0.01}}[ev.Key]
			if ev.Mods != 0 || !by(d[0], d[1]) {
				return false
			}
			k.picked(true)
			return true
		})
	}
	// The square: white into the hue across, all into black down.
	sq := ui.Box().Style(s.Height(k.tall), s.Shrink(0), s.Radius(8), s.Cursor(s.CursorCrosshair))
	keys(sq, "饱和度和亮度", func() float32 { return *k.sat }, func(x, y float32) bool {
		*k.sat, *k.val = clamp01(*k.sat+x), clamp01(*k.val+y)
		return x != 0 || y != 0
	})
	drag(sq, func(x, y float32) { *k.sat, *k.val = x, 1-y })
	sq.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, deskHSV(*k.h, 1, 1), 8)
		p.FillGradient(r, ui.LinearGradient{From: nWhite(1), To: nWhite(0), Angle: 90}, 8)
		p.FillGradient(r, ui.LinearGradient{From: s.RGBA(0, 0, 0, 0), To: s.RGBA(0, 0, 0, 1), Angle: 180}, 8)
		knob(p, r.X+*k.sat*r.W, r.Y+(1-*k.val)*r.H, 8, k.color())
	})
	// The hue, a rainbow around the wheel.
	bar := ui.Box().Style(s.Height(18), s.Radius(999), s.Shrink(0), s.Cursor(s.CursorPointer))
	keys(bar, "色相", func() float32 { return *k.h }, func(x, _ float32) bool {
		*k.h = min(clamp01(*k.h+x), 0.999)
		return x != 0
	})
	drag(bar, func(x, _ float32) { *k.h = min(x, 0.999) })
	rainbow := make([]ui.GradientStop, 7)
	for i := range rainbow {
		rainbow[i] = ui.GradientStop{Color: deskHSV(float32(i)/6, 1, 1), At: float32(i) / 6}
	}
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		strip := ui.Rect{X: r.X, Y: r.Y + 3, W: r.W, H: r.H - 6}
		p.FillGradient(strip, ui.LinearGradient{Stops: rainbow, Angle: 90}, strip.H/2)
		p.Border(strip, nWhite(0.12), 1, strip.H/2)
		knob(p, r.X+*k.h*r.W, r.Y+r.H/2, 9, deskHSV(*k.h, 1, 1))
	})
	ui.Watch(from(l, func() [3]float32 { return [3]float32{*k.h, *k.sat, *k.val} }), func(_, _ [3]float32) {
		sq.Repaint()
		bar.Repaint()
	})
	// The color, and its numbers to type.
	ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
		ui.Box().Style(
			s.Width(30), s.Height(30), s.Radius(8), s.Shrink(0), s.BorderWidth(1), s.BorderColor(nWhite(0.25)),
			s.Background(from(l, k.color)),
		)
		k.fields(l)
	})
}

// fields are the picker's color to type: its hex, and its red, green and
// blue. They show the color while none of them has the keyboard.
func (k *colorPick) fields(l *live) {
	set := func(c s.Color) {
		*k.h, *k.sat, *k.val = toHSVKeep(c, *k.h)
		k.picked(true)
	}
	part := func(name string, at func(c *s.Color) *uint8) colorField {
		return colorField{name, 1, func(c s.Color) string { return strconv.Itoa(int(*at(&c))) }, func(v string) {
			if n, err := strconv.ParseUint(v, 10, 8); err == nil {
				c := k.color()
				*at(&c) = uint8(n)
				set(c)
			}
		}}
	}
	typing := ui.NewSignal(-1) // the field with the keyboard
	for i, f := range []colorField{
		{"HEX", 2.2, func(c s.Color) string { return strings.TrimPrefix(hexOf(c), "#") }, func(v string) {
			if c, ok := deskColorOf("#" + strings.TrimPrefix(v, "#")); ok {
				set(c)
			}
		}},
		part("R", func(c *s.Color) *uint8 { return &c.R }),
		part("G", func(c *s.Color) *uint8 { return &c.G }),
		part("B", func(c *s.Color) *uint8 { return &c.B }),
	} {
		text := ui.NewSignal("")
		ui.Effect(func() {
			if l.rev.Get(); typing.Get() < 0 {
				text.Set(f.show(k.color()))
			}
		})
		ui.Column().Style(s.Grow(f.grow), s.Basis(0), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Text(f.name).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(k.label), s.TextAlign(s.Center))
			in := ui.TextInputBase(text).OnChange(func() { f.typed(strings.TrimSpace(text.Peek())) })
			in.Label(f.name).OnFocus(func(on bool) {
				if on {
					typing.Set(i)
				} else if typing.Peek() == i {
					typing.Set(-1)
				}
			}).Style(
				s.Height(30), s.PaddingX(6), s.Radius(8), s.MinWidth(0), s.FontSize(12.5), s.TextColor(k.text), s.TextAlign(s.Center),
				s.Background(k.field), s.BorderWidth(1), s.BorderColor(k.line), s.Focused(s.BorderColor(k.lit)),
			)
		})
	}
}

// A colorField is one of the numbers of a color: what it shows of one, and
// what typing in it does.
type colorField struct {
	name  string
	grow  float32
	show  func(c s.Color) string
	typed func(v string)
}
