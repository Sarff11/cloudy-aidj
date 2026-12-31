package app

import (
	"slices"
	"strings"
)

// Where the taskbar has room for its lyrics (taskbar_lyrics.go), told from
// its parts as taskbar_host_windows.go finds them.

// tbRect is a rectangle of the screen, in pixels.
type tbRect struct{ L, T, R, B int32 }

func (r tbRect) w() int32 { return r.R - r.L }
func (r tbRect) h() int32 { return r.B - r.T }

func tbPx(dip float32, dpi int) int32 { return int32(dip*float32(dpi)/96 + 0.5) }

// tbBarOnScreen reports whether at least half of bar lies inside monitor mon
// (auto-hidden taskbars slide mostly off-screen when collapsed).
func tbBarOnScreen(bar, mon tbRect) bool {
	if bar.w() <= 0 || bar.h() <= 0 || mon.w() <= 0 || mon.h() <= 0 {
		return false
	}
	visW := min(bar.R, mon.R) - max(bar.L, mon.L)
	visH := min(bar.B, mon.B) - max(bar.T, mon.T)
	return visW >= bar.w()/2 && visH >= bar.h()/2
}

// tbPart is a part of the taskbar UI Automation tells of.
type tbPart struct {
	id, class string
	r         tbRect
	own       bool // of Cloudy itself: the lyrics' window, or what is in it
}

// tbLayout is what a look at the taskbar found: the taskbar, its scale,
// and its free room.
type tbLayout struct {
	ok      bool
	xaml    bool    // Windows 11 XAML taskbar (StartButton / TaskbarFrame / XAML host)
	taskbar uintptr // Shell_TrayWnd
	bar     tbRect
	dpi     int
	// gaps are all the free rooms wide enough for the lyrics, from the left.
	gaps []tbRect
	// left is the room before the apps' buttons, where they are centered:
	// left of the Start button, or right of it as another app keeps Start
	// alone in the corner (#776). right is the room after them, up to the
	// tray, or to the widgets there.
	left, right tbRect
}

// same reports whether nothing changed since the look that found o.
func (l tbLayout) same(o tbLayout) bool {
	return l.ok == o.ok && l.xaml == o.xaml && l.taskbar == o.taskbar && l.bar == o.bar && l.dpi == o.dpi &&
		l.left == o.left && l.right == o.right && slices.Equal(l.gaps, o.gaps)
}

// roomFor returns where the lyrics go, and whether that is the left: the
// side chosen, else the left on a centered taskbar (#650: its left corner),
// else by the tray. A side with no room gives way to the other.
func (l tbLayout) roomFor(side string) (tbRect, bool) {
	least := tbPx(tbMinW, l.dpi)
	left := side == "left" || side != "right" && (l.left.w() >= l.right.w() || l.left.w() >= tbPx(240, l.dpi))
	if left && l.left.w() < least && l.right.w() >= least {
		left = false
	} else if !left && l.right.w() < least && l.left.w() >= least {
		left = true
	}
	if left {
		return l.left, true
	}
	return l.right, false
}

// tbSpot is where the lyrics were dragged to.
type tbSpot struct {
	// At is where their left end is, or the end that Stick names, along the
	// taskbar: from 0 to 1, for a screen of another size or scale.
	At float64 `json:"at"`
	// Stick is "left" or "right" as they were left against that end of a
	// gap: they keep to it, as the apps' buttons come and go and move it.
	Stick string `json:"stick,omitempty"`
}

// How near an end of a gap the lyrics dragged there stick to it, in DIPs.
const tbSnap = 12

// spotAt is the spot of the place x along the taskbar, in pixels.
func (l tbLayout) spotAt(x int32, stick string) tbSpot {
	return tbSpot{At: float64(x-l.bar.L) / float64(max(l.bar.w(), 1)), Stick: stick}
}

// nearest returns the gap that far tells is the nearest, none as there is none.
func (l tbLayout) nearest(far func(tbRect) int32) (near tbRect) {
	for i, g := range l.gaps {
		if i == 0 || far(g) < far(near) {
			near = g
		}
	}
	return near
}

// apart is how far x is from the gap g, 0 in it.
func (g tbRect) apart(x int32) int32 { return max(g.L-x, x-g.R, 0) }

// roomAt is roomFor for a spot: the room there is from it on, in the gap
// nearest to it. What takes the place moves them only while it does: the spot
// stays as it was chosen.
func (l tbLayout) roomAt(at tbSpot) (tbRect, bool) {
	x := l.bar.L + int32(at.At*float64(l.bar.w())+0.5)
	dist := func(a int32) int32 { return max(a-x, x-a) }
	switch at.Stick {
	case "left":
		return l.nearest(func(g tbRect) int32 { return dist(g.L) }), true
	case "right":
		return l.nearest(func(g tbRect) int32 { return dist(g.R) }), false
	}
	room := l.nearest(func(g tbRect) int32 { return g.apart(x) })
	room.L = max(room.L, min(x, room.R-tbPx(tbMinW, l.dpi)))
	return room, true
}

// dragged is the spot of the lyrics, w wide, held by the pointer grab right of
// their left end, all in pixels. They follow it along the gap nearest to the
// pointer and stick to either end. Pushed on past the right one they get
// narrower, and stay there once they can get no more so.
func (l tbLayout) dragged(pointer, grab, w int32) tbSpot {
	g, x, snap := l.nearest(func(g tbRect) int32 { return g.apart(pointer) }), pointer-grab, tbPx(tbSnap, l.dpi)
	switch off := x + w - g.R; {
	case x <= g.L+snap:
		return l.spotAt(g.L, "left")
	case off >= -snap && off <= snap:
		return l.spotAt(g.R, "right")
	}
	return l.spotAt(min(x, g.R-tbPx(tbMinW, l.dpi)), "")
}

// find finds the free room of a taskbar lying along the screen's edge, from
// its parts: what is between those that take some, less a little kept clear
// by each. Its buttons take room (a part whose class says it is a button, the
// tray's icons), and others, the windows of other apps in it; what holds them,
// as the frame, takes none, nor do the lyrics' own parts, which are in the
// taskbar's tree too. They are told by their process, not by where they are:
// that is a pixel off at some scales, and the lyrics on Windows 10 then took
// their own room, hid, and came back every 10 s (#865). tray is
// the tray's window.
func (l *tbLayout) find(tray tbRect, parts []tbPart, others []tbRect) {
	bar, pad, least := l.bar, tbPx(8, l.dpi), tbPx(tbMinW, l.dpi)
	inBar := func(r tbRect) bool {
		return r.w() > 0 && r.h() > 0 && r.R > bar.L && r.L < bar.R && r.B > bar.T && r.T < bar.B
	}
	var taken []tbRect
	if inBar(tray) {
		taken = append(taken, tray) // whole: what is between its icons is its own
	}
	for _, r := range others {
		// One over most of the taskbar is its backdrop, or covers it all.
		if inBar(r) && r.w() < bar.w()/2 {
			taken = append(taken, r)
		}
	}
	var start int32 = -1 // where Start is
	var taskBtns []tbRect
	xaml := l.xaml
	for _, p := range parts {
		if !p.own && (p.id == "StartButton" || p.id == "TaskbarFrame" ||
			p.class == "Windows.UI.Input.InputSite.WindowClass" ||
			strings.HasPrefix(p.class, "Taskbar.") ||
			strings.HasPrefix(p.class, "SystemTray.")) {
			xaml = true
		}
		button := strings.Contains(p.class, "Button") || p.id == "SystemTrayIcon"
		if !button || p.own || !inBar(p.r) || p.r.w() >= bar.w()*3/4 {
			continue
		}
		taken = append(taken, p.r)
		if p.id == "StartButton" {
			start = p.r.L
		} else if strings.Contains(p.class, "TaskListButton") {
			taskBtns = append(taskBtns, p.r)
		}
	}
	l.xaml = xaml
	var apps int32 = -1 // where the first app's button is
	if start >= 0 {
		// Prefer task buttons at or right of Start so a transient animating
		// button reported near bar.L cannot pull apps to 0 and empty l.left.
		for _, r := range taskBtns {
			if r.L >= start && (apps < 0 || r.L < apps) {
				apps = r.L
			}
		}
		if apps < 0 {
			for _, r := range taskBtns {
				if apps < 0 || r.L < apps {
					apps = r.L
				}
			}
		}
	} else {
		// On a Windows 11 XAML taskbar, missing StartButton means UI Automation
		// returned an incomplete tree; do not fall into the Windows 10 branch,
		// which would clear l.left and move left-pinned lyrics to the right.
		if xaml || tray.w() <= 0 {
			return
		}
		// Not Windows 11's taskbar (Windows 10's names its parts
		// otherwise): by the tray alone, after whatever small part is
		// before it, the apps' buttons among them.
		before := bar.L
		for _, p := range parts {
			if r := p.r; !p.own && inBar(r) && r.w() < bar.w()/4 && r.R <= tray.L {
				before = max(before, r.R)
			}
		}
		if before == bar.L {
			return
		}
		taken, apps = append(taken, tbRect{L: bar.L, T: bar.T, R: before, B: bar.B}), before
	}
	l.ok = true
	if apps < 0 {
		apps = start
	}
	slices.SortFunc(taken, func(a, b tbRect) int { return int(a.L - b.L) })
	at := bar.L
	for _, r := range append(taken, tbRect{L: bar.R, R: bar.R}) {
		if gap := (tbRect{L: at + pad, T: bar.T, R: r.L - pad, B: bar.B}); gap.w() >= least {
			l.gaps = append(l.gaps, gap)
			if gap.R > apps {
				l.right = gap // the last: by the tray
			} else if gap.w() > l.left.w() {
				l.left = gap
			}
		}
		at = max(at, r.R)
	}
}
