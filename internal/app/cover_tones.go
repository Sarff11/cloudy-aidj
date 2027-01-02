package app

import (
	"image"
	"math"

	"github.com/egoist/mygo/style"
)

// coverTones are the colors of a cover's still backdrop, from its top left to
// its bottom right, all deep enough for white to read over; the zero value is
// no cover's.
type coverTones [6]style.Color

// tonesOf are those of the one color tint.
func tonesOf(tint style.Color) (out coverTones) {
	top, foot := backdropColors(tint)
	for i := range out {
		out[i] = mixOklab(top, foot, float32(i)/float32(len(out)-1))
	}
	return out
}

// tonesOfCover are img's: the hue most of it is of, running on into the next,
// if that has a good part of it too. Hues are counted by the room they take,
// dark ones as well, not by how vivid they are: a little pink on a navy night
// had the whole backdrop wine red.
func tonesOfCover(img image.Image) (out coverTones) {
	const (
		steps = 72   // the hues looked at, 5° apart
		near  = 30.0 // how far a hue's own reach, in degrees
	)
	small := shrink(img, 32)
	n := float64(len(small.Pix) / 4)
	type pixel struct{ h, s, v, w float64 }
	px := make([]pixel, 0, len(small.Pix)/4)
	var room [steps]float64
	var gray float64
	for i := 0; i < len(small.Pix); i += 4 {
		h, s, v := hsv(float64(small.Pix[i])/255, float64(small.Pix[i+1])/255, float64(small.Pix[i+2])/255)
		gray += s / n
		w := float64(smoothstep(0.12, 0.42, float32(s)) * smoothstep(0.06, 0.22, float32(v)))
		if w == 0 {
			continue
		}
		px = append(px, pixel{h, s, v, w})
		for k := range room {
			room[k] += w / n * max(0, 1-math.Abs(hueTurn(float64(k)*360/steps, h))/40)
		}
	}
	// at is the hue about step k, in the mean of its pixels, the vivid and
	// light ones telling more, how saturated they are and their part of the
	// cover.
	at := func(k int) (h, s, part float64) {
		mid := float64(k) * 360 / steps
		var turn, sat, all float64
		for _, p := range px {
			d := hueTurn(mid, p.h)
			if math.Abs(d) >= near {
				continue
			}
			w := p.w * p.s * (0.3 + p.v)
			turn, sat, all, part = turn+d*w, sat+p.s*w, all+w, part+p.w/n
		}
		if all == 0 {
			return mid, 0, 0
		}
		return turnHue(mid, turn/all), sat / all, part
	}
	first := 0
	for k := range room {
		if room[k] > room[first] {
			first = k
		}
	}
	h, s, part := at(first)
	if part < 0.01 {
		// Black, white and gray: so is its backdrop.
		return tonesOf(hsvColor(h, min(gray, 0.12), 0.5))
	}
	// The next one, unless so far round that the way there would pass
	// through hues the cover has not.
	next := -1
	for k := range room {
		if d := math.Abs(hueTurn(float64(first)*360/steps, float64(k)*360/steps)); d >= 40 && d <= 125 && (next < 0 || room[k] > room[next]) {
			next = k
		}
	}
	h2, s2, part2 := at(next)
	on := float64(smoothstep(0.12, 0.45, float32(part2/part)) * smoothstep(0.03, 0.08, float32(part2)))
	// As rich as a cover of so much color wants.
	rich := func(s, part float64) float64 {
		return min(max(s*1.25, 0.45), 0.66) * math.Pow(min(1, part/0.12), 0.6)
	}
	s = rich(s, part)
	turn, more := hueTurn(h, h2)*on, (rich(s2, max(part2, min(part, 0.12)))-s)*on
	for i := range out {
		k := float64(i) / float64(len(out)-1)
		// Along the hues, not across: straight from one to the other, the
		// middle was gray.
		out[i] = hsvColor(turnHue(h, turn*k), s+more*k, 0.35-0.11*k)
	}
	return out
}

// hueTurn is the shorter way round from hue a to b, in degrees.
func hueTurn(a, b float64) float64 { return math.Mod(b-a+540, 360) - 180 }
