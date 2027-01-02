package app

import s "github.com/egoist/mygo/style"

// The app keeps its colors inside sRGB. One outside it, shown on a Mac whose
// screen shows more, has the window's layer change its format, and back two
// seconds after the last frame with one: the frames after each change could
// wait a second for a drawable (#787), and those drawables take twice the
// memory. The amber of the accents did it as the settings' 外观 opened. The
// nearest sRGB color is what Windows and Linux show anyway.

// oklch is s.Oklch's color, or the nearest one inside sRGB.
func oklch(l, c, h float32) s.Color { return inSRGB(s.Oklch(l, c, h)) }

// mixOklab is a.MixOklab's color, or the nearest one inside sRGB: two colors
// inside it can mix to one outside.
func mixOklab(a, b s.Color, t float32) s.Color { return inSRGB(a.MixOklab(b, t)) }

// inSRGB returns c, or the nearest color inside sRGB, which R, G and B hold.
func inSRGB(c s.Color) s.Color {
	if !c.IsWide() {
		return c
	}
	in := s.RGB(c.R, c.G, c.B)
	in.A = c.A
	return in
}
