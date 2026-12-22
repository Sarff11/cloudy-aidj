package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/legacy/ui"
	s "github.com/egoist/mygo/style"
	nui "github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

// The mini window can be dragged larger or smaller by its edges and
// corners, within a range, and lays itself out for the room it has:
//
//   - a strip, when it is short: the disc, the title and the controls in a
//     row, the wheel turning the volume with its percent in place of the
//     artists;
//   - as it always was, a little taller;
//   - a card, tall and wide: the cover beside the title, the line sung and
//     the one after it, the controls and the volume;
//   - a square, tall and narrow: the cover filling it, and all that over
//     its foot.

const (
	miniMinW, miniMaxW = 260, 720
	miniMinH, miniMaxH = 64, 440
	miniGrip           = 6  // how far in from an edge the pointer resizes
	miniCorner         = 14 // and from a corner
)

type miniLayout int

const (
	miniStrip miniLayout = iota
	miniStandard
	miniCard
	miniSquare
)

// miniLayoutOf is the layout of a mini window w by h.
func miniLayoutOf(w, h float32) miniLayout {
	switch {
	case h < 100:
		return miniStrip
	case h < 170:
		return miniStandard
	case w >= h*1.45:
		return miniCard
	}
	return miniSquare
}

// miniSize is the mini window's size, as it was left, within the range.
func (a *app) miniSize() (int, int) {
	w, h := a.settings.MiniW, a.settings.MiniH
	if w == 0 || h == 0 {
		return miniW, miniH
	}
	return min(max(w, miniMinW), miniMaxW), min(max(h, miniMinH), miniMaxH)
}

// miniResize is a resize of the mini window under way: from which edges,
// and where the window and the pointer were as it began. On Windows it
// follows the pointer and the button over the whole screen, from a
// goroutine, rather than the grip's own press: a grip is a few DIPs wide,
// and a pointer moving faster than the window grows leaves it at once.
type miniResize struct {
	key            string
	left, top      bool // the edges that move: else the right and the foot
	horiz, vert    bool // which ways it resizes
	from           mygo.Rectangle
	pointer        mygo.Point
	shownW, shownH int
	gen            int  // which resize, for what the goroutine posts
	tracked        bool // the goroutine follows it
}

// miniGrips are the mini window's edges and corners, which resize it.
func (a *app) miniGrips() {
	const thick, corner = miniGrip, miniCorner
	r := &a.more.miniResize
	for _, g := range []struct {
		key                    string
		left, top, horiz, vert bool
		cursor                 s.CursorShape
		at                     s.Attr
	}{
		{"n", false, true, false, true, s.CursorResizeNS, s.Of(s.Top(0), s.Left(corner), s.Right(corner), s.Height(thick))},
		{"s", false, false, false, true, s.CursorResizeNS, s.Of(s.Bottom(0), s.Left(corner), s.Right(corner), s.Height(thick))},
		{"w", true, false, true, false, s.CursorResizeEW, s.Of(s.Left(0), s.Top(corner), s.Bottom(corner), s.Width(thick))},
		{"e", false, false, true, false, s.CursorResizeEW, s.Of(s.Right(0), s.Top(corner), s.Bottom(corner), s.Width(thick))},
		{"nw", true, true, true, true, s.CursorResizeNWSE, s.Of(s.Top(0), s.Left(0), s.Width(corner), s.Height(corner))},
		{"se", false, false, true, true, s.CursorResizeNWSE, s.Of(s.Bottom(0), s.Right(0), s.Width(corner), s.Height(corner))},
		{"ne", false, true, true, true, s.CursorResizeNESW, s.Of(s.Top(0), s.Right(0), s.Width(corner), s.Height(corner))},
		{"sw", true, false, true, true, s.CursorResizeNESW, s.Of(s.Bottom(0), s.Left(0), s.Width(corner), s.Height(corner))},
	} {
		nui.ButtonBase().Label("调整迷你窗口大小").FocusRing(false).
			OnPointer(func(ev nui.PointerEvent) {
				switch {
				case ev.Button != 0 || a.miniWin == nil:
				case ev.Kind == nui.PointerPress && ev.Clicks == 2:
					// As it was at first.
					a.endMiniResize()
					a.setMiniBounds(a.miniBoundsFor(miniW, miniH, g.left, g.top))
					a.settings.MiniW, a.settings.MiniH = 0, 0
					a.settings.save()
				case ev.Kind == nui.PointerPress && r.key == "":
					a.startMiniResize(g.key, g.left, g.top, g.horiz, g.vert)
				case r.key != g.key || r.tracked:
				case ev.Kind == nui.PointerMove:
					a.miniResizeTo(mygo.Screen.CursorScreenPoint())
				case ev.Kind == nui.PointerRelease || ev.Kind == nui.PointerCancel:
					a.endMiniResize()
				}
			}).
			Style(s.Position(s.Absolute), s.Cursor(g.cursor), g.at)
	}
}

func (a *app) startMiniResize(key string, left, top, horiz, vert bool) {
	r := &a.more.miniResize
	gen := r.gen + 1
	*r = miniResize{key: key, left: left, top: top, horiz: horiz, vert: vert, gen: gen,
		from: a.miniWin.Bounds(), pointer: mygo.Screen.CursorScreenPoint()}
	if _, known := primaryButtonDown(); !known {
		return
	}
	r.tracked = true
	go func() {
		tick := time.NewTicker(8 * time.Millisecond)
		defer tick.Stop()
		var last mygo.Point
		for range tick.C {
			down, _ := primaryButtonDown()
			p := mygo.Screen.CursorScreenPoint()
			if down && p == last {
				continue
			}
			last = p
			a.post(func() {
				if r.gen != gen || r.key == "" {
					return
				}
				a.miniResizeTo(p)
				if !down {
					a.endMiniResize()
				}
			})
			if !down {
				return
			}
		}
	}()
}

// miniResizeTo resizes the mini window for the pointer at p.
func (a *app) miniResizeTo(p mygo.Point) {
	r := &a.more.miniResize
	w, h := r.from.Width, r.from.Height
	if r.horiz {
		dx := p.X - r.pointer.X
		if r.left {
			dx = -dx
		}
		w = min(max(r.from.Width+dx, miniMinW), miniMaxW)
	}
	if r.vert {
		dy := p.Y - r.pointer.Y
		if r.top {
			dy = -dy
		}
		h = min(max(r.from.Height+dy, miniMinH), miniMaxH)
	}
	if w == r.shownW && h == r.shownH {
		return
	}
	r.shownW, r.shownH = w, h
	nb := mygo.Rectangle{X: r.from.X, Y: r.from.Y, Width: w, Height: h}
	if r.left {
		nb.X = r.from.X + r.from.Width - w
	}
	if r.top {
		nb.Y = r.from.Y + r.from.Height - h
	}
	a.setMiniBounds(nb)
}

// endMiniResize keeps the size let go at for the next time.
func (a *app) endMiniResize() {
	r := &a.more.miniResize
	if r.shownW > 0 {
		a.settings.MiniW, a.settings.MiniH = r.shownW, r.shownH
		a.settings.save()
	}
	*r = miniResize{gen: r.gen}
	a.mini.changed()
}

// miniBoundsFor is the mini window at size w by h, keeping the edges that
// do not move where they are.
func (a *app) miniBoundsFor(w, h int, left, top bool) mygo.Rectangle {
	b := a.miniWin.Bounds()
	nb := mygo.Rectangle{X: b.X, Y: b.Y, Width: w, Height: h}
	if left {
		nb.X = b.X + b.Width - w
	}
	if top {
		nb.Y = b.Y + b.Height - h
	}
	return nb
}

func (a *app) setMiniBounds(b mygo.Rectangle) {
	if a.miniWin == nil {
		return
	}
	a.miniWin.SetBounds(b)
	a.settings.MiniX, a.settings.MiniY = b.X, b.Y
}

// A miniView is the mini window's view, laid out one way.
type miniView struct {
	a *app
	l *live
	// w and h are the window's size; over, whether the pointer is on it;
	// turned, whether the volume just changed there.
	w, h   func() float32
	over   *nui.Signal[bool]
	turned *nFlash
}

// miniView is what plays, in small: over its cover's colors, as Now Playing,
// with how far it has played and how loud along with what controls it.
func (a *app) miniView() {
	l := newLive()
	a.mini = l
	a.nFloatTheme(l, true)
	c := nui.Current()
	size := c.Size()
	v := &miniView{a: a, l: l, over: nui.NewSignal(false), turned: newFlash(),
		w: func() float32 { return size.Get().Width }, h: func() float32 { return size.Get().Height }}
	// ← and → go back and on there too.
	a.nSeekKeys()
	type how struct {
		layout miniLayout
		locked bool // held where it is: no press moves it
	}
	nui.DynamicOn(from(l, func() how {
		return how{miniLayoutOf(v.w(), v.h()), a.settings.MiniLocked}
	}), func(now how) {
		root := nui.Box().OnHover(v.over.Set).
			// Its panel, from anywhere on it: a narrow strip has no room
			// for the gear.
			ContextMenu(noMenu).OnMenuPress(func(nui.Point) { miniRightClick(a) }).
			OnScroll(func(ev nui.ScrollEvent) bool {
				v.turned.touch()
				defer l.changed()
				return a.nScrollVolume(ev)
			}).
			Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(func() float32 { return miniRadius(now.layout, v.h()) }), s.TextColor(nWhite(1)),
				s.Background(from(l, func() s.Color { a.followCover(); return nc(a.miniSurface()) })), s.BorderWidth(1), s.BorderColor(nWhite(0.14)))
		if !now.locked {
			root.DragWindow()
		}
		root.Children(func() {
			switch now.layout {
			case miniStrip:
				v.strip()
			case miniStandard:
				v.standard()
			case miniCard:
				v.card()
			default:
				v.square()
			}
			if !now.locked {
				a.miniGrips()
			}
		})
	})
}

func miniRadius(l miniLayout, h float32) float32 {
	if l == miniStrip {
		return min(26, h/2)
	}
	return 26
}

// restoreFromMini is what a click on the mini window's cover does; tests
// count it. Set in init: closeMini leads back to miniCover.
var restoreFromMini func(*app)

func init() { restoreFromMini = (*app).closeMini }

// miniRightClick is what a right click on the mini window does: its panel;
// tests count it.
var miniRightClick = (*app).toggleMiniMore

// cover is the cover at size: the disc, turning, while small; else the
// cover, square. Hovered, it dims under the expand mark, and a click on it
// goes back to the main window. As a button it is no handle of the window,
// as the rest of it is: it does not move the window.
func (v *miniView) cover(size func() float32, square bool) {
	a, over := v.a, nui.NewSignal(false)
	box := nui.ButtonBase().Label("迷你窗口封面").FocusRing(false).OnClick(func() { restoreFromMini(a) }).OnHover(over.Set).
		Style(s.Width(size), s.Height(size), s.Shrink(0), s.Cursor(s.CursorPointer))
	kind := from(v.l, func() string {
		switch {
		case a.pl.Current() == nil:
			return "none"
		case square:
			return "square"
		case !a.miniSpins():
			// Still, as chosen, or as motion is less (#204).
			return "still"
		}
		return "disc"
	})
	radius := func() float32 {
		if kind() == "square" {
			return 14
		}
		return size() / 2
	}
	// Where it is, for the player to fly to and from.
	box.Draw(func(*nui.Painter, nui.Rect) {
		a.more.miniCoverAt, a.more.miniCoverRound = ui.Rect(box.LayoutBounds()), radius()
	})
	nui.Effect(func() { radius(); box.Repaint() })
	box.Children(func() {
		nui.DynamicOn(kind, func(kind string) {
			px := func() int { return 120 }
			look := s.Of(s.Width(size), s.Height(size), s.Radius(radius))
			switch kind {
			case "none":
				nui.Box().Style(look, s.Align(s.Center), s.Justify(s.Center), s.Background(nWhite(0.08))).Children(func() {
					nMark(func() float32 { return size() * 0.72 }, nWhite(0.4))
				})
				return
			case "disc":
				a.nDisc(v.l, a.pl.Current, size, func() time.Duration {
					if size() < 60 {
						return discFrame
					}
					return discSmooth
				})
				return
			case "square":
				look = s.Of(look, s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Spread: -6, Color: s.RGBA(0, 0, 0, 0.45)}))
				px = func() int { return miniArtPx(size(), size()) }
			}
			nui.Box().Style(look, s.Background(from(v.l, func() s.Color { return nc(a.pal.hover) }))).Children(func() {
				a.nCoverFill(v.l, from(v.l, a.shownCover), px, radius)
			})
		})
		nui.Show(over.Get, func() {
			mark := func() float32 { return min(24, max(16, size()*0.28)) }
			nui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Insets(0), s.Radius(radius), s.Align(s.Center), s.Justify(s.Center),
				s.Background(s.RGBA(0, 0, 0, 0.35))).Children(func() {
				nui.Icon(nIcon(iconExpand)).Style(s.Width(mark), s.Height(mark), s.TextColor(nWhite(1)))
			})
		})
	})
}

// title is the title and the artists, or the volume's percent in the
// artists' place while the wheel turns it, where there is no slider.
func (v *miniView) title(size func() float32, percent func() bool) {
	a := v.a
	nui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(1)).Children(func() {
		a.nMarquee(v.l, "mini-title", func() string {
			if tr := a.pl.Current(); tr != nil {
				return tr.Name
			}
			return "未在播放"
		}, size, 700, 0)
		nui.Text(from(v.l, func() string {
			if percent() && v.turned.on.Get() {
				return fmt.Sprintf("音量 %d%%", int(a.volume*100+0.5))
			}
			if tr := a.pl.Current(); tr != nil {
				return firstArtist(tr)
			}
			return ""
		})).Style(s.FontSize(func() float32 { return size() * 0.86 }), s.TextColor(nWhite(0.62)), s.SingleLine(true))
	})
}

// ink is the color of the buttons at the window's corner: faint until the
// pointer is over it, or as on says.
func (v *miniView) ink(over, on func() bool) func() ui.Color {
	return from(v.l, func() ui.Color {
		switch {
		case on():
			return miniOnInk
		case over():
			return white.Alpha(0.85)
		}
		return white.Alpha(0.35)
	})
}

// back goes back to the main window, after the lock where lock says there is
// room and the gear of its panel where gear does.
func (v *miniView) back(over, lock, gear func() bool) {
	a := v.a
	size := s.Of(s.Width(26), s.Height(26))
	nui.Show(lock, func() { v.lock(over) })
	nui.Show(gear, func() {
		open := func() bool { return a.more.miniMore.win != nil }
		a.nIconButton(just(iconSettings), just(float32(14)), v.ink(over, open), says("迷你窗口设置"), a.did(a.toggleMiniMore)).
			Style(size).Tooltip("设置")
	})
	a.nIconButton(just(iconExpand), just(float32(14)), v.ink(over, just(false)), says("回到主窗口"), a.did(a.closeMini)).
		Style(size).Tooltip("回到主窗口")
}

// lock holds the mini window where it is, at its size, or lets it go
// (#196): in the place the pin had, which went into the panel. Its
// buttons work all the same.
func (v *miniView) lock(over func() bool) {
	a := v.a
	locked := func() bool { return a.settings.MiniLocked }
	tip := from(v.l, func() string {
		if locked() {
			return "解除锁定"
		}
		return "锁定位置和大小"
	})
	// The shackle closes or opens as the icon changes, on a little spring:
	// the window's view is made anew with it, no handle any more or again.
	pop := nui.NewAnimated(1, nui.Snappy)
	if a.more.miniLocking {
		a.more.miniLocking = false
		pop.Jump(0.7)
		pop.Set(1)
	}
	a.nRoundButton(just(float32(26)), v.ink(over, locked), tip, a.did(func() {
		a.settings.MiniLocked = !a.settings.MiniLocked
		a.settings.save()
		a.more.miniLocking = true
	}), func() {
		nui.Icon(from(v.l, func() *nui.SVG {
			if locked() {
				return nIcon(iconLock)
			}
			return nIcon(iconUnlock)
		})).Style(s.Width(13), s.Height(13), nui.LivePose(func() s.Transform { return s.Transform{Scale: pop.Get()} }))
	}).Tooltip(tip)
}

// controls are previous, play and next, then as room allows the heart
// and the lyrics on the desktop.
func (v *miniView) controls(scale func() float32, extras func() bool) {
	a := v.a
	by := func(k float32) func() float32 { return func() float32 { return k * scale() } }
	size := s.Of(s.Width(by(30)), s.Height(by(28)))
	ink := just(white)
	a.nIconButton(just(iconPrev), by(14), ink, says("上一首"), a.did(a.pl.Prev)).Style(size)
	a.nPlayButton(v.l, by(18), ink).Style(size)
	a.nIconButton(just(iconNext), by(14), ink, says("下一首"), a.did(a.pl.Next)).Style(size)
	nui.Show(from(v.l, func() bool { tr := a.pl.Current(); return extras() && tr != nil && tr.LocalPath == "" }), func() {
		a.nLikeButton(v.l, a.pl.Current, by(14), ink, just(ui.Hex("#ff3b43"))).Style(size)
	})
	nui.Show(extras, func() {
		on := from(v.l, func() bool { return a.settings.DeskLyrics })
		tip := func() string {
			if on() {
				return "关闭桌面歌词"
			}
			return "打开桌面歌词"
		}
		a.nIconButton(just(iconSubtitles), by(14), func() ui.Color {
			if on() {
				return white
			}
			return white.Alpha(0.45)
		}, tip, a.did(a.toggleDeskLyrics)).Style(size)
	})
}

// volume is the speaker and the slider, width wide in all.
func (v *miniView) volume(width func() float32) {
	a, ink := v.a, just(white.Alpha(0.75))
	nui.Row().Style(s.Gap(4), s.Align(s.Center), s.Shrink(0)).Children(func() {
		a.nMuteButton(v.l, ink)
		a.nVolumeBar(v.l, func() float32 { return max(48, width()-36) }, ink, just(white.Alpha(0.18)), just(white.Alpha(0.9)),
			from(v.l, func() ui.Color { return a.miniSurface().Alpha(0.92) }), v.turned)
	})
}

func (v *miniView) scrubber() nui.Element {
	a := v.a
	return a.nScrubber(v.l, &a.miniScrub, a.nTicks(v.l, false), just(white.Alpha(0.18)), just(white.Alpha(0.85)), just(ui.Color{}), 14)
}

// strip is the strip: everything in a row.
func (v *miniView) strip() {
	from := func(w float32) func() bool { return func() bool { return v.w() >= w } }
	nui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 12, 0, 10), s.Gap(10), s.Align(s.Center)).Children(func() {
		v.cover(func() float32 { return v.h() - 20 }, false)
		v.title(just(float32(13.5)), just(true))
		nui.Row().Style(s.Align(s.Center), s.Shrink(0)).Children(func() { v.controls(just(float32(1)), from(380)) })
		nui.Row().Style(s.Gap(10), s.Align(s.Center), s.Shrink(0)).Children(func() { v.back(v.over.Get, from(340), from(300)) })
	})
	round := func() float32 { return v.h() / 2 }
	v.scrubber().Style(s.Position(s.Absolute), s.Left(round), s.Right(round), s.Bottom(-3-scrubTouch), s.Margin(0))
}

// standard is the mini window as it always was.
func (v *miniView) standard() {
	yes := just(true)
	nui.Row().Style(s.Position(s.Absolute), s.Top(12), s.Left(14), s.Right(12), s.Gap(13), s.Align(s.Start)).Children(func() {
		v.cover(just(float32(miniDisc)), false)
		nui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			nui.Row().Style(s.Gap(6), s.Align(s.Start)).Children(func() {
				v.title(just(float32(14)), func() bool { return v.w() < 380 })
				v.back(v.over.Get, yes, yes)
			})
			nui.Row().Style(s.Gap(2), s.Align(s.Center), s.Margin(3, 0, 0, -6)).Children(func() {
				v.controls(just(float32(1)), func() bool { return v.w() >= 330 })
				nui.Show(func() bool { return v.w() >= 380 }, func() {
					nui.Spacer()
					v.volume(func() float32 { return min(128, v.w()-330) })
				})
			})
		})
	})
	v.scrubber().Style(s.Position(s.Absolute), s.Left(18), s.Right(18), s.Bottom(5-scrubTouch), s.Margin(0))
}

// lyric is the line sung, and under it what 原文下方 asks for or the
// one after it.
func (v *miniView) lyric(size func() float32, center bool) {
	a := v.a
	sung := a.nLyricTick(v.l)
	pair := nui.NewMemo(from(v.l, func() [2]string {
		sung()
		tr := a.pl.Current()
		if tr == nil {
			return [2]string{}
		}
		lines, _ := a.shownLyrics()
		main, next, _ := a.lyricPair(lines)
		if main == "" && next == "" {
			main = tr.Album.Name
		}
		return [2]string{main, next}
	}))
	a.nLyricLines(v.l, func() string { return pair.Get()[0] }, func() string { return pair.Get()[1] }, size, 4, 8, center)
}

// lyricPair is what the mini window and the analysis show of lines where
// the song is: the line sung, and under it what 原文下方 asks for, its
// translation or how it reads, or else the next line with words (#296).
// cur is the line sung, -1 before the first.
func (a *app) lyricPair(lines []lyrics.Line) (main, next string, cur int) {
	cur = lyrics.Index(lines, a.lyricPos())
	if cur < 0 || cur >= len(lines) {
		if len(lines) > 0 {
			next = lines[0].Text
		}
		return "", next, -1
	}
	l := lines[cur]
	switch {
	case l.Translation != "" && a.settings.LyricTrans:
		return l.Text, l.Translation, cur
	case l.Roman != "" && a.settings.LyricRoman:
		return l.Text, l.Roman, cur
	}
	for _, n := range lines[cur+1:] {
		if n.Text != "" {
			return l.Text, n.Text, cur
		}
	}
	return l.Text, "", cur
}

// lyricLines shows main, large, and next under it, smaller and faint, as
// the mini window has them: a new line rises rise into place as the one
// before rises away, and the line under it changes along. Centered, a long
// line takes two lines rather than ending in an ellipsis.
func (a *app) lyricLines(c *ui.Context, key, main, next string, size, gap, rise float32, center bool) ui.Element {
	col := ui.Column(c.Key(key)).Gap(gap).MinWidth(0).AlignItems(ui.Stretch)
	a.lyricFace(col)
	col.Children(func() {
		line := ui.Text(c.Key(main), main).FontSize(size).FontWeight(700).TextColor(white.Alpha(0.95)).
			Transition(ui.ElementTransition{Animation: &motionPane, Enter: &ui.Motion{Y: rise}, Exit: &ui.Motion{Y: -rise}})
		after := ui.Text(c.Key("next"+next), next).FontSize(size * 0.78).TextColor(white.Alpha(0.5))
		if center {
			line.TextAlign(ui.Center).MaxLines(2).LineHeight(1.3)
			after.TextAlign(ui.Center).MaxLines(1)
		} else {
			line.SingleLine()
			after.SingleLine()
		}
	})
	return col
}

// nLyricLines is lyricLines for the new engine.
func (a *app) nLyricLines(l *live, main, next func() string, size func() float32, gap, rise float32, center bool) nui.Element {
	lay := func(size func() float32, lines int) s.Attr {
		if center {
			return s.Of(s.FontSize(size), s.TextAlign(s.Center), s.MaxLines(lines))
		}
		return s.Of(s.FontSize(size), s.SingleLine(true))
	}
	return nui.Column().Style(s.Gap(gap), s.MinWidth(0), s.Font(from(l, a.nLyricFamily))).Children(func() {
		nui.DynamicOn(main, func(text string) {
			nui.Text(text).Style(lay(size, 2), s.FontWeight(700), s.TextColor(nWhite(0.95)),
				nui.Animate(&nui.Transition{Opacity: true, Pose: true, Animation: nPop}),
				s.Enter(s.Opacity(0), s.Y(rise)), s.Exit(s.Opacity(0), s.Y(-rise)))
		})
		nui.Text(next).Style(lay(func() float32 { return size() * 0.78 }, 1), s.TextColor(nWhite(0.5)))
	})
}

// card is the card: the cover beside all the rest.
func (v *miniView) card() {
	yes := just(true)
	side := func() float32 { return min(v.h()-32, v.w()*0.42, 300) }
	scale := func() float32 { return min(1.3, max(1, v.h()/220)) }
	by := func(k float32) func() float32 { return func() float32 { return k * scale() } }
	nui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16, 18, 16, 16), s.Gap(18), s.Align(s.Center)).Children(func() {
		v.cover(side, true)
		nui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Height(side)).Children(func() {
			nui.Row().Style(s.Gap(6), s.Align(s.Start)).Children(func() {
				v.title(by(16), just(false))
				v.back(v.over.Get, yes, yes)
			})
			nui.Spacer()
			v.lyric(by(15), false)
			nui.Spacer()
			nui.Row().Style(s.Gap(2), s.Align(s.Center), s.Margin(0, 0, 4, -6)).Children(func() { v.controls(scale, yes) })
			v.foot(func() bool { return v.w()-side() >= 330 }, 120)
		})
	})
}

// foot is the progress, and the volume beside it, wide wide, where there is
// room.
func (v *miniView) foot(room func() bool, wide float32) {
	nui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
		v.scrubber().Style(s.Grow(1))
		nui.Show(room, func() { v.volume(just(wide)) })
	})
}

// square is the square: the cover filling it, the rest over its
// foot, on a shade that keeps it legible. A moment after the pointer leaves
// it, all but the lyrics fade away and the lyrics settle, larger and in the
// middle, low on the cover, as an album's sleeve would set them; the
// pointer coming back brings the rest back at once.
func (v *miniView) square() {
	a, l, c := v.a, v.l, nui.Current()
	k := nui.NewAnimated(0, nui.Animation{NonMotion: true})
	idle := func(is bool) {
		dur := 520 * time.Millisecond
		if !is {
			dur = 220 * time.Millisecond // back at once for the pointer
		}
		k.Animate(b2f(is), nui.Animation{Duration: dur, Ease: nui.EaseInOut, NonMotion: true})
	}
	stop := func() {}
	nui.Watch(func() bool { l.rev.Get(); return v.over.Get() || a.more.miniResize.key != "" }, func(busy, _ bool) {
		stop()
		stop = func() {}
		if busy {
			idle(false)
			return
		}
		stop = c.After(miniIdleAfter, func() { idle(true) })
	})

	full := s.Of(s.Position(s.Absolute), s.Insets(0), s.Radius(26))
	art := nui.Box().PassThrough(true).Style(full)
	art.Draw(func(*nui.Painter, nui.Rect) {
		if a.pl.Current() != nil {
			a.more.miniCoverAt, a.more.miniCoverRound = ui.Rect(art.LayoutBounds()), 26
		}
	})
	art.Children(func() {
		a.nCoverFill(l, from(l, a.shownCover), func() int { return miniArtPx(v.w(), v.h()) }, just(float32(26)))
	})
	shade := nui.Box().PassThrough(true).Style(full)
	shade.Draw(drawn(func(p painter, r ui.Rect) { drawSquareShade(p, r, k.Peek(), 1) }))
	nui.Effect(func() { k.Get(); shade.Repaint() })

	yes := just(true)
	scale := func() float32 { return min(1.3, max(1, v.w()/300)) }
	by := func(k float32) func() float32 { return func() float32 { return k * scale() } }
	rest := func() float32 { return 1 - k.Get() }
	nui.Show(func() bool { return rest() > 0.01 }, func() {
		nui.Row().Style(s.Position(s.Absolute), s.Top(10), s.Right(10), nui.LiveOpacity(rest)).Children(func() { v.back(yes, yes, yes) })
		nui.Column().Style(s.Position(s.Absolute), s.Left(18), s.Right(18), s.Bottom(14), s.Gap(6), nui.LiveOpacity(rest),
			nui.LivePose(func() s.Transform { return s.Transform{Y: 10 * k.Get()} })).Children(func() {
			v.title(by(17), just(false))
			nui.Show(func() bool { return v.h() >= 260 }, func() { v.lyric(by(14), false) })
			nui.Row().Style(s.Gap(2), s.Align(s.Center), s.Justify(s.Center)).Children(func() { v.controls(scale, yes) })
			v.foot(func() bool { return v.w() >= 340 }, 110)
		})
	})
	nui.Show(func() bool { return k.Get() > 0.01 }, func() {
		// Alone, the lyrics: centered, low, and a size larger, rising into
		// place as the rest goes, straight on the cover, with nothing under
		// them.
		nui.Column().PassThrough(true).Style(s.Position(s.Absolute), s.Left(22), s.Right(22), s.Bottom(func() float32 { return v.h()*0.1 + 8 }),
			s.Align(s.Center), nui.LiveOpacity(k), nui.LivePose(func() s.Transform { return s.Transform{Y: 14 * rest()} })).
			Children(func() { v.lyric(by(19), true) })
	})
}

// miniIdleAfter is how long after the pointer leaves the square that all
// but its lyrics fade away.
const miniIdleAfter = 1500 * time.Millisecond

// drawSquareShade darkens the cover of the square where things are over it:
// its top a little, for its buttons, and its foot, for the rest. Idle (k
// 1), with only the lyrics over it, nothing: the cover shows as it is. alpha is
// how opaque it is.
func drawSquareShade(p painter, r ui.Rect, k, alpha float32) {
	dark := alpha * (1 - k)
	top, mid, foot := 0.25*dark, 0.15*dark, 0.78*dark
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: ui.RGBA(0, 0, 0, top), At: 0}, {Color: ui.RGBA(0, 0, 0, 0), At: 0.22},
		{Color: ui.RGBA(0, 0, 0, mid), At: lerp(0.42, 0.55, k)}, {Color: ui.RGBA(0, 0, 0, foot), At: 1},
	}}, 26)
}

// miniArtPx is the size the mini window asks its cover at, w by h, in a few
// steps, for the morph and the window to share one image.
func miniArtPx(w, h float32) int {
	switch side := max(w, h) * 1.5; {
	case side <= 240:
		return 240
	case side <= 480:
		return 480
	}
	return 800
}

// applyMiniLayer keeps the mini window over the other windows, or, kept on
// the desktop, under them.
func (a *app) applyMiniLayer() {
	if a.miniWin == nil {
		return
	}
	a.miniWin.SetAlwaysOnTop(!a.settings.MiniDesk)
	a.sinkMini()
}

// sinkMini puts the mini window back under the others, when it is kept on
// the desktop.
func (a *app) sinkMini() {
	if a.miniWin != nil && a.settings.MiniDesk && a.more.miniResize.key == "" {
		sinkWindow(a.miniWin.NativeHandle())
	}
}

// miniOnInk is the ink of the mini window's buttons for what is on: the
// lock locked, the panel open.
var miniOnInk = ui.Hex("#7cc4ff")

// miniSpins reports whether the mini window's record turns: unless kept
// still, as the bar's, with full motion.
func (a *app) miniSpins() bool { return !a.settings.MiniStill && a.motion == motionFull }
