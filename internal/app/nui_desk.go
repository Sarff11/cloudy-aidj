package app

import (
	"sync"
	"time"

	nui "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

// What the lyrics' windows of the new engine share.

// nDeskFamily is deskFamily for the new engine.
func (a *app) nDeskFamily() string {
	if a.settings.DeskFont != "" {
		return nFamilies(familyOf(a.settings.DeskFont))
	}
	return a.nLyricFamily()
}

// shownCover is the address of the cover of what plays, "" for none.
func (a *app) shownCover() string {
	if tr := a.pl.Current(); tr != nil {
		return tr.Album.ImageURL
	}
	return ""
}

// nLyricTick changes as the next line comes to be sung: what shows the line
// reads it.
func (a *app) nLyricTick(l *live) func() int {
	n, c := nui.NewSignal(0), nui.Current()
	stop := func() {}
	nui.Effect(func() {
		l.rev.Get()
		n.Get()
		stop()
		stop = func() {}
		if !a.pl.Playing() {
			return
		}
		lines, _ := a.shownLyrics()
		pos, wait := a.lyricPos(), time.Second
		if i := lyrics.Index(lines, pos); i+1 < len(lines) {
			wait = max(lines[i+1].At-pos, 30*time.Millisecond)
		}
		stop = c.After(wait, func() { n.Set(n.Peek() + 1) })
	})
	return n.Get
}

// nEdgeFade is deskScrollEffect for the new engine: it fades what slides
// along toward the ends it has more past. On the CPU, too slow for every
// frame, it leaves it cut there.
type nEdgeFade struct {
	off, run float32
	standing bool
	margin   nui.Point
}

func deskEdgeFade() *nEdgeFade { return &nEdgeFade{} }

func (f *nEdgeFade) set(off, run float32, standing bool) {
	f.off, f.run, f.standing = min(off, run), run, standing
}

func (f *nEdgeFade) EffectMargin() nui.Point { return f.margin }

func (f *nEdgeFade) PaintEffect(p *nui.Painter, box nui.Rect, content *nui.Bitmap, inset nui.Point) {
	fade := float32(deskScrollFade)
	if !p.Accelerated() && !deskEffectAlways {
		fade = 0
	}
	nEdgeShader().Effect(shader.Options{
		Uniforms:        map[string]any{"Off": f.off, "Run": f.run, "Fade": fade, "Standing": b2f(f.standing)},
		MaxSampleOffset: f.margin,
	}).PaintEffect(p, box, content, inset)
}

var nEdgeShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(deskScrollSource) })
