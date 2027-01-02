package app

import (
	"fmt"
	"math"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

// The lyrics in the Windows taskbar (#377): the line sung over its
// translation, or over the line that follows, by the song's cover, in the
// taskbar's free room (taskbar_host_windows.go puts the window there). Over
// the pointer, the song's buttons come in over the words; a click on the
// cover brings the app forward or minimizes it, a right click opens its
// menu, and the wheel sets the volume.
// Held and dragged, by the cover or the words, they go along the taskbar to
// any of its gaps, and stay there.

// tbState is the taskbar lyrics' window and what places it.
type tbState struct {
	win     *mygo.Window
	scan    *tbScanner
	layout  tbLayout // what the scanner last found
	want    float32  // how wide the content would be, in DIPs
	placed  tbRect   // where the window was put, in screen pixels
	blocked bool     // hidden because taskbar is hidden or covered by full screen
	// shows is where the lyrics are along the taskbar, or are gliding to, and
	// reach the part of the window that takes the mouse (tbReach).
	shows, reach tbSpan
	settle       *time.Timer // has reach shrink to shows once they are there
	// widthOf is the song and lyrics want was measured for.
	widthOf tbWidthKey
	live    *live
	drag    tbDrag
}

// tbDrag is a drag of the lyrics along the taskbar.
type tbDrag struct {
	pressed bool  // a press may become one
	on      bool  // the lyrics are in the pointer's hand, at spot
	from    int32 // where the press was, in pixels along the screen
	grab    int32 // how far right of the lyrics' left end
	spot    tbSpot
	view    tbDragView
	ended   time.Time // when a press that dragged ended, which clicks nothing
}

// tbDragView is what a drag tells the view.
type tbDragView struct {
	left func() float32 // where the lyrics' left end shows, in DIPs along the taskbar
	held func(bool)     // they are being dragged, or no more
	// moved has them go where the drag has them now, at once, or from where
	// they showed as they stick to an end of a gap or come off it.
	moved func(ease bool)
}

// tbSpan is a stretch along the taskbar, in its pixels.
type tbSpan struct{ L, R int32 }

// and returns the span over both.
func (v tbSpan) and(o tbSpan) tbSpan {
	if v.R <= v.L {
		return o
	}
	return tbSpan{min(v.L, o.L), max(v.R, o.R)}
}

// clip returns the part of v inside o, empty if they do not overlap.
func (v tbSpan) clip(o tbSpan) tbSpan {
	if v.R <= v.L || o.R <= o.L {
		return tbSpan{}
	}
	l, r := max(v.L, o.L), min(v.R, o.R)
	if r <= l {
		return tbSpan{}
	}
	return tbSpan{l, r}
}

// tbReachSpan computes the window clip span for the taskbar lyrics: during a
// drag it spans the whole taskbar so pointer moves keep arriving; otherwise
// it covers the lyrics' target span plus any part of the previous span that
// remains inside the current free room (so song-width glides never clip, while
// side jumps or narrowed rooms never cover taskbar app icons).
func tbReachSpan(prev, shows, room tbSpan, dragging bool, barW int32) tbSpan {
	if dragging {
		return tbSpan{R: barW}
	}
	if room.R > room.L {
		return prev.clip(room).and(shows)
	}
	return shows
}

// tbDragFrom is how far a press goes before it drags, in DIPs.
const tbDragFrom = 5

// tbRoom returns the room the lyrics have where they were put, and whether
// they keep to its left end.
func (a *app) tbRoom() (tbRect, bool) {
	t, s := &a.tb, &a.settings
	switch {
	case t.drag.on:
		return t.layout.roomAt(t.drag.spot)
	case s.TaskbarLyricsSide == "custom":
		return t.layout.roomAt(s.TaskbarLyricsSpot)
	}
	return t.layout.roomFor(s.TaskbarLyricsSide)
}

// setTaskbarSide puts the lyrics on a side, or with "custom" where they were
// dragged last: where they are, if never.
func (a *app) setTaskbarSide(side string) {
	s, l := &a.settings, a.tb.layout
	if side == "custom" && s.TaskbarLyricsSpot == (tbSpot{}) {
		if room, left := a.tbRoom(); !left && room.w() > 0 {
			s.TaskbarLyricsSpot = l.spotAt(room.R, "right")
		} else {
			s.TaskbarLyricsSpot = l.spotAt(room.L, "left")
		}
	}
	s.TaskbarLyricsSide = side
	a.tb.live.changed()
	a.placeTaskbarLyrics()
	a.changed()
}

// setTaskbarInk has the lyrics in ink, "light", "dark" or, for "", the
// taskbar's own.
func (a *app) setTaskbarInk(ink string) {
	a.settings.TaskbarLyricsInk = ink
	a.tb.live.changed()
	a.changed()
}

// tbDragged follows the pointer on the cover or the words: a press that moves
// takes the lyrics along the taskbar.
func (a *app) tbDragged(e ui.PointerEvent, view tbDragView) {
	t := &a.tb
	d, l := &t.drag, t.layout
	switch e.Kind {
	case ui.PointerPress:
		if e.Button == 0 {
			*d = tbDrag{pressed: l.ok && len(l.gaps) > 0, from: tbPointer(), view: view}
		}
	case ui.PointerMove:
		at := tbPointer()
		if d.pressed && max(at-d.from, d.from-at) >= tbPx(tbDragFrom, l.dpi) {
			x := l.bar.L + tbPx(view.left(), l.dpi)
			d.pressed, d.on, d.grab, d.spot = false, true, d.from-x, l.spotAt(x, "")
			view.held(true)
			a.tbReach()
		}
		if !d.on {
			return
		}
		was := d.spot
		a.tbFollow()
		stuck := was.Stick != d.spot.Stick && math.Abs(d.spot.At-was.At)*float64(l.bar.w()) < float64(3*tbPx(tbSnap, l.dpi))
		view.moved(stuck)
	case ui.PointerRelease, ui.PointerCancel:
		if e.Kind == ui.PointerRelease && e.Button != 0 {
			return
		}
		if d.on && e.Kind == ui.PointerRelease {
			a.settings.TaskbarLyricsSpot = d.spot
			a.settings.TaskbarLyricsSide = "custom"
			a.changed()
		}
		if a.tbLetGo() {
			a.placeTaskbarLyrics()
		}
	}
}

// tbFollow takes the lyrics being dragged to the pointer, in the layout now.
func (a *app) tbFollow() {
	t := &a.tb
	if t.drag.on && len(t.layout.gaps) > 0 {
		t.drag.spot = t.layout.dragged(tbPointer(), t.drag.grab, tbPx(t.want, t.layout.dpi))
	}
}

// tbLetGo ends a drag, or a press that may become one, and reports whether
// the lyrics were being dragged: they are where the settings say again.
func (a *app) tbLetGo() bool {
	d := &a.tb.drag
	was := d.on
	d.pressed, d.on = false, false
	if was {
		d.ended = time.Now()
		d.view.held(false)
		a.tb.live.changed()
	}
	return was
}

// dropped reports whether the press just ended dragged the lyrics.
func (d *tbDrag) dropped() bool { return d.on || time.Since(d.ended) < 50*time.Millisecond }

// How the cover and the width change with the song.
const tbCoverFade = 450 * time.Millisecond

var tbGlide = ui.Animation{Spring: ui.SpringOptions{Duration: 450 * time.Millisecond}}

type tbWidthKey struct {
	id    string
	lines int
}

// tbSettle is when the lyrics are surely where they glide to (tbGlide), and
// tbStickEase how they go the last bit to an end they stick to.
const (
	tbSettle    = time.Second
	tbStickEase = 140 * time.Millisecond
)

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
		t.placed, t.shows, t.reach = tbRect{}, tbSpan{}, tbSpan{}
		t.blocked = false
		if t.settle != nil {
			t.settle.Stop()
			t.settle = nil
		}
		a.tbLetGo()
		a.dropFloat(&t.win)
		return
	}
	if t.scan == nil {
		var syncPending atomic.Bool
		t.scan = startTaskbarScan(func(l tbLayout) {
			a.post(func() {
				a.tb.layout = l
				a.tbFollow()
				a.tb.live.changed()
				a.placeTaskbarLyrics()
			})
		}, func() {
			if syncPending.CompareAndSwap(false, true) {
				a.post(func() {
					syncPending.Store(false)
					a.syncTaskbarHost()
				})
			}
		})
	}
	a.placeTaskbarLyrics()
}

// syncTaskbarHost keeps the floating taskbar lyrics hidden while the taskbar
// is hidden or covered by a full-screen window, and back directly above
// Shell_TrayWnd whenever the taskbar rose over it.
func (a *app) syncTaskbarHost() {
	t := &a.tb
	if !a.settings.TaskbarLyrics || a.quitting || !t.layout.ok {
		return
	}
	var hwnd, mainHwnd uintptr
	if t.win != nil {
		hwnd = t.win.NativeHandle()
	}
	if a.win != nil {
		mainHwnd = a.win.NativeHandle()
	}
	blocked := tbHostBlocked(t.layout.taskbar, hwnd, mainHwnd, a.npFull && a.win != nil && a.win.IsVisible())
	if blocked != t.blocked {
		t.blocked = blocked
		a.placeTaskbarLyrics()
		return
	}
	if !blocked && hwnd != 0 && t.win.IsVisible() {
		tbKeepOver(hwnd, t.layout.taskbar)
	}
}

// toggleTaskbarLyrics turns them on or off, from wherever that is offered.
func (a *app) toggleTaskbarLyrics() {
	a.settings.TaskbarLyrics = !a.settings.TaskbarLyrics
	a.applyTaskbarLyrics()
	a.changed()
}

// placeTaskbarLyrics puts the window in the taskbar's room, as wide as its
// content, or hides it where there is no room. Paused, or with no song, it
// stays, as the owner wants it (2026-12-29).
func (a *app) placeTaskbarLyrics() {
	t := &a.tb
	l := t.layout
	if !a.settings.TaskbarLyrics || a.quitting {
		return
	}
	room, _ := a.tbRoom()
	var hwnd, mainHwnd uintptr
	if t.win != nil {
		hwnd = t.win.NativeHandle()
	}
	if a.win != nil {
		mainHwnd = a.win.NativeHandle()
	}
	t.blocked = l.ok && tbHostBlocked(l.taskbar, hwnd, mainHwnd, a.npFull && a.win != nil && a.win.IsVisible())
	if !l.ok || t.blocked || room.w() < tbPx(tbMinW, l.dpi) {
		a.tbLetGo() // gone from under the pointer: back where they were
		t.reach = tbSpan{}
		if t.settle != nil {
			t.settle.Stop()
			t.settle = nil
		}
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
		hwnd = t.win.NativeHandle()
	}
	// Over all of the taskbar in screen coordinates, never moving with the
	// lyrics inside it: what a window shows comes a frame after its place, so
	// they move inside it instead (tbView) and take the mouse on them alone
	// (tbReach). Staying top-level avoids SetParent into Shell_TrayWnd.
	if r := l.bar; r != t.placed {
		t.placed, t.reach = r, tbSpan{} // no part of it, till the view says where
		tbClip(hwnd, t.reach, r.h())
		tbMove(hwnd, l.taskbar, r.L, r.T, r.w(), r.h())
	}
	a.tbReach()
	if !t.win.IsVisible() {
		t.win.ShowInactive()
	}
	tbKeepOver(hwnd, l.taskbar)
}

// tbReach has the window take the mouse, and show, where the lyrics are
// alone: the rest of the taskbar under it stays the taskbar's. While they are
// dragged that is anywhere, and while they glide within a room it covers the
// glide without ever bridging across taskbar app icons.
func (a *app) tbReach() {
	t := &a.tb
	if t.win == nil || t.placed == (tbRect{}) || t.shows.R <= t.shows.L {
		return
	}
	var roomSpan tbSpan
	if room, _ := a.tbRoom(); room.w() > 0 && t.layout.ok {
		roomSpan = tbSpan{room.L - t.layout.bar.L, room.R - t.layout.bar.L}
	}
	reach := tbReachSpan(t.reach, t.shows, roomSpan, t.drag.on, t.placed.w())
	changed := reach != t.reach
	if changed {
		t.reach = reach
		tbClip(t.win.NativeHandle(), reach, t.placed.h())
	}
	if reach == t.shows || t.drag.on {
		if t.settle != nil {
			t.settle.Stop()
			t.settle = nil
		}
		return
	}
	if changed || t.settle == nil {
		if t.settle != nil {
			t.settle.Stop()
		}
		t.settle = time.AfterFunc(tbSettle, func() {
			a.post(func() {
				if t.win != nil && !t.drag.on && t.placed != (tbRect{}) {
					t.settle = nil
					if t.reach != t.shows {
						t.reach = t.shows
						tbClip(t.win.NativeHandle(), t.shows, t.placed.h())
					}
				}
			})
		})
	}
}

// openTaskbarLyrics makes the window: a flyout, which alone shows what is
// behind where it draws nothing, of the tray's icon or else of the main
// window, which never takes the keyboard. Being a child of the taskbar
// once placed, its owner places it again only as it is resized or moves.
func (a *app) openTaskbarLyrics() {
	opts := mygo.FlyoutOptions{Hidden: true, Width: tbMinW, Height: 48, Content: ui.View(a.tbView)}
	if a.tray != nil {
		opts.Tray = a.tray
	} else {
		opts.Parent = a.win
	}
	win := mygo.NewFlyout(opts)
	showAtOnce(win.NativeHandle())
	win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault() // an Escape: it stays
		}
	})
	// The taskbar went, explorer restarting, and took its children with
	// it: a new window goes in the new taskbar, as the scanner finds it.
	win.OnClosed(func() {
		if a.tb.win == win {
			a.tbLetGo()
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

// tbInk is the color of the taskbar lyrics' words and buttons: the one chosen,
// or else the taskbar's own, light on a dark taskbar.
func (a *app) tbInk() s.Color {
	light := a.thumbDark
	switch a.settings.TaskbarLyricsInk {
	case "light":
		light = true
	case "dark":
		light = false
	}
	if light {
		return white
	}
	return s.RGB(0, 0, 0)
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
	ui.Effect(func() { l.rev.Get(); a.followCover() })
	next := a.nLyricTick(l) // read again as the line changes, not on a clock
	sh := ui.NewMemo(from(l, func() tbShown { next(); return a.tbLines() }))
	ink := from(l, a.tbInk)
	// Where they are along the taskbar, in DIPs, and which end stays put.
	type place struct {
		l, r float32
		left bool
	}
	moved, slip := ui.NewSignal(0), ui.NewAnimated(0, ui.Animation{})
	in := ui.NewMemo(from(l, func() place {
		moved.Get()
		if la := t.layout; la.ok && la.dpi > 0 {
			room, left := a.tbRoom()
			dip := func(x int32) float32 { return float32(x-la.bar.L) * 96 / float32(la.dpi) }
			return place{dip(room.L), dip(room.R), left}
		}
		return place{0, tbMaxW, true}
	}))
	left := ui.NewMemo(func() bool { return in.Get().left })

	// As wide as the song's longest line, between the shortest and the
	// longest, gliding there as the song changes.
	room := func() float32 { p := in.Get(); return p.r - p.l }
	longest := ui.NewMemo(from(l, func() float32 { t.want = a.tbWidth(); return t.want }))
	want := func() float32 { return min(longest.Get(), room()) }
	glide := ui.AnimateTo(longest.Get, tbGlide)
	// No wider than the room, at once as that gets narrower: the buttons at
	// its end stay in it, and what is dragged against an end.
	wide := func() float32 { return min(glide.Get(), room()) }
	start := func(w float32) float32 {
		if p := in.Get(); !p.left {
			return p.r - w // by the tray
		}
		return in.Get().l
	}
	at := func() float32 { return start(wide()) + slip.Get() }
	ui.Watch(func() tbSpan {
		w, dpi := want(), max(t.layout.dpi, 96)
		x := start(w)
		return tbSpan{tbPx(x, dpi), tbPx(x+w, dpi)}
	}, func(v, _ tbSpan) {
		a.post(func() { t.shows = v; a.tbReach() })
	})

	over, held := ui.NewSignal(false), ui.NewSignal(false)
	shown := ui.AnimateTo(func() float32 { return b2f(over.Get() && !held.Get()) }, nHover.Animation)
	drag := func(e ui.PointerEvent) {
		a.tbDragged(e, tbDragView{
			left: func() float32 { return ui.Untrack(at) },
			held: func(on bool) { held.Set(on) },
			moved: func(ease bool) {
				was := ui.Untrack(at)
				moved.Set(moved.Peek() + 1)
				if ease {
					off := was - ui.Untrack(func() float32 { return start(wide()) })
					slip.Play([]ui.Keyframe{{Value: off}, {At: tbStickEase, Value: 0, Ease: ui.EaseOut}})
				}
			},
		})
	}

	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Font(from(l, a.nDeskFamily))).Children(func() {
		ui.Row().Style(s.Position(s.Absolute), s.Left(at), s.Top(0), s.Bottom(0), s.Width(wide), s.Align(s.Center), s.PaddingX(tbPad), s.Gap(tbGap)).
			OnPointer(drag).
			OnScroll(a.nScrollVolume).
			ContextMenu(noMenu).OnMenuPress(func(ui.Point) { tbRightClick(a) }).
			OnHover(func(in bool) { over.Set(in) }).
			Children(func() {
				ui.ButtonBase().Label(from(l, func() string {
					if tbForeground(a) {
						return "最小化 Cloudy"
					}
					return "打开 Cloudy"
				})).OnPointer(drag).OnClick(func() {
					if t.drag.dropped() || automationQuiet() {
						return
					}
					// Check again on click: another window may have taken focus.
					if tbForeground(a) {
						tbMinimize(a)
					} else {
						tbOpen(a)
					}
				}).FocusRing(false).
					Style(s.Width(tbCover), s.Height(tbCover), s.Shrink(0), s.Cursor(s.CursorPointer)).
					Children(func() { a.tbCoverArt(l, ink) })
				ui.Box().PassThrough(true).Style(s.Grow(1), s.Shrink(1), s.MinWidth(0),
					ui.LiveOpacity(func() float32 { return 1 - 0.85*shown.Get() })).Children(func() {
					first := true
					ui.DynamicOn(func() string { return sh.Get().key }, func(string) {
						a.tbWords(l, sh, ink, wide, !first)
						first = false
					})
				})
				ui.Show(func() bool { return shown.Get() > 0 }, func() { a.tbButtons(l, ink, shown, left) })
			})
	})
}

// tbWords are the two lines of what sh now shows, main over sub, coming in
// as those before go: as the desk lyrics' do (deskSwapPose), on their clock.
func (a *app) tbWords(l *live, sh *ui.Memo[tbShown], ink func() s.Color, wide func() float32, coming bool) {
	// What they are, kept once the next come, as they go.
	now := ui.NewSignal(sh.Peek())
	ui.Watch(sh.Get, func(v, _ tbShown) {
		if v.key == now.Peek().key {
			now.Set(v)
		}
	})
	col := ui.Column().PassThrough(true).Style(s.Width(s.Fill), s.Gap(1), s.MinWidth(0))
	if level := a.nMotion(); level != motionOff {
		dur, out, rise := deskSwapIn, deskSwapOut, float32(deskSwapRise)
		if level != motionFull {
			dur, out, rise = deskSwapLiteIn, deskSwapLiteIn, 0
		}
		col.Style(
			ui.Animate(&ui.Transition{Opacity: true, Pose: true, ExitDuration: out,
				Animation: ui.Animation{Duration: dur, Ease: nOutCubic, NonMotion: true}}),
			s.Exit(s.Opacity(0), s.Y(-rise)))
		if coming {
			col.Style(s.Enter(s.Opacity(0), s.Y(rise)))
		}
	}
	room := func() float32 { return wide() - 2*tbPad - tbCover - tbGap }
	col.Children(func() {
		main := a.tbSlide(l, now, room, tbMainSize, 600, func(v tbShown) (string, bool) { return v.main, true })
		sub := a.tbSlide(l, now, room, tbSubSize, 500, func(v tbShown) (string, bool) { return v.sub, v.subSung })
		a.tbText(l, func() string { return now.Get().main }, tbMainSize, 600, ink, room, main)
		ui.Show(func() bool { return now.Get().sub != "" }, func() {
			a.tbText(l, func() string { return now.Get().sub }, tbSubSize, 500, func() s.Color { return ink().Alpha(0.7) }, room, sub)
		})
	})
}

// tbText is a line of the taskbar lyrics, slid off along its room, or with
// off -1, cut short.
func (a *app) tbText(l *live, text func() string, size float32, weight int, color func() s.Color, room func() float32, off *ui.Signal[float32]) {
	st := s.Of(s.FontSize(size), s.FontWeight(weight), s.TextColor(func() s.Color { return color() }), s.SingleLine(true))
	ui.Show(func() bool { return off.Get() < 0 }, func() {
		ui.Text(text).Style(st, s.Ellipsis("…"))
	}, func() {
		all := ui.NewMemo(from(l, func() ui.Point {
			w, h := a.tbTextSize(text(), size, weight)
			return ui.Point{X: w, Y: h}
		}))
		h := func() float32 { return all.Get().Y }
		box := ui.Box().PassThrough(true).Style(s.Width(room), s.Height(h), s.Overflow(s.Clip))
		box.Children(func() {
			// As wide as the whole line: laid out in the room, it was cut short.
			ui.Box().PassThrough(true).Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(func() float32 { return all.Get().X + 1 }), s.Height(h),
				ui.LivePose(func() s.Transform { return s.Transform{X: -max(off.Get(), 0)} }),
			).Children(func() { ui.Text(text).Style(st) })
		})
		// Fading toward the ends it has more past.
		fade := deskEdgeFade()
		box.Effect(fade)
		ui.Effect(func() {
			fade.set(max(off.Get(), 0), max(all.Get().X-room(), 0), false)
			box.Repaint()
		})
	})
}

// tbSlide is how far the line of now that of tells slides off along the
// room, as it is sung, too long for it: -1 as it fits, or is not sung.
func (a *app) tbSlide(l *live, now *ui.Signal[tbShown], room func() float32, size float32, weight int, of func(tbShown) (string, bool)) *ui.Signal[float32] {
	c, off := ui.Current(), ui.NewSignal(float32(-1))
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
		r := ui.Untrack(room)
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
	var loop *ui.FrameLoop
	loop = ui.OnFrame(func(f ui.Frame) bool {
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
	ui.Watch(func() [2]any { l.rev.Get(); return [2]any{now.Get(), room()} }, func(_, _ [2]any) { loop.Start() })
	step(time.Now())
	return off
}

// tbTextSize is how large text is, at size and weight, in the lyrics' font.
func (a *app) tbTextSize(text string, size float32, weight int) (w, h float32) {
	if text == "" {
		return 0, 0
	}
	l := ui.ShapeText(text, s.Of(s.Font(a.nDeskFamily()), s.FontSize(size), s.FontWeight(weight)), 0)
	return l.Width, l.Height
}

// tbCoverArt is the song's cover, the new one fading in over the one
// before and growing to its size as the song changes.
func (a *app) tbCoverArt(l *live, ink func() s.Color) {
	url := ui.NewMemo(from(l, a.shownCover))
	was := ui.NewSignal("")
	in := ui.NewAnimated(1, ui.Animation{Duration: tbCoverFade, Ease: nOutCubic})
	ui.Watch(url.Get, func(_, before string) {
		if before != "" && a.nMotion() != motionOff {
			was.Set(before)
			in.Jump(0)
			in.Set(1)
		}
	})
	art := func(url string) {
		a.nCover(l, url, int(math.Ceil(tbCover*3)), tbCover, 8, ink().Alpha(0.12), ink().Alpha(0))
	}
	// Under the new one, whole: never a gap as that one loads.
	ui.Show(func() bool { return in.Get() < 1 }, func() {
		ui.Box().Style(s.Position(s.Absolute), s.Insets(0)).Children(func() { ui.DynamicOn(was.Get, art) })
	})
	ui.Box().Style(s.Position(s.Absolute), s.Insets(0), ui.LiveOpacity(in),
		ui.LivePose(func() s.Transform { return s.Transform{Scale: 0.86 + 0.14*in.Get()} }),
	).Children(func() { ui.DynamicOn(url.Get, art) })
}

// tbButtons are the song's buttons, over the words, coming in as the
// pointer does: its heart, as the mini player's, then the previous song,
// play or pause, the next. They keep to the side that stays put: by the
// cover on the left, at the end by the tray.
func (a *app) tbButtons(l *live, ink func() s.Color, shown *ui.Animated, left *ui.Memo[bool]) {
	ui.Row().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Align(s.Center), s.Gap(tbButtonGap), ui.LiveOpacity(shown),
		s.Dynamic(func() s.Attr {
			if left.Get() {
				return s.Left(tbPad + tbCover + tbGap - (tbButton-16)/2)
			}
			return s.Right(tbPad)
		})).Children(func() {
		size := s.Of(s.Width(tbButton), s.Height(tbButton))
		a.nLikeButton(l, a.pl.Current, just(float32(16)), ink, just(s.Hex("#ff3b43"))).Style(size)
		a.nIconButton(just(iconPrev), just(float32(16)), ink, says("上一首"), a.did(a.pl.Prev)).Style(size)
		a.nPlayButton(l, just(float32(18)), ink).Style(size)
		a.nIconButton(just(iconNext), just(float32(16)), ink, says("下一首"), a.did(a.pl.Next)).Style(size)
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

// The taskbar flyout doesn't take focus. A visible window behind another
// app should come forward, just like a hidden or minimized one.
var tbForeground = func(a *app) bool {
	return a.win != nil && a.win.IsFocused() && a.win.IsVisible() && !a.win.IsMinimized()
}

var tbMinimize = func(a *app) { a.win.Minimize() }

// What a right click on them does, and a click on the cover; tests watch them.
var tbRightClick, tbOpen func(*app)

func init() { tbRightClick, tbOpen = (*app).tbMenu, (*app).showMain }

// tbMenu opens the app's menu, where the click is: the tray's own, or with
// no tray icon the system's.
func (a *app) tbMenu() {
	if a.tray != nil {
		a.toggleTrayPopup()
	} else if win := a.tb.win; win != nil {
		a.post(func() { a.trayMenu().Popup(win) })
	}
}
