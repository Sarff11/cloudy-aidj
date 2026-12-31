package app

import (
	"os"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// The taskbar lyrics' window floats directly over the taskbar's free room
// (#377): an unactivated topmost tool flyout positioned in screen coordinates,
// clipped by its window region to the lyrics alone, and kept right above
// Shell_TrayWnd (below Start, previews and popups). Keeping it top-level rather
// than calling SetParent into Shell_TrayWnd avoids Win32's implicit
// AttachThreadInput between Cloudy's main UI thread and explorer.exe's taskbar
// thread, which otherwise interferes with clicking Cloudy's own taskbar button.
//
// Where it has room is UI Automation's to tell: the Start button, the apps'
// buttons, the widgets and the tray icons, each with its rectangle. That is
// asked on a thread of its own, never the main one. An answer costs explorer
// some 60 ms, so it is asked again only as a window comes or goes (an app's
// button with it), as the taskbar moves or resizes, and every 10 s besides.

const tbSupported = true

var (
	procGetWindowLongPtrTb = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrTb = user32.NewProc("SetWindowLongPtrW")
	procSetWindowPosTb     = user32.NewProc("SetWindowPos")
	procSetWindowRgnTb     = user32.NewProc("SetWindowRgn")
	procCreateRectRgnTb    = syscall.NewLazyDLL("gdi32.dll").NewProc("CreateRectRgn")
	procGetShellWindowTb   = user32.NewProc("GetShellWindow")
	procFindWindowExTb     = user32.NewProc("FindWindowExW")
	procGetDpiForWindowTb  = user32.NewProc("GetDpiForWindow")
	procGetWindowTb        = user32.NewProc("GetWindow")
	procPostThreadMsgTb    = user32.NewProc("PostThreadMessageW")
	procGetMessageTb       = user32.NewProc("GetMessageW")
	procSetTimerTb         = user32.NewProc("SetTimer")
	procKillTimerTb        = user32.NewProc("KillTimer")
	procUnhookWinEventTb   = user32.NewProc("UnhookWinEvent")
	procCurrentThreadTb    = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId")
	procDispatchMsgTb      = user32.NewProc("DispatchMessageW")
	procWindowProcessTb    = user32.NewProc("GetWindowThreadProcessId")
	procSysFreeStringTb    = syscall.NewLazyDLL("oleaut32.dll").NewProc("SysFreeString")
)

// tbInsertAboveTaskbar returns the HWND to insert the lyrics' window after so
// it sits directly above taskbar while staying below Start, taskbar previews
// and tray popups.
func tbInsertAboveTaskbar(hwnd, taskbar uintptr) uintptr {
	const (
		gwHwndPrev  = 3
		hwndTopmost = ^uintptr(0)
		gwlExStyle  = ^uintptr(19)
		wsExTopmost = 0x00000008
	)
	if taskbar == 0 {
		return hwndTopmost
	}
	after, _, _ := procGetWindowTb.Call(taskbar, gwHwndPrev)
	if after == 0 || after == hwnd {
		return hwndTopmost
	}
	if ex, _, _ := procGetWindowLongPtrTb.Call(after, gwlExStyle); ex&wsExTopmost == 0 {
		return hwndTopmost
	}
	return after
}

// tbMove puts the floating lyrics window hwnd over the taskbar at screen
// coordinates (x, y, w, h), right above taskbar without taking activation.
func tbMove(hwnd, taskbar uintptr, x, y, w, h int32) {
	if hwnd == 0 {
		return
	}
	const (
		gwHwndPrev       = 3
		swpNoZOrder      = 0x0004
		swpNoActivate    = 0x0010
		swpNoOwnerZOrder = 0x0200
	)
	flags := uintptr(swpNoActivate | swpNoOwnerZOrder)
	var after uintptr
	if prev, _, _ := procGetWindowTb.Call(taskbar, gwHwndPrev); taskbar != 0 && prev == hwnd {
		flags |= swpNoZOrder
	} else {
		after = tbInsertAboveTaskbar(hwnd, taskbar)
	}
	procSetWindowPosTb.Call(hwnd, after, uintptr(x), uintptr(y), uintptr(w), uintptr(h), flags)
}

// tbKeepOver places hwnd back right above taskbar whenever the taskbar rose
// above it (e.g. clicked, Start opened, or a taskbar styling tool reordered
// it), while staying below popups and thumbnail previews above the taskbar.
func tbKeepOver(hwnd, taskbar uintptr) {
	if hwnd == 0 || taskbar == 0 || !windowAbove(taskbar, hwnd) {
		return
	}
	const (
		swpNoSize        = 0x0001
		swpNoMove        = 0x0002
		swpNoActivate    = 0x0010
		swpNoOwnerZOrder = 0x0200
	)
	after := tbInsertAboveTaskbar(hwnd, taskbar)
	procSetWindowPosTb.Call(hwnd, after, 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoActivate|swpNoOwnerZOrder)
}

// tbHostBlocked reports whether the floating taskbar lyrics must stay hidden:
// when the taskbar is missing, hidden, cloaked, auto-hidden off-screen, or
// covered by a full-screen window on the same monitor.
func tbHostBlocked(taskbar, hwnd, mainHwnd uintptr, mainFullScreen bool) bool {
	if taskbar == 0 {
		return true
	}
	if v, _, _ := procIsWindowVisible.Call(taskbar); v == 0 {
		return true
	}
	var cloaked uint32
	if r, _, _ := procDwmGetWindowAttrTray.Call(taskbar, 14 /* DWMWA_CLOAKED */, uintptr(unsafe.Pointer(&cloaked)), 4); r == 0 && cloaked != 0 {
		return true
	}
	var bar tbRect
	if ok, _, _ := procGetWindowRect.Call(taskbar, uintptr(unsafe.Pointer(&bar))); ok == 0 {
		return true
	}
	mon, _, _ := procMonitorFromWindowDesk.Call(taskbar, 2 /* nearest */)
	var mi struct {
		size          uint32
		monitor, work trayRect
		flags         uint32
	}
	mi.size = uint32(unsafe.Sizeof(mi))
	if r, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r != 0 {
		monRect := tbRect{L: mi.monitor.left, T: mi.monitor.top, R: mi.monitor.right, B: mi.monitor.bottom}
		if !tbBarOnScreen(bar, monRect) {
			return true
		}
	}
	if mainFullScreen && mainHwnd != 0 && ownFullscreenInFront(mainHwnd, taskbar) {
		return true
	}
	if fullscreenInFront(taskbar) {
		return true
	}
	// Borderless full-screen windows (e.g. browser F11 video or borderless games)
	// may not always flip SHQueryUserNotificationState, but they cover the
	// monitor while sitting above Shell_TrayWnd.
	if fg, _, _ := procGetForegroundWnd.Call(); fg != 0 && fg != taskbar && fg != hwnd {
		var buf [64]uint16
		procGetClassNameW.Call(fg, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if !shellWindowClass(syscall.UTF16ToString(buf[:])) {
			if v, _, _ := procIsWindowVisible.Call(fg); v != 0 {
				if ic, _, _ := procIsIconicDesk.Call(fg); ic == 0 {
					var fr trayRect
					if ok, _, _ := procGetWindowRect.Call(fg, uintptr(unsafe.Pointer(&fr))); ok != 0 {
						fgMon, _, _ := procMonitorFromWindowDesk.Call(fg, 2 /* nearest */)
						if fgMon == mon && coversMonitor(fr, mi.monitor) && windowAbove(fg, taskbar) {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

// tbClip has the window hwnd, h high, show and take the mouse in v alone.
func tbClip(hwnd uintptr, v tbSpan, h int32) {
	if rgn, _, _ := procCreateRectRgnTb.Call(uintptr(v.L), 0, uintptr(v.R), uintptr(h)); rgn != 0 {
		procSetWindowRgnTb.Call(hwnd, rgn, 1) // the window's from here on
	}
}

// tbPointer is where the pointer is along the screen, in pixels; tests move it.
var tbPointer = func() int32 { return cursorPos().x }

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

func startTaskbarScan(got func(tbLayout), onSync func()) *tbScanner {
	s := &tbScanner{ready: make(chan struct{})}
	go s.run(got, onSync)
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
// tbDirty and tbSyncFn are that thread's alone.
var (
	tbEvents uintptr
	tbDirty  time.Time // a window came or went: look again a little later
	tbSyncFn func()    // notifies the main thread to sync visibility & Z-order
)

func (s *tbScanner) run(got func(tbLayout), onSync func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	coInitializeEx.Call(0, 0) // COINIT_MULTITHREADED: UI Automation's clients' own
	defer coUninitialize.Call()
	tid, _, _ := procCurrentThreadTb.Call()
	s.thread = uint32(tid)
	u := newTbAutomation()
	defer u.close()

	tbSyncFn = onSync
	defer func() { tbSyncFn = nil }()

	const (
		eventSystemCaptureStart = 0x0008
		eventSystemCaptureEnd   = 0x0009
		wineventSkipOwn         = 0x0002
	)
	if tbEvents == 0 {
		tbEvents = syscall.NewCallback(func(hook, event, hwnd, object, child, thread, at uintptr) uintptr {
			switch uint32(event) {
			case eventSystemForeground, eventSystemCaptureStart, eventSystemCaptureEnd:
				if tbSyncFn != nil {
					tbSyncFn()
				}
			case eventObjectShow, eventObjectHide:
				if object == 0 && child == 0 && hwnd != 0 && tbButtonWindow(hwnd) {
					if tbDirty.IsZero() {
						tbDirty = time.Now()
					}
					if tbSyncFn != nil {
						tbSyncFn()
					}
				}
			}
			return 0
		})
	}
	// Windows shown/hidden, foreground switches, and taskbar clicks/captures:
	// out of context, delivered through this thread's message loop.
	hookObj, _, _ := procSetWinEventHook.Call(eventObjectShow, eventObjectHide, 0, tbEvents, 0, 0, wineventOutOfContext|wineventSkipOwn)
	defer procUnhookWinEventTb.Call(hookObj)
	hookFg, _, _ := procSetWinEventHook.Call(eventSystemForeground, eventSystemForeground, 0, tbEvents, 0, 0, wineventOutOfContext|wineventSkipOwn)
	defer procUnhookWinEventTb.Call(hookFg)
	hookCap, _, _ := procSetWinEventHook.Call(eventSystemCaptureStart, eventSystemCaptureEnd, 0, tbEvents, 0, 0, wineventOutOfContext|wineventSkipOwn)
	defer procUnhookWinEventTb.Call(hookCap)
	tick, _, _ := procSetTimerTb.Call(0, 0, 120, 0)
	close(s.ready)

	var last tbLayout
	var lastBar tbRect
	var lastTaskbar uintptr
	var lastLook time.Time
	var miss int
	look := func() {
		l := u.scan()
		lastLook = time.Now()
		// Ignore a transient incomplete UIA scan on the same unchanged taskbar
		// (e.g. Windows 11's XAML taskbar mid-update) and retry shortly instead
		// of clearing or flipping the lyrics' side.
		if last.ok && l.taskbar != 0 && l.taskbar == last.taskbar && l.bar == last.bar && (!l.ok || last.xaml && !l.xaml) {
			miss++
			if miss < 3 {
				if tbDirty.IsZero() {
					tbDirty = time.Now()
				}
				return
			}
		} else {
			miss = 0
		}
		if !l.same(last) {
			last = l
			got(l)
		}
	}
	look()
	lastBar, lastTaskbar = last.bar, last.taskbar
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
			// window settled in: look again. Else keep Z-order / fullscreen
			// visibility synced cheaply, and rescan UIA every 10 s.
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
			if onSync != nil {
				onSync()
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

// tbProcess is the process of the window hwnd.
func tbProcess(hwnd uintptr) (pid uint32) {
	procWindowProcessTb.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

// tbBar returns the taskbar and its rectangle: the shell's own. Other apps
// have hidden windows of its class, to hear what is told to the tray, and
// theirs may be found first.
func tbBar() (tbRect, uintptr) {
	desktop, _, _ := procGetShellWindowTb.Call()
	shell := tbProcess(desktop)
	var h uintptr
	for range 16 {
		h, _, _ = procFindWindowExTb.Call(0, h, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Shell_TrayWnd"))), 0)
		if h == 0 || tbProcess(h) == shell {
			break
		}
	}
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
	uiaCachedProcessID    = 52 // IUIAutomationElement
	uiaCachedAutomationID = 61
	uiaCachedClassName    = 62
	uiaCachedBounds       = 75
	uiaArrayLength        = 3 // IUIAutomationElementArray
	uiaArrayElement       = 4

	uiaBoundsProp       = 30001
	uiaProcessIDProp    = 30002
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
		for _, p := range []uintptr{uiaBoundsProp, uiaProcessIDProp, uiaAutomationIDProp, uiaClassNameProp} {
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
	parts, self := make([]tbPart, 0, n), int32(os.Getpid())
	for i := int32(0); i < n; i++ {
		var e *tbCom
		arr.call(uiaArrayElement, uintptr(i), uintptr(unsafe.Pointer(&e)))
		if e == nil {
			continue
		}
		var id, cls *uint16
		var pid int32
		var r tbRect
		e.call(uiaCachedProcessID, uintptr(unsafe.Pointer(&pid)))
		e.call(uiaCachedAutomationID, uintptr(unsafe.Pointer(&id)))
		e.call(uiaCachedClassName, uintptr(unsafe.Pointer(&cls)))
		e.call(uiaCachedBounds, uintptr(unsafe.Pointer(&r)))
		parts = append(parts, tbPart{id: tbBSTR(id), class: tbBSTR(cls), r: r, own: pid == self})
		e.release()
	}
	l.xaml = tbHasXamlHost(taskbar)
	l.find(tbTray(taskbar), parts, tbOthers(taskbar))
	return l
}

// tbHasXamlHost reports whether taskbar hosts a visible Windows 11 XAML
// taskbar bridge window.
func tbHasXamlHost(taskbar uintptr) bool {
	h, _, _ := procFindWindowExTb.Call(taskbar, 0, uintptr(unsafe.Pointer(syscall.StringToUTF16Ptr("Windows.UI.Composition.DesktopWindowContentBridge"))), 0)
	if h == 0 {
		return false
	}
	v, _, _ := procIsWindowVisible.Call(h)
	return v != 0
}

// tbOthers returns where other apps have put windows of their own in the
// taskbar, as a battery's or a network monitor's: UI Automation tells of them
// by names of their own, or not at all.
func tbOthers(taskbar uintptr) []tbRect {
	shell, own := tbProcess(taskbar), uint32(os.Getpid())
	var out []tbRect
	var after uintptr
	for range 64 {
		after, _, _ = procFindWindowExTb.Call(taskbar, after, 0, 0)
		if after == 0 {
			break
		}
		if pid := tbProcess(after); pid == shell || pid == own || pid == 0 {
			continue
		}
		if v, _, _ := procIsWindowVisible.Call(after); v == 0 {
			continue
		}
		var r tbRect
		if ok, _, _ := procGetWindowRect.Call(after, uintptr(unsafe.Pointer(&r))); ok != 0 {
			out = append(out, r)
		}
	}
	return out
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
