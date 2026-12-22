package app

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The pictures kept for the main window's background (#222): a gallery of
// them, in a pane that grows out of 设置 → 外观 → 自定义背景, each shown as
// the window would look over it, to choose one, add another or delete one.

// pageImageItem is a picture kept for the background: the copy in the
// app's data, and what the listener's file was called.
type pageImageItem struct {
	Path  string `json:"path"`
	Label string `json:"label,omitempty"`
}

// pageGallery is the gallery's state: open, the picture asked to be
// deleted and when (a second click deletes it), and the pictures' small
// copies for its previews, by path.
type pageGallery struct {
	open     bool
	shutAt   time.Time // when a press outside it closed it
	deleting string
	deleteAt time.Time
	leave    *pageLeave      // the picture on its way out, or back in
	undo     *pageUndo       // the picture last deleted, which may be put back
	cellH    float32         // how far down a row of cards the next one is
	cols     int             // how many cards a row has
	tick     *ui.Signal[int] // counts the frames of a picture on its way
	// gpuAt is when the gallery last painted on the GPU, which a card
	// burns on: on the CPU it fades, as in Lite. A paint off screen, on the
	// CPU, as a capture of the window hidden, leaves it.
	gpuAt     time.Time
	thumbs    map[string]*pageThumb
	thumbBusy map[string]bool
	thumbSeen map[string]time.Time // when each preview was last asked for (trimPageThumbs)
}

// pageThumb is a picture of the gallery small, as it is and blurred.
type pageThumb struct {
	sharp, soft *ui.Bitmap
	w, h        float32
	failed      bool
}

// pageThumbLong is how many pixels across a picture's preview keeps.
const pageThumbLong = 480

// pageShutFor is how soon after a press outside closed the gallery a
// click on what opens it is the end of that press, not one to open it.
const pageShutFor = 500 * time.Millisecond

// pageDeleteFor is how long the second click that deletes a picture may
// come after the first.
const pageDeleteFor = 3 * time.Second

// pageImages are the pictures kept, the one chosen among them: one chosen
// before there was a gallery is kept in it.
func (a *app) pageImages() []pageImageItem {
	s := &a.settings
	if s.PageImage != "" && !slices.ContainsFunc(s.PageImages, func(it pageImageItem) bool { return it.Path == s.PageImage }) {
		s.PageImages = append(s.PageImages, pageImageItem{Path: s.PageImage, Label: s.PageImageLabel})
	}
	return s.PageImages
}

// pageThumbOf is the preview of the picture at path, loaded off the main
// thread the first time it is asked for: nil until it is.
func (a *app) pageThumbOf(path string) *pageThumb {
	g := &a.pageGallery
	if t := g.thumbs[path]; t != nil {
		g.thumbSeen[path] = time.Now()
		return t
	}
	if g.thumbBusy[path] || a.win == nil {
		return nil
	}
	if g.thumbBusy == nil {
		g.thumbBusy, g.thumbs, g.thumbSeen = map[string]bool{}, map[string]*pageThumb{}, map[string]time.Time{}
	}
	g.thumbBusy[path] = true
	go func() {
		t := readPageThumb(path)
		a.post(func() {
			delete(g.thumbBusy, path)
			g.thumbs[path], g.thumbSeen[path] = t, time.Now()
		})
	}()
	return nil
}

// readPageThumb reads the picture at path small, as it is and blurred.
func readPageThumb(path string) *pageThumb {
	b, err := os.ReadFile(path)
	if err != nil {
		return &pageThumb{failed: true}
	}
	img, err := decodeImage(b)
	if err != nil {
		return &pageThumb{failed: true}
	}
	small := fitImage(img, pageThumbLong)
	r := small.Bounds()
	return &pageThumb{sharp: ui.NewBitmap(small), soft: ui.NewBitmap(blurPageImage(small)), w: float32(r.Dx()), h: float32(r.Dy())}
}

// pickPageImage asks for pictures for the main window's background, keeps
// a copy of each in the app's data and the gallery, and chooses the first.
func (a *app) pickPageImage() {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "添加背景图片", Multiple: true,
			Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"png", "jpg", "jpeg", "webp", "bmp", "gif"}}}})
		if err != nil || len(paths) == 0 {
			return
		}
		var kept []pageImageItem
		failed := false
		for _, p := range paths {
			to, err := keepPageImage(p)
			if err != nil {
				failed = true
				continue
			}
			kept = append(kept, pageImageItem{Path: to, Label: filepath.Base(p)})
		}
		a.post(func() { a.addPageImages(kept, failed) })
	}()
}

// addPageImages keeps pictures in the gallery, and chooses the first.
func (a *app) addPageImages(kept []pageImageItem, failed bool) {
	if failed {
		a.toast = "有图片读取失败，请换一张"
	}
	if len(kept) == 0 {
		return
	}
	a.pageImages()
	a.settings.PageImages = append(a.settings.PageImages, kept...)
	a.choosePageImage(kept[0].Path)
}

// choosePageImage makes the kept picture at path the background, or none
// if "".
func (a *app) choosePageImage(path string) {
	s := &a.settings
	// The picture there was fades out as none is chosen.
	a.pageImgOut = pageImageState{}
	if path == "" && s.PageImage != "" && a.pageImg.bmp != nil && a.pageImg.path == s.PageImage {
		a.pageImgOut = a.pageImg
	}
	s.PageImage, s.PageImageLabel = path, ""
	for _, it := range a.pageImages() {
		if it.Path == path {
			s.PageImageLabel = it.Label
		}
	}
	a.pageImg = pageImageState{}
	a.loadPageImage()
	a.changed()
}

// setPageImage makes path the background picture, or none if "".
func (a *app) setPageImage(path string) { a.choosePageImage(path) }

// deletePageImage takes the picture at path out of the gallery and deletes
// its copy; the background it was is none then.
func (a *app) deletePageImage(path string) {
	s := &a.settings
	list := a.pageImages()
	s.PageImages = slices.DeleteFunc(slices.Clone(list), func(it pageImageItem) bool { return it.Path == path })
	if s.PageImage == path {
		a.choosePageImage("")
	} else {
		a.changed()
	}
	if isKeptPageImage(path) {
		os.Remove(path) // at once: 撤销删除 may write it back
	}
}

// isKeptPageImage says path is a copy the app keeps, which it may delete,
// not a picture of the listener's own.
func isKeptPageImage(path string) bool {
	return strings.HasPrefix(filepath.Base(path), pageImageName+"-")
}

// keepPageImage copies the picture at from into the app's data, under a
// name of its own.
func keepPageImage(from string) (string, error) {
	b, err := os.ReadFile(from)
	if err != nil {
		return "", err
	}
	if _, err := decodeImage(b); err != nil {
		return "", err
	}
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(from))
	to := filepath.Join(dir, pageImageName+"-"+strconv.FormatInt(time.Now().UnixNano(), 36)+ext)
	if err := os.WriteFile(to, b, 0o644); err != nil {
		return "", err
	}
	return to, nil
}

// pageImageRows are the background's settings: 自定义背景, which opens the
// gallery, saying the picture chosen; chosen, how much of it shows, and
// whether it is soft.
func (a *app) pageImageRows(k *settingsKit) {
	set, g := &a.settings, &a.pageGallery
	on := func() bool { return set.PageImage != "" }
	o := &rowOpens{key: "page-gallery", name: just("自定义背景"), open: func() bool { return g.open }}
	c := ui.Current()
	o.toggle = func() {
		switch {
		case g.open:
			g.open = false
			a.growShut("page-gallery")
		case c.Now().Sub(g.shutAt) < pageShutFor:
			// The press that closed it, outside it, on this row: the
			// click it ends in does not open it again.
		default:
			a.growFrom("page-gallery", o.row, 14)
			g.open = true
		}
	}
	k.rowOf(settingRow{label: "自定义背景", desc: "用自己的图片作为主界面的背景，铺在侧栏和页面后面；播放页仍用封面", opens: o}, func() {
		ui.Row().Key("page-gallery-value").Style(style.Gap(4), style.Align(style.Center)).Children(func() {
			ui.Text(now(func() string {
				switch {
				case set.PageImage == "":
					return "未使用"
				case set.PageImageLabel == "":
					return "已设置"
				}
				return set.PageImageLabel
			})).Style(style.FontSize(13), style.TextColor(k.ink.muted), style.SingleLine(true), style.MaxWidth(180))
			bg := inkTo(func() style.Color {
				if o.hovered != nil && o.hovered() {
					return k.ink.hover
				}
				return style.Transparent
			}, motionHover)
			ui.Box().Key("page-gallery-chevron").Style(square(30), style.Radius(999), centered, style.Shrink(0), style.Background(bg.Get)).Children(func() {
				ui.Icon(iconForward).Style(square(13), style.TextColor(k.ink.muted))
			})
		})
	})
	if k.probe {
		return
	}
	a.pageGalleryPane(ui.Rect{})
	k.sub("图片显示程度", "越高图片越清楚，越低文字越好认", on, func() {
		v := new(float64)
		*v = float64(set.pageImageShowOf())
		// Searched for, it shows with none chosen too, dimmed.
		a.settingSlider("图片显示程度", v, !k.searching || on(), k.ink)
		follow(func() float64 { return *v }, func(x, _ float64) {
			x = max(pageImageShowMin, min(x, pageImageShowMax))
			if float32(x) != set.pageImageShowOf() {
				set.PageImageShow = x
				a.redraw()
			}
		})
	})
	k.sub("模糊图片", "", on, func() {
		k.toggle("page-image-blur", "模糊背景图片", &set.PageImageBlur, func() bool { return !on() }, nil)
	})
}

// pageGalleryW is how wide the gallery is, and pageCardW one of its cards.
const (
	pageGalleryW = 600
	pageCardW    = 172
	pageCardH    = pageCardW * 10 / 16
)

// pageGalleryPane is the gallery, grown out of the row that opens it, from:
// 不使用, then the pictures kept, each as the window would look over it,
// the one chosen ringed, then 添加图片.
func (a *app) pageGalleryPane(from ui.Rect) {
	g := &a.pageGallery
	c, l := ui.Current(), here()
	g.tick = ui.NewSignal(0)
	// A picture on its way ends with its motion, or as the gallery shuts,
	// which takes 撤销删除 with it.
	loop := ui.OnFrame(func(f ui.Frame) bool {
		if g.leave == nil {
			return false
		}
		a.settlePageLeave(f.Now, !g.open)
		g.tick.Set(g.tick.Peek() + 1)
		if g.leave == nil {
			a.redraw()
		}
		return g.leave != nil
	})
	follow(func() bool { return g.leave != nil }, func(on, _ bool) {
		if on {
			loop.Start()
		}
	})
	follow(func() bool { return g.open }, func(open, _ bool) {
		if !open && (g.leave != nil || g.undo != nil) {
			a.settlePageLeave(c.Now(), true)
			a.settlePageUndo()
			a.redraw()
		}
	})
	var expire func()
	follow(func() *pageUndo { return g.undo }, func(u, _ *pageUndo) {
		if expire != nil {
			expire()
			expire = nil
		}
		if u != nil {
			expire = c.After(u.at.Add(pageUndoFor).Sub(c.Now()), func() {
				if g.undo == u {
					a.settlePageUndo()
					a.redraw()
				}
			})
		}
	})
	a.growing("page-gallery", func() bool { return g.open }, growOpen, func(gr *grown) {
		if from.W > 0 {
			gr.from, gr.radius, gr.use = from, 14, true
		}
		ink := a.inkOn(false)
		tall := ui.NewSignal(gr.h)
		ui.Overlay(func() {
			width := func() float32 { return min(float32(pageGalleryW), c.Size().Get().Width-48) }
			// Centred, its top easing as its height does.
			top := eased(func() float32 {
				h := tall.Get()
				if h <= 0 {
					h = 420
				}
				return max(24, (c.Size().Get().Height-h)/2)
			}, growEase)
			full := func() ui.Rect {
				l.rev.Get()
				w := width()
				return ui.Rect{X: (c.Size().Get().Width - w) / 2, Y: top.Get(), W: w}
			}
			shape := a.growPane(gr, growSpec{full: full, guess: 420, radius: 26, easeH: true}, func(panel ui.Element) {
				panel.Style(style.Padding(14, 16, 18, 16), style.Gap(12), style.TextColor(ink.text)).Label("自定义背景")
				size := panel.Size()
				ui.Watch(func() float32 { return size.Get().Height }, func(h, _ float32) {
					if h > 0 {
						tall.Set(h)
					}
				})
				ui.Row().Style(style.Height(32), style.Align(style.Center), style.PaddingX(4)).Children(func() {
					ui.Text("自定义背景").Style(style.FontSize(17), style.FontWeight(700), style.LetterSpacing(-0.2), style.Grow(1))
					// The picture last deleted can be put back for a while.
					offered := eased(func() float32 { l.rev.Get(); return b2f(g.undo != nil) }, motionFast)
					when(func() bool { return offered.Get() > 0.01 }, func() {
						ui.Box().Style(style.Margin(0, 4, 0, 0), ui.LiveOpacity(offered)).Children(func() {
							b := settingAction(ink, a.pal.accent, "撤销删除", nil, func() bool { return g.undo == nil }, false).Key("page-undo")
							b.OnClick(func() { a.undoPageDelete(c.Now()) })
						})
					})
					iconButton(iconX, 12, ink.muted, "关闭").Style(square(28)).OnClick(func() {
						g.open = false
						a.growShut("page-gallery")
					})
				})
				cols := now(func() int { return max(1, int((width()-32-8+14)/(pageCardW+14))) })
				follow(cols, func(n, _ int) { g.cols = n })
				g.cols = ui.Untrack(cols)
				ui.ScrollView().Key("page-gallery-cards").Style(style.MaxHeight(now(func() float32 {
					return min(c.Size().Get().Height-160, 3*(pageCardH+46))
				}))).Children(func() {
					// Room about the cards for the ring of the one chosen, and
					// their shadow, which the scroll would cut.
					grid(cols).Style(style.GapX(14), style.GapY(14), style.Padding(4)).Children(func() {
						paths := func() string {
							var b strings.Builder
							for _, it := range a.pageImages() {
								b.WriteString(it.Path + "\n")
							}
							return b.String()
						}
						by(paths, func(string) {
							items := slices.Clone(a.pageImages())
							// The cards after one on its way slide up a place
							// into its, or, after one coming back, down out of it.
							shift := func(j int) func() (float32, float32, int) {
								return func() (dx, dy float32, _ int) {
									if l := g.leave; l != nil {
										i := slices.IndexFunc(items, func(it pageImageItem) bool { return it.Path == l.item.Path })
										if i >= 0 && j > i+1 {
											dx, dy = a.pageSlotShift(j, g.cols, l.look(a.motion, c.Now()).slide)
										}
									}
									return dx, dy, j
								}
							}
							first := a.pageCard(pageImageItem{}, ink, shift(0))
							card := first.Size()
							ui.Watch(func() float32 { return card.Get().Height }, func(h, _ float32) {
								if h > 0 {
									g.cellH = h + 14
								}
							})
							for i, it := range items {
								a.pageCard(it, ink, shift(i+1))
							}
							a.pageAddCard(ink, shift(len(items)+1))
						})
					})
				})
			})
			// Solid, not glass: it opens over the settings, a pane of their
			// own, and a light glass over another let their rows read
			// through it.
			shape.MaterialFunc(func() ui.Material { return nil }).Style(style.Background(now(func() style.Color { return a.pal.bg })))
			shut := func() {
				if gr.open() {
					g.open, g.shutAt = false, c.Now()
					a.growShut("page-gallery")
					a.redraw()
				}
			}
			shape.OnPressOutside(shut).OverlayShortcut(0, ui.KeyEscape, shut)
		})
	})
}

// pageCard is a card of the gallery: it, as the window would look over it
// (none for 不使用), its name under it, ringed if chosen; under the pointer
// it rises a little and offers to delete it, which a second click does.
// shift says how far it stands from its place, as the cards about one on
// its way slide (pageSlotShift); it returns the card's column.
func (a *app) pageCard(it pageImageItem, ink paneInk, shift func() (float32, float32, int)) ui.Element {
	set, g := &a.settings, &a.pageGallery
	c := ui.Current()
	label := it.Label
	if it.Path == "" {
		label = "不使用"
	}
	thumb := now(func() *pageThumb {
		if it.Path == "" {
			return nil
		}
		return a.pageThumbOf(it.Path)
	})
	chosen := now(func() bool { return set.PageImage == it.Path })
	type going struct {
		look pageLeaveLook
		on   bool
	}
	leave := now(func() going {
		g.tick.Get()
		look, on := a.pageLeaving(it, c.Now())
		return going{look, on}
	})
	leaving := func() bool { return leave().on }
	burning := func() bool { return leave().on && leave().look.burning }
	type lit struct {
		heat float32
		fire ui.Point
		pose style.Transform
	}
	// Near a card burning, lit on the side facing it, leaning away.
	stands := now(func() lit {
		g.tick.Get()
		dx, dy, j := shift()
		heat, fire := a.pageBurnLight(j, g.cols, c.Now())
		scale := float32(1)
		if heat > 0.005 {
			ax, ay := pageCardW/2-fire.X, pageCardH/2-fire.Y
			if n := float32(math.Hypot(float64(ax), float64(ay))); n > 0 {
				lean := 3 * heat / 0.42
				dx, dy = dx+ax/n*lean, dy+ay/n*lean
			}
			scale = 1 - 0.006*heat/0.42
		}
		return lit{heat, fire, style.Transform{X: dx, Y: dy, Scale: scale}}
	})
	col := ui.Column().Key("page-card-"+it.Path).Style(style.Gap(8), ui.LivePose(func() style.Transform { return stands().pose }))
	col.Children(func() {
		card := ui.ButtonBase().Key("card").Style(style.Width(pageCardW), style.Height(pageCardH), style.Radius(14)).FocusRing(false).
			Role(ui.RoleRadio).Checked(chosen).Label("背景：" + label)
		over, down := hovering(card), pressing(card)
		hot := func() bool { return over.Get() && !leaving() }
		lift := eased(func() float32 { return b2f(hot() && !down.Get()) }, motionFast)
		press := eased(func() float32 {
			if down.Get() && !leaving() {
				return 0.97
			}
			return 1
		}, ui.Snappy)
		ring := eased(func() float32 { return b2f(chosen()) }, motionFast)
		a.pageLeaveCard(card, func() (pageLeaveLook, bool) { v := leave(); return v.look, v.on }, press.Get)
		redrawn(card, func() {
			lift.Get()
			ring.Get()
			thumb()
			stands()
			_, _, _, _ = set.PageImageShow, set.PageImageBlur, a.pal.dark, a.pal.accent
		})
		card.Draw(func(p *ui.Painter, r ui.Rect) {
			if p.Accelerated() {
				g.gpuAt = p.Now()
			}
			accent, dark, bg, text := a.pal.accent, a.pal.dark, a.pal.bg, a.pal.text
			if lift := lift.Get(); lift > 0.01 {
				p.Shadow(r, 14, 0, 4+6*lift, 10+12*lift, -4, style.RGBA(0, 0, 0, 0.14+0.14*lift))
			}
			p.Clip(r, 14, func() {
				drawPagePreview(p, r, thumb(), set.pageImageShowOf(), set.PageImageBlur, dark, bg, text)
			})
			drawBurnLight(p, r, stands().heat, stands().fire, dark)
			p.Border(r, text.Alpha(0.08), 1, 14)
			if ring := ring.Get(); ring > 0.01 {
				o := ui.Rect{X: r.X - 3, Y: r.Y - 3, W: r.W + 6, H: r.H + 6}
				p.Border(o, accent.Alpha(ring), 2, 17)
			}
		})
		card.Children(func() {
			when(chosen, func() {
				ui.Box().Key("check").Style(style.Position(style.Absolute), style.Right(8), style.Top(8), square(20), style.Radius(999), centered,
					style.Background(now(func() style.Color { return a.pal.accent }))).PassThrough(true).Children(func() {
					ui.Icon(iconCheck).Style(square(11), style.TextColor(a.pal.onAccent))
				})
			})
			when(func() bool { return it.Path != "" && !leaving() && (over.Get() || g.deleting == it.Path) }, func() {
				a.pageDeleteButton(it)
			})
			// Burning, its 删除 burns first, with the card.
			when(burning, func() {
				ui.Box().Key("delete").Style(style.Position(style.Absolute), style.Left(8), style.Top(8), style.Height(24), style.Width(max(g.leave.dotW, 24)),
					style.Radius(999), centered, style.Background(dangerColor)).PassThrough(true).Children(func() {
					ui.Text("删除").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(white), style.SingleLine(true))
				})
			})
			when(func() bool { t := thumb(); return t != nil && t.failed }, func() {
				ui.Box().Style(fills, centered).PassThrough(true).Children(func() {
					ui.Text("读取失败").Style(style.FontSize(12), style.TextColor(ink.muted))
				})
			})
		})
		card.OnClick(func() {
			if !chosen() && !leaving() {
				a.choosePageImage(it.Path)
			}
		})
		ui.Text(label).Style(style.FontSize(12.5), style.TextColor(ink.text.Alpha(0.86)), style.SingleLine(true), style.Width(pageCardW), style.TextAlign(style.Center),
			style.FontWeight(now(func() style.Weight {
				if chosen() {
					return 600
				}
				return 500
			})),
			ui.LiveOpacity(func() float32 {
				if v := leave(); v.on {
					return 1 - v.look.name
				}
				return 1
			}))
		// Its sparks, over it, not burnt with it.
		when(burning, func() { a.pageBurnSparks(func() pageLeaveLook { return leave().look }) })
	})
	return col
}

// pageDeleteButton deletes the picture it of the gallery: once clicked it
// says 删除 in red, and a second click in pageDeleteFor deletes it.
func (a *app) pageDeleteButton(it pageImageItem) {
	g := &a.pageGallery
	c := ui.Current()
	asking := now(func() bool { return g.deleting == it.Path && time.Since(g.deleteAt) < pageDeleteFor })
	b := ui.ButtonBase().Key("delete").Style(style.Position(style.Absolute), style.Left(8), style.Top(8), style.Height(24), style.Radius(999), centered,
		style.When(asking, style.PaddingX(10)), style.When(func() bool { return !asking() }, style.Width(24))).FocusRing(false).
		Label(now(func() string {
			if asking() {
				return "确认删除 " + it.Label
			}
			return "删除 " + it.Label
		}))
	over := hovering(b)
	fill := inkTo(func() style.Color {
		switch {
		case asking():
			return dangerColor
		case over.Get():
			return style.RGBA(20, 20, 24, 0.8)
		}
		return style.RGBA(20, 20, 24, 0.62)
	}, motionHover)
	b.Style(style.Background(fill.Get))
	follow(asking, func(on, _ bool) {
		if on {
			c.After(time.Until(g.deleteAt.Add(pageDeleteFor)), func() {
				if g.deleting == it.Path && time.Since(g.deleteAt) >= pageDeleteFor {
					g.deleting = ""
					a.redraw()
				}
			})
		}
	})
	b.Children(func() {
		when(asking, func() {
			ui.Text("删除").Style(style.FontSize(12), style.FontWeight(600), style.TextColor(white))
		}, func() {
			ui.Icon(iconX).Style(square(10), style.TextColor(white))
		})
	})
	b.OnClick(func() {
		if asking() {
			g.deleting = ""
			a.startPageDelete(it, b.LayoutBounds().W, c.Now())
			return
		}
		g.deleting, g.deleteAt = it.Path, time.Now()
	})
}

// pageAddCard adds pictures to the gallery.
func (a *app) pageAddCard(ink paneInk, shift func() (float32, float32, int)) {
	g := &a.pageGallery
	moved := now(func() style.Transform {
		g.tick.Get()
		dx, dy, _ := shift()
		return style.Transform{X: dx, Y: dy, Scale: 1}
	})
	ui.Column().Key("page-card-add").Style(style.Gap(8), ui.LivePose(moved)).Children(func() {
		card := ui.ButtonBase().Key("card").Style(style.Width(pageCardW), style.Height(pageCardH), style.Radius(14), centered,
			style.BorderWidth(1), style.BorderColor(ink.faint)).FocusRing(false).Label("添加图片")
		over, down := hovering(card), pressing(card)
		press := eased(func() float32 {
			if down.Get() {
				return 0.97
			}
			return 1
		}, ui.Snappy)
		fill := inkTo(func() style.Color {
			if over.Get() {
				return ink.hover
			}
			return ink.hover.Alpha(0)
		}, motionHover)
		card.Style(style.Background(fill.Get), ui.LivePose(func() style.Transform { return style.Transform{Scale: press.Get()} }))
		card.Children(func() {
			ui.Icon(iconPlus).Style(square(20), style.TextColor(ink.muted))
		})
		card.OnClick(a.pickPageImage)
		ui.Text("添加图片").Style(style.FontSize(12.5), style.TextColor(ink.muted), style.Width(pageCardW), style.TextAlign(style.Center))
	})
}

// drawPagePreview draws, in r, the window as it would look over the picture
// of thumb (none, plain), shown show of the way, soft or sharp: its
// sidebar, a page of cards, the bar floating at its foot.
func drawPagePreview(p *ui.Painter, r ui.Rect, thumb *pageThumb, show float32, soft, dark bool, bg, text style.Color) {
	p.Fill(r, bg, 0)
	if thumb != nil && !thumb.failed {
		bmp := thumb.sharp
		if soft {
			bmp = thumb.soft
		}
		p.ImageRegion(bmp, ui.Rect{}, coverRect(r, thumb.w, thumb.h), ui.ImageOptions{Tint: white.Alpha(show)})
		p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H / 3}, ui.LinearGradient{Angle: 180, From: bg.Alpha(0.35), To: bg.Alpha(0)}, 0)
		p.FillGradient(ui.Rect{X: r.X, Y: r.Y + r.H*2/3, W: r.W, H: r.H / 3}, ui.LinearGradient{Angle: 180, From: bg.Alpha(0), To: bg.Alpha(0.4)}, 0)
	}
	// The sidebar, under a heavier veil, and its rows.
	sw := r.W * 0.27
	if thumb != nil && !thumb.failed {
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: sw, H: r.H}, bg.Alpha(0.34), 0)
	} else {
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: sw, H: r.H}, text.Alpha(0.04), 0)
	}
	ink := text.Alpha(0.28)
	if dark {
		ink = text.Alpha(0.34)
	}
	for i := range 5 {
		p.Fill(ui.Rect{X: r.X + 8, Y: r.Y + 12 + float32(i)*11, W: sw - 18 - float32(i%3)*6, H: 4}, ink, 2)
	}
	// A page: its title, and a row of cards.
	px := r.X + sw + 10
	p.Fill(ui.Rect{X: px, Y: r.Y + 12, W: r.W * 0.28, H: 7}, text.Alpha(0.5), 3.5)
	cw := (r.X + r.W - 10 - px - 12) / 3
	for i := range 3 {
		p.Fill(ui.Rect{X: px + float32(i)*(cw+6), Y: r.Y + 28, W: cw, H: cw}, text.Alpha(0.1), 5)
	}
	// The bar, floating.
	bar := ui.Rect{X: px - 4, Y: r.Y + r.H - 20, W: r.X + r.W - 6 - (px - 4), H: 12}
	p.Fill(bar, bg.Alpha(0.82), 6)
	p.Border(bar, text.Alpha(0.08), 0.5, 6)
}

// maxPageThumbs is how many previews the gallery keeps once closed, those
// asked for last: each is about a megabyte, as it is and blurred.
const maxPageThumbs = 64

// trimPageThumbs bounds the previews kept while the gallery is closed.
// Open, it asks for all of its pictures each time it builds, and a bound
// below them would read them again and again.
func (a *app) trimPageThumbs() {
	g := &a.pageGallery
	if g.open {
		return
	}
	trimMap(g.thumbs, maxPageThumbs, func(path string) time.Time { return g.thumbSeen[path] }, func(string, *pageThumb) bool { return false })
	for path := range g.thumbSeen {
		if g.thumbs[path] == nil {
			delete(g.thumbSeen, path)
		}
	}
}
