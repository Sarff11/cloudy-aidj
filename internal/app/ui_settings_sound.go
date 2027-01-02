package app

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/audio"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
)

// 播放's picture is the way a song's sound goes, from its file to the
// ear: a node for each thing done to it on the way, the one chosen set in
// the bar under them.

// soundNode is one of them.
type soundNode int

const (
	soundQuality soundNode = iota
	soundNormalize
	soundEffects
	soundTransition
	soundOutput
)

// The nodes' pictures, of 132 by 72, each going on from the one before.
var soundArts = [...]string{
	soundQuality:    "M0 36 H10 V24 H20 V13 H31 V25 H42 V38 H52 V50 H63 C74 60 80 58 88 40 S104 12 114 24 S124 36 132 36",
	soundNormalize:  "M0 36 H8 M124 36 H132",
	soundEffects:    "M0 36 C16 36 20 50 34 50 S52 16 68 16 S92 30 100 40 S118 36 132 36",
	soundTransition: "M0 36 C10 36 10 16 24 16 H46 C70 16 68 56 92 56 M132 36 C122 36 122 16 108 16 H86 C62 16 64 56 40 56",
	soundOutput:     "M0 36 H40 M40 26 H50 L64 14 V58 L50 46 H40 V26 M76 26 C84 31 84 41 76 46 M86 18 C99 27 99 45 86 54 M96 10 C114 23 114 49 96 62",
}

// Those of the ways one song goes on to the next, of 170 by 56.
var transitionArts = [...]string{
	transitionOff:   "M4 44 V16 H80 V44 M90 44 V16 H166 V44",
	transitionFade:  "M4 14 H56 C84 14 92 46 112 46 M166 14 H114 C86 14 78 46 58 46",
	transitionSmart: "M4 14 H70 L104 46 M166 14 H104 L70 46",
}

// pathIn is the path d, in a box of w by h, stretched to r. d has the
// absolute commands of an SVG's M, L, H, V, C and S.
func pathIn(d string, r ui.Rect, w, h float32) *ui.Path {
	path := &ui.Path{}
	var op byte
	var in []float32
	var at, ctl ui.Point
	pt := func(i int) ui.Point { return ui.Point{X: r.X + in[i]*r.W/w, Y: r.Y + in[i+1]*r.H/h} }
	for _, f := range strings.Fields(d) {
		if f[0] >= 'A' && f[0] <= 'Z' {
			op, f, in = f[0], f[1:], in[:0]
		}
		v, _ := strconv.ParseFloat(f, 32)
		in = append(in, float32(v))
		need := map[byte]int{'M': 2, 'L': 2, 'H': 1, 'V': 1, 'C': 6, 'S': 4}[op]
		if len(in) < need {
			continue
		}
		switch op {
		case 'M':
			at = pt(0)
			path.MoveTo(at.X, at.Y)
		case 'L':
			at = pt(0)
			path.LineTo(at.X, at.Y)
		case 'H':
			at.X = r.X + in[0]*r.W/w
			path.LineTo(at.X, at.Y)
		case 'V':
			at.Y = r.Y + in[0]*r.H/h
			path.LineTo(at.X, at.Y)
		case 'C', 'S':
			first := ui.Point{X: 2*at.X - ctl.X, Y: 2*at.Y - ctl.Y}
			if op == 'C' {
				first = pt(0)
			}
			ctl, at = pt(need-4), pt(need-2)
			path.CubeTo(first.X, first.Y, ctl.X, ctl.Y, at.X, at.Y)
		}
		in = in[:0]
	}
	return path
}

// drawSoundNode draws node n in r.
func drawSoundNode(p *ui.Painter, r ui.Rect, n soundNode, color style.Color) {
	p.StrokePath(pathIn(soundArts[n], r, 132, 72), 2.25, color)
	x := func(v float32) float32 { return r.X + v*r.W/132 }
	switch n {
	case soundNormalize:
		// Loud and quiet, then all as loud.
		for i, h := range []float32{14, 42, 22, 54, 10, 28, 28, 28, 28, 28} {
			at := 18 + float32(i)*10
			if i >= 5 {
				at += 6
			}
			p.Fill(ui.Rect{X: x(at) - 3, Y: r.Y + (r.H-h)/2, W: 6, H: h}, color, 3)
		}
	case soundEffects:
		for _, at := range []ui.Point{{X: 34, Y: 50}, {X: 68, Y: 16}, {X: 100, Y: 40}} {
			p.Fill(ui.Rect{X: x(at.X) - 5, Y: r.Y + at.Y - 5, W: 10, H: 10}, color, 5)
		}
	}
}

// soundChain is the nodes, and what the one chosen has to set.
func (a *app) soundChain(k *settingsKit) {
	ink, s := k.ink, &a.settings
	type node struct {
		id    soundNode
		name  string
		value func() string
		live  func() bool
		set   func(k *settingsKit)
	}
	onOff := func(on bool) string { return pick2(on, "开", "关") }
	var nodes []node
	if srcs := a.qualitySources(); len(srcs) > 0 {
		nodes = append(nodes, node{soundQuality, "音质", func() string { return a.qualitySources()[0].now() }, just(true), func(k *settingsKit) { a.qualityLadder(k, srcs) }})
	}
	effects := func() string {
		if s.Effects.On {
			return a.presetLabel()
		}
		return "关"
	}
	nodes = append(nodes,
		node{soundNormalize, "音量均衡", func() string { return onOff(s.Normalize) }, func() bool { return s.Normalize }, a.normalizePane},
		node{soundEffects, "音效", effects, func() bool { return s.Effects.On }, a.effectsPane},
		node{soundTransition, "歌曲过渡", func() string { return transitionLabels[s.transition()] }, func() bool { return s.transition() != transitionOff }, a.transitionPane})
	if outs := a.outputs(); len(outs) > 0 || exclusiveOffered {
		out := func() string {
			for _, o := range outs {
				if o.ID == s.OutputDevice {
					return o.Name
				}
			}
			return "系统默认"
		}
		nodes = append(nodes, node{soundOutput, "输出设备", out, just(true), a.outputPane})
	}
	chosen := func() node {
		for _, n := range nodes {
			if n.id == a.settingsView.sound {
				return n
			}
		}
		return nodes[0]
	}
	k.lead("", func() {
		ui.Row().Style(style.Align(style.Stretch)).Children(func() {
			for i, n := range nodes {
				on := func() bool { return n.id == chosen().id }
				value := now(n.value)
				b := ui.ButtonBase().Style(style.Grow(1)).Style(style.Basis(0)).Style(style.MinWidth(0)).Style(style.Padding(14, 0, 12, 0)).FocusRing(false).Label(now(func() string { return n.name + "，" + n.value() })).Checked(now(on)).Style(style.Background(style.Transparent)).Style(style.TextColor(ink.text))
				hot := hovering(b)
				strength := eased(func() float32 { return pick2(on(), float32(1), pick2(hot.Get(), float32(.4), 0)) }, motionHover)
				redrawn(b, func() { strength.Get() })
				color := inkTo(func() style.Color { return pick2(n.live(), a.pal.accent, ink.faint) }, motionHover)
				b.Draw(func(p *ui.Painter, r ui.Rect) {
					lit := strength.Get()
					fill := func() { p.Fill(r, ink.text.Alpha(pick2(a.pal.dark, float32(0.05), 0.07)*lit), 0) }
					// The card's corners, on the first and the last.
					if lit < 0.01 {
						return
					}
					round := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}
					if i > 0 {
						round.X, round.W = round.X-mainRadius, round.W+mainRadius
					}
					if i < len(nodes)-1 {
						round.W += mainRadius
					}
					clipTop(p, round, mainRadius, fill)
				})
				b.Children(func() {
					ui.Column().Style(style.Grow(1)).Style(style.MinWidth(0)).Style(style.Align(style.Stretch)).Children(func() {
						art := ui.Box().Style(style.Height(72)).Draw(func(p *ui.Painter, r ui.Rect) { drawSoundNode(p, r, n.id, color.Get()) })
						redrawn(art, func() { color.Get() })
						ui.Text(n.name).Style(style.FontSize(12.5)).Style(style.TextColor(ink.muted)).Style(style.TextAlign(style.Center)).Style(style.SingleLine(true)).Style(style.Margin(8, 0, 0, 0))
						ui.Text(value).Style(style.FontSize(14)).Style(style.FontWeight(600)).Style(style.TextAlign(style.Center)).Style(style.SingleLine(true)).Style(style.Margin(1, 8, 0, 8))
					})
				})
				b.OnClick(func() {
					a.settingsView.sound = n.id
				})
			}
		})
		by(func() soundNode { return chosen().id }, func(soundNode) {
			pane := ui.Column().Draw(func(p *ui.Painter, r ui.Rect) { a.barFill(p, r, ink, barLast) })
			pane.Children(func() {
				n := k.rows
				k.rows = 0
				chosen().set(k)
				k.rows = n
			})
		})
	})
}

// A qualityChoice is a source whose songs' quality is chosen here: its
// levels, what each needs, and the one chosen.
type qualityChoice struct {
	name   string
	labels []string       // as 无损（FLAC）
	needs  []*music.Needs // the membership each takes, or nil
	chosen int
	pick   func(i int)
}

func (q qualityChoice) now() string {
	if q.chosen < 0 || q.chosen >= len(q.labels) {
		return "默认"
	}
	return qualityShort(q.labels[q.chosen])
}

// qualitySources are those there are, the account's first.
func (a *app) qualitySources() []qualityChoice {
	var out []qualityChoice
	add := func(info music.Info) {
		levels := levelsOf(info.ID)
		if len(levels) == 0 {
			return
		}
		q := qualityChoice{name: info.Name, chosen: -1, pick: func(i int) {
			if why := a.levelLocked(info.ID, levels[i]); why != "" {
				a.toast = why
				return
			}
			a.setQuality(info.ID, levels[i].ID)
		}}
		if info.ID == music.NetEase {
			q.chosen = 2 // what an unknown level plays as
		}
		now := a.qualityFor(info.ID)
		for i, l := range levels {
			q.labels, q.needs = append(q.labels, l.Label), append(q.needs, l.Needs)
			if l.ID == now {
				q.chosen = i
			}
		}
		out = append(out, q)
	}
	if src, err := sources.Of(music.Ref{Source: accountSource()}); err == nil {
		add(src.Info())
	}
	for _, src := range sources.All() {
		if info := src.Info(); info.ID != accountSource() {
			add(info)
		}
	}
	return out
}

// qualityLadder is a source's levels as steps, each to choose.
func (a *app) qualityLadder(k *settingsKit, srcs []qualityChoice) {
	sv := &a.settingsView
	source := func() int { return min(sv.soundSource, len(srcs)-1) }
	desc := "切换后立即生效；会员不够时，播放所能播放的最高音质"
	if len(srcs) > 1 {
		desc += "。每个音源各记各的"
	}
	k.row("播放音质", desc, func() {
		if len(srcs) == 1 {
			return
		}
		names := make([]string, len(srcs))
		for i, s := range srcs {
			names[i] = s.name
		}
		if len(srcs) <= 3 {
			k.pickIndex("quality-source", "音源", source, func(at int) {
				sv.soundSource = at
			}, names...)
			return
		}
		k.choose("quality-source", "音源", func() string { return names[source()] }, names, func(i int) { sv.soundSource = i })
	})
	by(source, func(at int) { a.ladderSteps(k, at, srcs[at]) })
}

// ladderSteps are the levels of q, the source at at.
func (a *app) ladderSteps(k *settingsKit, at int, q qualityChoice) {
	ink := k.ink
	chosen := func() int {
		if srcs := a.qualitySources(); at < len(srcs) {
			return srcs[at].chosen
		}
		return -1
	}
	dark := a.pal.dark
	n := len(q.labels)
	ui.Row().Style(style.Height(138)).Style(style.Padding(0, 12, 14, 12)).Style(style.Align(style.End)).Children(func() {
		for i, label := range q.labels {
			name, rate := qualityShort(label), ""
			if name != label {
				rate = strings.Trim(label[len(name):], "（）")
			}
			on := func() bool { return i == chosen() }
			b := ui.ButtonBase().Style(style.Grow(1)).Style(style.Basis(0)).Style(style.MinWidth(0)).Style(style.Padding(0, 4, 0, 4)).Style(style.Align(style.End)).FocusRing(false).Label("播放音质：" + label).Checked(now(on)).Style(style.Background(style.Transparent)).Style(style.TextColor(ink.text))
			if n := q.needs[i]; n != nil {
				b.Tooltip("需要" + needsName(n))
			}
			fill := style.Hex(pick2(dark, "#48474f", "#d9d8df"))
			hot := hovering(b)
			tone := inkTo(func() style.Color {
				c := fill
				switch {
				case on():
					c = a.pal.accent
				case i < chosen():
					c = fill.Mix(a.pal.accent, 0.42)
				}
				if hot.Get() {
					c = c.Mix(white, 0.12)
				}
				return c
			}, motionHover)

			h := float32(56)
			if n > 1 {
				h = 22 + 46*float32(math.Pow(float64(i)/float64(n-1), 0.85))
			}
			b.Children(func() {
				ui.Column().Style(style.Grow(1)).Style(style.MinWidth(0)).Children(func() {
					if n := q.needs[i]; n != nil {
						ui.Text(needsName(n)).Style(style.FontSize(11)).Style(style.TextColor(ink.muted)).Style(style.TextAlign(style.Center)).Style(style.SingleLine(true)).Style(style.Margin(0, 0, 3, 0))
					}
					ui.Box().Style(style.Height(h), style.Radius(8), style.Background(tone.Get))
					ui.Text(name).Style(style.FontSize(13), style.FontWeight(400), style.When(now(on), style.FontWeight(600))).Style(style.TextAlign(style.Center)).Style(style.SingleLine(true)).Style(style.Margin(5, 0, 0, 0))
					ui.Text(rate).Style(style.FontSize(11.5)).Style(style.LineHeight(1.3)).Style(style.TextColor(ink.muted)).Style(style.TextAlign(style.Center)).Style(style.SingleLine(true))
				})
			})
			b.OnClick(func() {
				q.pick(i)
			})
		}
	})
}

// normalizePane is 音量均衡: four songs as loud as they are, or all as loud.
func (a *app) normalizePane(k *settingsKit) {
	s := &a.settings
	k.row("音量均衡", "按歌曲的响度调整音量，让每首歌听起来一样响", func() { a.normalizeSwitch(k) })
	shape := []float32{.4, .7, .5, .9, 1, .6, .8, 1, .7, .5, .8, .45}
	ui.Row().Style(style.Padding(4, 16, 16, 16)).Style(style.Gap(12)).Children(func() {
		for _, song := range []struct {
			name string
			loud float32
		}{{"民谣", 26}, {"摇滚", 82}, {"钢琴", 36}, {"电子", 70}} {
			loud := eased(func() float32 { return pick2(s.Normalize, 54, song.loud) }, ui.Snappy)
			col := ui.Column().Style(style.Grow(1)).Style(style.Basis(0)).Style(style.MinWidth(0)).Style(style.Gap(6))
			color := inkTo(func() style.Color { return pick2(s.Normalize, a.pal.accent, k.ink.faint) }, motionHover)
			col.Children(func() {
				bars := ui.Box().Style(style.Height(84)).Draw(func(p *ui.Painter, r ui.Rect) {
					x := r.X + (r.W-float32(len(shape))*9+4)/2
					for j, h := range shape {
						h *= loud.Get()
						p.Fill(ui.Rect{X: x + float32(j)*9, Y: r.Y + (r.H-h)/2, W: 5, H: h}, color.Get(), 2.5)
					}
				})
				redrawn(bars, func() { loud.Get(); color.Get() })
				ui.Text(song.name).Style(style.FontSize(12)).Style(style.TextColor(k.ink.muted)).Style(style.TextAlign(style.Center))
			})
		}
	})
}

func (a *app) normalizeSwitch(k *settingsKit) {
	k.toggle("normalize", "音量均衡", &a.settings.Normalize, false, func() { a.pl.SetVolume(a.volume) })
}

// effectsPane is 音效: the curve of what is on.
func (a *app) effectsPane(k *settingsKit) {
	ink, s := k.ink, &a.settings
	settingsBy(k, a.effectsKey, a.effectsRow)
	ui.Column().Style(style.Padding(0, 16, 12, 16)).Style(style.Gap(4)).Children(func() {
		box := ui.Box().Style(style.Height(112)).Label(now(func() string { return "均衡曲线：" + a.presetLabel() }))
		color := inkTo(func() style.Color { return pick2(s.Effects.On, a.pal.accent, ink.faint) }, motionHover)

		var shown [len(player.EffectBands)]*ui.Animated
		for i := range shown {
			shown[i] = eased(func() float32 { return float32(a.currentEffects().Bands[i]) }, ui.Snappy)
		}
		redrawn(box, func() {
			color.Get()
			for _, g := range shown {
				g.Get()
			}
		})
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			color := color.Get()
			mid := r.Y + r.H/2
			p.Fill(ui.Rect{X: r.X, Y: mid - 0.5, W: r.W, H: 1}, ink.line, 0)
			pts := make([]ui.Point, len(shown))
			for i, g := range shown {
				pts[i] = ui.Point{X: r.X + 6 + (r.W-12)*float32(i)/float32(len(shown)-1), Y: mid - max(-8, min(8, g.Get()))/8*(r.H/2-7)}
			}
			area := (&ui.Path{}).MoveTo(pts[0].X, mid).LineTo(pts[0].X, pts[0].Y)
			curveThrough(area, pts)
			area.LineTo(pts[len(pts)-1].X, mid).Close()
			p.FillPath(area, color.Alpha(0.14))
			p.StrokePath(curveThrough((&ui.Path{}).MoveTo(pts[0].X, pts[0].Y), pts), 2.5, color)
			for _, pt := range pts {
				p.Fill(ui.Rect{X: pt.X - 4, Y: pt.Y - 4, W: 8, H: 8}, color, 4)
			}
		})
		ui.Row().Style(style.Justify(style.SpaceBetween)).Children(func() {
			for _, s := range []string{"31 Hz", "1 kHz", "16 kHz"} {
				ui.Text(s).Style(style.FontSize(11.5)).Style(style.FontFeatures("tnum")).Style(style.TextColor(ink.muted))
			}
		})
	})
}

// effectsKey is what effectsRow says.
func (a *app) effectsKey() string {
	return fmt.Sprint(a.settings.Effects.On, a.presetLabel())
}

// effectsRow is whether the effects are on, their preset, and the way to
// all of them.
func (a *app) effectsRow(k *settingsKit) {
	s := &a.settings
	// On, the preset is the row's value; off, what it is, its tooltip.
	row, desc := k.row, "均衡器与预设音效，对所有歌曲生效"
	if s.Effects.On {
		row, desc = k.stateRow, a.presetLabel()
	}
	row("音效", desc, func() {
		b := k.button("effects-open", "打开均衡器", nil, false, false)
		b.OnClick(func() {
			a.growFrom("effects", b, 14)
			a.openEffects()
		})
		settingSwitch(&s.Effects.On, func() {
			a.effectsChanged()
		}).Label("开启音效")
	})
}

// The ways one song goes on to the next, as they are called, and what each
// does.
var (
	transitionLabels = []string{"关闭", "淡入淡出", "智能混音"}
	transitionTips   = []string{
		"一首放完再放下一首",
		"每首歌快结束时渐渐变轻，下一首渐渐响起",
		"像 DJ 一样接歌：先听两首歌的节奏和结尾，再自动决定是在鼓点上直接切过去，还是慢慢叠过去；两首速度接近时会对齐鼓点。不会盖住最后一句歌词，专辑里连着的歌照原样播放",
	}
)

func (a *app) chooseTransition(i int) {
	a.settings.setTransition(i)
	a.changed()
	a.useAutomix()
}

// transitionPane is 歌曲过渡: each way of it a card.
func (a *app) transitionPane(k *settingsKit) {
	ink := k.ink
	fill, _ := a.cardColors()
	ui.Row().Style(style.Padding(16, 16, 12, 16)).Style(style.Gap(10)).Children(func() {
		for i, name := range transitionLabels {
			on := func() bool { return i == a.settings.transition() }
			b := ui.ButtonBase().Style(style.Grow(1)).Style(style.Basis(0)).Style(style.MinWidth(0)).Style(style.Padding(12)).Style(style.Radius(14)).FocusRing(false).Label("歌曲过渡：" + name).Checked(now(on)).Tooltip(transitionTips[i]).Style(style.Background(fill)).Style(style.TextColor(ink.text))
			color := inkTo(func() style.Color { return pick2(on(), a.pal.accent, ink.muted) }, motionHover)
			b.Style(style.When(now(func() bool { return !on() }), style.Hover(style.Background(ink.hover))), turnColors)
			lit := easedOn(on, motionHover)
			redrawn(b, func() { lit.Get() })
			b.Draw(func(p *ui.Painter, r ui.Rect) {
				if ring := lit.Get(); ring > 0.01 {
					p.Border(r, a.pal.accent.Alpha(ring), 2, 14)
				}
			})
			b.Children(func() {
				ui.Column().Style(style.Grow(1)).Style(style.MinWidth(0)).Style(style.Gap(8)).Children(func() {
					art := ui.Box().Style(style.Height(56)).Draw(func(p *ui.Painter, r ui.Rect) {
						color := color.Get()
						p.StrokePath(pathIn(transitionArts[i], r, 170, 56), 2.25, color)
						if i == transitionSmart {
							// The beats, met in the middle.
							for _, x := range []float32{22, 42, 87, 132, 152} {
								top := pick2(x == 87, float32(20), 26)
								p.Fill(ui.Rect{X: r.X + x*r.W/170 - 2, Y: r.Y + top, W: 4, H: 46 - top}, color, 2)
							}
						}
					})
					redrawn(art, func() { color.Get() })
					ui.Text(name).Style(style.FontSize(14)).Style(style.FontWeight(600)).Style(style.TextAlign(style.Center)).Style(style.SingleLine(true))
				})
			})
			b.OnClick(func() {
				if on() {
					return
				}
				a.chooseTransition(i)
			})
		}
	})
	settingsBy(k, a.transitionKey, a.transitionRows)
}

// transitionKey is what transitionRows say: the way chosen, and where the
// models stand.
func (a *app) transitionKey() string {
	m := &a.automix.model
	return fmt.Sprint(a.settings.transition(), a.automixReady(), a.automixInUse(), m.downloading, m.done, m.total, m.err)
}

// transitionRows are what the way chosen has to set.
func (a *app) transitionRows(k *settingsKit) {
	s := &a.settings
	a.automixRow(k, s.transition() == transitionSmart)
	k.sub("使用完全体", "打开后，换歌前后约两分钟，后台会额外占用 400 MB～1 GB 内存", s.transition() == transitionSmart && a.automixReady(), func() {
		k.toggle("automix-use", "使用完全体", &s.AutomixUse, false, a.useAutomix)
	})
	k.sub("鼓点加花", "换歌前，上一首的鼓越敲越密、越来越快，在下一首进来的那一刻落下", a.automixInUse(), func() {
		k.toggle("build-up", "鼓点加花", &s.BuildUp, false, nil)
	})
	k.sub("淡入淡出时长", "两首歌最多重叠的时间；歌很短时会缩短，不超过一首的四分之一", s.transition() == transitionFade, func() {
		labels := make([]string, len(crossfadeChoices))
		for i, n := range crossfadeChoices {
			labels[i] = fmt.Sprintf("%d 秒", n)
		}
		chosen := func() string { return fmt.Sprintf("%d 秒", a.crossfadeSec()) }
		k.choose("crossfade-sec", "淡入淡出时长", chosen, labels, func(i int) {
			s.CrossfadeSec = crossfadeChoices[i]
			a.changed()
		})
	})
}

// outputPane is 输出设备: a card for each device, and 独占模式.
func (a *app) outputPane(k *settingsKit) {
	ink, s := k.ink, &a.settings
	outs := a.outputs()
	type card struct{ id, name, said string }
	cards := []card{{"", "跟随系统默认", ""}}
	for _, o := range outs {
		said := ""
		if o.Default {
			said = "系统默认"
			cards[0].said = "现在是" + o.Name
		}
		cards = append(cards, card{o.ID, o.Name, said})
	}
	if len(outs) > 0 {
		fill, _ := a.cardColors()
		grid(just(3)).Style(style.Gap(10)).Style(style.Padding(16, 16, 12, 16)).Children(func() {
			for _, o := range cards {
				on := func() bool { return o.id == s.OutputDevice }
				b := ui.ButtonBase().Style(style.MinHeight(80)).Style(style.MinWidth(0)).Style(style.Padding(12, 14)).Style(style.Radius(14)).FocusRing(false).Style(style.Justify(style.Start)).Style(style.Align(style.Start)).Label("输出设备：" + o.name).Checked(now(on)).Tooltip(o.name).Style(style.Background(fill)).Style(style.TextColor(ink.text))
				b.Style(style.When(now(func() bool { return !on() }), style.Hover(style.Background(ink.hover))), turnColors)
				lit := easedOn(on, motionHover)
				redrawn(b, func() { lit.Get() })
				b.Draw(func(p *ui.Painter, r ui.Rect) {
					if ring := lit.Get(); ring > 0.01 {
						p.Border(r, a.pal.accent.Alpha(ring), 2, 14)
					}
				})
				b.Children(func() {
					ui.Column().Style(style.Grow(1)).Style(style.MinWidth(0)).Style(style.Gap(3)).Children(func() {
						ui.Text(o.name).Style(style.FontSize(13.5)).Style(style.FontWeight(600)).Style(style.MaxLines(2))
						if o.said != "" {
							ui.Text(o.said).Style(style.FontSize(12)).Style(style.TextColor(ink.muted)).Style(style.SingleLine(true))
						}
					})
				})
				b.OnClick(func() {
					if on() {
						return
					}
					s.OutputDevice = o.id
					a.applyOutput()
					a.changed()
				})
			}
		})
	}
	settingsBy(k, func() bool {
		return len(outs) > 0 && s.OutputDevice != "" && !slices.ContainsFunc(outs, func(o audio.Output) bool { return o.ID == s.OutputDevice })
	}, func(k *settingsKit) {
		if s.OutputDevice != "" && len(outs) > 0 && !slices.ContainsFunc(outs, func(o audio.Output) bool { return o.ID == s.OutputDevice }) {
			k.rowOf(settingRow{label: "所选设备不可用", desc: "暂时从系统默认设备播放", keep: true}, func() {})
		}
	})
	settingsBy(k, a.exclusiveKey, a.exclusiveRow)
}

// exclusiveKey is what exclusiveRow says of the output while it is on.
func (a *app) exclusiveKey() string {
	s := &a.settings
	if !s.Exclusive {
		return ""
	}
	f, open := audio.OutputFormat()
	return fmt.Sprint(f, open, a.pl.SampleRate(), a.volume, a.pl.Speed(), s.Normalize, s.Effects.On)
}

// soundRows are the chain's settings as rows, for the search.
func (a *app) soundRows(k *settingsKit) {
	s := &a.settings
	k.group("音质与声音", func() {
		for i, q := range a.qualitySources() {
			label := "播放音质"
			if i > 0 || !installedSource(accountSource()) {
				label = q.name + "音质"
			}
			chosen := func() string {
				if srcs := a.qualitySources(); i < len(srcs) && srcs[i].chosen >= 0 {
					return q.labels[srcs[i].chosen]
				}
				return ""
			}
			k.row(label, "切换后立即生效；会员不够时，播放所能播放的最高音质", func() {
				k.chooseLevel(fmt.Sprint("quality-", i), label, chosen, q.labels, q.needs, q.pick)
			})
		}
		k.row("音量均衡", "按歌曲的响度调整音量，让每首歌听起来一样响", func() { a.normalizeSwitch(k) })
		k.row("歌曲过渡", "一首歌放完、接上下一首的方式，只对歌曲生效；开启后手动切歌也会短暂淡入淡出", func() {
			k.pickWithTips("transition", s.transition, transitionTips, func(i int) {
				a.chooseTransition(i)
			}, transitionLabels...)
		})
		settingsBy(k, a.transitionKey, a.transitionRows)
		settingsBy(k, a.effectsKey, a.effectsRow)
		settingsBy(k, func() string { return s.OutputDevice }, func(k *settingsKit) { a.outputRow(k.row) })
		settingsBy(k, a.exclusiveKey, a.exclusiveRow)
	})
}

// settingsPlaybackPage is 播放.
func (a *app) settingsPlaybackPage(k *settingsKit) {
	s := &a.settings
	// What the sound's rows are made of; the rest of them follow.
	type soundPage struct {
		outputs string
		accent  style.Color
		dark    bool
	}
	settingsBy(k, func() soundPage {
		return soundPage{fmt.Sprint(a.outputs()), a.pal.accent, a.pal.dark}
	}, func(k *settingsKit) {
		if k.probe || k.searching {
			a.soundRows(k)
		} else {
			a.soundChain(k)
		}
	})
	k.group("播放方式", func() {
		k.row("单击歌曲时", "替换列表：播放这首歌所在的整个列表；插播：这首歌插到正在播放的歌后面马上播放，原来的列表不变。搜索结果里的歌总是插播，页头的「播放全部」总是替换列表", func() {

			k.pickIndex("click-adds", "单击歌曲时", func() int { return int(b2f(s.ClickAdds)) }, func(i int) {
				s.ClickAdds = i == 1
				a.changed()
			}, "替换列表", "插播")
		})
		a.sleepRow(k)
		k.row("标出副歌", "在进度条上用浅色标出副歌，鼠标停在上面显示时间。没有标出的歌，按歌词里重复的段落推测", func() {
			k.toggle("chorus-marks", "在进度条上标出副歌", &s.ChorusMarks, false, nil)
		})
		k.row("播完自动相似续播", "顺序播放到列表最后一首结束后，自动追加并继续播放相似歌曲", func() {
			k.toggle("auto-similar-continue", "播完自动相似续播", &s.AutoSimilarContinue, false, nil)
		})
		if a.showsPlugins() {
			k.row("灰歌自动换源播放", "当前音源无版权或无法播放时，自动从其他已启用的音源匹配并播放替代音轨", func() {
				k.toggle("source-fallback", "灰歌自动换源播放", &s.SourceFallback, false, func() {
					a.syncFallbackConfig()
					if !s.SourceFallback {
						a.clearFallbackCache()
					}
				})
			})
		}
	})
	a.aidjSettingsGroup(k)
	k.group("播客", func() {
		a.podcastSpeedRow(k.row)
		if a.captionsShown() {
			m := &a.captions.model
			settingsBy(k, func() string { return fmt.Sprint(a.modelReady(), m.downloading, m.done, m.total) }, a.captionSettings)
		}
	})
}
