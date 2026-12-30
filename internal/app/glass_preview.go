package app

import (
	"sync"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// glassBackdrop is a picture the glass preview can lie over: a sky, and
// waves in it from mid to low, glossy with hi along their crests.
type glassBackdrop struct {
	label             string
	sky, mid, low, hi mygostyle.Color
}

// glassBackdrops are the preview's pictures: the first as vibedesign.tips's
// liquid glass demo has it, the last in the cover's colors.
var glassBackdrops = []glassBackdrop{
	{label: "海湾", sky: mygostyle.RGB(222, 232, 246), mid: mygostyle.RGB(70, 140, 240), low: mygostyle.RGB(10, 52, 178), hi: mygostyle.RGB(196, 240, 255)},
	{label: "晚霞", sky: mygostyle.RGB(255, 226, 208), mid: mygostyle.RGB(246, 124, 112), low: mygostyle.RGB(134, 38, 104), hi: mygostyle.RGB(255, 236, 196)},
	{label: "青柠", sky: mygostyle.RGB(228, 246, 222), mid: mygostyle.RGB(84, 200, 140), low: mygostyle.RGB(12, 100, 92), hi: mygostyle.RGB(220, 255, 206)},
	{label: "薰衣草", sky: mygostyle.RGB(236, 230, 250), mid: mygostyle.RGB(150, 128, 240), low: mygostyle.RGB(62, 38, 152), hi: mygostyle.RGB(242, 220, 255)},
	{label: "封面色"},
}

// glassBackdropOf returns picture i, the cover's for the last, darker in
// its sky in dark mode.
func glassBackdropOf(i int, cover mygostyle.Color, dark bool) glassBackdrop {
	i = min(max(i, 0), len(glassBackdrops)-1)
	b := glassBackdrops[i]
	if i == len(glassBackdrops)-1 {
		b.sky, b.mid, b.low, b.hi = cover.Mix(white, 0.82), cover, cover.Mix(mygostyle.RGB(0, 0, 0), 0.55), cover.Mix(white, 0.7)
	}
	if dark {
		b.sky = b.sky.Mix(mygostyle.RGB(18, 18, 24), 0.62)
		b.mid = b.mid.Mix(mygostyle.RGB(0, 0, 0), 0.18)
	}
	return b
}

// glassFlowSource paints the waves: four, one behind another, rolling
// slowly, each shaded down from its glossy crest.
const glassFlowSource = `package main

var Time float
var Sky vec4
var Mid vec4
var Low vec4
var Hi vec4

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	uv := pos / size
	t := Time
	col := mix(Sky.rgb, mix(Sky.rgb, Mid.rgb, 0.4), smoothstep(0.0, 0.7, uv.y))
	for i := 0; i < 4; i++ {
		n := float(i)
		x := uv.x*(1.5+0.3*n) + n*1.9
		crest := 0.26 + 0.17*n + 0.08*sin(x*2.1+t*(0.3+0.07*n)) + 0.035*sin(x*4.6-t*(0.42-0.05*n)+n) + 0.06*(0.5-uv.x)*(1.0-0.4*n)
		d := uv.y - crest
		body := mix(Mid.rgb, Low.rgb, (n+1.0)/4.0)
		shade := body * (1.0 - 0.3*smoothstep(0.0, 0.4, d))
		shade = mix(shade, Hi.rgb, 0.6*exp(-max(d, 0.0)*34.0))
		col = mix(col, shade, 0.94*smoothstep(-0.01, 0.02, d))
	}
	col += Hi.rgb * 0.14 * exp(-length(uv-vec2(0.12, 0.0))*2.4)
	return vec4(col, 1)
}
`

var glassFlowShader = sync.OnceValue(func() *shader.Shader { return shader.MustCompile(glassFlowSource) })

// glassPreview shows the glass as the two sliders under it set it, as they
// move: a small player of the panes' even glass (none of the bar's darker
// ends) over waves rolling by, whose picture can be chosen at its corner.
func (a *app) glassPreview() {
	s := &a.settings
	sv := &a.settingsView
	pv := &sv.glassPv
	picture := func() glassBackdrop {
		return glassBackdropOf(glassBackdropIndex(s.GlassPreviewBg), a.thumbTint(), a.pal.dark)
	}
	box := ui.Box().Style(mygostyle.Height(196), mygostyle.Radius(20), mygostyle.Margin(12, 20, 8, 20), mygostyle.Background(white.Alpha(0.06))).Label("玻璃预览")
	redrawn(box, func() { picture(); _ = s.PowerSaver })
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		w, h := int(r.W), int(r.H)
		if w < 2 || h < 2 {
			return
		}
		if pv.canvas == nil || pv.w != w || pv.h != h {
			pv.canvas, pv.w, pv.h = ui.NewCanvas(w, h), w, h
			pv.at = time.Time{}
		}
		still := p.ReduceMotion() || s.PowerSaver
		bg := picture()
		shown := previewBackdrop{style: bg.label, tint: bg.mid, fog: a.pal.dark, moving: !still}
		now := p.Now()
		if pv.start.IsZero() {
			pv.start = now
		}
		drift := float32(now.Sub(pv.start).Seconds())
		if still {
			drift = 4
		}
		if pv.at.IsZero() || shown != pv.shown || shown.moving && now.Sub(pv.at) >= backdropFrame-2*time.Millisecond {
			pv.at, pv.shown = now, shown
			pv.canvas.Draw(p, func(cp *ui.Painter) {
				b := ui.Rect{W: float32(w), H: float32(h)}
				if !cp.Accelerated() {
					cp.Fill(b, bg.mid, 0)
					return
				}
				glassFlowShader().Draw(cp, b, shader.Options{Uniforms: map[string]any{
					"Time": drift, "Sky": bg.sky, "Mid": bg.mid, "Low": bg.low, "Hi": bg.hi,
				}})
			})
		}
		p.Clip(r, 20, func() { p.Image(pv.canvas.Bitmap(), r, ui.Cover) })
		if shown.moving {
			p.RepaintAfter(backdropFrame)
		}
	})
	ink := func(alpha float32) func() mygostyle.Color {
		return now(func() mygostyle.Color {
			if a.pal.dark {
				return white.Alpha(alpha)
			}
			return mygostyle.RGB(22, 22, 28).Alpha(alpha)
		})
	}
	solid := ink(1)
	box.Children(func() {
		ui.Box().Style(fills, centered).Children(func() {
			l := here()
			card := ui.Column().Style(mygostyle.Width(292), mygostyle.Padding(16, 18), mygostyle.Gap(10), mygostyle.Radius(26), mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 14, Blur: 34, Spread: -10, Color: mygostyle.RGBA(0, 0, 0, 0.32)})).
				MaterialFunc(func() ui.Material {
					l.rev.Get()
					dark := a.pal.dark
					return barGlass{dark: dark, clear: s.glassClear(dark), bend: float32(s.GlassBend), surface: true, style: s.glassStyle(),
						veil: [2]float32{0.01, 0.01}, basis: 152}
				})
			card.Children(func() {
				ui.Row().Style(mygostyle.Gap(12), mygostyle.Align(mygostyle.Center)).Children(func() {
					cover := now(func() mygostyle.Color { bg := picture(); return bg.low.Mix(bg.mid, 0.45) })
					ui.Box().Style(mygostyle.Width(48), mygostyle.Height(48), mygostyle.Radius(14), mygostyle.Background(cover), centered, mygostyle.Shadow(mygostyle.BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 0, Color: mygostyle.RGBA(0, 0, 0, 0.25)})).Children(func() {
						ui.Icon(iconSparkles).Style(mygostyle.Width(20), mygostyle.Height(20), mygostyle.TextColor(white.Alpha(0.9)))
					})
					ui.Column().Style(mygostyle.Gap(2)).Children(func() {
						ui.Text("玻璃时光").Style(mygostyle.FontSize(16), mygostyle.FontWeight(700), mygostyle.TextColor(solid))
						ui.Text("Cloudy").Style(mygostyle.FontSize(13), mygostyle.TextColor(ink(0.6)))
					})
				})
				bar := ui.Box().Style(mygostyle.Height(22))
				redrawn(bar, func() { solid() })
				bar.Draw(func(p *ui.Painter, r ui.Rect) {
					y := r.Y + r.H - 4
					p.Fill(ui.Rect{X: r.X, Y: y - 2, W: r.W, H: 4}, solid().Alpha(0.16), 2)
					fill := ui.Rect{X: r.X, Y: y - 2, W: r.W * 0.36, H: 4}
					p.Fill(fill, solid().Alpha(0.82), 2)
					p.Fill(ui.Rect{X: fill.X + fill.W - 6, Y: y - 6, W: 12, H: 12}, white, 6)
				}).Children(func() {
					ui.Row().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Left(0), mygostyle.Right(0), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
						ui.Text("1:12").Style(mygostyle.FontSize(10.5), mygostyle.FontWeight(600), mygostyle.TextColor(ink(0.72)))
						ui.Text("-2:31").Style(mygostyle.FontSize(10.5), mygostyle.FontWeight(600), mygostyle.TextColor(ink(0.72)))
					})
				})
				ui.Row().Style(mygostyle.Justify(mygostyle.Center), mygostyle.Align(mygostyle.Center), mygostyle.Gap(30)).Children(func() {
					ui.Icon(iconPrev).Style(mygostyle.Width(18), mygostyle.Height(18), mygostyle.TextColor(ink(0.88)))
					ui.Icon(iconPause).Style(mygostyle.Width(22), mygostyle.Height(22), mygostyle.TextColor(ink(0.88)))
					ui.Icon(iconNext).Style(mygostyle.Width(18), mygostyle.Height(18), mygostyle.TextColor(ink(0.88)))
				})
			})
		})
		// The pictures to choose from, at the corner.
		ui.Row().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Right(14), mygostyle.Bottom(12), mygostyle.Gap(8)).Children(func() {
			for i := range glassBackdrops {
				label := glassBackdrops[i].label
				dot := ui.ButtonBase().Style(mygostyle.Width(18), mygostyle.Height(18), mygostyle.Radius(999),
					mygostyle.Background(now(func() mygostyle.Color { return glassBackdropOf(i, a.thumbTint(), false).mid })),
					mygostyle.BorderWidth(2), mygostyle.BorderColor(now(func() mygostyle.Color {
						if i == glassBackdropIndex(s.GlassPreviewBg) {
							return white.Alpha(0.95)
						}
						return white.Alpha(0.4)
					}))).FocusRing(false).Label("预览背景：" + label).Tooltip(label)
				dot.OnClick(func() {
					s.GlassPreviewBg = label
					if i == 0 {
						s.GlassPreviewBg = ""
					}
					a.changed()
				})
			}
		})
	})
}

// glassBackdropIndex returns the place in glassBackdrops of the picture
// labelled label, the first for one unknown.
func glassBackdropIndex(label string) int {
	for i, b := range glassBackdrops {
		if b.label == label {
			return i
		}
	}
	return 0
}
