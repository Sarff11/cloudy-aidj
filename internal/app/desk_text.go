package app

import (
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/legacy/ui"
	s "github.com/egoist/mygo/style"
	nui "github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

// How a line of the desktop lyrics is laid out and drawn, lying or standing:
// one way of it, for their window (desk_scene.go) and for the characters
// flying to it and from it (desk_fly.go, desk_sprites.go), which must end up
// where that window shows them, to the pixel.

// deskFont is the look of the desktop lyrics' text.
func (a *app) deskFont(size float32, weight int) s.Attr {
	return s.Of(s.Font(a.nDeskFamily()), s.FontSize(size), s.FontWeight(weight))
}

// deskShape lays out the line sung: word by word if it is sung so, for a
// line of runs and the same text in one run are not always as wide, kana and
// hanzi falling back to fonts of their own.
func (a *app) deskShape(m deskMain) *nui.TextLayout {
	font := a.deskFont(m.size, 800)
	if len(m.words) == 0 {
		return nui.ShapeText(m.text, font, 0)
	}
	spans := make([]nui.Span, len(m.words))
	for i, wd := range m.words {
		spans[i] = nui.Span{Text: wd.Text}
	}
	return nui.ShapeRichText(spans, font, 0)
}

// deskShapeUnder lays out a line that is not the one sung, cut short with an
// ellipsis if it is longer than the room.
func (a *app) deskShapeUnder(text string, size float32) *nui.TextLayout {
	return nui.ShapeText(text, s.Of(a.deskFont(size, 700), s.SingleLine(true), s.Ellipsis("…")), deskRoom)
}

// A deskSung is how far along a line the singing is, -1 before its first
// word, and how wide the soft edge there is (sweepEdge).
type deskSung struct{ at, edge float32 }

// deskSungAt returns how far along m, laid out as ink, the singing is at pos:
// through each word and across it, the spaces after it left out. A word with
// no ink holds at the end of the last before it that has.
func deskSungAt(m deskMain, ink *nui.TextLayout, pos time.Duration) deskSung {
	i, f := lyrics.SungAt(m.words, pos)
	for ; i >= 0; i, f = i-1, 1 {
		text := m.words[i].Text
		n := utf8.RuneCountInString(text[:lyrics.Inked(text)])
		if n == 0 {
			continue
		}
		from := 0
		for _, wd := range m.words[:i] {
			from += utf8.RuneCountInString(wd.Text)
		}
		x0, _, _ := ink.Caret(from)
		x1, _, _ := ink.Caret(from + n)
		x := x0 + (x1-x0)*float32(min(max(f, 0), 1))
		return deskSung{at: x, edge: sweepEdge(m.size, max(0, min(x-x0, x1-x)))}
	}
	return deskSung{at: -1}
}

// paintDeskEdge has put draw a text eight times around where it goes, in the
// edge's color, if look has one: how an edge is given to text of size.
func paintDeskEdge(look deskLook, size float32, put func(dx, dy float32, c ui.Color)) {
	if look.edge.A == 0 {
		return
	}
	width := deskEdgeWidth(size)
	for i := range 8 {
		turn := float64(i) * math.Pi / 4
		put(width*float32(math.Cos(turn)), width*float32(math.Sin(turn)), look.edge)
	}
}

// deskEdgeWidth is how wide the edge around text of size is.
func deskEdgeWidth(size float32) float32 { return max(1.1, size*0.055) }

// paintDeskLine paints the line laid out as ink at x, y, edged as look has
// it: in color, or, sung not nil, lit as far as it is sung. fade, if not nil,
// is how far each character, by its rune, shows, its edge with it.
func paintDeskLine(p nPainter, ink *nui.TextLayout, x, y, size float32, look deskLook, color ui.Color, sung *deskSung, fade func(rune int) float32) {
	put := func(x, y float32, c ui.Color) { p.Text(ink, x, y, nc(c)) }
	edge := put
	if fade != nil {
		put = func(x, y float32, c ui.Color) {
			p.TextColored(ink, x, y, nc(c), func(r int) (s.Color, bool) { return nc(deskFaded(c, fade(r))), true })
		}
		edge = func(x, y float32, c ui.Color) {
			p.TextColored(ink, x, y, nc(c), func(r int) (s.Color, bool) { return nc(deskEdgeFaded(c, fade(r))), true })
		}
	}
	paintDeskEdge(look, size, func(dx, dy float32, c ui.Color) { edge(x+dx, y+dy, c) })
	if sung == nil {
		put(x, y, color)
		return
	}
	put(x, y, look.unsung)
	deskSwept(sung.at, sung.edge, -size, func(x0, x1, lit float32) {
		p.Clip(ui.Rect{X: x + x0, Y: y - size, W: x1 - x0, H: ink.Height + 2*size}, 0, func() {
			put(x, y, look.unsung.Mix(look.sung, lit))
		})
	})
}

// deskStep is how tall a character standing is, of its size.
const deskStep = 1.12

// A deskPiece is what stands as one in a column: a character of Chinese or
// Japanese, upright, or a run of others, a word of English, lying on its
// side, as vertical text has them.
type deskPiece struct {
	text     string
	at       int  // its first character's, in the line
	sideways bool // lying, turned a quarter right
	h        float32
}

// upright reports whether r stands upright in vertical text.
func upright(r rune) bool {
	return r >= 0x2E80 || unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

// deskPieces cuts chars into what stands as one, at size.
func deskPieces(chars []rune, size float32, weight int, family string) []deskPiece {
	var out []deskPiece
	for i := 0; i < len(chars); {
		if upright(chars[i]) {
			out = append(out, deskPiece{text: string(chars[i]), at: i, h: size * deskStep})
			i++
			continue
		}
		// A run of others lies word by word, each a piece of its own, the
		// spaces between them room: a long English line, one piece, was
		// longer than a column and cut short with an ellipsis (1.3.9); now
		// its words go on into the next column as characters do.
		j := i
		for j < len(chars) && !upright(chars[j]) && !unicode.IsSpace(chars[j]) {
			j++
		}
		if j == i {
			out = append(out, deskPiece{at: i, h: size * 0.4}) // a space between
			i++
			continue
		}
		// Measured in the font it shows in: in the app's, a serif lyric
		// font's words came out longer than their room, and were cut to
		// an ellipsis (1.3.10 test.2).
		w := nui.ShapeText(string(chars[i:j]), s.Of(s.Font(family), s.FontSize(size), s.FontWeight(weight)), 0).Width
		out = append(out, deskPiece{text: string(chars[i:j]), at: i, sideways: true, h: w + size*0.3})
		i = j
	}
	return out
}

// deskColumns cuts chars, at size, into as many columns of room as they take,
// the first the one on the right, and returns the size they show at: a word
// longer than a column is made small enough to fit in one, with the rest.
func (a *app) deskColumns(chars []rune, size float32, weight int, room float32) ([][]deskPiece, float32) {
	pieces := deskPieces(chars, size, weight, a.nDeskFamily())
	var longest float32
	for _, p := range pieces {
		longest = max(longest, p.h)
	}
	if longest > room {
		size *= room / longest
		pieces = deskPieces(chars, size, weight, a.nDeskFamily())
	}
	var cols [][]deskPiece
	var h float32
	for _, p := range pieces {
		if len(cols) == 0 || h+p.h > room {
			cols, h = append(cols, nil), 0
		}
		cols[len(cols)-1] = append(cols[len(cols)-1], p)
		h += p.h
	}
	return cols, size
}

// deskStood is a piece of a standing line, where it stands.
type deskStood struct {
	piece  deskPiece
	size   float32
	weight int
	at     ui.Rect // in the window
}

// standDesk stands pieces down a column at x, from y, each in a room wide.
func standDesk(pieces []deskPiece, size float32, weight int, x, y float32) []deskStood {
	var out []deskStood
	for _, p := range pieces {
		if p.text != "" {
			out = append(out, deskStood{piece: p, size: size, weight: weight, at: ui.Rect{X: x, Y: y, W: size * deskStep, H: p.h}})
		}
		y += p.h
	}
	return out
}

// paintDeskStood paints what stands, edged as look has it, each piece in the
// color of its first character. lit is how many characters are sung, for the
// one being sung to be lit down to where the singing is in it, -1 for none
// lit so; fade, if not nil, how far each shows, its edge with it.
func (a *app) paintDeskStood(p nPainter, stood []deskStood, look deskLook, color func(at int) ui.Color, lit float32, fade func(at int) float32) {
	for _, st := range stood {
		shows := func(c ui.Color, by func(ui.Color, float32) ui.Color) ui.Color {
			if fade == nil {
				return c
			}
			return by(c, fade(st.piece.at))
		}
		ink := a.deskInkStanding(st.piece.text, st.size, st.weight)
		cx, cy, turn := st.at.X+st.at.W/2, st.at.Y+st.at.H/2, float32(0)
		if st.piece.sideways {
			turn = 90 // about the middle of its room
		}
		put := func(dx, dy float32, c ui.Color) { p.inkAbout(ink, cx+dx, cy+dy, 1, turn, c) }
		paintDeskEdge(look, st.size, func(dx, dy float32, c ui.Color) { put(dx, dy, shows(c, deskEdgeFaded)) })
		put(0, 0, shows(color(st.piece.at), deskFaded))
		if lit < 0 {
			continue
		}
		part := clamp01((lit - float32(st.piece.at)) / float32(max(utf8.RuneCountInString(st.piece.text), 1)))
		if part <= 0 || part >= 1 {
			continue
		}
		// Down the glyph, not its room: upright, where CJK glyphs are inked,
		// from 0.78 of the size over the baseline to 0.12 under (measured),
		// the line centered in its room.
		top, tall := float32(0), st.at.H
		if !st.piece.sideways {
			m := nui.Font{Family: a.nDeskFamily(), Size: st.size, Weight: st.weight}.Metrics()
			base := (st.size*deskStep-m.Ascent-m.Descent)/2 + m.Ascent
			top, tall = base-0.78*st.size, 0.9*st.size
		}
		y := top + part*tall
		deskSwept(y, sweepEdge(st.size, min(y-top, top+tall-y)), 0, func(y0, y1, k float32) {
			// Its whole width and what of it leans out of it, its edge's.
			p.Clip(ui.Rect{X: st.at.X - st.size, Y: st.at.Y + y0, W: st.at.W + 2*st.size, H: y1 - y0}, 0, func() {
				put(0, 0, shows(look.unsung.Mix(look.sung, k), deskFaded))
			})
		})
	}
}

// deskInkStanding lays out text as it stands in a column.
func (a *app) deskInkStanding(text string, size float32, weight int) *nui.TextLayout {
	return nui.ShapeText(text, s.Of(a.deskFont(size, weight), s.LineHeight(deskStep)), 0)
}

// inkAbout paints ink with its middle at x, y, scaled and turned about it.
func (p nPainter) inkAbout(ink *nui.TextLayout, x, y, scale, turn float32, c ui.Color) {
	put := func() { p.Text(ink, x-ink.Width/2, y-ink.Height/2, nc(c)) }
	if scale == 1 && turn == 0 {
		put()
		return
	}
	p.Transform(ui.Scaling(scale, scale).Then(ui.Rotation(turn)), x, y, put)
}

// deskChars returns the characters of the line sung, and the color of each:
// lit with its word, as the line lying down lights them.
func (a *app) deskChars(m deskMain, look deskLook, pos time.Duration) ([]rune, []ui.Color) {
	chars := []rune(m.shaped())
	colors := make([]ui.Color, len(chars))
	// Each character sung through is lit, and those to come, the one being
	// sung among them, are not: standing, that one is cut across where the
	// singing is (paintDeskStood).
	lit := float32(math.Inf(1))
	if a.deskSweeps(m) {
		lit = deskSungRunes(m.words, pos)
	}
	for i := range colors {
		colors[i] = look.unsung
		if float32(i+1) <= lit+0.001 {
			colors[i] = look.sung
		}
	}
	return chars, colors
}

// deskSweeps reports whether the line m lights as it is sung.
func (a *app) deskSweeps(m deskMain) bool { return len(m.words) > 0 && a.settings.DeskWords }

// shaped is the text of the line as deskShape lays it out: its words
// together, if it has them.
func (m deskMain) shaped() string {
	if len(m.words) == 0 {
		return m.text
	}
	var b strings.Builder
	for _, wd := range m.words {
		b.WriteString(wd.Text)
	}
	return b.String()
}
