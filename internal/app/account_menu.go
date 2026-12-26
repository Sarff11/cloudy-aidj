package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The account menu grows out of the account row at the foot of the sidebar,
// as a sheet of glass: the row's hover turns into the pane, which keeps its
// foot on the row and rises, a little wider, the rows of the menu showing
// as it uncovers them, clearing from a blur. The row stays where it was, the
// menu's last row. Put away, the rows fade first and the pane sinks back
// into the row.

const (
	accountPad   = 6     // the pane's padding round its rows, as a menu's
	accountWider = 16    // how far past the row the pane reaches, to the right
	accountGone  = 0.002 // a menu shown less than this is gone
	accountGuess = 197   // the menu's height before it has been laid out
)

var (
	// accountOpening rises with a little give at the top, as a sheet.
	accountOpening = growOpen
	accountClosing = growClose
	accountLite    = motionFade
)

// accountMenuK is how far the account menu has grown out of row: 0 put
// away, 1 open, a little over on the way.
func (a *app) accountMenuK() func() float32 {
	k := ui.NewAnimated(0, accountOpening)
	follow(func() [2]int { return [2]int{int(b2f(a.accountOpen)), a.motion} }, func(v, _ [2]int) {
		target := float32(v[0])
		anim := accountClosing
		if a.accountOpen {
			anim = accountOpening
		}
		if a.motion == motionLite {
			anim = accountLite
		}
		if a.motion == motionOff {
			k.Jump(target)
		} else {
			k.Animate(target, anim)
		}
	})
	return k.Get
}

// accountFull is where the open account menu is, h tall, over row: its foot
// on the row's, the row inside it as its last row.
func accountFull(row ui.Rect, h float32) ui.Rect {
	return ui.Rect{X: row.X - accountPad, Y: row.Y + row.H + accountPad - h, W: row.W + 2*accountPad + accountWider, H: h}
}

// accountShape is the pane of the account menu k of the way from row to
// full, and its corner radius: the row's, then a menu's.
func accountShape(row, full ui.Rect, k float32) (ui.Rect, float32) {
	return lerpRect(row, full, k), lerp(8, 20, clamp01(k))
}

// accountShown is how much the menu's rows show at k: once the pane has
// grown some, opening; they go before it shrinks much, put away.
func accountShown(k float32, open bool) float32 {
	if open {
		return smoothstep(0.3, 0.85, k)
	}
	return smoothstep(0.5, 0.9, k)
}

// accountMenu builds the account menu over row while it shows, k of the
// way out of it.
func (a *app) accountMenu(row ui.Element, k func() float32) {
	prof := a.profile
	open := now(func() bool { return a.accountOpen })
	when(func() bool { return (a.accountOpen || k() > accountGone) && row.LayoutBounds().W > 0 }, func() {
		ui.Overlay(func() {
			bounds := ui.NewSignal(row.LayoutBounds())
			ui.AfterFrame(func() { bounds.Set(row.LayoutBounds()) })
			r := bounds.Get
			h := ui.NewSignal(a.accountMenuH)
			if h.Peek() <= 0 {
				h.Set(accountGuess)
			}
			full := func() ui.Rect { return accountFull(r(), h.Get()) }
			shape := func() ui.Rect { v, _ := accountShape(r(), full(), k()); return v }
			pane := ui.Box().Key("account-pane").Style(at(shape), s.Overflow(s.Clip))
			a.paneGrowing(pane, false, func() float32 { v := full(); return min(v.W, v.H) })
			pane.Style(s.Radius(func() float32 { _, radius := accountShape(r(), full(), k()); return radius }))
			pane.Style(ui.LiveOpacity(func() float32 { return smoothstep(0, .18, k()) }))
			pane.Children(func() {
				shown := func() float32 { return accountShown(k(), open()) }
				menu := ui.Column().Key("account-menu").Role(ui.RoleMenu).FocusGroup(ui.Vertical).Label("账户").Style(s.Position(s.Absolute), s.Left(func() float32 { return full().X - shape().X }), s.Top(func() float32 { return full().Y - shape().Y }), s.Width(func() float32 { return full().W }), s.Padding(accountPad), s.Gap(1), s.TextColor(pal.text), ui.LiveOpacity(shown), s.Blur(now(func() float32 {
					if a.motion == motionFull {
						return (1 - shown()) * 6
					}
					return 0
				})))
				menu.Children(func() {
					a.accountItems()
					ui.Box().Key("account-room").Style(s.Height(func() float32 { return r().H }))
				})
				ui.Watch(func() float32 { return menu.Size().Get().Height }, func(v, _ float32) {
					if v > 0 {
						a.accountMenuH = v
						h.Set(v)
					}
				})
			})
			c := ui.Current()
			here := ui.ButtonBase().Key("account-here").Style(at(r), s.Padding(0, 8), s.Gap(10), s.Radius(func() float32 { return lerp(8, 14, clamp01(k())) }), s.Align(s.Center), s.Justify(s.Start), s.TextColor(pal.text)).FocusRing(false).Label(prof.Name).Expanded(open)
			hover := hovering(here)
			here.Style(s.Background(now(func() s.Color {
				if !hover.Get() {
					return s.Transparent
				}
				p := a.pal.hover
				return p.Alpha(float32(p.A) / 255 * (1 - smoothstep(0, .35, k())))
			}))).Children(func() { a.accountRowContent(prof) })
			closeMenu := func() {
				if a.accountOpen {
					a.accountOpen, a.accountShut = false, c.Now()
				}
			}
			pane.OnPressOutside(closeMenu)
			escapes(pane, open, closeMenu)
			here.OnClick(func() {
				if a.accountOpen {
					a.accountOpen = false
				} else if c.Now().Sub(a.accountShut) > 300*time.Millisecond {
					a.accountOpen = true
				}
			})
		})
	})
}
