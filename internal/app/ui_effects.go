package app

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

// The sound effects, as a pane of their own from a song's details: on the
// left the presets, each drawn as the curve it makes; on the right what
// the sound is now, the ten bands as one curve to drag, the finer
// controls, and the sound placed round the head and in a room. They shape
// every song, and are kept.

// effectsView is the pane: open or not, and whether what was changed has
// yet to be heard at once and kept.
type effectsView struct {
	open    bool
	dirty   bool
	held    bool // a slider is being dragged
	nudged  bool // the wheel or a key moved a band and has yet to rest
	compare bool // the effects are off while 按住听原声 is held
}

// effectPreset is a starting point: the bands, and how much of the bass,
// the room, the voice and the evening out, and what it is called.
type effectPreset struct {
	id, label, desc string
	bands           [10]float64
	bass, width     float64
	vocal, loud     float64
}

// effectPresets are the presets the pane offers, the first leaving the
// sound as it is.
var effectPresets = []effectPreset{
	{"flat", "原声", "不做处理，保留录音原貌", [10]float64{}, 0, 0, 0, 0},
	{"pop", "流行", "人声靠前，节奏明快", [10]float64{-1, 0, 1.5, 3, 3.5, 2.5, 1, 0, 1, 1.5}, 0.15, 0.1, 0.2, 0},
	{"rock", "摇滚", "鼓点有力，吉他明亮", [10]float64{4, 3, 2, 0, -1.5, -1, 1, 2.5, 3.5, 4}, 0.2, 0.15, 0, 0},
	{"jazz", "爵士", "温暖松弛，像在小酒馆", [10]float64{3, 2, 1, 2, -1, -1, 0, 1, 2, 3}, 0, 0.2, 0, 0},
	{"classical", "古典", "层次开阔，弦乐通透", [10]float64{4, 3, 2, 1, -1, -1, 0, 2, 3, 4}, 0, 0.3, 0, 0},
	{"electronic", "电子", "低频饱满，高频闪亮", [10]float64{4, 3.5, 1, 0, -2, 1.5, 1, 1, 3, 4}, 0.35, 0.25, 0, 0},
	{"vocal", "人声", "突出歌声，听清每个字", [10]float64{-2, -2, -1, 1, 3, 4, 3.5, 1.5, 0, -1}, 0, 0, 0.6, 0},
	{"bass", "重低音", "低频下潜，鼓点更震撼", [10]float64{6, 5, 4, 2, 0, 0, 0, 0, 0, 0}, 0.5, 0, 0, 0},
	{"night", "夜间", "高音柔和，音量平稳不吵人", [10]float64{0, 0, 0, 0, 0, 0, -1, -2, -3.5, -5}, 0, 0, 0, 0.6},
}

// customPreset is what the effects are once the listener shaped them.
const customPreset = "custom"

// iconHeadphones is the icon of 按住听原声.
var iconHeadphones = strokeIcon(`<path d="M4 15v-3a8 8 0 0 1 16 0v3"/><path d="M4 15h3v5H5a1 1 0 0 1-1-1z"/><path d="M20 15h-3v5h2a1 1 0 0 0 1-1z"/>`)

func (a *app) openEffects() {
	a.effects.open = true
	a.redraw()
}

// effectsChanged has what plays shaped as the settings say: heard at once
// once no slider is held, rather than after the second decoded ahead, and
// kept then.
func (a *app) effectsChanged() {
	a.pl.SetEffects(a.currentEffects(), false)
	a.effects.dirty = true
}

// effectsSettle hears and keeps what changed, once nothing is held and the
// wheel and the keys rest.
func (a *app) effectsSettle() {
	if !a.effects.dirty || a.effects.held || a.effects.nudged {
		return
	}
	a.effects.dirty = false
	a.pl.SetEffects(a.currentEffects(), true)
	a.settings.save()
}

// usePreset starts from p, turning the effects on.
func (a *app) usePreset(p effectPreset) {
	// Where the sound comes from and the room it plays in go with any.
	was, e := a.settings.Effects, presetEffects(p)
	e.Spatial, e.Orbit, e.Room = was.Spatial, was.Orbit, was.Room
	a.settings.Effects = e
	a.settings.EffectsPreset = p.id
	a.effectsChanged()
}

// shaped marks the effects the listener's own, turned on, as the curve or
// a finer control moved.
func (a *app) shaped() {
	a.settings.Effects.On = true
	a.settings.EffectsPreset = customPreset
	a.effectsChanged()
}

// presetLabel names the preset the effects are at.
func (a *app) presetLabel() string {
	for _, p := range effectPresets {
		if p.id == a.settings.EffectsPreset {
			return p.label
		}
	}
	switch a.settings.EffectsPreset {
	case customPreset:
		return "自定义"
	case smartPreset:
		return "智能音效"
	case moodPreset:
		return "情绪调音"
	}
	return effectPresets[0].label
}

// presetDesc says in a line what the preset the effects are at does: for
// those that choose themselves, what they chose for this song.
func (a *app) presetDesc() string {
	e := a.settings.Effects
	switch {
	case !e.On:
		return "音效已关闭，选一个预设就会打开"
	case a.effects.compare:
		return "正在听原声，松开恢复"
	}
	for _, p := range effectPresets {
		if p.id == a.settings.EffectsPreset {
			return p.desc
		}
	}
	switch a.settings.EffectsPreset {
	case smartPreset:
		if a.auto.note != "" {
			return a.auto.note + " · 每首歌自动挑选，切歌时平滑过渡"
		}
		return "按歌曲的曲风，每首歌自动挑选最合适的预设"
	case moodPreset:
		if a.auto.note != "" {
			return a.auto.note
		}
		return "读取歌曲的情绪标签和歌词，按情绪调音"
	}
	return "拖动曲线上的点调整，滚轮微调，双击归零"
}

// effectsFollowAuto shows, while the effects choose themselves, what they
// chose: the curve and the finer controls are where the song's are, so
// that moving one goes on from there.
func (a *app) effectsFollowAuto() {
	if a.effects.held || !a.autoOn() || a.auto.fx == nil {
		return
	}
	e, fx := &a.settings.Effects, a.auto.fx
	e.Bands, e.Bass, e.Treble, e.Width, e.Depth, e.Vocal, e.Loudness = fx.Bands, fx.Bass, fx.Treble, fx.Width, fx.Depth, fx.Vocal, fx.Loudness
}

// effectsDialog is the pane of the effects: the presets down the left, and
// on the right the curve, the finer controls, the space and the room.
func (a *app) effectsDialog() {
	v := &a.effects
	ink := a.inkOn(false)
	e := &a.settings.Effects
	win := ui.Current().Size()
	// What the effects chose for the song, shown as they choose it.
	type chosen struct {
		open, held bool
		fx         *player.Effects
		song       music.TrackKey
	}
	follow(func() chosen { return chosen{v.open, v.held, a.auto.fx, a.auto.song} }, func(is, _ chosen) {
		if is.open {
			a.effectsFollowAuto()
		} else if v.compare {
			a.effectsCompare(false)
		}
	})
	follow(func() bool { return v.dirty && !v.held && !v.nudged }, func(due, _ bool) {
		if due {
			a.effectsSettle()
			// So that the next change is seen as one.
			a.redraw()
		}
	})
	// Notches of the wheel and presses of the keys are heard and kept
	// together, as a drag is: each by itself would decode what plays again.
	c, stop := ui.Current(), func() {}
	nudged := func() {
		stop()
		v.nudged = true
		stop = c.After(bandRest, func() {
			v.nudged = false
			a.redraw()
		})
	}
	a.dialog("effects", 0.35, &v.open, func(panel ui.Element) {
		panel.Style(style.Width(func() float32 { return min(760, win.Get().Width-80) }),
			style.MaxHeight(func() float32 { return win.Get().Height - 56 }), style.TextColor(ink.text))
		a.dialogPane(panel, 26, false)
		panel.Children(func() {
			ui.Row().Style(style.Padding(20, 20, 12, 28), style.Gap(14), style.Align(style.Center)).Children(func() {
				ui.Text("音效").Style(style.FontSize(20), style.FontWeight(700), style.Grow(1))
				settingSwitch(&e.On, a.effectsChanged).Label("开启音效")
				iconButton(iconX, 16, ink.muted, "关闭").OnClick(func() { v.open = false })
			})
			ui.ScrollView().Style(style.Shrink(1), style.MinHeight(0), style.Padding(4, 28, 26, 28)).Children(func() {
				ui.Row().Style(style.Align(style.Stretch)).Children(func() {
					a.effectsRail(ink)
					ui.Box().Style(style.Width(1), style.Shrink(0), style.Background(ink.line), style.Margin(0, 24, 0, 22))
					ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0)).Children(func() {
						a.effectsNow(ink)
						a.equalizer(ink, nudged)
						a.effectsFine(ink)
						ui.Box().Style(style.Height(1), style.Background(ink.line), style.Margin(16, 0, 10, 0))
						a.effectsSpace(ink)
					})
				})
			})
		})
	})
}

// effectsCompare turns the effects off while 按住听原声 is held, and back
// as it lets go, heard at once either way.
func (a *app) effectsCompare(held bool) {
	if a.effects.compare == held {
		return
	}
	a.effects.compare = held
	fx := a.currentEffects()
	if held {
		fx.On = false
	}
	a.pl.SetEffects(fx, true)
	a.redraw()
}

// railHeading is a group's name in the presets' rail.
func railHeading(ink paneInk, title string, top float32) {
	ui.Text(title).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(ink.faint), style.Margin(top, 0, 6, 10))
}

// effectsRail is the presets down the left: those that choose themselves,
// those of a kind of music, each drawn as its curve, and the listener's own.
func (a *app) effectsRail(ink paneInk) {
	chosen := func(id string) func() bool {
		return now(func() bool { return a.settings.EffectsPreset == id })
	}
	drawn := func(col func() style.Color, draw func(*ui.Painter, ui.Rect, style.Color)) {
		box := ui.Box().Style(style.Width(30), style.Height(16), style.Shrink(0)).Draw(func(p *ui.Painter, r ui.Rect) { draw(p, r, col()) })
		redrawn(box, func() { col() })
	}
	ui.Column().Style(style.Width(176), style.Shrink(0), style.Gap(2)).Children(func() {
		railHeading(ink, "自动", 2)
		for _, m := range []struct {
			id, label string
			icon      *ui.SVG
		}{{smartPreset, "智能音效", iconWand}, {moodPreset, "情绪调音", iconHeart}} {
			a.railItem(m.label, chosen(m.id), func(col func() style.Color) {
				ui.Box().Style(style.Width(30), style.Height(16), style.Shrink(0), centered).Children(func() {
					ui.Icon(m.icon).Style(square(15), style.TextColor(col))
				})
			}).OnClick(func() { a.useAuto(m.id) })
		}
		railHeading(ink, "风格", 14)
		for _, p := range effectPresets {
			a.railItem(p.label, chosen(p.id), func(col func() style.Color) {
				drawn(col, func(pt *ui.Painter, r ui.Rect, col style.Color) { drawShape(pt, r, p.bands, col) })
			}).OnClick(func() { a.usePreset(p) })
		}
		ui.Box().Style(style.Height(1), style.Background(ink.line), style.Margin(8, 10, 8, 10))
		a.railItem("自定义", chosen(customPreset), func(col func() style.Color) {
			drawn(col, drawFaders)
		}).OnClick(func() {
			// From where the sound is now.
			if a.settings.EffectsPreset != customPreset {
				a.shaped()
			}
		})
	})
}

// railItem is a preset in the rail: its glyph and its name, on a quiet fill
// while it is chosen, the glyph in the accent while the effects are on.
func (a *app) railItem(label string, chosen func() bool, glyph func(col func() style.Color)) ui.Element {
	ink := a.inkOn(false)
	col := now(func() style.Color {
		switch {
		case !chosen():
			return ink.faint
		case a.settings.Effects.On:
			return pal.accent
		}
		return ink.muted
	})
	return ui.ButtonBase().Label(label).FocusRing(false).Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.Start),
		style.Height(32), style.Shrink(0), style.Radius(8), style.PaddingX(10), style.Gap(10), style.TextColor(ink.muted),
		style.Hover(style.Background(ink.text.Alpha(0.035)), style.TextColor(ink.text)), style.Pressed(style.Scale(0.98)), turnCard,
		style.When(chosen, style.Background(ink.hover), style.TextColor(ink.text), style.FontWeight(600),
			style.Hover(style.Background(ink.hover)))).Children(func() {
		glyph(col)
		ui.Text(label).Style(style.FontSize(13.5), style.SingleLine(true))
	})
}

// effectsNow is what the effects are at: the preset's name, what it does,
// and 按住听原声.
func (a *app) effectsNow(ink paneInk) {
	on := now(func() bool { return a.settings.Effects.On })
	ui.Row().Style(style.Align(style.Start), style.Gap(12)).Children(func() {
		ui.Column().Style(style.Grow(1), style.Shrink(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Text(now(a.presetLabel)).Style(style.FontSize(19), style.FontWeight(600), style.SingleLine(true), style.TextColor(func() style.Color {
				if !on() {
					return ink.muted
				}
				return ink.text
			}))
			ui.Text(now(a.presetDesc)).Style(style.FontSize(12.5), style.TextColor(ink.muted), style.MaxLines(2), style.LineHeight(1.4))
		})
		ui.ButtonBase().Label("按住听原声").FocusRing(false).Disabled(func() bool { return !on() }).Style(
			style.Direction(style.Horizontal), style.Align(style.Center), style.Height(28), style.PaddingX(12), style.Gap(6), style.Radius(999), style.Shrink(0),
			style.BorderWidth(0.5), style.BorderColor(ink.line), style.TextColor(ink.muted),
			style.Hover(style.Background(ink.hover)), style.Pressed(style.Background(ink.press)), turnColors,
			style.Disabled(style.Background(style.Transparent), style.Opacity(0.5))).Children(func() {
			ui.Icon(iconHeadphones).Style(square(14))
			ui.Text("按住听原声").Style(style.FontSize(12.5), style.SingleLine(true))
		}).OnPress(func(down bool) { a.effectsCompare(down && a.settings.Effects.On) })
	})
}

// eqHeight is how tall the equalizer's bands run.
const eqHeight = 128

// knobEQ is the size of a band's point on the curve.
const knobEQ = 10

// bandStep is how far a notch of the wheel or an arrow key moves a band, in
// dB, and bandDragStep the steps a drag snaps to.
const (
	bandStep     = 0.1
	bandDragStep = 0.5
)

// bandRest is how long the wheel and the keys rest before what they
// set is heard.
const bandRest = 300 * time.Millisecond

// equalizer is the ten bands as one curve, filled to the zero line, a
// point on it for each band to drag up or down. A preset chosen, the curve
// glides to its shape; held to hear the sound as it was, it lies flat.
// nudged is called as the wheel or a key moves a band.
func (a *app) equalizer(ink paneInk, nudged func()) {
	e := &a.settings.Effects
	// 1 while the curve is heard: in the accent.
	live := easedOn(func() bool { return e.On && !a.effects.compare }, motionHover)
	bands := now(func() [10]float64 {
		if a.effects.compare {
			return [10]float64{}
		}
		return e.Bands
	})
	glide := ui.Animation{Spring: ui.SpringOptions{Duration: 520 * time.Millisecond}}
	var shown [10]*ui.Animated
	for i, g := range bands() {
		shown[i] = ui.NewAnimated(float32(g), glide)
	}
	ui.Watch(bands, func(is, _ [10]float64) {
		for i, g := range is {
			if a.effects.held || a.motion != motionFull {
				shown[i].Jump(float32(g))
			} else {
				shown[i].Set(float32(g))
			}
		}
	})
	color := func(p *ui.Painter) style.Color {
		t := p.Theme()
		return t.Resolve(ink.faint).Mix(a.pal.accent, clamp01(live.Get()))
	}
	fill := now(func() style.Color { fill, _ := a.cardColors(); return fill })
	ui.Column().Style(style.Margin(14, 0, 0, 0), style.Padding(22, 8, 10, 8), style.Radius(14), style.Background(fill)).Children(func() {
		row := ui.Row().Style(style.Align(style.Stretch))
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			top := r.Y + knobEQ/2
			span := float32(eqHeight - knobEQ)
			yOf := func(g float32) float32 { return top + span*(1-(g+player.EffectRange)/(2*player.EffectRange)) }
			for _, g := range []float32{12, 6, -6, -12} {
				p.Fill(ui.Rect{X: r.X + 10, Y: yOf(g) - 0.5, W: r.W - 20, H: 1}, ink.text.Alpha(0.04), 0)
			}
			zero := yOf(0)
			p.Fill(ui.Rect{X: r.X + 10, Y: zero - 0.5, W: r.W - 20, H: 1}, ink.text.Alpha(0.1), 0)
			col := r.W / float32(len(shown))
			pts := make([]ui.Point, len(shown))
			for i, g := range shown {
				pts[i] = ui.Point{X: r.X + col*(float32(i)+0.5), Y: yOf(g.Get())}
			}
			area := (&ui.Path{}).MoveTo(pts[0].X, zero).LineTo(pts[0].X, pts[0].Y)
			curveThrough(area, pts)
			area.LineTo(pts[len(pts)-1].X, zero).Close()
			c := color(p)
			p.FillPath(area, c.Alpha(0.1))
			p.StrokePath(curveThrough((&ui.Path{}).MoveTo(pts[0].X, pts[0].Y), pts), 2, c)
		})
		redrawn(row, func() {
			live.Get()
			for _, g := range shown {
				g.Get()
			}
		})
		row.Children(func() {
			for i := range e.Bands {
				ui.Column().Style(style.Grow(1), style.Basis(0), style.Align(style.Center), style.Gap(6)).Children(func() {
					a.bandSlider(i, shown[i].Get, color, ink, nudged)
					ui.Text(freqLabel(player.EffectBands[i])).Style(style.FontSize(10.5), style.FontFeatures("tnum"), style.TextColor(ink.faint))
				})
			}
		})
	})
}

// curveThrough adds to path, which is at pts[0], a curve through the rest
// of pts, as smooth as Catmull-Rom makes it.
func curveThrough(path *ui.Path, pts []ui.Point) *ui.Path {
	for i := 0; i+1 < len(pts); i++ {
		p0, p1, p2, p3 := pts[max(i-1, 0)], pts[i], pts[i+1], pts[min(i+2, len(pts)-1)]
		path.CubeTo(p1.X+(p2.X-p0.X)/6, p1.Y+(p2.Y-p0.Y)/6, p2.X-(p3.X-p1.X)/6, p2.Y-(p3.Y-p1.Y)/6, p2.X, p2.Y)
	}
	return path
}

// drawShape draws bands small in r, a preset's glyph: its curve, ±7 dB
// to the edges.
func drawShape(p *ui.Painter, r ui.Rect, bands [10]float64, col style.Color) {
	pts := make([]ui.Point, len(bands))
	for i, g := range bands {
		g = max(-7, min(7, g))
		pts[i] = ui.Point{X: r.X + 1 + (r.W-2)*float32(i)/float32(len(bands)-1), Y: r.Y + r.H/2 - float32(g/7)*(r.H/2-1.5)}
	}
	p.StrokePath(curveThrough((&ui.Path{}).MoveTo(pts[0].X, pts[0].Y), pts), 1.5, col)
}

// drawFaders draws three faders small in r, the glyph of 自定义.
func drawFaders(p *ui.Painter, r ui.Rect, col style.Color) {
	for i, at := range []float32{0.35, 0.7, 0.5} {
		x := r.X + r.W*(0.25+0.25*float32(i))
		p.Fill(ui.Rect{X: x - 0.75, Y: r.Y + 1, W: 1.5, H: r.H - 2}, col.Alpha(0.55), 0.75)
		y := r.Y + 1 + (r.H-2)*(1-at)
		p.Fill(ui.Rect{X: x - 3, Y: y - 1.5, W: 6, H: 3}, col, 1.5)
	}
}

// bandSlider is band i, standing up over the curve: up lifts it, down
// cuts it, and the wheel over it or the arrow keys move it in finer steps,
// after which nudged is called. It shows its point on the curve at g, where the
// curve is drawn now, and its gain above while it is pointed at or held:
// a tooltip would cover that.
func (a *app) bandSlider(i int, g func() float32, color func(*ui.Painter) style.Color, ink paneInk, nudged func()) {
	e := &a.settings.Effects
	label := freqLabel(player.EffectBands[i]) + "Hz"
	ui.Box().Children(func() {
		value := sliderValue(&e.Bands[i])
		sl := ui.SliderBase(value, -player.EffectRange, player.EffectRange, ui.SliderOptions{Orientation: ui.Vertical, Step: bandDragStep}).
			Style(style.Width(28), style.Height(eqHeight), style.PaddingY(knobEQ/2), style.Cursor(style.CursorResizeNS)).
			FocusRing(false).Label(label)
		sl.OnChange(func() {
			e.Bands[i] = value.Get()
			a.shaped()
		})
		nudge := func(steps int) {
			g := max(-player.EffectRange, min(e.Bands[i]+float64(steps)*bandStep, player.EffectRange))
			// A whole tenth, without what adding tenths leaves behind.
			e.Bands[i] = math.Round(g*10) / 10
			a.shaped()
			nudged()
		}
		// Before the slider's own keys, which move it as far as a drag's step.
		sl.OnKey(func(k ui.KeyEvent) bool {
			if k.Mods != 0 {
				return false
			}
			switch k.Key {
			case ui.KeyUp, ui.KeyRight:
				nudge(1)
			case ui.KeyDown, ui.KeyLeft:
				nudge(-1)
			default:
				return false
			}
			return true
		})
		// A touchpad's finer moves add up to a notch.
		var turned float32
		sl.OnScroll(func(ev ui.ScrollEvent) bool {
			_, dy := ev.Distance()
			turned -= dy / 100
			if n := int(turned); n != 0 {
				turned -= float32(n)
				nudge(n)
			}
			return true
		})
		over := hovering(sl)
		down := a.sliderHeld(sl, func() {
			// Back to nothing, as a fader is.
			e.Bands[i] = 0
			a.shaped()
		})
		hot := func() bool { return over.Get() || down.Get() }
		tag := easedOn(func() bool { return hot() && !a.effects.compare }, motionHover)
		size := eased(func() float32 {
			if hot() {
				return knobEQ + 3
			}
			return knobEQ
		}, ui.Snappy)
		sl.Draw(func(p *ui.Painter, r ui.Rect) {
			top, foot := r.Y+knobEQ/2, r.Y+r.H-knobEQ/2
			f := (g() + player.EffectRange) / (2 * player.EffectRange)
			y := foot - (foot-top)*f
			if t := tag.Get(); t > 0.01 {
				p.Fill(ui.Rect{X: r.X + r.W/2 - 0.5, Y: top, W: 1, H: foot - top}, ink.text.Alpha(0.06*t), 0.5)
			}
			size := size.Get()
			k := ui.Rect{X: r.X + (r.W-size)/2, Y: y - size/2, W: size, H: size}
			p.Shadow(k, size/2, 0, 1, 3, 0, style.RGBA(0, 0, 0, 0.18))
			p.Fill(k, white, size/2)
			p.Border(k, color(p), 1.6, size/2)
		})
		redrawn(sl, func() {
			g()
			tag.Get()
			size.Get()
		})
		// The gain, over the column while it is pointed at.
		ui.Text(now(func() string { return gainLabel(e.Bands[i]) })).PassThrough(true).Style(style.FontSize(10.5), style.FontWeight(600), style.FontFeatures("tnum"),
			style.TextColor(ink.muted), style.SingleLine(true), style.Position(style.Absolute), style.Top(-18), style.Left(0), style.Right(0),
			style.TextAlign(style.Center), ui.LiveOpacity(tag.Get))
	})
}

// fineControls are the finer controls: what each moves, its name, what it
// does, and whether it goes down as well as up.
var fineControls = []struct {
	key, label, tip string
	lo              float64
}{
	{"bass", "低音", "低音：向左减弱，向右加强", -1},
	{"treble", "高音", "高音：向左减弱，向右加强", -1},
	{"vocal", "人声", "人声增强：居中的人声更靠前、更清楚，伴奏不受影响", 0},
	{"loud", "响度", "响度均衡：压低过响的段落、抬起轻柔的段落", 0},
	{"depth", "纵深", "环绕深度：声音前后的层次", 0},
	{"width", "声场", "声场宽度：左右声场更开阔", 0},
}

// fineValue is where the finer control of key is.
func fineValue(e *player.Effects, key string) *float64 {
	switch key {
	case "bass":
		return &e.Bass
	case "treble":
		return &e.Treble
	case "vocal":
		return &e.Vocal
	case "loud":
		return &e.Loudness
	case "depth":
		return &e.Depth
	}
	return &e.Width
}

// effectsFine is the finer controls, two by two, and 重置 while any is
// moved.
func (a *app) effectsFine(ink paneInk) {
	e := &a.settings.Effects
	ui.Row().Style(style.Align(style.Center), style.Height(22), style.Margin(18, 0, 4, 0)).Children(func() {
		ui.Text("细调").Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(ink.faint), style.Grow(1))
		when(func() bool {
			for _, f := range fineControls {
				if *fineValue(e, f.key) != 0 {
					return true
				}
			}
			return false
		}, func() {
			ui.ButtonBase().Label("重置细调").FocusRing(false).Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(4),
				style.Height(22), style.PaddingX(6), style.Radius(8), style.TextColor(ink.faint), style.Hover(style.TextColor(ink.text))).Children(func() {
				ui.Icon(iconReload).Style(square(12))
				ui.Text("重置").Style(style.FontSize(12))
			}).OnClick(func() {
				e.Bass, e.Treble, e.Vocal, e.Loudness, e.Depth, e.Width = 0, 0, 0, 0, 0, 0
				a.shaped()
			})
		})
	})
	grid(just(2)).Style(style.GapX(28), style.GapY(2)).Children(func() {
		for _, f := range fineControls {
			ui.Row().Style(style.Align(style.Center), style.Gap(12), style.Height(32), style.MinWidth(0)).Children(func() {
				ui.Text(f.label).Tooltip(f.tip).Style(style.FontSize(13), style.Width(30), style.Shrink(0), style.SingleLine(true))
				a.effectSlider(f.tip, fineValue(e, f.key), f.lo, 0, nil, a.shaped)
			})
		}
	})
}

// effectsSpace is the sound placed round the head, how fast it goes round
// in 8D, and the room it plays in: these go with any preset.
func (a *app) effectsSpace(ink paneInk) {
	e := &a.settings.Effects
	name := func(text string) {
		ui.Text(text).Style(style.FontSize(13), style.Width(30), style.Shrink(0), style.SingleLine(true))
	}
	spatial := []string{"", player.Spatial8D, player.Spatial360}
	ui.Row().Style(style.Align(style.Center), style.Gap(12), style.Height(38)).Children(func() {
		name("空间")
		a.segmented(func() int { return max(slices.Index(spatial, e.Spatial), 0) }, func(i int) {
			if e.Spatial == spatial[i] {
				return
			}
			e.Spatial = spatial[i]
			if e.Spatial != "" {
				e.On = true
			}
			a.effectsChanged()
		}, "关", "8D 环绕", "360° 环绕")
		ui.Spacer()
		ui.Text("戴耳机效果最好").Style(style.FontSize(12), style.TextColor(ink.faint), style.SingleLine(true))
	})
	when(func() bool { return e.Spatial == player.Spatial8D }, func() {
		ui.Row().Style(style.Align(style.Center), style.Gap(12), style.Height(34)).Children(func() {
			ui.Text("转速").Style(style.FontSize(13), style.Width(30), style.Shrink(0), style.TextColor(ink.muted), style.SingleLine(true))
			a.effectSlider("转速", &e.Orbit, 0, 206, func() string { return fmt.Sprintf("约 %.0f 秒一圈", 16-12*e.Orbit) }, a.effectsChanged)
		})
	})
	labels := make([]string, len(player.Rooms))
	for i, r := range player.Rooms {
		labels[i] = r.Label
	}
	ui.Row().Style(style.Align(style.Center), style.Gap(12), style.Height(38), style.Margin(6, 0, 0, 0)).Children(func() {
		name("环境")
		a.segmented(func() int {
			for i, r := range player.Rooms {
				if r.ID == e.Room {
					return i
				}
			}
			return 0
		}, func(i int) {
			if e.Room == player.Rooms[i].ID {
				return
			}
			e.Room = player.Rooms[i].ID
			if e.Room != "" {
				e.On = true
			}
			a.effectsChanged()
		}, labels...)
	})
}

// useAuto has the effects choose themselves for each song, by id: by
// genre, or by mood.
func (a *app) useAuto(id string) {
	a.settings.Effects.On = true
	a.settings.EffectsPreset = id
	a.auto.song, a.auto.fx, a.auto.note = music.TrackKey{}, nil, ""
	a.autoFollow()
	a.effectsChanged()
}

// effectSlider is the slider of an effect, from lo, -1 or 0, to 1, and how
// much beside it, or note if one is given: one that goes down and up is lit
// from its middle, and a double click puts it back to 0. It is width wide,
// or as a finer control's at 0; changed is called as it moves.
func (a *app) effectSlider(label string, v *float64, lo float64, width float32, note func() string, changed func()) {
	ink := a.inkOn(false)
	row := ui.Row().Style(style.Gap(10), style.Align(style.Center))
	if width == 0 {
		row.Style(style.Grow(1), style.Shrink(1), style.MinWidth(0))
	}
	row.Children(func() {
		sl := a.tickSlider(tickSlider{label: label, v: v, lo: lo, size: 0.75, changed: changed,
			unlit: func() bool { return !a.settings.Effects.On },
			held:  func(down bool) { a.effects.held = down }})
		if width == 0 {
			sl.Style(style.Width(126), style.MinWidth(60))
		} else {
			sl.Style(style.Width(width))
		}
		if note != nil {
			ui.Text(now(note)).Style(style.FontSize(12), style.FontFeatures("tnum"), style.TextColor(ink.faint), style.SingleLine(true))
			return
		}
		ui.Text(now(func() string { return effectAmount(*v, lo) })).
			Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(ink.faint), style.MinWidth(38), style.Grow(1), style.Shrink(0), style.TextAlign(style.End))
	})
}

// effectAmount says how much of an effect from lo there is: 0, 40%, +15%.
func effectAmount(v, lo float64) string {
	n := int(math.Round(math.Abs(v) * 100))
	switch {
	case n == 0:
		return "0"
	case lo >= 0:
		return strconv.Itoa(n) + "%"
	case v > 0:
		return "+" + strconv.Itoa(n) + "%"
	}
	return "−" + strconv.Itoa(n) + "%"
}

// gainLabel says a band's gain: +3, -2.5, 0.
func gainLabel(g float64) string {
	switch {
	case g == 0:
		return "0"
	case g == float64(int(g)):
		return fmt.Sprintf("%+d", int(g))
	}
	return fmt.Sprintf("%+.1f", g)
}

// freqLabel says a band's frequency: 31, 1k, 16k.
func freqLabel(f float64) string {
	if f >= 1000 {
		return strconv.Itoa(int(f/1000)) + "k"
	}
	return strconv.Itoa(int(f))
}

// effectsNote is what the menu says of the effects beside their name.
func (a *app) effectsNote() string {
	if !a.settings.Effects.On {
		return "关闭"
	}
	return a.presetLabel()
}

// sliderValue is the value at gives, a slider's, as a signal.
func sliderValue(at *float64) *ui.Signal[float64] {
	v := ui.NewSignal(*at)
	follow(func() float64 { return *at }, func(is, _ float64) { v.Set(is) })
	return v
}

// sliderHeld is whether el, a slider of the effects, is pressed: what it
// changes is heard at once only as it is let go. A double click puts its
// value back with reset.
func (a *app) sliderHeld(el ui.Element, reset func()) *ui.Signal[bool] {
	down, twice := ui.NewSignal(false), false
	el.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress {
			twice = ev.Button == 0 && ev.Clicks == 2
		}
	})
	// As it is let go: the press itself set the value under the pointer.
	el.OnPress(func(is bool) {
		down.Set(is)
		a.effects.held = is
		if !is && twice {
			twice = false
			reset()
		}
	})
	return down
}
