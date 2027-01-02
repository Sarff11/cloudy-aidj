package app

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The settings are sorted by where a setting shows, not by how it is
// made: what Now Playing looks like is one page, whatever of it is the
// backdrop, the lyrics or a glow. What is chosen by its look is chosen
// from cards showing it; the rest are rows, which say in a few words
// only what their names don't.

// choiceCards are cards to choose one of, perRow to a row, each a
// picture thumb builds over its label, with nothing about it but, on
// the one chosen, a ring: chosen is the one chosen now, or none of them
// for -1. It returns the one picked, if one was.
func (a *app) choiceCards(key, what string, labels []string, chosen func() int, perRow int, thumb func(i int), pick func(int)) {
	ink := a.inkOn(false)
	ui.Column().Style(style.Padding(16, 16, 10, 16)).Style(style.Gap(12)).Children(func() {
		for from := 0; from < len(labels); from += perRow {
			ui.Row().Style(style.Gap(14)).Style(style.Align(style.Stretch)).Children(func() {
				for i := from; i < from+perRow; i++ {
					if i >= len(labels) {
						// The last row's cards are as wide as the others'.
						// Padded as they are, to come out as wide.
						ui.Box().Style(style.Grow(1)).Style(style.Basis(0)).Style(style.MinWidth(0)).Style(style.Padding(4))
						continue
					}
					l, on := labels[i], func() bool { return chosen() == i }
					card := ui.ButtonBase().Style(style.Grow(1)).Style(style.Basis(0)).Style(style.MinWidth(0)).Style(style.Padding(4)).Style(style.Radius(14)).FocusRing(false).Label(what + "：" + l).Checked(now(on)).Style(style.Background(style.Transparent))
					card.Style(style.Hover(style.Scale(1.04)), turnCard, a.pressTo(.97))
					ring := easedOn(on, ui.Snappy)
					redrawn(card, func() { ring.Get(); _ = a.pal.accent })
					card.Draw(func(p *ui.Painter, r ui.Rect) {
						if ring := ring.Get(); ring > 0.01 {
							// About the picture, a little way off it, as far all
							// round: the card's padding of 4 is the gap and the
							// ring, inside its edge, and its corners are the
							// picture's, 8, as far out.
							p.Border(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: thumbHeight + 8}, a.pal.accent.Alpha(ring), 2, 8+4)
						}
					})
					card.Children(func() {
						ui.Column().Style(style.Grow(1)).Style(style.Basis(0)).Style(style.MinWidth(0)).Style(style.Gap(9)).Children(func() {
							thumb(i)
							ui.Text(l).Style(style.FontSize(12.5), style.FontWeight(400), style.TextColor(ink.muted), style.TextAlign(style.Center), style.SingleLine(true),
								style.When(now(on), style.TextColor(ink.text), style.FontWeight(600)))
						})
					})
					card.OnClick(func() {
						pick(i)
					})
				}
			})
		}
	})

}

// settingSwitch is the switch of the settings: larger than the theme's,
// its knob springing across.
func settingSwitch(on any, then ...func()) ui.Element {
	ptr, _ := on.(*bool)
	get := func() bool {
		if ptr != nil {
			return *ptr
		}
		return on.(func() bool)()
	}
	v := ui.NewSignal(get())
	follow(get, func(x, _ bool) { v.Set(x) })
	sw := ui.SwitchBase(v).Style(square(26), style.Width(44), style.Radius(13), style.Shrink(0)).FocusRing(false)
	sw.OnChange(func() {
		if ptr != nil {
			*ptr = v.Peek()
		}
		for _, fn := range then {
			fn()
		}
		v.Set(get())
	})
	pos := ui.AnimateTo(func() float32 { return b2f(v.Get()) }, ui.Snappy)
	held := easedOn(pressing(sw).Get, motionPress)
	redrawn(sw, func() { held.Get(); pos.Get() })
	sw.Draw(func(p *ui.Painter, r ui.Rect) {
		t := p.Theme()
		off := style.RGBA(120, 120, 128, pick2(t.Dark, float32(.42), .3))
		p.Fill(r, off.Mix(t.AccentPressed, clamp01(pos.Get())), 13)
		knob := switchKnob(r, 2, pos.Get(), switchStretch*max(0, held.Get()))
		p.Shadow(knob, knob.H/2, 0, 1.5, 4, 0, style.RGBA(0, 0, 0, .28))
		p.Fill(knob, white, knob.H/2)
	})
	return sw
}

// switchStretch is how much wider a switch's knob is while it is held.
const switchStretch = 6

// switchKnob is the knob of a switch in r, inset by in, pos of the way
// across, stretched wider by stretch: from the left while it is off, toward
// the right, and from the right while it is on, its far side where it was.
func switchKnob(r ui.Rect, in, pos, stretch float32) ui.Rect {
	d := r.H - 2*in
	return ui.Rect{X: r.X + in + pos*(r.W-r.H-stretch), Y: r.Y + in, W: d + stretch, H: d}
}

// thumbHeight is how tall the cards' pictures are.
const thumbHeight = 58

// sceneThumb is the picture of a backdrop on its card: painted once for
// a cover's color, by the scene's own shaders, into a small canvas.
type sceneThumb struct {
	canvas *ui.Canvas
	tint   style.Color
	done   bool
	cover  *ui.Bitmap // the one run together in it, if any
	waited bool       // its scene was not ready as the card first showed
	at     time.Time  // when it was first painted
}

// thumbFade is how long a picture that was waited for takes to fade in.
const thumbFade = 240 * time.Millisecond

// thumbTint is the color the cards' pictures are painted in: that of
// the cover Now Playing last showed, or the accent before any.
func (a *app) thumbTint() style.Color {
	if t := a.backdropCache.cover; t.A > 0 {
		return t
	}
	return a.pal.accent
}

// sceneThumbnail is the picture of the backdrop of id on its card, the
// still one for still.
func (a *app) sceneThumbnail(id string, still bool) {
	key := "scene-" + id
	if still {
		key = "still"
	}
	sv := &a.settingsView
	if sv.thumbs == nil {
		sv.thumbs = map[string]*sceneThumb{}
	}
	th := sv.thumbs[key]
	if th == nil {
		th = &sceneThumb{}
		sv.thumbs[key] = th
	}
	tintOf := func() style.Color { return a.settings.tintOf(id, a.thumbTint()) }
	// The still one's shows it as it is painted, once it can be.
	melts := func() bool { return still && a.settings.CoverBack != "" }
	box := ui.Box().Key(key).Style(style.Height(thumbHeight), style.Radius(8), style.Background(white.Alpha(0.06)))
	redrawn(box, func() { tintOf(); melts() })
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if !still && p.Accelerated() && !a.sceneReady(id) {
			th.waited = true // an empty card until then
			return
		}
		tint := tintOf()
		w, h := 176, 96
		if backdropSceneOf(id).latent && !still {
			// Its grain keeps its size in pixels, coarse on so small a
			// picture: painted larger, it shows as fine as on Now Playing.
			w, h = 3*w, 3*h
		}
		if !still && !p.Accelerated() {
			w, h = 44, 24
		}
		if th.canvas != nil {
			if cw, ch := th.canvas.Size(); cw != w || ch != h {
				th.canvas, th.done = nil, false // the GPU went away, or came back
			}
		}
		if th.canvas == nil {
			th.canvas = ui.NewCanvas(w, h)
		}
		now := p.Now()
		defer func() {
			if !th.done {
				return
			}
			in := float32(1)
			if th.waited && a.motion != motionOff {
				// The card showed without it: it fades in.
				in = clamp01(float32(now.Sub(th.at)) / float32(thumbFade))
				if in < 1 {
					p.AnimationFrame()
				}
			}
			k := max(r.W/float32(w), r.H/float32(h))
			part := ui.Rect{W: r.W / k, H: r.H / k}
			part.X, part.Y = (float32(w)-part.W)/2, (float32(h)-part.H)/2
			p.Clip(r, 8, func() { p.ImageRegion(th.canvas.Bitmap(), part, r, ui.ImageOptions{Tint: white.Alpha(in)}) })
		}()
		melt := melts() && (!p.Accelerated() || a.sceneReady(coverScene))
		var cover coverPicture
		if melt {
			cover = a.pictureShown(tint)
		} else if still {
			cover = coverPictureOf(a.npArt)
		}
		if th.done && th.tint == tint && th.cover == cover.pic {
			return
		}
		// One a frame, for the page to open, or take another song's color,
		// without waiting for them all.
		if sv.thumbAt.Equal(now) {
			p.AnimationFrame()
			return
		}
		sv.thumbAt = now
		if !th.done {
			th.at = now
		}
		th.canvas.Draw(p, func(cp *ui.Painter) {
			b := ui.Rect{W: float32(w), H: float32(h)}
			if melt {
				drawCover(cp, b, cover, tint, coverStill)
				return
			}
			if still {
				drawBackdrop(cp, b, a.npArt, tint)
				return
			}
			// A moment of it with the music loud enough to show.
			drawScene(cp, b, id, tint, 6.4, 0.4)
			drawSceneOver(cp, b, id, tint, 6.4, 0.4, 1, nil, nil)
		})
		th.done, th.tint, th.cover = true, tint, cover.pic
	})
}

// backdropCards choose Now Playing's backdrop: the still one, or a
// scene of the living one.
func (a *app) backdropCards() {
	s := &a.settings
	labels := []string{"静态"}
	for _, sc := range backdropScenes {
		labels = append(labels, sc.label)
	}
	chosen := func() int {
		for i := range backdropScenes {
			if s.Fog && backdropSceneOf(s.FogStyle) == &backdropScenes[i] {
				return i + 1
			}
		}
		return 0
	}
	a.choiceCards("backdrop-cards", "播放页背景", labels, chosen, 5, func(i int) {
		if i == 0 {
			a.sceneThumbnail("", true)
			return
		}
		a.sceneThumbnail(backdropScenes[i-1].id, false)
	}, func(picked int) {
		s.Fog = picked > 0
		if picked > 0 {
			s.FogStyle = backdropScenes[picked-1].id
			// One of the effects that cost power, turned on, leaves the saver.
			a.leavePowerSaver()
		}
		a.changed()
	})
}

func (a *app) settingsNowPlayingPage(k *settingsKit) {
	s := &a.settings
	effect := func(key, label string, on *bool) {
		k.toggle(key, label, on, false, a.leavePowerSaver)
	}
	slider := func(label string, v *float64, on func() bool) {
		k.sub(label, "", on, func() { a.settingSlider(label, v, 0.5, true, k.ink) })
	}
	k.lead("", func() {
		if !k.probe && !k.searching {
			when(a.previewPinned, func() {
				// Its place, kept, while it stays at the top of the view.
				ui.Box().Style(style.Height(previewHeight)).Draw(func(p *ui.Painter, r ui.Rect) { a.placePreview(r) })
			}, func() { a.nowPlayingPreview(false) })
		}
		k.block("背景 动态背景 静态 封面化开 封面流动 烟雾 光斑 极光 星空 深海 波纹 月夜 丝绸 隐现 像素 封面色", func() {
			bar := ui.Column()
			redrawn(bar, func() { _, _ = s.Fog, s.FogStyle })
			bar.Draw(func(p *ui.Painter, r ui.Rect) {
				if !k.searching { // found, it stands without the picture
					scene := backdropSceneOf(s.FogStyle)
					at := barLast
					if _, own := sceneTints[scene.id]; !s.Fog || own || scene.latent {
						at = barMiddle
					}
					a.barFill(p, r, k.ink, at)
				}
			}).Children(func() { a.backdropCards() })
		})
		settingsBy(k, func() struct {
			id  string
			fog bool
		} {
			return struct {
				id  string
				fog bool
			}{s.FogStyle, s.Fog}
		}, func(k *settingsKit) {
			// The scene chosen alone: each keeps its own answer.
			scene := backdropSceneOf(s.FogStyle)
			_, own := sceneTints[scene.id]
			k.sub("背景样式", "主色用封面里占得最多的一两种颜色；封面化开把整张封面揉成柔和的底图；封面流动让它跟着音乐慢慢流动，会多用一点显卡", !s.Fog, func() {
				styles := []string{"", coverMelt, coverFlow}
				k.pickIndex("cover-back", "背景样式", func() int { return max(slices.Index(styles, s.CoverBack), 0) }, func(i int) {
					s.CoverBack = styles[i]
					if i == 2 {
						a.leavePowerSaver()
					}
					a.changed()
				}, "主色", "封面化开", "封面流动")
			})
			k.sub("颜色跟随封面", "关闭时"+scene.label+"用自己的颜色；打开后用当前歌曲封面的颜色。每种背景各记各的", s.Fog && own, func() {
				on := s.SceneCover[scene.id]
				k.toggle("scene-cover-"+scene.id, scene.label+"颜色跟随封面", &on, false, func() {
					if s.SceneCover == nil {
						s.SceneCover = map[string]bool{}
					}
					if on {
						s.SceneCover[scene.id] = true
					} else {
						delete(s.SceneCover, scene.id)
					}
				})
			})
			a.latentSettings(k, s.Fog && scene.latent)
		})
	})
	k.group("效果", func() {
		k.row("微光", "当前歌词、进度条与音量带一层柔光", func() {
			effect("np-light", "播放页微光", &s.NpLight)
		})
		slider("微光强度", &s.GlowLevel, func() bool { return s.NpLight })
		k.row("进度条烟雾", "进度条化作拖着烟雾的光点", func() {
			effect("smoke", "进度条烟雾特效", &s.Smoke)
		})
		k.row("空闲时隐藏控件", "鼠标静止 3 秒后只留封面、歌名、进度和播放键", func() {
			k.toggle("np-calm", "播放页空闲时隐藏控件", &s.NpCalm, false, nil)
		})
	})
}

// The materials the window is made of, as presets of the five switches
// under 自定义: flat color, the cover's colors with a glass bar and glass
// panels, as the app comes, or liquid glass all through.
const (
	materialFlat = iota
	materialCover
	materialGlass
)

// material returns the preset the settings are at, or -1 for a mix of
// its own.
func (s *settings) material() int {
	switch {
	case s.GlobalGlass:
		return materialGlass
	case s.SidebarGlass && s.MainGlass && s.LiquidGlass && s.GlassPanels && !s.MenuPlain && !s.DialogPlain && !s.AnalysisPlain:
		return materialCover
	case !s.SidebarGlass && !s.MainGlass && !s.LiquidGlass && !s.GlassPanels:
		return materialFlat
	}
	return -1
}

// materialNames are the presets, as they are called.
var materialNames = []string{"纯色", "封面色", "液态玻璃"}

// materialRow chooses the window's material, a preset; 自定义 sets each part
// of it (materialGroup).
func (a *app) materialRow(k *settingsKit) {
	row, desc := k.row, "纯色、当前歌曲封面的颜色，或通透的液态玻璃；「自定义材质」可以分别设置每一处"
	if a.settings.material() < 0 {
		row, desc = k.stateRow, "自定义"
	}
	row("材质", desc, func() {
		a.segmentedOf(func() int { return max(a.settings.material(), 0) }, a.chooseMaterial, wordSegments(materialNames), func() bool { return a.settings.material() >= 0 })
	})
}

// chooseMaterial makes the window of the preset picked.
func (a *app) chooseMaterial(picked int) {
	s, sv := &a.settings, &a.settingsView
	switch picked {
	case materialGlass:
		// Asked first, as its switch asks.
		sv.confirmGlass = true
		return
	case materialFlat:
		s.GlobalGlass, s.SidebarGlass, s.MainGlass, s.LiquidGlass, s.GlassPanels = false, false, false, false, false
		s.MenuPlain, s.DialogPlain, s.AnalysisPlain = false, false, false
	case materialCover:
		s.GlobalGlass, s.SidebarGlass, s.MainGlass, s.LiquidGlass, s.GlassPanels = false, true, true, true, true
		s.MenuPlain, s.DialogPlain, s.AnalysisPlain = false, false, false
		a.leavePowerSaver()
		if a.chosenAccent() != "" {
			a.toast = "已改用封面色背景，所选主题色将不再显示"
		}
	}
	a.changed()
}

var (
	topVeilLabels = []string{"关闭", "底色", "模糊"}
	topVeilTips   = []string{
		"不铺顶部遮罩，封面与背景色直达顶部",
		"在顶部铺一层淡淡的页面底色，让右上角的按钮看得更清楚",
		"在顶部使用渐进模糊，在封面色和液态玻璃下自然融入背景",
	}
)

// backgroundGroup is what lies behind the window's pages.
func (a *app) backgroundGroup(k *settingsKit) {
	k.group("背景", func() {
		a.pageImageRows(k)
		k.row("封面上的顶部遮罩", "在有封面的页面顶部或内容滚到顶栏下时遮罩顶部，让右上角的最小化、关闭按钮看得更清楚", func() {
			k.pickWithTips("top-veil", func() int { return a.settings.topVeilMode() }, topVeilTips, func(i int) {
				a.settings.TopVeil = i != topVeilOff
				a.settings.TopVeilBlur = i == topVeilBlur
				a.changed()
			}, topVeilLabels...)
		})
	})
}

// materialParts sets each part of the window's material, in a drawer under
// its presets (materialRow).
func (a *app) materialParts(k *settingsKit) {
	s := &a.settings
	sv := &a.settingsView
	open := func() bool { return sv.materialOpen }
	k.opens("material-custom", just("自定义材质"), "自定义材质", "分别设置侧栏、主界面、播放栏和弹窗", open, func() {
		sv.materialOpen = !open()
		a.redraw()
	})
	// What it opens: in a drawer, but as rows where a search looks.
	parts := func(k *settingsKit) {
		k.sub("全局液态玻璃", "通透的封面色背景，播放栏、菜单和对话框都用玻璃", true, func() {
			settingSwitch(func() bool { return s.GlobalGlass }, func() {
				if !s.GlobalGlass {
					sv.confirmGlass = true
				} else {
					s.GlobalGlass = false
					a.changed()
				}
			}).Label("切换全局液态玻璃")
		})
		part := func(key, label string, stored *bool, after func()) {
			// Under the global glass each shows on, and not to be turned.
			k.toggle(key, label, func() bool { return s.GlobalGlass || *stored }, func() bool { return s.GlobalGlass }, func() {
				*stored = !*stored
				if after != nil {
					after()
				}
			})
		}
		// The cover's colors take the place of the accent chosen: said, in a
		// toast, as either is turned on.
		coverOn := func(on *bool) func() {
			return func() {
				a.leavePowerSaver()
				if *on && a.chosenAccent() != "" {
					a.toast = "已改用封面色背景，所选主题色将不再显示"
				}
			}
		}
		k.sub("侧栏封面色背景", "透出当前歌曲封面的颜色", true, func() {
			part("sidebar-glass", "侧栏封面色背景", &s.SidebarGlass, coverOn(&s.SidebarGlass))
		})
		k.sub("主界面封面色背景", "", true, func() {
			part("main-glass", "主界面封面色背景", &s.MainGlass, coverOn(&s.MainGlass))
		})
		k.sub("圆角悬浮播放栏", "播放栏浮在页面上，四角圆润；关闭后贴着窗口底边", true, func() {
			k.toggle("bar-floats", "圆角悬浮播放栏", func() bool { return !s.BarDocked }, false, func() { s.BarDocked = !s.BarDocked })
		})
		// Each place is plain (默认), in liquid glass, which bends at its
		// rim and thickens over what is busy, or in frosted. 玻璃播放栏 and
		// 界面玻璃 were switches of their own up to 1.3.10.
		leaveGlobal := func() {
			if !s.GlobalGlass {
				return
			}
			// Each place keeps the glass the global glass gave it.
			s.MenuLiquid, s.DialogLiquid = new(!s.frosted(sceneMenu)), new(!s.frosted(sceneDialog))
			s.GlobalGlass, s.SidebarGlass, s.MainGlass, s.LiquidGlass, s.GlassPanels = false, true, true, true, true
			s.MenuPlain, s.DialogPlain, s.AnalysisPlain = false, false, false
			a.toast = "已关闭全局液态玻璃"
		}
		glassKind := func(key, label string, scene glassScene, glazed func() bool, pick func(i int)) {
			at := func() int {
				switch {
				case !glazed():
					return 0
				case s.frosted(scene):
					return 2
				}
				return 1
			}
			k.pickIndex(key, label, at, func(i int) {
				if i == 0 {
					leaveGlobal()
				}
				pick(i)
				if i > 0 {
					a.leavePowerSaver()
				}
				a.changed()
			}, "默认", "液态玻璃", "毛玻璃")
		}
		paneKind := func(scene glassScene, liquid func(bool)) func(int) {
			return func(i int) {
				plain := s.plainOf(scene)
				if i == 0 {
					*plain = true
					s.tidyPanes()
					return
				}
				if !s.GlassPanels {
					// The others stay as they were: plain.
					s.GlassPanels = true
					s.MenuPlain, s.DialogPlain, s.AnalysisPlain = true, true, true
				}
				*plain = false
				liquid(i == 1)
			}
		}
		placeGlazed := func(scene glassScene) func() bool {
			return func() bool { return s.GlobalGlass || s.GlassPanels && !*s.plainOf(scene) }
		}
		k.sub("播放栏玻璃", "液态玻璃边缘折射、随背景调整浓淡；毛玻璃更朦胧", true, func() {
			glassKind("bar-glass-kind", "播放栏玻璃", sceneBar, func() bool { return s.GlobalGlass || s.LiquidGlass }, func(i int) {
				s.LiquidGlass = i > 0
				if i > 0 {
					s.BarFrost = i == 2
				}
			})
		})
		k.sub("菜单与浮层玻璃", "菜单、下拉列表、提示和托盘菜单", true, func() {
			glassKind("menu-glass-kind", "菜单与浮层玻璃", sceneMenu, placeGlazed(sceneMenu), paneKind(sceneMenu, func(l bool) { s.MenuLiquid = new(l) }))
		})
		k.sub("对话框与设置玻璃", "对话框、设置和私信面板", true, func() {
			glassKind("dialog-glass-kind", "对话框与设置玻璃", sceneDialog, placeGlazed(sceneDialog), paneKind(sceneDialog, func(l bool) { s.DialogLiquid = new(l) }))
		})
		k.sub("分析页卡片玻璃", "播放页「分析」里的两张卡片", true, func() {
			glassKind("analysis-glass-kind", "分析页卡片玻璃", sceneAnalysis, placeGlazed(sceneAnalysis), paneKind(sceneAnalysis, func(l bool) { s.AnalysisFrost = !l }))
		})
		// Where Windows's transparency effects are off, the glass chosen
		// above is solid: said, with the way to keep it (#69).
		k.sub("无视系统透明效果设置", onSystem("", "关闭了透明效果时，玻璃会改用不透明底色；打开后仍按上面的设置显示玻璃"),
			func() bool { return a.sysOpaque || s.IgnoreSystemTransparency || k.searching }, func() {
				k.toggle("ignore-system-transparency", "无视系统透明效果设置", &s.IgnoreSystemTransparency, false, nil)
			})
		refractive := func() bool {
			is := s.playerGlass() && !s.BarFrost
			for _, scene := range []glassScene{sceneMenu, sceneDialog, sceneAnalysis} {
				is = is || s.glassIn(scene) && !s.frosted(scene)
			}
			return is
		}
		k.sub("液态玻璃款式", "播放栏、菜单和对话框的液态玻璃一起换；「透明」最通透，「面板」最不透明", refractive, func() {
			labels := make([]string, len(glassLooks))
			for i, l := range glassLooks {
				labels[i] = l.label
			}
			k.choose("glass-look", "液态玻璃款式", func() string { return labels[glassLookAt(s.GlassLook)] }, labels, func(i int) {
				s.GlassLook = glassLooks[i].id
				a.changed()
			})
		})
		look := func() glassLook { return glassLooks[glassLookAt(s.GlassLook)] }
		own := func() bool { return refractive() && !look().original }
		original := func() bool { return refractive() && look().original }
		k.block("玻璃预览 玻璃透明度 折射强度 玻璃款式", func() {
			when(refractive, a.glassPreview)
		})
		k.sub("玻璃透明度", "浅色和深色模式各自记住", own, func() {
			by(func() bool { return a.pal.dark }, func(dark bool) {
				clear := &s.GlassClear
				if dark {
					if s.GlassClearDark == nil {
						v := s.GlassClear
						s.GlassClearDark = &v
					}
					clear = s.GlassClearDark
				}
				a.settingSlider("玻璃透明度", clear, 0.6, true, k.ink)
			})
		})
		k.sub("折射强度", "", own, func() {
			a.settingSlider("折射强度", &s.GlassBend, 0.3, true, k.ink)
		})
		// Each look keeps its own.
		for _, v := range []struct {
			label, desc string
			of          func(*glassTune) *float64
		}{
			{"玻璃模糊", "底下的画面化开多少，越小看得越清楚", func(t *glassTune) *float64 { return &t.Blur }},
			{"玻璃折射", "边缘把底下的画面弯折多少", func(t *glassTune) *float64 { return &t.Bend }},
			{"玻璃底色", "玻璃自己的颜色有多浓，越大文字越清楚", func(t *glassTune) *float64 { return &t.Tint }},
			{"玻璃鲜艳度", "透上来的颜色有多鲜艳", func(t *glassTune) *float64 { return &t.Color }},
			{"玻璃高光", "上下边缘的反光有多亮", func(t *glassTune) *float64 { return &t.Shine }},
			{"播放栏两侧底色", "歌名和右边按钮底下多压的一层底色，越大越清楚", func(t *glassTune) *float64 { return &t.Ends }},
		} {
			k.sub(v.label, v.desc+"。每款各自记住，滑块在中间（50%）是默认值", original, func() {
				by(func() string { return look().id }, func(id string) {
					a.settingSlider(v.label, v.of(s.glassTuneOf(id)), 0.5, true, k.ink)
				})
			})
		}
		k.sub("恢复默认玻璃", "现在这款玻璃的参数都回到默认值", original, func() {
			k.button("glass-reset", "恢复", nil, func() bool { return s.glassStyle().tune == defaultGlassTune() }, false).OnClick(func() {
				*s.glassTuneOf(look().id) = defaultGlassTune()
				a.changed()
			})
		})
	}
	if k.probe || k.searching {
		parts(k)
	} else {
		at := *k // the drawer is built as it opens, after the card
		drawer(open, func() { k := at; parts(&k) })
	}

}

func (a *app) settingsAppearancePage(k *settingsKit) {
	s := &a.settings
	k.lead("", func() {
		if k.probe || k.searching {
			a.themeRows(k)
			return
		}
		a.lookPicture(k)
		ui.Column().Draw(func(p *ui.Painter, r ui.Rect) { a.barFill(p, r, k.ink, barLast) }).Children(func() { a.themeRows(k) })
	})
	a.backgroundGroup(k)
	k.group("动效与省电", func() {
		k.row("界面动画", "精简时只保留淡入淡出", func() {
			modes := []string{"", "lite", "off"}
			k.pickIndex("motion", "界面动画", func() int { return max(0, slices.Index(modes, s.Motion)) }, func(i int) {
				s.Motion = modes[i]
				a.changed()
			}, "完整", "精简", "关闭")
		})
		// Only where the desktop asks for less motion, or it was turned on:
		// elsewhere it changes nothing (PR #28).
		settingsBy(k, func() bool { return s.IgnoreSystemMotion || ui.Current().Preferences().ReduceMotion }, func(k *settingsKit) {
			if s.IgnoreSystemMotion || ui.Untrack(ui.Current().Preferences).ReduceMotion || k.searching {
				k.row("无视系统动效设置", onSystem("", "关闭了动画效果时，仍按上面的设置播放动画"), func() {
					k.toggle("ignore-system-motion", "无视系统动效设置", &s.IgnoreSystemMotion, false, nil)
				})
			}
		})
		k.row("封面旋转", "播放时播放栏里的封面像黑胶一样转动", func() {
			k.toggle("bar-spin", "播放栏封面旋转", &s.BarSpin, false, a.leavePowerSaver)
		})
		k.row("省电模式", "一键关闭玻璃、封面旋转、微光和动态背景；再关一次恢复原样", func() {
			settingSwitch(func() bool { return s.PowerSaver }, func() {
				a.setPowerSaver(!s.PowerSaver)
			}).Label("省电模式")
		})
	})
	k.group("文字", func() {
		k.row("界面缩放", "也可以按 Ctrl 加 + 或 - 调整，Ctrl 加 0 恢复", func() {
			labels, values := scaleChoices(80, 200)
			k.choose("ui-zoom", "界面缩放", func() string { return scaleLabel(s.UIZoom) }, labels, func(i int) {
				s.UIZoom = values[i]
				if s.UIZoom == 1 {
					s.UIZoom = 0
				}
				a.changed()
			})
		})
		settingsBy(k, func() int { return a.settingsView.fontLang }, a.fontRows)
	})
}

// opens is a row, label over desc, that opens what is under it, as the
// calendar's contents: all of it a button called name, its chevron at the
// end turning down as it opens. toggle opens or closes it.
func (k *settingsKit) opens(key string, name func() string, label, desc string, open func() bool, toggle func()) {
	o := &rowOpens{key: key, name: name, open: open, toggle: toggle}
	k.rowOf(settingRow{label: label, desc: desc, opens: o}, func() {
		ui.Box().Style(square(30), style.Radius(999), centered, style.Shrink(0), style.When(o.hovered, style.Background(k.ink.hover)), turnColors).Children(func() {
			turn := easedOn(open, motionFast)
			ui.Icon(iconDown).Style(square(15), style.TextColor(k.ink.muted), style.Rotate(func() float32 { return -90 * (1 - turn.Get()) }))
		})
	})
}

// rowOpening is a settings row, a button if it opens what is under it,
// lit as the pointer is over it, and more as it is pressed.
func (k *settingsKit) rowOpening(o *rowOpens) ui.Element {
	row := ui.Row()
	if o != nil {
		row.Role(ui.RoleDisclosure).Label(now(o.name)).Expanded(now(o.open)).FocusRing(false).OnClick(o.toggle)
		o.row, o.hovered = row, k.lightRow(row)
	}
	return row
}

// lightRow gives whole-row buttons the same hover and press. Inset the
// corners as far as the edges, keeping their centres on the card's.
func (k *settingsKit) lightRow(row ui.Element) func() bool {
	over, down := hovering(row), pressing(row)
	fade := motionHover
	if k.a.motion == motionOff {
		fade = ui.Animation{Duration: time.Nanosecond}
	}
	lit := inkTo(func() style.Color {
		if down.Get() {
			return k.ink.press
		}
		if over.Get() {
			return k.ink.hover
		}
		return style.Transparent
	}, fade)
	const inset = 6
	radius := k.cardRadius() - inset
	redrawn(row, func() { lit.Get() })
	row.Draw(func(p *ui.Painter, b ui.Rect) {
		if color := lit.Peek(); color.A > 0 {
			p.Fill(ui.Rect{X: b.X + inset, Y: b.Y + inset, W: b.W - 2*inset, H: b.H - 2*inset}, color, radius)
		}
	})
	return over.Get
}

// managing names a row that opens the managing of what, by what a click
// on it does.
func managing(open func() bool, what string) func() string {
	return func() string {
		if open() {
			return "收起" + what
		}
		return "管理" + what
	}
}

// npPreview is Now Playing in small, at the head of its settings: its
// backdrop, alive, and a few lines of lyrics set as the settings say.
type npPreview struct {
	canvas *ui.Canvas
	start  time.Time
	at     time.Time
	w, h   int
	shown  previewBackdrop
	// top is where the preview stands in the page, from the top of the
	// page's view when it is scrolled to the start, once it has been laid
	// out (placed): scrolled past it, the preview stays at the view's top
	// (previewPinned).
	top    float32
	placed bool
}

type previewBackdrop struct {
	style       string
	tint        style.Color
	fog, moving bool
	tune        latentTune // 隐现 as set out, which it shows as it changes
	back        string     // how the still one is painted (settings.coverBack)
	cover       coverPicture
}

// previewDrops are drops as music lets them fall, one after another,
// for a picture that moves, at drift seconds.
func previewDrops(drift float32) []float32 {
	const every = 3.4
	out := make([]float32, 4*sceneDrops)
	for i := range 4 {
		phase := float32(i) * every / 4
		n := float32(math.Floor(float64((drift - phase) / every)))
		x := 0.12 + 0.76*float32(math.Mod(float64(0.37*float32(i)+0.618*n+0.2), 1))
		y := 0.1 + 0.8*float32(math.Mod(float64(0.29*float32(i)+0.414*n+0.5), 1))
		out[4*i], out[4*i+1], out[4*i+2], out[4*i+3] = x, y, n*every+phase, 0.9
	}
	return out
}

// nowPlayingPreview shows Now Playing in small: what the settings under
// it change, as they change it.
func (a *app) nowPlayingPreview(pinned bool) {
	s := &a.settings
	pv := &a.settingsView.preview
	// Still, as Now Playing is, until the scene chosen can be drawn.
	living := func() bool { return s.Fog && a.sceneReadyFirst(s.FogStyle) }
	by(func() previewBackdrop {
		tint, fog := a.thumbTint(), living()
		if fog {
			tint = s.tintOf(backdropSceneOf(s.FogStyle).id, tint)
		}
		b := previewBackdrop{style: s.FogStyle, tint: tint, fog: fog, tune: s.latentTune(), back: a.coverBackReady()}
		if b.back != "" {
			b.cover = a.pictureShown(tint)
		} else if !fog {
			b.cover = coverPictureOf(a.npArt)
		}
		return b
	}, func(previewBackdrop) {
		still := ui.Untrack(ui.Current().Preferences).ReduceMotion
		cover := a.thumbTint()
		id := s.FogStyle
		scene := backdropSceneOf(id)
		tint, fog := cover, living()
		if fog {
			tint = s.tintOf(scene.id, cover)
		}
		backdrop := previewBackdrop{style: id, tint: tint, fog: fog, moving: fog && !still}
		if scene.latent {
			backdrop.tune = s.latentTune()
		}
		if back := a.coverBackReady(); back != "" {
			backdrop.back, backdrop.cover = back, a.pictureShown(tint)
			backdrop.moving = back == coverFlow && !still && a.motion != motionOff
		} else if !fog {
			backdrop.cover = coverPictureOf(a.npArt)
		}
		height, radius := float32(previewHeight), float32(0)
		if pinned {
			height, radius = pinnedHeight, 20
		}
		box := ui.Box().Style(style.Height(height)).Style(style.TextColor(white)).Label("播放页预览")
		hot := hovering(box)
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			if !pinned {
				a.placePreview(r)
			}
			w, h := int(r.W), int(r.H)
			if w < 2 || h < 2 {
				return
			}
			// Without a GPU, a small still picture of the scene, as Now
			// Playing's own backdrop is.
			backdrop, still := backdrop, still
			if (fog || backdrop.back != "") && !p.Accelerated() {
				div := cpuSceneDiv(r.W)
				w, h = int(r.W/div)+1, int(r.H/div)+1
				backdrop.moving, still = false, true
			}
			if pv.canvas == nil || pv.w != w || pv.h != h {
				pv.canvas, pv.w, pv.h = ui.NewCanvas(w, h), w, h
				pv.at = time.Time{}
			}
			now := p.Now()
			if pv.start.IsZero() {
				pv.start = now
			}
			drift := float32(now.Sub(pv.start).Seconds())
			if still {
				drift = 6.4
			}
			if pv.at.IsZero() || backdrop != pv.shown || backdrop.moving && now.Sub(pv.at) >= backdropFrame-2*time.Millisecond {
				pv.at, pv.shown = now, backdrop
				pv.canvas.Draw(p, func(cp *ui.Painter) {
					b := ui.Rect{W: float32(w), H: float32(h)}
					if backdrop.back != "" {
						t := float32(coverStill)
						if backdrop.moving {
							t += drift * 0.6
						}
						drawCover(cp, b, backdrop.cover, tint, t)
						return
					}
					if !fog {
						drawBackdrop(cp, b, a.npArt, tint)
						return
					}
					if scene.latent {
						drawLatent(cp, b, tint, latentPicture(drift, 0.3, backdrop.tune))
						return
					}
					var drops, leaves []float32
					if scene.drops {
						drops = previewDrops(drift)
					}
					if scene.over != nil {
						leaves = demoLeaves(drift)
					}
					drawSceneDrops(cp, b, id, tint, drift, 0.3, drops, leaves, nil)
					drawSceneOver(cp, b, id, tint, drift, 0.3, 1, drops, leaves)
				})
			}
			paint := func() { p.Image(pv.canvas.Bitmap(), r, ui.Cover) }
			if pinned {
				p.Clip(r, radius, paint)
			} else {
				clipTop(p, r, mainRadius, paint)
			}
			if backdrop.moving {
				p.RepaintAfter(backdropFrame)
			}
		})
		// The bar under it, as the glow and the smoke are set.
		bar := func() {
			el := ui.Box().Style(style.Height(12))
			redrawn(el, func() { _, _, _ = s.NpLight, s.GlowLevel, s.Smoke })
			el.Draw(func(p *ui.Painter, r ui.Rect) {
				glow := float32(0)
				if s.NpLight {
					glow = float32(0.35 + 0.65*s.GlowLevel)
				}
				drawPreviewBar(p, r, glow, s.Smoke)
			})
		}
		name := now(func() string { n, _, _ := a.sampleSong(); return n })
		artist := now(func() string { _, by, _ := a.sampleSong(); return by })
		box.Children(func() {
			if pinned {
				ui.Row().Style(style.Position(style.Absolute)).Style(style.Top(0)).Style(style.Left(0)).Style(style.Right(0)).Style(style.Bottom(0)).Style(style.Padding(0, 36)).Style(style.Gap(32)).Style(style.Align(style.Center)).Children(func() {
					ui.Column().Style(style.Width(132)).Style(style.Shrink(0)).Style(style.Gap(10)).Children(func() {
						a.sampleCover(104, 14).Style(style.Shadow(style.BoxShadow{Y: 10, Blur: 24, Spread: 0, Color: style.RGBA(0, 0, 0, 0.35)}))
						bar()
					})
					a.previewLines(18).Style(style.Grow(1)).Style(style.Shrink(1))
				})
				return
			}
			ui.Column().Style(style.Position(style.Absolute)).Style(style.Left(52)).Style(style.Top(32)).Style(style.Width(170)).Children(func() {
				a.sampleCover(140, 14).Style(style.Shadow(style.BoxShadow{Y: 14, Blur: 34, Spread: 0, Color: style.RGBA(0, 0, 0, 0.35)}))
				ui.Text(name).Style(style.FontSize(16)).Style(style.FontWeight(700)).Style(style.SingleLine(true)).Style(style.Margin(11, 0, 0, 0))
				ui.Text(artist).Style(style.FontSize(12.5)).Style(style.TextColor(white.Alpha(0.8))).Style(style.SingleLine(true))
			})
			ui.Column().Style(style.Position(style.Absolute)).Style(style.Left(258)).Style(style.Right(20)).Style(style.Top(20)).Style(style.Height(200)).Style(style.Justify(style.Center)).Children(func() { a.previewLines(25) })
			ui.Column().Style(style.Position(style.Absolute), style.Left(52), style.Right(52), style.Bottom(50)).Children(bar)
			// Hidden while the pointer is away, as Now Playing's are, all but
			// the play key.
			ui.Row().Style(style.Position(style.Absolute)).Style(style.Left(52)).Style(style.Right(52)).Style(style.Bottom(10)).Style(style.Height(32)).Style(style.Align(style.Center)).Children(func() {
				icon := func(svg *ui.SVG, size float32, stays bool) {
					el := ui.Icon(svg).Style(style.Width(size), style.Height(size)).Style(style.Shrink(0))
					if !stays {
						el.Style(ui.LiveOpacity(eased(func() float32 { return pick2(s.NpCalm && !hot.Get(), float32(0), 1) }, ui.Animation{Duration: 400 * time.Millisecond})))
					}
				}
				icon(iconHeart, 19, false)
				ui.Spacer()
				icon(iconPrev, 20, false)
				ui.Box().Style(style.Width(24))
				icon(iconPause, 24, true)
				ui.Box().Style(style.Width(24))
				icon(iconNext, 20, false)
				ui.Spacer()
				icon(iconVolume, 19, false)
			})
		})
	})
}

// drawPreviewBar is Now Playing's progress in small: with the glow, and
// the smoke's point of light.
func drawPreviewBar(p *ui.Painter, r ui.Rect, glow float32, smoke bool) {
	y := r.Y + r.H/2
	p.Fill(ui.Rect{X: r.X, Y: y - 1.5, W: r.W, H: 3}, white.Alpha(0.22), 1.5)
	fill := ui.Rect{X: r.X, Y: y - 1.5, W: r.W * 0.44, H: 3}
	if glow > 0 {
		p.Shadow(fill, 1.5, 0, 0, 3+6*glow, 0, white.Alpha(0.55*glow))
	}
	p.Fill(fill, white, 1.5)
	d := float32(8)
	end := fill.X + fill.W
	if smoke {
		d = 10
		// The smoke trails off behind the light, wider as it thins.
		for i, long := range []float32{34, 74, 128} {
			long = min(long, fill.W)
			tall := 7 + 4*float32(i)
			p.Shadow(ui.Rect{X: end - long, Y: y - tall/2, W: long, H: tall}, tall/2, 0, -float32(i), 11+4*float32(i), 0, white.Alpha(0.42-0.1*float32(i)))
		}
	}
	dot := ui.Rect{X: end - d/2, Y: y - d/2, W: d, H: d}
	if smoke {
		p.Shadow(dot, d/2, 0, 0, 9, 1, white.Alpha(0.75))
	}
	p.Fill(dot, white, d/2)
}

// latentSettings set 隐现 out, under its card while it is the backdrop
// (on): a row that opens what it sets, each slider at its middle Folia's
// own. Values kept from before it opened (when it was a
// switch, turned off) go back to Folia's as it is first opened.
func (a *app) latentSettings(k *settingsKit, on bool) {
	s, sv := &a.settings, &a.settingsView
	if !on && !k.searching {
		return
	}
	if s.Latent == nil {
		d := defaultLatentTune()
		s.Latent = &d
	}
	t := s.Latent
	open := func() bool { return sv.latentOpen }
	k.opens("latent-custom", just("自定义隐现"), "自定义隐现", "图层、像素、流速和网格", open, func() {
		sv.latentOpen = !open()
		a.redraw()
	})
	parts := func(k *settingsKit) {
		settingsBy(k, func() int { return t.Layers }, func(k *settingsKit) { a.latentRows(k, t, on) })
	}
	if k.probe || k.searching {
		parts(k)
	} else {
		at := *k // the drawer is built as it opens, after the card
		drawer(open, func() { k := at; parts(&k) })
	}
}

// latentRows are the rows latentSettings opens, which set t.
func (a *app) latentRows(k *settingsKit, t *latentTune, shown bool) {
	s := &a.settings
	if !k.probe && !s.LatentTuned {
		*t = defaultLatentTune()
		s.LatentTuned = true
	}
	grain, mesh := t.Layers != 2, t.Layers != 1
	const mid = "。滑块在中间（50%）是默认值"
	// A layer not shown keeps its rows, dimmed.
	slider := func(key, label, desc string, v *float64, lit bool) {
		k.sub(label, desc+mid, shown, func() { a.settingSlider(label, v, 0.5, lit, k.ink) })
	}
	k.sub("图层", "叠加是像素光带以柔光叠在流动的网格上；也可以只看其中一层", shown, func() {
		k.pickIndex("latent-layers", "图层", func() int { return t.Layers }, func(i int) {
			t.Layers = i
			a.changed()
		}, "叠加", "只像素", "只网格")
	})
	slider("over", "底色遮罩", "盖在最上面的一层底色，越大画面越暗、歌词越清楚", &t.Over, true)
	slider("px", "像素大小", "每个像素方格的大小", &t.Px, grain)
	slider("opacity", "像素浓度", "像素光带有多浓", &t.Opacity, grain)
	k.sub("像素随低音变小", "Folia 的做法：低音越重像素越小，鼓点时整片像素会跟着跳动", shown, func() {
		k.toggle("latent-bass-px", "像素随低音变小", &t.BassPx, !grain, nil)
	})
	k.sub("对齐整像素", "像素方格对齐屏幕的像素，缩放 125%、150% 时不出现一宽一窄的条纹", shown, func() {
		k.toggle("latent-snap", "对齐整像素", func() bool { return !t.Loose }, !grain, func() { t.Loose = !t.Loose })
	})
	slider("grain-speed", "光带流速", "安静时像素光带流动的速度", &t.GrainSpeed, grain)
	slider("grain-beat", "光带随乐加速", "鼓点时像素光带最快流多快", &t.GrainBeat, grain)
	slider("mesh-speed", "网格流速", "安静时网格颜色流动的速度", &t.MeshSpeed, mesh)
	slider("mesh-beat", "网格随乐加速", "鼓点时网格颜色最快流多快", &t.MeshBeat, mesh)
	slider("distortion", "扭曲", "网格颜色被拉扯、弯曲的程度", &t.Distortion, mesh)
	slider("swirl", "旋涡", "网格绕中心旋转的程度", &t.Swirl, mesh)
	k.sub("恢复默认", "隐现的参数都回到默认值", shown, func() {
		k.button("latent-reset", "恢复", nil, func() bool { return *t == defaultLatentTune() }, false).OnClick(func() {
			*t = defaultLatentTune()
			a.changed()
		})
	})
}

// previewHeight is the height of Now Playing in small, and pinnedHeight
// that of it at the top of the view.
const (
	previewHeight = 296
	pinnedHeight  = 184
)

// placePreview notes where the preview, at r, stands in its page.
func (a *app) placePreview(r ui.Rect) {
	v := &a.settingsView
	pv := &v.preview
	pv.top = r.Y - v.viewTop + v.scroll[settingsNowPlaying].Y()
	pv.placed = true
}

// previewPinned reports whether 播放页's page is scrolled past its preview
// but for as much of it as is pinned, which then stays at the top of the view, above the settings
// that pass under it: what they change shows as they change it.
func (a *app) previewPinned() bool {
	v := &a.settingsView
	// Read first, for what follows it to hear of every scroll.
	y := v.scroll[settingsNowPlaying].Y()
	return v.tab == settingsNowPlaying && !v.searching() && v.preview.placed &&
		y > v.preview.top+previewHeight-pinnedHeight
}
