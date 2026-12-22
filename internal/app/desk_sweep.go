package app

import (
	"time"
	"unicode/utf8"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

// The desktop lyrics light the line sung as Now Playing does (跟唱高亮,
// lyric_sweep.go): as far as it is sung, through each word and across it.
// Their lines have edges of eight copies, slide and stand up, so the line is
// painted twice rather than with a shader: in the colors of what is not sung
// yet, and over it in those of what is, cut off where the singing is;
// standing, the character being sung is cut across, down its column.

// deskSweepBands is how many steps the edge between what is sung and what
// is not takes, across sweepFeather ems: each a copy of the line, cut to
// it, in a color between the two.
const deskSweepBands = 3

// deskSungRunes returns how many of the runes of words the singing has
// passed at pos, a fraction of the one being sung: none before the first
// word. The spaces after a word are passed as it ends (lyrics.Inked).
func deskSungRunes(words []lyrics.Word, pos time.Duration) float32 {
	i, f := lyrics.SungAt(words, pos)
	if i < 0 {
		return 0
	}
	n := 0
	for _, w := range words[:i] {
		n += utf8.RuneCountInString(w.Text)
	}
	text := words[i].Text
	if f >= 1 {
		return float32(n + utf8.RuneCountInString(text))
	}
	return float32(n) + float32(f)*float32(utf8.RuneCountInString(text[:lyrics.Inked(text)]))
}

// deskSwept calls cut for each part of a line lit with the singing at at
// along it, -1 before its first word: lit whole (1) from start, and then its
// edge, over feather, in deskSweepBands steps.
func deskSwept(at, feather, start float32, cut func(from, to, lit float32)) {
	if at < 0 {
		return
	}
	from := at - feather/2
	if from > start {
		cut(start, from, 1)
	}
	from = max(from, start)
	step := (at + feather/2 - from) / deskSweepBands
	if step <= 0 {
		return
	}
	for k := range deskSweepBands {
		x0 := from + step*float32(k)
		cut(x0, x0+step, 1-(float32(k)+0.5)/deskSweepBands)
	}
}
