package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/legacy/ui"
	s "github.com/egoist/mygo/style"
	nui "github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

// The lyrics in the Windows taskbar (#377): the line sung over its
// translation, or over the line that follows, by the song's cover, in the
// taskbar's free room (taskbar_host_windows.go puts the window there). Over
// the pointer, the song's buttons come in over the words; a click on the
// cover opens the app, a right click its menu, the wheel sets the volume.

// tbState is the taskbar lyrics' window and what places it.
type tbState struct {
	win    *mygo.Window
	scan   *tbScanner
	layout tbLayout // what the scanner last found
	want   float32  // how wide the content would be, in DIPs
	// winW is how wide the window is, in DIPs: as wide as the content at
	// once as it grows, as it shrinks only once it has (tbView).
	winW   float32
	placed tbRect // where the window was put, in the taskbar's pixels
	over   bool   // the pointer is over it
	// pausedAt is when the song was paused: the lyrics leave the taskbar
	// tbPauseHide later, as nothing is sung, unless the pointer is there.
	pausedAt time.Time
	// widthOf is the song and lyrics want was measured for.
	widthOf tbWidthKey
	live    *live
}

// How the cover and the width change with the song.
const tbCoverFade = 450 * time.Millisecond

var tbGlide = nui.Animation{Spring: nui.SpringOptions{Duration: 450 * time.Millisecond}}

type tbWidthKey struct {
	id    string
	lines int
}

const tbPauseHide = 10 * time.Second

// How wide the taskbar lyrics may be, in DIPs: the shortest that still
// holds the cover, the buttons and a few words; the longest before a line
// is better cut short than taking the taskbar.
const tbMinW, tbMaxW = 180, 440

// applyTaskbarLyrics shows the taskbar lyrics or takes them away, as the
// settings say.
func (a *app) applyTaskbarLyrics() {
	if !tbSupported || a.win == nil {
		return
	}
	t := &a.tb
	if !a.settings.TaskbarLyrics {
		t.scan.stop()
		t.scan, t.layout = nil, tbLayout{}
		t.placed = tbRect{}
		a.dropFloat(&t.win)
		return
	}
	if t.scan == nil {
		t.scan = startTaskbarScan(func(l tbLayout) {
			a.post(func() {
				a.tb.layout = l
				a.tb.live.changed()
				a.placeTaskbarLyrics()
			})
		})
	}
	a.placeTaskbarLyrics()
}

// toggleTaskbarLyrics turns them on or off, from wherever that is offered.
func (a *app) toggleTaskbarLyrics() {
	a.settings.TaskbarLyrics = !a.settings.TaskbarLyrics
	a.applyTaskbarLyrics()
	a.changed()
}

// placeTaskbarLyrics puts the window in the taskbar's room, as wide as its
// content, or hides it where there is no room or nothing plays.
func (a *app) placeTaskbarLyrics() {
	t := &a.tb
	l := t.layout
	if !a.settings.TaskbarLyrics || a.quitting {
		return
	}
	room, left := l.roomFor(a.settings.TaskbarLyricsSide)
	idle := false
	if a.pl.Playing() {
		t.pausedAt = time.Time{}
	} else if t.pausedAt.IsZero() {
		t.pausedAt = time.Now()
		time.AfterFunc(tbPauseHide+100*time.Millisecond, func() { a.post(a.placeTaskbarLyrics) })
	} else {
		idle = time.Since(t.pausedAt) >= tbPauseHide && !t.over
	}
	if !l.ok || a.pl.Current() == nil || idle || room.w() < tbPx(tbMinW, l.dpi) {
		if t.win != nil && t.win.IsVisible() {
			t.win.Hide()
		}
		return
	}
	if t.win == nil {
		a.openTaskbarLyrics()
		if t.win == nil {
			return
		}
	}
	hwnd := t.win.NativeHandle()
	if tbParent(hwnd) != l.taskbar {
		if !tbAttach(hwnd, l.taskbar) {
			a.dropFloat(&t.win)
			return
		}
		t.placed = tbRect{}
	}
	want := t.winW
	if want == 0 {
		want = tbMinW
	}
	if !left {
		// By the tray, as wide as the room, never resized: its right end
		// stays put, and a window resized shows what it drew before by its
		// left end for a frame, the buttons a little off. The lyrics glide
		// in it (tbView).
		want = tbMaxW
	}
	w := min(tbPx(want, l.dpi), room.w())
	x := room.L
	if !left {
		x = room.R - w // by the tray
	}
	r := tbRect{L: x - l.bar.L, R: x - l.bar.L + w, B: l.bar.h()}
	if r != t.placed {
		t.placed = r
		tbMove(hwnd, r.L, r.T, r.w(), r.h())
		tbSetOwn(tbRect{L: x, T: l.bar.T, R: x + w, B: l.bar.B})
	}
	if !t.win.IsVisible() {
		t.win.ShowInactive()
	}
}

// openTaskbarLyrics makes the window: a flyout, which alone shows what is
// behind where it draws nothing, of the tray's icon or else of the main
// window, which never takes the keyboard. Being a child of the taskbar
// once placed, its owner places it again only as it is resized or moves.
func (a *app) openTaskbarLyrics() {
	opts := mygo.FlyoutOptions{Hidden: true, Width: tbMinW, Height: 48, Content: nui.View(a.tbView)}
	if a.tray != nil {
		opts.Tray = a.tray
	} else {
		opts.Parent = a.win
	}
	win := mygo.NewFlyout(opts)
	win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault() // an Escape: it stays
		}
	})
	// The taskbar went, explorer restarting, and took its children with
	// it: a new window goes in the new taskbar, as the scanner finds it.
	win.OnClosed(func() {
		if a.tb.win == win {
			a.tb.win, a.tb.placed = nil, tbRect{}
		}
	})
	if opts.Parent != nil {
		// Placed again by its owner as that moves: back in the taskbar.
		off := a.win.OnMove(func() { a.tb.placed = tbRect{}; a.placeTaskbarLyrics() })
		win.OnClosed(off)
	}
	a.tb.win = win
}

// tbShown is what the taskbar lyrics show (tbLines).
type tbShown struct {
	main, sub string
	key       string // changes as what shows does, also for a line sung again in the same words
	// line is the line sung, nil for the song; its translation, under it,
	// is sung with it (subSung), to end with it.
	line    *lyrics.Line
	subSung bool
	end     time.Duration
}

// tbLines returns what the taskbar lyrics show: the line sung and its
// translation, or the line after it; the song and its artists before the
// first line, between lines, while paused, or with no lyrics.
func (a *app) tbLines() tbShown {
	tr := a.pl.Current()
	if tr == nil {
		return tbShown{main: mygo.App.Name()}
	}
	id := tr.Source + ":" + tr.ID
	song := tbShown{main: tr.Name, sub: tr.ArtistNames(), key: id}
	if !a.pl.Playing() {
		return song
	}
	lines, _ := a.shownLyrics()
	cur := lyrics.Index(lines, a.lyricPos())
	if cur < 0 || lines[cur].Text == "" {
		return song
	}
	l := &lines[cur]
	sh := tbShown{main: l.Text, key: fmt.Sprintf("%s:%d", id, cur), line: l, end: l.End}
	if sh.end <= l.At {
		sh.end = l.At + 4*time.Second
		if cur+1 < len(lines) {
			sh.end = lines[cur+1].At
		}
	}
	switch {
	case l.Translation != "":
		sh.sub, sh.subSung = l.Translation, true
	case cur+1 < len(lines):
		sh.sub = lines[cur+1].Text
	}
	return sh
}

// tbSung is how far through the line sung the singing is at pos, from 0
// to 1: through its words as they are sung, else through its time.
func tbSung(sh tbShown, pos time.Duration) float32 {
	l := sh.line
	if i, f := lyrics.SungAt(l.Words, pos); i >= 0 {
		before, all := 0, 0
		for k, w := range l.Words {
			n := len([]rune(w.Text))
			if k < i {
				before += n
			}
			all += n
		}
		if all > 0 {
			n := float32(len([]rune(l.Words[i].Text)))
			return clamp01((float32(before) + n*float32(min(f, 1))) / float32(all))
		}
	}
	if sh.end > l.At {
		return clamp01(float32(pos-l.At) / float32(sh.end-l.At))
	}
	return 0
}

// tbInk is the color of the taskbar lyrics' words: the taskbar's own, light
// on a dark taskbar.
func (a *app) tbInk() ui.Color {
	if a.thumbDark {
		return white
	}
	return ui.RGB(0, 0, 0)
}

const (
	tbCover     = 32 // the cover's size, in DIPs
	tbGap       = 10 // between the cover and the words
	tbPad       = 6  // at either end
	tbMainSize  = 14
	tbSubSize   = 12
	tbButton    = 28 // the song's buttons, over the pointer
	tbButtonGap = 2
)

// tbView is the taskbar lyrics: the cover, the two lines, and over the
// pointer the song's buttons. They keep to the side of the room they
// start from, by the widgets or by the tray: as the song changes and the
// lyrics grow or shrink to it, the cover there and the buttons stay put,
// to be pressed again and again.
func (a *app) tbView() {
	t := &a.tb
	l := newLive()
	t.live = l
	a.nFloatTheme(l, true)
	c, pl := nui.Current(), a.pl
	nui.Watch(from(l, func() string { return a.shownCover() }), func(_, _ string) { a.followCover() })

	// Read again as the line changes, not on a clock.
	next := nui.NewSignal(0)
	stop := func() {}
	nui.Effect(func() {
		l.rev.Get()
		next.Get()
		stop()
		stop = func() {}
		if !pl.Playing() {
			return
		}
		lines, _ := a.shownLyrics()
		pos := a.lyricPos()
		wait := time.Second
		if i := lyrics.Index(lines, pos); i+1 < len(lines) {
			wait = max(lines[i+1].At-pos, 30*time.Millisecond)
		}
		stop = c.After(wait, func() { next.Set(next.Peek() + 1) })
	})
	sh := nui.NewMemo(from(l, func() tbShown { next.Get(); return a.tbLines() }))
	ink := from(l, a.tbInk)
	left := nui.NewMemo(from(l, func() bool { _, left := t.layout.roomFor(a.settings.TaskbarLyricsSide); return left }))

	// As wide as the song's longest line, between the shortest and the
	// longest, gliding there as the song changes; the window, by the
	// widgets, as wide at once as the lyrics grow, and narrower only once
	// they have shrunk (by the tray it holds the room: placeTaskbarLyrics).
	want := nui.NewMemo(from(l, func() float32 {
		t.want = a.tbWidth()
		if la := t.layout; la.ok && la.dpi > 0 {
			// No wider than the room: the buttons at its end stay in it.
			room, _ := la.roomFor(a.settings.TaskbarLyricsSide)
			return min(t.want, float32(room.w())*96/float32(la.dpi))
		}
		return t.want
	}))
	wide := nui.AnimateTo(want.Get, tbGlide)
	resize := func(w float32) {
		if w != t.winW {
			t.winW = w
			a.post(a.placeTaskbarLyrics)
		}
	}
	nui.Watch(want.Get, func(w, _ float32) {
		if w > t.winW {
			resize(w)
		}
	})
	nui.Watch(func() bool { return math.Abs(float64(wide.Get()-want.Get())) <= 0.5 }, func(there, _ bool) {
		if there {
			resize(want.Peek())
		}
	})

	over := nui.NewSignal(false)
	shown := nui.AnimateTo(func() float32 { return b2f(over.Get()) }, nHover.Animation)

	nui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Font(from(l, a.nDeskFamily)),
		s.Justify(func() s.Alignment {
			if left.Get() {
				return s.Start
			}
			return s.End // by the tray
		})).Children(func() {
		// Its input is on the lyrics alone: by the tray, the window holds
		// more than them.
		nui.Row().Style(s.Width(wide.Get), s.Shrink(0), s.Height(s.Fill), s.Align(s.Center), s.PaddingX(tbPad), s.Gap(tbGap)).
			OnScroll(a.nScrollVolume).
			OnMenuPress(func(nui.Point) {
				// The app's menu, where the click is: the tray's own, or with
				// no tray icon the system's.
				if a.tray != nil {
					a.toggleTrayPopup()
				} else if win := t.win; win != nil {
					a.post(func() { a.trayMenu().Popup(win) })
				}
			}).
			OnHover(func(in bool) {
				over.Set(in)
				t.over = in
				if !in {
					a.post(a.placeTaskbarLyrics) // paused long since: it goes now
				}
			}).
			Children(func() {
				nui.ButtonBase().Label("打开 Cloudy").OnClick(a.showMain).FocusRing(false).
					Style(s.Width(tbCover), s.Height(tbCover), s.Shrink(0), s.Cursor(s.CursorPointer)).
					Children(func() { a.tbCoverArt(l, ink) })
				nui.Box().PassThrough(true).Style(s.Grow(1), s.Shrink(1), s.MinWidth(0),
					nui.LiveOpacity(func() float32 { return 1 - 0.85*shown.Get() })).Children(func() {
					first := true
					nui.DynamicOn(func() string { return sh.Get().key }, func(string) {
						a.tbWords(l, sh, ink, wide, !first)
						first = false
					})
				})
				nui.Show(func() bool { return shown.Get() > 0 }, func() { a.tbButtons(l, ink, shown, left) })
			})
	})
}

// tbWords are the two lines of what sh now shows, main over sub, coming in
// as those before go: as the desk lyrics' do (deskSwapPose), on their clock.
func (a *app) tbWords(l *live, sh *nui.Memo[tbShown], ink func() ui.Color, wide *nui.Animated, coming bool) {
	// What they are, kept once the next come, as they go.
	now := nui.NewSignal(sh.Peek())
	nui.Watch(sh.Get, func(v, _ tbShown) {
		if v.key == now.Peek().key {
			now.Set(v)
		}
	})
	col := nui.Column().PassThrough(true).Style(s.Width(s.Fill), s.Gap(1), s.MinWidth(0))
	if level := a.nMotion(); level != motionOff {
		dur, out, rise := deskSwapIn, deskSwapOut, float32(deskSwapRise)
		if level != motionFull {
			dur, out, rise = deskSwapLiteIn, deskSwapLiteIn, 0
		}
		col.Style(
			nui.Animate(&nui.Transition{Opacity: true, Pose: true, ExitDuration: out,
				Animation: nui.Animation{Duration: dur, Ease: nOutCubic, NonMotion: true}}),
			s.Exit(s.Opacity(0), s.Y(-rise)))
		if coming {
			col.Style(s.Enter(s.Opacity(0), s.Y(rise)))
		}
	}
	room := func() float32 { return wide.Get() - 2*tbPad - tbCover - tbGap }
	col.Children(func() {
		main := a.tbSlide(l, now, room, tbMainSize, 600, func(v tbShown) (string, bool) { return v.main, true })
		sub := a.tbSlide(l, now, room, tbSubSize, 500, func(v tbShown) (string, bool) { return v.sub, v.subSung })
		a.tbText(l, func() string { return now.Get().main }, tbMainSize, 600, ink, room, main)
		nui.Show(func() bool { return now.Get().sub != "" }, func() {
			a.tbText(l, func() string { return now.Get().sub }, tbSubSize, 500, func() ui.Color { return ink().Alpha(0.7) }, room, sub)
		})
	})
}

// tbText is a line of the taskbar lyrics, slid off along its room, or with
// off -1, cut short.
func (a *app) tbText(l *live, text func() string, size float32, weight int, color func() ui.Color, room func() float32, off *nui.Signal[float32]) {
	st := s.Of(s.FontSize(size), s.FontWeight(weight), s.TextColor(func() s.Color { return nc(color()) }), s.SingleLine(true))
	nui.Show(func() bool { return off.Get() < 0 }, func() {
		nui.Text(text).Style(st, s.Ellipsis("…"))
	}, func() {
		all := nui.NewMemo(from(l, func() nui.Point {
			w, h := a.tbTextSize(text(), size, weight)
			return nui.Point{X: w, Y: h}
		}))
		h := func() float32 { return all.Get().Y }
		box := nui.Box().PassThrough(true).Style(s.Width(room), s.Height(h), s.Overflow(s.Clip))
		box.Children(func() {
			// As wide as the whole line: laid out in the room, it was cut short.
			nui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(func() float32 { return all.Get().X + 1 }), s.Height(h),
				nui.LivePose(func() s.Transform { return s.Transform{X: -max(off.Get(), 0)} }),
			).Children(func() { nui.Text(text).Style(st) })
		})
		// Fading toward the ends it has more past.
		fade := deskEdgeFade()
		box.Effect(fade)
		nui.Effect(func() {
			fade.set(max(off.Get(), 0), max(all.Get().X-room(), 0), false)
			box.Repaint()
		})
	})
}

// tbSlide is how far the line of now that of tells slides off along the
// room, as it is sung, too long for it: -1 as it fits, or is not sung.
func (a *app) tbSlide(l *live, now *nui.Signal[tbShown], room func() float32, size float32, weight int, of func(tbShown) (string, bool)) *nui.Signal[float32] {
	c, off := nui.Current(), nui.NewSignal(float32(-1))
	var at deskSlideState
	// step slides the line to where it is sung and tells whether it is
	// still moving.
	step := func(t time.Time) bool {
		sh := now.Peek()
		text, sung := of(sh)
		if sh.line == nil || !sung {
			off.Set(-1)
			return false
		}
		w, _ := a.tbTextSize(text, size, weight)
		r := nui.Untrack(room)
		if w <= r+0.5 {
			at = deskSlideState{}
			off.Set(-1)
			return false
		}
		x, moving := a.slideTo(&at, t, text, w*tbSung(sh, a.lyricPos())-r*deskScrollLead, w-r, r)
		off.Set(x)
		return moving
	}
	stop := func() {}
	var loop *nui.FrameLoop
	loop = nui.OnFrame(func(f nui.Frame) bool {
		if step(f.Now) {
			return true
		}
		stop()
		stop = func() {}
		if off.Peek() >= 0 && a.pl.Playing() {
			// The line waits to slide: look again soon.
			stop = c.After(100*time.Millisecond, loop.Start)
		}
		return false
	})
	nui.Watch(func() [2]any { l.rev.Get(); return [2]any{now.Get(), room()} }, func(_, _ [2]any) { loop.Start() })
	step(time.Now())
	return off
}

// tbTextSize is how large text is, at size and weight, in the lyrics' font.
func (a *app) tbTextSize(text string, size float32, weight int) (w, h float32) {
	if text == "" {
		return 0, 0
	}
	l := nui.ShapeText(text, s.Of(s.Font(a.nDeskFamily()), s.FontSize(size), s.FontWeight(weight)), 0)
	return l.Width, l.Height
}

// tbCoverArt is the song's cover, the new one fading in over the one
// before and growing to its size as the song changes.
func (a *app) tbCoverArt(l *live, ink func() ui.Color) {
	url := nui.NewMemo(from(l, a.shownCover))
	was := nui.NewSignal("")
	in := nui.NewAnimated(1, nui.Animation{Duration: tbCoverFade, Ease: nOutCubic})
	nui.Watch(url.Get, func(_, before string) {
		if before != "" && a.nMotion() != motionOff {
			was.Set(before)
			in.Jump(0)
			in.Set(1)
		}
	})
	art := func(url string) {
		a.nCover(l, url, int(math.Ceil(tbCover*3)), tbCover, 8, nc(ink().Alpha(0.12)), nc(ink().Alpha(0)))
	}
	// Under the new one, whole: never a gap as that one loads.
	nui.Show(func() bool { return in.Get() < 1 }, func() {
		nui.Box().Style(s.Position(s.Absolute), s.Insets(0)).Children(func() { nui.DynamicOn(was.Get, art) })
	})
	nui.Box().Style(s.Position(s.Absolute), s.Insets(0), nui.LiveOpacity(in),
		nui.LivePose(func() s.Transform { return s.Transform{Scale: 0.86 + 0.14*in.Get()} }),
	).Children(func() { nui.DynamicOn(url.Get, art) })
}

// tbButtons are the song's buttons, over the words, coming in as the
// pointer does: its heart, as the mini player's, then the previous song,
// play or pause, the next. They keep to the side that stays put: by the
// cover on the left, at the end by the tray.
func (a *app) tbButtons(l *live, ink func() ui.Color, shown *nui.Animated, left *nui.Memo[bool]) {
	nui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Align(s.Center), s.Gap(tbButtonGap), nui.LiveOpacity(shown),
		s.Dynamic(func() s.Attr {
			if left.Get() {
				return s.Left(tbPad + tbCover + tbGap - (tbButton-16)/2)
			}
			return s.Right(tbPad)
		})).Children(func() {
		size := s.Of(s.Width(tbButton), s.Height(tbButton))
		a.nLikeButton(l, a.pl.Current, 16, ink, just(ui.Hex("#ff3b43"))).Style(s.Margin((tbButton - 32) / 2))
		a.nIconButton(just(iconPrev), 16, ink, says("上一首"), a.did(a.pl.Prev)).Style(size)
		a.nPlayButton(l, 18, ink).Style(size)
		a.nIconButton(just(iconNext), 16, ink, says("下一首"), a.did(a.pl.Next)).Style(size)
	})
}

// tbWidth is how wide the taskbar lyrics are for the song playing: as its
// longest line and translation, or its name and artists.
func (a *app) tbWidth() float32 {
	tr := a.pl.Current()
	lines, _ := a.shownLyrics()
	key := tbWidthKey{lines: len(lines)}
	if tr != nil {
		key.id = tr.Source + ":" + tr.ID
	}
	if key == a.tb.widthOf && a.tb.want != 0 {
		return a.tb.want
	}
	a.tb.widthOf = key
	width := func(text string, size float32, weight int) float32 {
		w, _ := a.tbTextSize(text, size, weight)
		return w
	}
	var words float32
	if tr != nil {
		words = max(width(tr.Name, tbMainSize, 600), width(tr.ArtistNames(), tbSubSize, 500))
	}
	for i := range lines {
		words = max(words, width(lines[i].Text, tbMainSize, 600), width(lines[i].Translation, tbSubSize, 500))
		if words >= tbMaxW {
			break
		}
	}
	return min(max(tbPad*2+tbCover+tbGap+words+2, tbMinW), tbMaxW)
}
