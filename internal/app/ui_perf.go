package app

import (
	"fmt"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/diag"
)

// 性能面板 is a line of readings in the empty part of the title bar, which a
// press grows into a pane: how the app does in words first, then a minute of
// frames, the memory, and a report to copy. The line is for watching while
// the app is used; the pane goes as a menu does, on a press outside or Esc.
const (
	perfLineH = 28
	perfPaneW = 320
	perfPaneR = 20
	perfPadX  = 21
)

// perfWarn marks what is not as it should be, and only that.
func perfWarn(dark bool) s.Color {
	if dark {
		return s.Hex("#ffb84d")
	}
	return s.Hex("#c2410c")
}

// perfRight is how far from the window's right edge the line ends: left of
// the buttons beside the window's own, the page's or Now Playing's, on its
// way between them as that opens.
func (a *app) perfRight(bar float32) float32 {
	page := bar + 10 + 2*(17+16) + 4 + 8
	np := bar + 14 + 2*npTopButton + npTopGap + 10
	if runtime.GOOS == "linux" {
		np += 22 + 16 + 2*npTopGap - 14 // the chevron that closes it
	}
	return lerp(page, np, a.npAt())
}

// perfFit is what of the line there is room for.
type perfFit struct{ mem, frames, cpu, gpu, slow bool }

// any reports whether there is a line at all.
func (f perfFit) any() bool { return f.mem || f.slow }

// perfFits is what fits in room of v: what is wrong first, then the memory,
// the frames, the CPU and the GPU. The widths are of the default font, each
// with the gap before it.
func perfFits(room float32, v perfShown) (f perfFit) {
	digits := func(n int) float32 { return 7.5 * float32(len(fmt.Sprint(n))) }
	mem := 14 + 56 + digits(v.mem)
	if v.memHot {
		mem += 13
	}
	room -= 2*13 + 12
	fits := func(w float32) bool {
		if room < w {
			room = 0 // nothing less wanted takes its place
			return false
		}
		room -= w
		return true
	}
	if v.slow > 0 {
		f.slow = fits(14 + 13 + 29 + digits(v.slow))
	}
	f.mem = fits(mem)
	f.frames = fits(108)
	f.cpu = fits(76)
	f.gpu = fits(76)
	return f
}

// perfLayer is the line and its pane, and has the app measured while they
// show.
func (a *app) perfLayer() {
	m, c := a.perfOf(), ui.Current()
	a.watchPerfFrames()
	m.open, m.out = false, false
	win, bar := c.Size(), c.TitleBar()
	dark := now(func() bool { return a.npAt() > 0.5 })
	night := now(func() bool { return a.npAt() > 0.5 || a.pal.dark })
	ink := func(of func(paneInk) s.Color) func() s.Color { return func() s.Color { return of(a.inkOn(dark())) } }
	text, muted := ink(func(i paneInk) s.Color { return i.text }), ink(func(i paneInk) s.Color { return i.muted })
	warn := func() s.Color { return perfWarn(night()) }
	v := m.shown.Get

	right := now(func() float32 { return a.perfRight(bar.Get().Right) })
	top := func() float32 { return (topBar() - perfLineH) / 2 }
	fits := ui.NewMemo(now(func() perfFit {
		w := win.Get().Width
		left := w/2 + 34 // the chevron that closes Now Playing, in the middle
		if a.npAt() < 0.5 {
			left = 20 + a.sideWidth(w) + 2*(18+16) + 4
			if n := a.perfOf().beside.Get(); n > 0 {
				left += n + 8
			}
		}
		return perfFits(w-left-right(), v())
	}))

	// How far the pane has grown out of the line, which goes as it does.
	way := ui.NewSignal[*ui.Animated](nil).OwnedWrite()
	grownBy := func() float32 {
		if k := way.Get(); k != nil {
			return clamp01(k.Get())
		}
		return 0
	}
	calm := easedOn(func() bool { return a.nowPlaying && a.more.npCalm.calm }, npRevealing)

	dot := func(size, gap float32) {
		ui.Box().Style(square(size), s.Radius(999), s.Shrink(0), s.Margin(0, gap, 0, 0), s.Background(warn))
	}
	out := now(func() bool { return m.open })
	line := ui.ButtonBase().Label("性能面板").FocusRing(false).Style(s.Position(s.Absolute), s.Right(right), s.Top(top), s.Height(perfLineH),
		s.PaddingX(13), s.Gap(14), s.Radius(14), s.Align(s.Center), s.TextColor(text), s.FontSize(12), s.FontWeight(600), s.FontFeatures("tnum"),
		turnColors,
		ui.LiveOpacity(func() float32 { return (1 - smoothstep(0, 0.18, grownBy())) * (1 - calm.Get()) })).
		// Under the open pane it takes no press: the one that shuts the pane
		// would open it again.
		PassThrough(func() bool { return m.shown.Get().mem == 0 || calm.Get() > 0.5 || out() })
	over := hovering(line)
	line.Style(s.Background(ink(func(i paneInk) s.Color {
		veil := i.hover
		if over.Get() {
			veil = i.press
		}
		if dark() {
			return veil
		}
		// The page scrolls under it: of the page's color, half through.
		return veil.Over(a.pageTone().Alpha(0.5))
	})))
	line.Style(s.Invisible(func() bool { return !fits.Get().any() || v().mem == 0 }))
	line.Children(func() {
		item := func(label string, hot func() bool, value func() string) {
			ui.Row().Style(s.Align(s.Center), s.Shrink(0)).Children(func() {
				ui.Show(hot, func() { dot(7, 6) })
				ui.Text(label).Style(s.FontWeight(400), s.TextColor(muted), s.Margin(0, 5, 0, 0), s.SingleLine(true))
				ui.Text(value).Style(s.SingleLine(true))
			})
		}
		ui.Show(func() bool { return fits.Get().mem }, func() {
			item("内存", func() bool { return v().memHot }, func() string { return fmt.Sprintf("%d MB", v().mem) })
		})
		ui.Show(func() bool { return fits.Get().cpu }, func() { item("CPU", just(false), func() string { return v().cpu }) })
		ui.Show(func() bool { return fits.Get().gpu && v().gpu != "" }, func() { item("GPU", just(false), func() string { return v().gpu }) })
		ui.Show(func() bool { return fits.Get().frames }, func() { item("画面", just(false), func() string { return v().frames }) })
		ui.Show(func() bool { return fits.Get().slow }, func() { item("慢帧", just(true), func() string { return fmt.Sprint(v().slow) }) })
		ui.Icon(iconDown).Style(square(12), s.TextColor(muted), s.Shrink(0))
	})
	open := func() {
		a.growFrom("perf", line, perfLineH/2)
		m.open, m.out = true, true
		m.show()
	}
	line.OnClick(open)
	shut := func() {
		// Back into the line as wide as it is by now.
		a.growFrom("perf", line, perfLineH/2)
		m.open = false
	}
	// The pane goes with what it opened over, a page or Now Playing.
	follow(func() bool { return a.nowPlaying }, func(_, _ bool) {
		if m.open {
			shut()
		}
	})

	a.growing("perf", func() bool { return m.open }, growOpen, func(g *grown) {
		way.Set(g.k)
		ui.OnCleanup(func() {
			way.Set(nil)
			m.out = false
		})
		pane := a.growPane(g, growSpec{
			full: func() ui.Rect {
				w := win.Get().Width
				r := ui.Rect{X: w - right() - perfPaneW, Y: top(), W: perfPaneW}
				if a.npAt() > 0.5 && r.X < w/2+34 {
					r.Y = topBar() // under the chevron that closes Now Playing
				}
				return r
			},
			guess: 340, radius: perfPaneR, solid: true, fill: now(a.perfPlate), back: open,
		}, func(body ui.Element) {
			body.Style(s.Padding(18, perfPadX, perfPadX, perfPadX), s.TextColor(text), s.FontSize(13), s.FontFeatures("tnum"))
			body.Children(func() { a.perfBody(m, text, muted, warn, dot, shut) })
		})
		edge := func() s.Color {
			if night() {
				return white.Alpha(0.12)
			}
			return s.RGBA(0, 0, 0, 0.06)
		}
		pane.Style(s.BorderWidth(0.5), s.BorderColor(edge))
		pane.Label("性能面板").Children(func() {
			b := iconButton(iconUp, 14, muted, "收起性能面板")
			b.Style(s.Position(s.Absolute), s.Right(12), s.Top(17), ui.LiveOpacity(func() float32 { return smoothstep(0.3, 0.8, grownBy()) }))
			b.OnClick(shut).IgnoreInput(func() bool { return !g.open() })
		})
		pane.OnPressOutside(func() {
			if g.open() {
				shut()
			}
		})
		escapes(pane, g.open, shut)
	})
}

// perfPlate is the pane's color: that of what it lies over, with the cover's
// or the listener's picture's in it, for its words to read. In the dark it is
// the calendar's, which it opens over. Glass would do as much, and cost some
// of what the pane measures.
func (a *app) perfPlate() s.Color {
	plate := func(art *artwork, tone s.Color) s.Color {
		deep, rich, _ := deckColors(art, tone)
		return deep.Mix(rich, 0.6)
	}
	if a.npAt() > 0.5 {
		if art := a.npArt; art != nil && len(art.palette) > 0 {
			return plate(art, art.palette[0].Mix(s.RGB(0, 0, 0), 0.6))
		}
		return a.paneOverDark()
	}
	switch tone := a.pageTone(); {
	case tone == a.pal.bg:
		return a.pal.pane
	case a.pal.dark:
		return plate(a.pageGlass.shown, tone)
	default:
		return tone.Mix(a.pal.pane, 0.5)
	}
}

// perfBody is what the pane holds. It is as tall whatever it says.
func (a *app) perfBody(m *perfMeter, text, muted, warn func() s.Color, dot func(size, gap float32), shut func()) {
	v := m.shown.Get
	janky := func() bool { return v().verdict == perfJanky }
	// Pressed where the line was, it shuts, as the chevron does.
	ui.Row().Style(s.Height(28), s.Align(s.Center)).OnClick(shut).Children(func() {
		ui.Show(janky, func() { dot(8, 8) })
		ui.Text(func() string {
			return [...]string{perfSmooth: "流畅", perfIdle: "空闲", perfJanky: "有点卡"}[v().verdict]
		}).
			Style(s.FontSize(20), s.FontWeight(700), s.LetterSpacing(-0.3))
	})
	ui.Text(func() string { return v().why }).Style(s.Margin(2, 0, 0, 0), s.Height(18), s.FontSize(12.5), s.SingleLine(true), s.TextColor(func() s.Color {
		if janky() || v().memHot {
			return text()
		}
		return muted()
	}))

	wave := ui.Box().Label("近一分钟每秒最慢的一帧").Style(s.Height(30), s.Margin(16, 0, 8, 0))
	redrawn(wave, func() { v(); text(); warn() })
	wave.Draw(func(p *ui.Painter, r ui.Rect) {
		bars, plain, bad := m.shown.Peek().bars, ui.Untrack(text), ui.Untrack(warn)
		step := (r.W - 3) / (perfBars - 1)
		for i, b := range bars {
			h, c := float32(b.h), plain.Alpha(0.42)
			switch {
			case b.h == 0:
				h, c = 3, plain.Alpha(0.2)
			case b.bad:
				c = bad
			}
			p.Fill(ui.Rect{X: r.X + float32(i)*step, Y: r.Y + r.H - h, W: 3, H: h}, c, 1.5)
		}
	})
	row := func(label, value func() string) {
		ui.Row().Style(s.Height(20), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(label).Style(s.TextColor(muted))
			ui.Text(value).Style(s.FontWeight(600))
		})
	}
	row(just("画面"), func() string {
		if n := v().slow; n > 0 {
			return fmt.Sprintf("%s，慢帧 %d", v().frames, n)
		}
		return v().frames
	})

	ui.Box().Style(s.Height(20))
	row(func() string {
		if v().shared {
			return "内存（含与其他程序共享的）"
		}
		return "内存"
	}, func() string { return fmt.Sprintf("%d MB", v().mem) })
	shades := [3]float32{0.85, 0.42, 0.24}
	parts := func() [3]int { v := v(); return [3]int{v.used, v.spare, v.rest} }
	split := ui.Box().Style(s.Height(6), s.Margin(9, 0))
	redrawn(split, func() { v(); text() })
	split.Draw(func(p *ui.Painter, r ui.Rect) {
		parts, plain := ui.Untrack(parts), ui.Untrack(text)
		const gap = 2
		all, x := float32(max(parts[0]+parts[1]+parts[2], 1)), r.X
		for i, n := range parts {
			// Never so narrow that its round ends overlap.
			w := max((r.W-2*gap-3*6)*float32(n)/all+6, 6)
			p.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: r.H}, plain.Alpha(shades[i]), 3)
			x += w + gap
		}
	})
	ui.Row().Style(s.Height(18), s.Align(s.Center), s.Justify(s.SpaceBetween), s.FontSize(12), s.TextColor(muted)).Children(func() {
		for i, name := range [...]string{"程序", "可回收", "图形和系统"} {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Box().Style(square(6), s.Radius(999), s.Background(func() s.Color { return text().Alpha(shades[i]) }))
				ui.Text(func() string { return fmt.Sprintf("%s %d", name, parts()[i]) })
			}).Tooltip([...]string{"歌单、歌词、封面等正在用的数据", "用过、暂时留着的内存，闲下来会还给系统", "界面、显卡驱动和系统组件用的内存"}[i])
		}
	})

	ui.Box().Style(s.Height(20))
	ui.Row().Children(func() {
		cell := func(label string, align func() s.Alignment, value func() string) {
			ui.Column().Style(s.Grow(1), s.Basis(0), s.Align(align)).Children(func() {
				ui.Text(label).Style(s.FontSize(12), s.LineHeight(1.5), s.TextColor(muted))
				ui.Text(value).Style(s.FontWeight(600), s.LineHeight(1.5))
			})
		}
		ui.Show(func() bool { return v().video != "" }, func() { cell("显存", just(s.Start), func() string { return v().video }) })
		cell("CPU", func() s.Alignment {
			switch v := v(); {
			case v.video == "":
				return s.Start
			case v.gpu == "":
				return s.End
			}
			return s.Center
		}, func() string { return v().cpu })
		ui.Show(func() bool { return v().gpu != "" }, func() { cell("GPU", just(s.End), func() string { return v().gpu }) })
	})

	ui.Row().Style(s.Gap(8), s.Margin(20, 0, 0, 0)).Children(func() {
		c := ui.Current()
		button := func(label func() string) ui.Element {
			b := ui.ButtonBase().FocusRing(false).Style(s.Grow(1), s.Basis(0), s.Height(36), s.Radius(14), centered,
				turnColors, a.pressTo(0.96))
			over := hovering(b)
			b.Style(s.Background(func() s.Color { return text().Alpha(pick2(over.Get(), float32(0.14), 0.08)) }))
			b.Children(func() { ui.Text(label).Style(s.FontWeight(600), s.SingleLine(true)) })
			return b
		}
		fresh := func() bool { return !m.copied.IsZero() && c.Now().Sub(m.copied) < copiedFor }
		tick := ticking(func() time.Duration { return copiedFor - c.Now().Sub(m.copied) }, fresh)
		button(now(func() string {
			tick()
			switch {
			case fresh() && m.failed:
				return "复制失败"
			case fresh():
				return "已复制"
			}
			return "复制报告"
		})).OnClick(func() { m.failed, m.copied = copyText(a.perfReport()) != nil, c.Now() })
		button(just("打开记录")).OnClick(func() {
			if path := diag.PerfPath(); path != "" {
				mygo.Shell.ShowItemInFolder(path)
			}
		})
	})
}
