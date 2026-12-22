package app

import (
	"time"

	"github.com/egoist/mygo/legacy/ui"
	s "github.com/egoist/mygo/style"
	nui "github.com/egoist/mygo/ui"
)

// painter is what the app's drawings draw with, on either engine: the old
// one's Painter as it is, and the new one's as nPainter (#676). A drawing
// both show takes a painter and is written once.
type painter interface {
	Now() time.Time
	Scale() float32
	Accelerated() bool
	AnimationFrame()
	AnimationFrameRate(fps float32)
	After(d time.Duration)

	Fill(r ui.Rect, c ui.Color, radius float32)
	FillGradient(r ui.Rect, g ui.LinearGradient, radius float32)
	Stroke(r ui.Rect, c ui.Color, radius, width float32)
	Shadow(r ui.Rect, radius, x, y, blur, spread float32, c ui.Color)
	Line(x0, y0, x1, y1, width float32, c ui.Color)
	FillPath(path *ui.Path, c ui.Color)
	FillPathGradient(path *ui.Path, g ui.LinearGradient)
	StrokePath(path *ui.Path, width float32, c ui.Color)
	StrokePathGradient(path *ui.Path, width float32, g ui.LinearGradient)
	Icon(icon *ui.SVG, r ui.Rect, c ui.Color)
	RichText(x, y, width float32, spans ...ui.Span) (w, h float32)
	MeasureText(width float32, spans ...ui.Span) (w, h float32)

	Clip(r ui.Rect, radius float32, fn func())
	Transform(t ui.Transform, ox, oy float32, fn func())
}

var _ painter = (*ui.Painter)(nil)

// nPainter is the new engine's Painter as a painter.
type nPainter struct{ *nui.Painter }

var _ painter = nPainter{}

// drawn is fn, a drawing of either engine, for an element's Draw.
func drawn(fn func(p painter, r ui.Rect)) func(*nui.Painter, nui.Rect) {
	return func(p *nui.Painter, r nui.Rect) { fn(nPainter{p}, ui.Rect(r)) }
}

// drawArt draws art over r, as opaque as in, on either engine; nothing while
// it loads.
func drawArt(p painter, art *artwork, r ui.Rect, in float32) {
	switch p := p.(type) {
	case *ui.Painter:
		if bmp := bitmap(art); bmp != nil {
			p.ImageRegion(bmp, ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(in)})
		}
	case nPainter:
		if pic := art.picture(); pic != nil {
			p.ImageRegion(pic, nui.Rect{}, nui.Rect(r), nui.ImageOptions{Tint: nWhite(in)})
		}
	}
}

func (p nPainter) After(d time.Duration) { p.RepaintAfter(d) }

func (p nPainter) Fill(r ui.Rect, c ui.Color, radius float32) {
	p.Painter.Fill(nui.Rect(r), nc(c), radius)
}

func (p nPainter) FillGradient(r ui.Rect, g ui.LinearGradient, radius float32) {
	p.Painter.FillGradient(nui.Rect(r), nGradient(g), radius)
}

func (p nPainter) Stroke(r ui.Rect, c ui.Color, radius, width float32) {
	p.Border(nui.Rect(r), nc(c), width, radius)
}

func (p nPainter) Shadow(r ui.Rect, radius, x, y, blur, spread float32, c ui.Color) {
	p.Painter.Shadow(nui.Rect(r), radius, x, y, blur, spread, nc(c))
}

func (p nPainter) Line(x0, y0, x1, y1, width float32, c ui.Color) {
	p.Painter.Line(x0, y0, x1, y1, width, nc(c))
}

func (p nPainter) FillPath(path *ui.Path, c ui.Color) { p.Painter.FillPath(nPath(path), nc(c)) }

func (p nPainter) FillPathGradient(path *ui.Path, g ui.LinearGradient) {
	p.Painter.FillPathGradient(nPath(path), nGradient(g))
}

func (p nPainter) StrokePath(path *ui.Path, width float32, c ui.Color) {
	p.Painter.StrokePath(nPath(path), width, nc(c))
}

func (p nPainter) StrokePathGradient(path *ui.Path, width float32, g ui.LinearGradient) {
	p.Painter.StrokePathGradient(nPath(path), width, nGradient(g))
}

func (p nPainter) Icon(icon *ui.SVG, r ui.Rect, c ui.Color) {
	p.Painter.Icon(nIcon(icon), nui.Rect(r), nc(c))
}

func (p nPainter) RichText(x, y, width float32, spans ...ui.Span) (w, h float32) {
	return p.Painter.RichText(x, y, width, nSpans(spans)...)
}

func (p nPainter) MeasureText(width float32, spans ...ui.Span) (w, h float32) {
	// Over the smallest span's size, as RichText lays them out.
	st, size := s.Font(p.Theme().Font), float32(0)
	for _, sp := range spans {
		if sp.Size > 0 && (size == 0 || sp.Size < size) {
			size = sp.Size
		}
	}
	if size == 0 {
		size = p.Theme().FontSize
	}
	l := nui.ShapeRichText(nSpans(spans), s.Of(st, s.FontSize(size)), width)
	return l.Width, l.Height
}

func (p nPainter) Clip(r ui.Rect, radius float32, fn func()) {
	p.Painter.Clip(nui.Rect(r), radius, fn)
}

func (p nPainter) Transform(t ui.Transform, ox, oy float32, fn func()) {
	var m nui.Matrix
	m.A, m.B, m.C, m.D, m.X, m.Y, m.G, m.H = t.Matrix(ox, oy)
	p.Painter.Transform(m, fn)
}

func nGradient(g ui.LinearGradient) nui.LinearGradient {
	n := nui.LinearGradient{From: nc(g.From), To: nc(g.To), Angle: g.Angle, Start: g.Start, End: g.End, Oklab: g.Oklab}
	for _, st := range g.Stops {
		n.Stops = append(n.Stops, nui.GradientStop{Color: nc(st.Color), At: st.At})
	}
	return n
}

func nPath(path *ui.Path) *nui.Path {
	d, n := path.Data(), &nui.Path{}
	for i, op := range d.Ops {
		switch q := d.Pts[i]; op {
		case 0:
			n.MoveTo(q[0][0], q[0][1])
		case 1:
			n.LineTo(q[0][0], q[0][1])
		case 2:
			n.QuadTo(q[0][0], q[0][1], q[1][0], q[1][1])
		case 3:
			n.CubeTo(q[0][0], q[0][1], q[1][0], q[1][1], q[2][0], q[2][1])
		case 4:
			n.Close()
		}
	}
	n.Cap(nui.LineCap(d.Cap)).Join(nui.LineJoin(d.Join))
	if d.Miter > 0 {
		n.MiterLimit(d.Miter)
	}
	if len(d.Dash) > 0 {
		n.Dash(d.DashOffset, d.Dash...)
	}
	if d.Trimmed {
		n.Trim(d.Trim[0], d.Trim[1])
	}
	return n
}

// nSpans are spans for the new engine: what a drawing sets of them.
func nSpans(spans []ui.Span) []nui.Span {
	out := make([]nui.Span, len(spans))
	for i, sp := range spans {
		st := []s.Attr{s.Italic(sp.Italic)}
		if sp.Font != "" {
			st = append(st, s.Font(sp.Font))
		}
		if sp.Size > 0 {
			st = append(st, s.FontSize(sp.Size))
		}
		if sp.Weight > 0 {
			st = append(st, s.FontWeight(sp.Weight))
		}
		if sp.Color.A > 0 {
			st = append(st, s.TextColor(nc(sp.Color)))
		}
		if sp.LetterSpacing != 0 {
			st = append(st, s.LetterSpacing(sp.LetterSpacing))
		}
		if sp.Features != "" {
			st = append(st, s.FontFeatures(sp.Features))
		}
		out[i] = nui.Span{Text: sp.Text, Style: s.Of(st...)}
	}
	return out
}
