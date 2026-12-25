package app

import (
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// The taskbar lyrics' window lives in the taskbar (#377): a child of
// Shell_TrayWnd, which no click on the taskbar, its tray or Start can put
// under it, as it did the desktop lyrics dragged there (#360), and which
// moves and hides with the taskbar. It is the app's own flyout, made a
// child of the taskbar: drawn by the app on its main thread. The taskbar
// keeps answering while that thread is busy (measured on 26300: a child's
// thread held 6 s, the tray still opened).
//
// Where it has room is UI Automation's to tell: the Start button, the apps'
// buttons, the widgets and the tray icons, each with its rectangle. That is
// asked on a thread of its own, never the main one: the window is in the
// taskbar's tree, and a question from its own thread waits for itself.
// An answer costs explorer some 60 ms, so it is asked again only as a
// window comes or goes (an app's button with it), as the taskbar moves or
// resizes, and every 10 s besides.

const tbSupported = true

var (
	procSetParentTb        = user32.NewProc("SetParent")
	procGetWindowLongPtrTb = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrTb = user32.NewProc("SetWindowLongPtrW")
	procSetWindowPosTb     = user32.NewProc("SetWindowPos")
	procFindWindowTb       = user32.NewProc("FindWindowW")
	procFindWindowExTb     = user32.NewProc("FindWindowExW")
	procGetDpiForWindowTb  = user32.NewProc("GetDpiForWindow")
	procGetParentTb        = user32.NewProc("GetParent")
	procGetWindowTb        = user32.NewProc("GetWindow")
	procPostThreadMsgTb    = user32.NewProc("PostThreadMessageW")
	procGetMessageTb       = user32.NewProc("GetMessageW")
	procSetTimerTb         = user32.NewProc("SetTimer")
	procKillTimerTb        = user32.NewProc("KillTimer")
	procUnhookWinEventTb   = user32.NewProc("UnhookWinEvent")
	procCurrentThreadTb    = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId")
	procDispatchMsgTb      = user32.NewProc("DispatchMessageW")
	procSysFreeStringTb    = syscall.NewLazyDLL("oleaut32.dll").NewProc("SysFreeString")
)

// tbRect is a rectangle of the screen, in pixels.
type tbRect struct{ L, T, R, B int32 }

func (r tbRect) w() int32 { return r.R - r.L }
func (r tbRect) h() int32 { return r.B - r.T }

// tbLayout is what a look at the taskbar found: the taskbar, its scale,
// and its free room by the Start button and by the tray.
type tbLayout struct {
	ok      bool
	taskbar uintptr // Shell_TrayWnd
	bar     tbRect
	dpi     int
	// left is the room left of the Start button, where a centered taskbar
	// has it, between it and the widgets; right is the room after the
	// apps' buttons, up to the tray, or to the widgets there.
	left, right tbRect
}

// roomFor returns where the lyrics go: the side chosen, else the left on a
// centered taskbar (#650: its left corner), else by the tray.
func (l tbLayout) roomFor(side string) (tbRect, bool) {
	switch side {
	case "left":
		return l.left, true
	case "right":
		return l.right, false
	}
	if l.left.w() >= l.right.w() || l.left.w() >= tbPx(240, l.dpi) {
		return l.left, true
	}
	return l.right, false
}

func tbPx(dip float32, dpi int) int32 { return int32(dip*float32(dpi)/96 + 0.5) }

// tbAttach makes the flyout hwnd a child of the taskbar: no longer a popup
// over the others, but a part of the taskbar. Child coordinates are the
// taskbar's own.
func tbAttach(hwnd, taskbar uintptr) bool {
	if hwnd == 0 || taskbar == 0 {
		return false
	}
	const (
		gwlStyle, gwlExStyle = ^uintptr(15), ^uintptr(19) // -16, -20
		wsPopup              = 0x80000000
		wsChild              = 0x40000000
		wsClipSiblings       = 0x04000000
		wsExTopmost          = 0x00000008
	)
	style, _, _ := procGetWindowLongPtrTb.Call(hwnd, gwlStyle)
	procSetWindowLongPtrTb.Call(hwnd, gwlStyle, style&^wsPopup|wsChild|wsClipSiblings)
	ex, _, _ := procGetWindowLongPtrTb.Call(hwnd, gwlExStyle)
	procSetWindowLongPtrTb.Call(hwnd, gwlExStyle, ex&^wsExTopmost)
	procSetParentTb.Call(hwnd, taskbar)
	p, _, _ := procGetParentTb.Call(hwnd)
	return p == taskbar
}

// tbParent returns the window hwnd is a child of.
func tbParent(hwnd uintptr) uintptr {
	p, _, _ := procGetParentTb.Call(hwnd)
	return p
}

// tbMove puts the child hwnd at x, y of the taskbar, w by h, over the
// taskbar's own parts.
func tbMove(hwnd uintptr, x, y, w, h int32) {
	const swpNoActivate = 0x0010
	procSetWindowPosTb.Call(hwnd, 0 /* HWND_TOP */, uintptr(x), uintptr(y), uintptr(w), uintptr(h), swpNoActivate)
}

// tbScanner looks at the taskbar on a thread of its own and hands what it
// finds to got, as it changes.
type tbScanner struct {
	thread uint32
	ready  chan struct{}
}

const (
	tbWake = 0x8000 + 41 // WM_APP+41: look again now
	tbQuit = 0x0012      // WM_QUIT
)

func startTaskbarScan(got func(tbLayout)) *tbScanner {
	s := &tbScanner{ready: make(chan struct{})}
	go s.run(got)
	<-s.ready
	return s
}

func (s *tbScanner) wake() {
	if s != nil && s.thread != 0 {
		procPostThreadMsgTb.Call(uintptr(s.thread), tbWake, 0, 0)
	}
}

func (s *tbScanner) stop() {
	if s != nil && s.thread != 0 {
		procPostThreadMsgTb.Call(uintptr(s.thread), tbQuit, 0, 0)
	}
}

// tbEvents is the hook's callback, made once. Out of context, it runs on
// the thread that set the hook, the scanner's, through its message loop:
// tbDirty is that thread's alone.
var (
	tbEvents uintptr
	tbDirty  time.Time // a window came or went: look again a little later
)

func (s *tbScanner) run(got func(tbLayout)) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	coInitializeEx.Call(0, 0) // COINIT_MULTITHREADED: UI Automation's clients' own
	defer coUninitialize.Call()
	tid, _, _ := procCurrentThreadTb.Call()
	s.thread = uint32(tid)
	u := newTbAutomation()
	defer u.close()

	if tbEvents == 0 {
		tbEvents = syscall.NewCallback(func(hook, event, hwnd, object, child, thread, at uintptr) uintptr {
			if object == 0 && child == 0 && hwnd != 0 && tbDirty.IsZero() && tbButtonWindow(hwnd) {
				tbDirty = time.Now()
			}
			return 0
		})
	}
	// Windows shown or hidden anywhere, out of context: through this
	// thread's message loop.
	hook, _, _ := procSetWinEventHook.Call(eventObjectShow, eventObjectHide, 0, tbEvents, 0, 0, wineventOutOfContext|0x0002 /* SKIPOWNPROCESS */)
	defer procUnhookWinEventTb.Call(hook)
	tick, _, _ := procSetTimerTb.Call(0, 0, 400, 0)
	close(s.ready)

	var last tbLayout
	var lastBar tbRect
	var lastTaskbar uintptr
	var lastLook time.Time
	look := func() {
		l := u.scan()
		lastLook = time.Now()
		if l != last {
			last = l
			got(l)
		}
	}
	look()
	var m struct {
		hwnd    uintptr
		message uint32
		wp, lp  uintptr
		time    uint32
		pt      [2]int32
		_       uint32
	}
	for {
		r, _, _ := procGetMessageTb.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		switch {
		case m.message == tbWake:
			look()
		case m.message == 0x0113 /* WM_TIMER */ && m.hwnd == 0:
			// The taskbar moved, came back as explorer restarted, or a
			// window settled in: look again. Else now and then.
			bar, taskbar := tbBar()
			switch {
			case bar != lastBar || taskbar != lastTaskbar:
				lastBar, lastTaskbar = bar, taskbar
				look()
			case !tbDirty.IsZero() && time.Since(tbDirty) > 300*time.Millisecond:
				tbDirty = time.Time{}
				look()
			case time.Since(lastLook) > 10*time.Second:
				look()
			}
		default:
			procDispatchMsgTb.Call(uintptr(unsafe.Pointer(&m)))
		}
	}
	procKillTimerTb.Call(0, tick)
}

// tbButtonWindow reports whether hwnd may have a button on the taskbar: a
// window of its own, neither owned nor a tool window. Menus, tooltips and
// the like come and go all the time, and change nothing there.
func tbButtonWindow(hwnd uintptr) bool {
	if top, _, _ := procGetAncestor.Call(hwnd, 2 /* GA_ROOT */); top != hwnd {
		return false
	}
	if owner, _, _ := procGetWindowTb.Call(hwnd, 4 /* GW_OWNER */); owner != 0 {
		return false
	}
	ex, _, _ := procGetWindowLongPtrTb.Call(hwnd, ^uintptr(19))
	return ex&0x80 == 0 // WS_EX_TOOLWINDOW
}

// tbBar returns the taskbar and its rectangle.
func tbBar() (tbRect, uintptr) {
	h, _, _ := procFindWindowTb.Call(uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Shell_TrayWnd"))), 0)
	var r tbRect
	if h != 0 {
		procGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
	}
	return r, h
}

// tbAutomation asks UI Automation about the taskbar, by vtable.
type tbAutomation struct{ auto, cond, req *tbCom }

// tbCom is a COM object, by its table of methods.
type tbCom struct{ vtable *[128]uintptr }

var (
	clsidCUIAutomation = [16]byte{0xa4, 0xdb, 0x48, 0xff, 0xef, 0x60, 0x01, 0x42, 0xaa, 0x87, 0x54, 0x10, 0x3e, 0xef, 0x59, 0x4e}
	iidIUIAutomation   = [16]byte{0x7d, 0xe5, 0xcb, 0x30, 0xd0, 0xd9, 0x2a, 0x45, 0xab, 0x13, 0x7a, 0xc5, 0xac, 0x48, 0x25, 0xee}
)

// Vtable slots, from UIAutomationClient.h.
const (
	uiaElementFromHandle  = 6  // IUIAutomation
	uiaCreateCacheRequest = 20 // IUIAutomation
	uiaCreateTrueCond     = 21 // IUIAutomation
	uiaCacheAddProperty   = 3  // IUIAutomationCacheRequest
	uiaFindAllBuildCache  = 8  // IUIAutomationElement
	uiaCachedAutomationID = 61 // IUIAutomationElement
	uiaCachedClassName    = 62
	uiaCachedBounds       = 75
	uiaArrayLength        = 3 // IUIAutomationElementArray
	uiaArrayElement       = 4

	uiaBoundsProp       = 30001
	uiaAutomationIDProp = 30011
	uiaClassNameProp    = 30012
	treeScopeDescendant = 4
)

// call calls a method; what the uintptrs in the call point at stays valid
// until it returns.
//
//go:uintptrescapes
func (o *tbCom) call(slot int, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.vtable[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return r
}

func (o *tbCom) release() {
	if o != nil {
		o.call(2)
	}
}

// tbBSTR returns the string of a BSTR, and frees it.
func tbBSTR(p *uint16) string {
	if p == nil {
		return ""
	}
	n := *(*uint32)(unsafe.Add(unsafe.Pointer(p), -4)) / 2
	s := syscall.UTF16ToString(unsafe.Slice(p, n))
	procSysFreeStringTb.Call(uintptr(unsafe.Pointer(p)))
	return s
}

func newTbAutomation() *tbAutomation {
	u := &tbAutomation{}
	if hr, _, _ := coCreateInstance.Call(uintptr(unsafe.Pointer(&clsidCUIAutomation)), 0, 1 /* INPROC */, uintptr(unsafe.Pointer(&iidIUIAutomation)), uintptr(unsafe.Pointer(&u.auto))); hr != 0 {
		u.auto = nil
		return u
	}
	u.auto.call(uiaCreateTrueCond, uintptr(unsafe.Pointer(&u.cond)))
	u.auto.call(uiaCreateCacheRequest, uintptr(unsafe.Pointer(&u.req)))
	if u.req != nil {
		for _, p := range []uintptr{uiaBoundsProp, uiaAutomationIDProp, uiaClassNameProp} {
			u.req.call(uiaCacheAddProperty, p)
		}
	}
	return u
}

func (u *tbAutomation) close() {
	u.req.release()
	u.cond.release()
	u.auto.release()
}

// tbPart is a part of the taskbar UI Automation tells of.
type tbPart struct {
	id, class string
	r         tbRect
}

// scan looks at the taskbar: one question for all its parts, cached.
func (u *tbAutomation) scan() tbLayout {
	bar, taskbar := tbBar()
	l := tbLayout{taskbar: taskbar, bar: bar}
	if taskbar == 0 || u.auto == nil || u.cond == nil || u.req == nil || bar.w() <= bar.h() {
		return l // none, or standing at a side of the screen: not yet
	}
	d, _, _ := procGetDpiForWindowTb.Call(taskbar)
	l.dpi = int(d)
	if l.dpi == 0 {
		l.dpi = 96
	}
	var el *tbCom
	u.auto.call(uiaElementFromHandle, taskbar, uintptr(unsafe.Pointer(&el)))
	if el == nil {
		return l
	}
	defer el.release()
	var arr *tbCom
	el.call(uiaFindAllBuildCache, treeScopeDescendant, uintptr(unsafe.Pointer(u.cond)), uintptr(unsafe.Pointer(u.req)), uintptr(unsafe.Pointer(&arr)))
	if arr == nil {
		return l
	}
	defer arr.release()
	var n int32
	arr.call(uiaArrayLength, uintptr(unsafe.Pointer(&n)))
	parts := make([]tbPart, 0, n)
	for i := int32(0); i < n; i++ {
		var e *tbCom
		arr.call(uiaArrayElement, uintptr(i), uintptr(unsafe.Pointer(&e)))
		if e == nil {
			continue
		}
		var id, cls *uint16
		var r tbRect
		e.call(uiaCachedAutomationID, uintptr(unsafe.Pointer(&id)))
		e.call(uiaCachedClassName, uintptr(unsafe.Pointer(&cls)))
		e.call(uiaCachedBounds, uintptr(unsafe.Pointer(&r)))
		parts = append(parts, tbPart{id: tbBSTR(id), class: tbBSTR(cls), r: r})
		e.release()
	}
	l.left, l.right, l.ok = tbRooms(bar, tbOwn(), tbTray(taskbar), parts, tbPx(8, l.dpi))
	return l
}

// tbRooms finds the free room of a taskbar lying along the screen's edge,
// from its parts: left of the Start button, and after the apps' buttons. Its
// buttons take room (a part whose class says it is a button, the tray's
// icons); what holds them, as the frame, takes none. pad is kept clear by
// them. own is the lyrics' own window, which is in the taskbar's tree
// too, and takes none; tray is the tray's window.
func tbRooms(bar, own, tray tbRect, parts []tbPart, pad int32) (left, right tbRect, ok bool) {
	var start, appsEnd int32 = -1, -1
	var taken []tbRect
	inOwn := func(r tbRect) bool { return r.L >= own.L && r.R <= own.R && r.T >= own.T && r.B <= own.B }
	for _, p := range parts {
		r := p.r
		if r.w() <= 0 || r.h() <= 0 || r.R <= bar.L || r.L >= bar.R || inOwn(r) {
			continue
		}
		button := strings.Contains(p.class, "Button") || p.id == "SystemTrayIcon"
		if !button || strings.HasPrefix(p.class, "MyGo") {
			continue
		}
		taken = append(taken, r)
		switch {
		case p.id == "StartButton":
			start = r.L
			appsEnd = max(appsEnd, r.R)
		case p.id == "SearchButton", p.id == "TaskViewButton", strings.Contains(p.class, "TaskListButton"):
			appsEnd = max(appsEnd, r.R)
		}
	}
	if start < 0 || appsEnd < 0 {
		// Not Windows 11's taskbar (Windows 10's names its parts
		// otherwise): by the tray alone, after whatever small part is
		// before it, the apps' buttons among them.
		if tray.w() <= 0 {
			return left, right, false
		}
		right = tbRect{L: bar.L, T: bar.T, R: tray.L, B: bar.B}
		for _, p := range parts {
			r := p.r
			if r.w() > 0 && r.w() < bar.w()/4 && r.h() > 0 && r.R <= tray.L && !inOwn(r) && !strings.HasPrefix(p.class, "MyGo") {
				right.L = max(right.L, r.R)
			}
		}
		right.L, right.R = right.L+pad, right.R-pad
		if right.w() < 0 {
			right = tbRect{}
		}
		return tbRect{}, right, true
	}
	// From the taskbar's end to the Start button, after whatever is
	// before it (the widgets); from the apps' last button to whatever is
	// after them (the tray, or the widgets of a taskbar aligned left).
	left = tbRect{L: bar.L, T: bar.T, R: start, B: bar.B}
	right = tbRect{L: appsEnd, T: bar.T, R: bar.R, B: bar.B}
	for _, t := range taken {
		if t.R <= start {
			left.L = max(left.L, t.R)
		}
		if t.L >= appsEnd {
			right.R = min(right.R, t.L)
		}
	}
	left.L, left.R = left.L+pad, left.R-pad
	right.L, right.R = right.L+pad, right.R-pad
	if left.w() < 0 {
		left = tbRect{}
	}
	if right.w() < 0 {
		right = tbRect{}
	}
	return left, right, true
}

// tbOwnRect is where the lyrics' window is on the screen, for the scanner
// to leave out of what takes room: set on the main thread, read on the
// scanner's.
var (
	tbOwnMu   sync.Mutex
	tbOwnRect tbRect
)

func tbSetOwn(r tbRect) {
	tbOwnMu.Lock()
	tbOwnRect = r
	tbOwnMu.Unlock()
}

func tbOwn() tbRect {
	tbOwnMu.Lock()
	defer tbOwnMu.Unlock()
	return tbOwnRect
}

// tbTray returns the tray's window rectangle, in the taskbar.
func tbTray(taskbar uintptr) tbRect {
	var r tbRect
	h, _, _ := procFindWindowExTb.Call(taskbar, 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("TrayNotifyWnd"))), 0)
	if h != 0 {
		procGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
	}
	return r
}
