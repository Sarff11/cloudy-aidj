package app

import (
	"time"

	"github.com/egoist/mygo/style"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Skeletons stand in for what is loading: gray blocks in its shape, which
// it takes the place of without moving anything, and over them a lighter
// band sweeping, across all the blocks of a view in step.

// shimmer is how the blocks of a skeleton look.
type shimmer struct {
	base, sheen style.Color
	span        float32 // the width the band crosses: the window's
	still       bool    // the desktop asks for less motion: no band
}

const (
	shimmerPeriod = 1600 * time.Millisecond
	shimmerSweep  = 1100 * time.Millisecond // of the period, the band crossing; then it rests
	shimmerBand   = 260                     // DIPs
)

// pageShimmer is the shimmer of the pages, on their background.
func (a *app) pageShimmer() shimmer {
	a.sawSkeleton()
	return shimmer{
		base:  s.LightDark(s.RGBA(0, 0, 0, 0.06), white.Alpha(0.07)),
		sheen: s.LightDark(s.RGBA(0, 0, 0, 0.022), white.Alpha(0.13)),
	}.in()
}

// npShimmer is the shimmer over the now playing view's backdrop.
func npShimmer() shimmer {
	return shimmer{base: white.Alpha(0.1), sheen: white.Alpha(0.2)}.in()
}

func (m shimmer) in() shimmer {
	c := ui.Current()
	m.span = c.Size().Peek().Width
	m.still = c.Preferences().ReduceMotion
	return m
}

// paint fills r, its corners rounded by radius, as a block of the skeleton.
func (m shimmer) paint(p *ui.Painter, r ui.Rect, radius float32) {
	if m.still || r.W <= 0 {
		p.Fill(r, m.base, radius)
		return
	}
	at := time.Duration(p.Now().UnixNano() % int64(shimmerPeriod))
	if at >= shimmerSweep {
		p.Fill(r, m.base, radius)
		p.RepaintAfter(shimmerPeriod - at)
		return
	}
	p.AnimationFrameRate(60)
	t := float32(at) / float32(shimmerSweep)
	x := -shimmerBand/2 + t*(m.span+shimmerBand)
	if x+shimmerBand/2 < r.X || x-shimmerBand/2 > r.X+r.W {
		p.Fill(r, m.base, radius)
		return
	}
	// The band's place along the block, which it may lie partly beyond.
	along := func(x float32) float32 { return (x - r.X) / r.W }
	p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: m.base, At: along(x - shimmerBand/2)},
		{Color: m.sheen, At: along(x)},
		{Color: m.base, At: along(x + shimmerBand/2)},
	}}, radius)
}

// bone is a block of the skeleton, as big as it is laid out.
func (m shimmer) bone(radius float32) ui.Element {
	return ui.Box().Style(s.Shrink(0)).Draw(func(p *ui.Painter, r ui.Rect) { m.paint(p, r, radius) })
}

// text is a line of text at size, as tall as the line and as wide as it
// is laid out, its block the height of the letters.
func (m shimmer) text(size, lineHeight float32) ui.Element {
	return ui.Box().Style(s.Shrink(0), s.Height(size*lineHeight)).Draw(func(p *ui.Painter, r ui.Rect) {
		h := size * 0.78
		m.paint(p, ui.Rect{X: r.X, Y: r.Y + (r.H-h)/2, W: r.W, H: h}, h*0.32)
	})
}

// boneWidths vary the lines of a skeleton, as the lengths of what they
// stand for do, as percentages.
var boneWidths = [...]float32{62, 44, 78, 53, 70, 38, 66, 49, 82, 57, 41, 73}

func boneWidth(i int) float32 { return boneWidths[i%len(boneWidths)] }

// Skeletons of the pages, shaped as homePage, chartsPage, trackRows and
// the cards they show.

func (a *app) homeSkeleton(m shimmer) {
	m.bone(dailyRadius).Style(s.Height(dailyHeight), s.Margin(0, 0, deckPeek+deckBoard, 0))
	// In the order of the page to come, those it hides left out (#228).
	for _, id := range a.settings.homeOrder() {
		if !a.settings.homeOn(id) {
			continue
		}
		switch id {
		case "daily":
			if a.profile != nil {
				a.section("今日为你推荐")
				a.playlistCardsSkeleton(m, 1, 168, false)
			}
		case "charts":
			a.section("官方榜单")
			a.chartCardsSkeleton(m)
		case "playlists":
			a.recommendedPlaylists()
		}
	}
}

func (a *app) chartCardsSkeleton(m shimmer) {
	grid(a.chartColumns()).Style(s.Gap(20)).Children(func() {
		for i := range 4 {
			ui.Row().Style(s.Gap(14), s.Padding(12), s.Radius(14), s.Align(s.Center), s.Background(pal.hover)).Children(func() {
				m.bone(8).Style(square(84))
				ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(5)).Children(func() {
					m.text(14, 1.3).Style(s.Width(s.Percent(46)))
					for j := range 3 {
						m.text(12, 1.3).Style(s.Width(s.Percent(boneWidth(i*3 + j))))
					}
				})
			})
		}
	})
}

// playlistCardsSkeleton is lines lines of playlistCard's cards, in columns
// at least min DIPs wide, with a line for how often they update if freq.
func (a *app) playlistCardsSkeleton(m shimmer, lines int, min float32, freq bool) {
	cols := a.columns(min)
	grid(cols).Style(s.GapX(20), s.GapY(28)).Children(func() {
		ui.DynamicOn(cols, func(n int) {
			for i := range n * lines {
				ui.Column().Style(s.Gap(10), s.Align(s.Stretch)).Children(func() {
					m.bone(14).Style(s.AspectRatio(1))
					ui.Column().Style(s.Gap(0)).Children(func() {
						m.text(13, 1.35).Style(s.Width(s.Percent(92)))
						m.text(13, 1.35).Style(s.Width(s.Percent(boneWidth(i))))
					})
					if freq {
						m.text(12, 1.3).Style(s.Width(s.Percent(40)), s.Margin(-6, 0, 0, 0))
					}
				})
			}
		})
	})
}

// trackSkeleton is trackRows while its tracks load: rows of blocks under
// the header, which may hold blocks of its own.
func (a *app) trackSkeleton(m shimmer, covers bool, header func()) {
	h := ui.Current().Size().Peek().Height
	wide := func() bool { return a.pageWidth() > 820 }
	top, bottom := a.insets()
	sk := ui.Column().Style(fills, s.Overflow(s.Clip), s.Padding(top+pageGap, pagePad-12, bottom+32, pagePad-12))
	if a.motion != motionOff {
		// It fades as the content comes in over it, rather than go at once.
		sk.Style(s.Exit(s.Opacity(0)), ui.Animate(&ui.Transition{Opacity: true, Animation: motionLeave}))
	}
	sk.Children(func() {
		header()
		for i := range max(8, int(h/songRowH)) {
			ui.Row().Style(s.Height(songRowH), s.Shrink(0), s.PaddingX(12), s.Gap(14), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(26), centered).Children(func() { m.text(13, 1.3).Style(s.Width(12)) })
				if covers {
					m.bone(8).Style(square(38))
				}
				ui.Column().Style(s.Grow(3), s.Basis(0), s.MinWidth(0), s.Gap(3)).Children(func() {
					m.text(14, 1.3).Style(s.Width(s.Percent(boneWidth(i) * 0.8)))
					m.text(12.5, 1.3).Style(s.Width(s.Percent(boneWidth(i+5) * 0.55)))
				})
				when(wide, func() {
					ui.Box().Style(s.Grow(2), s.Basis(0), s.MinWidth(0)).Children(func() {
						m.text(12.5, 1.3).Style(s.Width(s.Percent(boneWidth(i+3) * 0.8)))
					})
				})
				ui.Box().Style(square(32))
				ui.Row().Style(s.Width(44), s.Justify(s.End)).Children(func() { m.text(12.5, 1.3).Style(s.Width(30)) })
			})
		}
	})
}

// playlistHeaderSkeleton is playlistHeader while the playlist loads.
func (a *app) playlistHeaderSkeleton(m shimmer) {
	ui.Row().Style(s.Gap(28), s.Align(s.End), s.Padding(0, 0, 68, 0)).Children(func() {
		// The card opened gave its cover: it needs no skeleton.
		if url := a.heldCover(); url != "" {
			a.headCover(just(url))
		} else {
			m.bone(14).Style(square(212))
		}
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(8)).Children(func() {
			m.text(12, 1.3).Style(s.Width(36))
			m.text(30, 1.2).Style(s.Width(s.Percent(48)))
			m.text(13, 1.3).Style(s.Width(180))
			ui.Column().Style(s.Margin(2, 0, 0, 0)).Children(func() {
				m.text(12.5, 1.45).Style(s.Width(s.Percent(78)))
				m.text(12.5, 1.45).Style(s.Width(s.Percent(52)))
			})
			ui.Row().Style(s.Gap(10), s.Margin(10, 0, 0, 0)).Children(func() {
				m.bone(18).Style(s.Width(92), s.Height(36))
				m.bone(18).Style(s.Width(120), s.Height(36))
			})
		})
	})
}

// Skeletons of the now playing view.

// commentSkeleton is n of commentRow's comments.
func commentSkeleton(m shimmer, n int) {
	for i := range n {
		ui.Row().Style(s.Padding(12), s.Gap(12), s.Align(s.Start)).Children(func() {
			m.bone(17).Style(square(34))
			ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(6)).Children(func() {
				m.text(13, 1.3).Style(s.Width(60 + boneWidth(i)))
				ui.Column().Children(func() {
					m.text(15, 1.55).Style(s.Width(s.Percent(94)))
					if i%3 != 2 {
						m.text(15, 1.55).Style(s.Width(s.Percent(boneWidth(i + 2))))
					}
				})
				m.text(11.5, 1.3).Style(s.Width(96))
			})
		})
	}
}

// lyricsSkeleton is lyricsPane's lines while they load.
func lyricsSkeleton(m shimmer) {
	ui.Column().Style(s.Gap(6), s.Padding(0, 8, 0, 0)).Children(func() {
		for i := range 7 {
			ui.Box().Style(s.Padding(10, 12)).Children(func() {
				m.text(30, 1.25).Style(s.Width(s.Percent(boneWidth(i+1) * 0.9)))
			})
		}
	})
}

// stageSkeleton is stageLine's words while the lyrics load, f the size of
// the letters and w the stage's width.
func stageSkeleton(m shimmer, f, w func() float32) {
	ui.Row().Style(s.Wrap(true), centered, s.Padding(func() s.Edges { return s.Pad(0, w()*0.1) }), s.Gap(func() float32 { return f() * 0.35 })).Children(func() {
		for _, n := range []float32{2.2, 1.3, 3.1, 1.8} {
			m.bone(16).Style(s.Width(func() float32 { return f() * n }), s.Height(func() float32 { return f() * 0.85 }))
		}
	})
}

// qrSkeleton fills a QR code's room with what looks like one, at its
// size, its quiet zone pad: three finders, and modules between them.
func qrSkeleton(m shimmer, pad float32) ui.Element {
	return ui.Box().Draw(func(p *ui.Painter, r ui.Rect) {
		const n = 25
		cell := (min(r.W, r.H) - 2*pad) / n
		x0, y0 := r.X+(r.W-cell*n)/2, r.Y+(r.H-cell*n)/2
		at := func(x, y, w, h int) ui.Rect {
			return ui.Rect{X: x0 + float32(x)*cell, Y: y0 + float32(y)*cell, W: float32(w) * cell, H: float32(h) * cell}
		}
		finder := func(x, y int) bool { return (x < 8 || x >= n-8) && y < 8 || x < 8 && y >= n-8 }
		for _, f := range [][2]int{{0, 0}, {n - 7, 0}, {0, n - 7}} {
			x, y := f[0], f[1]
			for _, e := range []ui.Rect{at(x, y, 7, 1), at(x, y+6, 7, 1), at(x, y+1, 1, 5), at(x+6, y+1, 1, 5)} {
				m.paint(p, e, 0)
			}
			m.paint(p, at(x+2, y+2, 3, 3), cell*0.4)
		}
		// Modules, a run of them at a time, in a fixed pattern.
		for y := range n {
			run := -1
			for x := 0; x <= n; x++ {
				h := uint32(x*73856093^y*19349663) * 2654435761
				on := x < n && !finder(x, y) && h>>29 < 4
				switch {
				case on && run < 0:
					run = x
				case !on && run >= 0:
					m.paint(p, at(run, y, x-run, 1), cell*0.3)
					run = -1
				}
			}
		}
	})
}
