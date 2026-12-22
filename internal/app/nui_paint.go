package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// painter is what the app's drawings draw with: a window's Painter
// (winPainter), or in a test one that notes what is drawn.
type painter interface {
	Now() time.Time
	Scale() float32
	Accelerated() bool
	AnimationFrame()
	AnimationFrameRate(fps float32)
	After(d time.Duration)
	Within(d, slack time.Duration)

	Fill(r ui.Rect, c s.Color, radius float32)
	FillGradient(r ui.Rect, g ui.LinearGradient, radius float32)
	Stroke(r ui.Rect, c s.Color, radius, width float32)
	Shadow(r ui.Rect, radius, x, y, blur, spread float32, c s.Color)
	Line(x0, y0, x1, y1, width float32, c s.Color)
	FillPath(path *ui.Path, c s.Color)
	FillPathGradient(path *ui.Path, g ui.LinearGradient)
	StrokePath(path *ui.Path, width float32, c s.Color)
	StrokePathGradient(path *ui.Path, width float32, g ui.LinearGradient)
	Icon(icon *ui.SVG, r ui.Rect, c s.Color)
	ImageRegion(pic *ui.Bitmap, src, dst ui.Rect, opts ...ui.ImageOptions)
	RichText(x, y, width float32, spans ...ui.Span) (w, h float32)
	MeasureText(width float32, spans ...ui.Span) (w, h float32)

	Clip(r ui.Rect, radius float32, fn func())
	Transform(m ui.Matrix, fn func())
}

// winPainter is a window's Painter as a painter.
type winPainter struct{ *ui.Painter }

var _ painter = winPainter{}

// drawn is fn, a drawing of the app's, for an element's Draw.
func drawn(fn func(p painter, r ui.Rect)) func(*ui.Painter, ui.Rect) {
	return func(p *ui.Painter, r ui.Rect) { fn(winPainter{p}, r) }
}

func (p winPainter) After(d time.Duration)         { p.RepaintAfter(d) }
func (p winPainter) Within(d, slack time.Duration) { p.RepaintWithin(d, slack) }

func (p winPainter) Stroke(r ui.Rect, c s.Color, radius, width float32) {
	p.Border(r, c, width, radius)
}

func (p winPainter) MeasureText(width float32, spans ...ui.Span) (w, h float32) {
	// Over the smallest span's size, as RichText lays them out.
	size := float32(0)
	for _, sp := range spans {
		if v := s.Resolve(sp.Style).FontSize(); v > 0 && (size == 0 || v < size) {
			size = v
		}
	}
	if size == 0 {
		size = p.Theme().FontSize
	}
	l := ui.ShapeRichText(spans, s.Of(s.Font(p.Theme().Font), s.FontSize(size)), width)
	return l.Width, l.Height
}

// drawPic draws pic over r, as opaque as in; nothing while there is none.
func drawPic(p painter, pic *ui.Bitmap, r ui.Rect, in float32) {
	if pic != nil {
		p.ImageRegion(pic, ui.Rect{}, r, ui.ImageOptions{Tint: white.Alpha(in)})
	}
}

// drawArt is drawPic of a cover, which may be loading.
func drawArt(p painter, art *artwork, r ui.Rect, in float32) { drawPic(p, bitmap(art), r, in) }

// spanOf is words of a drawing, size tall in the color c, with what else
// more says of them.
func spanOf(text string, size float32, c s.Color, more ...s.Attr) ui.Span {
	return ui.Span{Text: text, Style: s.Of(s.FontSize(size), s.TextColor(c), s.Of(more...))}
}
