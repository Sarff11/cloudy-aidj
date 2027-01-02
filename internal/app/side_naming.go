package app

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The sidebar asks for a playlist's name in place, with no window over the
// app: in a row where a new one will be, or in the row of the one renamed.

// newPlaylistInSide asks for the name of a playlist to make in the sidebar,
// as its plus does. Asking already, it goes on with what is written.
func (a *app) newPlaylistInSide() {
	if a.profile == nil {
		a.newPlaylist(nil)
		return
	}
	if a.namingNew() {
		a.nameInput.Focus()
		return
	}
	a.ask(nameDialog{inSide: true})
}

// namingNew reports whether the sidebar asks for a new playlist's name.
func (a *app) namingNew() bool { return a.naming.inSide && a.naming.rename.IsZero() }

// newPlaylistRow is the row that asks for a new playlist's name, while the
// sidebar does and here holds. It opens and closes the room it takes; the
// playlist made takes its place at once. overPlus is as nameRow has it.
func (a *app) newPlaylistRow(here, overPlus func() bool) {
	shows := now(func() bool { return a.namingNew() && here() })
	k := ui.NewAnimated(0, motionPane)
	var in ui.Element
	ui.Watch(shows, func(is, _ bool) {
		if is {
			if k.Get() > growGone {
				// Asked again on its way out, it is not made anew, to take
				// the focus by itself.
				afterPaint(func() { in.Focus() })
			}
		}
		switch {
		case a.motion == motionOff, !is && a.naming.made, !here():
			k.Jump(b2f(is))
		case a.motion == motionLite:
			k.Animate(b2f(is), motionFade)
		default:
			k.Animate(b2f(is), motionPane)
		}
	})
	ui.Show(func() bool { return shows() || k.Get() > growGone }, func() {
		opened := func() float32 {
			if a.motion == motionLite {
				return 1
			}
			return clamp01(k.Get())
		}
		slot := ui.Column().Style(s.Shrink(0), ui.LiveOpacity(func() float32 { return clamp01(k.Get()) })).IgnoreInput(func() bool { return !shows() })
		slot.Children(func() {
			size := a.nameRow(overPlus).Style(s.Shrink(0)).Size()
			in = a.nameInput
			// At rest nothing cuts the glow around it.
			slot.Style(s.When(func() bool { return opened() < 1 }, s.Overflow(s.Clip)), s.Height(func() s.Length {
				if opened() >= 1 {
					return s.Auto
				}
				return s.Px(size.Get().Height * opened())
			}), s.Margin(func() s.Edges { return s.Pad(0, 0, -sidePlaylistGap*(1-opened()), 0) }))
		})
	})
}

// leaveNaming puts the row away. What the source is making goes on, and is
// told of once made.
func (a *app) leaveNaming() {
	if d := &a.naming; d.inSide {
		d.shut()
		a.redraw()
	}
}

// nameRow is a playlist's row in the sidebar as its name is written: Enter
// or the tick takes it, Escape leaves it as it was, as does a press
// elsewhere with nothing written, but for one on the plus that opened it,
// which overPlus tells.
func (a *app) nameRow(overPlus func() bool) ui.Element {
	d, size := &a.naming, a.side()
	old := ""
	if pl := a.editable(d.rename); pl != nil {
		old = pl.Name
		// The row gone, as the list is folded away, nothing asks any more.
		n := d.n
		ui.OnCleanup(func() {
			if d.n == n {
				d.shut()
			}
		})
	}
	idle := func() bool { return d.empty() || strings.TrimSpace(d.name) == old }
	row := ui.Column().Style(s.Radius(8), s.Align(s.Stretch), s.Background(pal.hover), s.BorderWidth(1), s.BorderColor(pal.hairline),
		s.FocusWithin(s.Shadow(s.BoxShadow{Spread: 3, Color: pal.accent.Alpha(0.25)}), s.BorderColor(pal.accent.Alpha(0.6))), turnColors)
	row.OnShortcut(0, ui.KeyEscape, a.leaveNaming)
	row.OnPressOutside(func() {
		if idle() && !overPlus() && !a.menu.open {
			a.leaveNaming()
		}
	})
	return row.Children(func() {
		// The border is within the height of the rows around it.
		ui.Row().Style(s.Height(size.row-2), s.Padding(0, 3, 0, 7), s.Gap(10), s.Align(s.Center)).Children(func() {
			if pl := a.editable(d.rename); pl != nil {
				a.cover(a.playlistCover(d.rename, pl), 96, size.cover, size.coverRadius)
			} else {
				ui.Box().Style(square(size.cover), s.Shrink(0), s.Radius(size.coverRadius), s.Background(pal.press), centered).Children(func() {
					ui.Icon(iconNote).Style(square(size.cover*0.55), s.TextColor(pal.muted))
				})
			}
			in := a.nameField(d)
			in.Style(s.FontSize(size.text))
			a.nameInput = in.Element
			type end struct{ busy, idle bool }
			by(func() end { return end{d.busy, idle()} }, func(is end) {
				switch {
				case is.busy:
					a.busyRing(14)
				case is.idle:
					iconButton(iconX, 13, pal.muted, "取消").Style(square(26)).KeepFocus().OnClick(a.leaveNaming)
				default:
					label := "创建"
					if !d.rename.IsZero() {
						label = "保存"
					}
					iconButton(iconCheck, 15, pal.accent, label).Style(square(26)).KeepFocus().OnClick(a.submitName)
				}
			})
		})
		when(func() bool { return d.err() != "" }, func() {
			ui.Text(now(d.err)).Style(s.FontSize(12), s.SingleLine(true), s.TextColor(dangerColor), s.Padding(0, 8, 7, 17+size.cover))
		})
	})
}

// busyRing is a ring that turns while the source works on what it is beside.
func (a *app) busyRing(size float32) {
	ring := ui.Icon(iconRing).Style(square(size), s.Margin(6), s.Shrink(0), s.TextColor(pal.accent))
	if a.motion != motionOff {
		turn := ui.Loop(time.Second, ui.Linear)
		ring.Style(ui.LivePose(func() s.Transform { return s.Transform{Rotate: 360 * turn.Get()} }))
	}
}
