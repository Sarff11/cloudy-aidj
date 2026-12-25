package app

import (
	"bytes"
	"image"
	"image/png"
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

// dwmRecord stands in for DWM: it notes the bitmaps it is given and each
// invalidation, and refuses bitmaps more than refuseOver pixels across
// (0: none), as DWM refuses ones too large for it.
type dwmRecord struct {
	given       [][2]int
	pixel       [4]byte // the first of the last bitmap
	invalidated int
	refuseOver  int
}

func (d *dwmRecord) install(t *testing.T) {
	set, inv := dwmSetIconicThumbnail, dwmInvalidateIconicBitmaps
	t.Cleanup(func() { dwmSetIconicThumbnail, dwmInvalidateIconicBitmaps = set, inv })
	getObject := gdi32.NewProc("GetObjectW")
	dwmSetIconicThumbnail = func(hwnd, bmp uintptr) bool {
		var bm struct {
			typ, width, height, widthBytes int32
			planes, bitsPixel              uint16
			bits                           *[4]byte
		}
		getObject.Call(bmp, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm)))
		if d.refuseOver > 0 && int(bm.width) > d.refuseOver {
			return false
		}
		d.given, d.pixel = append(d.given, [2]int{int(bm.width), int(bm.height)}), *bm.bits
		return true
	}
	dwmInvalidateIconicBitmaps = func(uintptr) { d.invalidated++ }
}

// redCover is a square cover, as a file.
func redCover(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 600, 600))
	for i := range img.Pix {
		img.Pix[i] = []byte{200, 30, 10, 255}[i%4]
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// thumbWindow makes a window that nothing shows, of the system's class for
// labels, for its messages to be hooked.
func thumbWindow(t *testing.T) uintptr {
	t.Helper()
	class, _ := syscall.UTF16PtrFromString("STATIC")
	hwnd, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 640, 400, 0, 0, 0, 0)
	if hwnd == 0 {
		t.Fatal("no window:", err)
	}
	t.Cleanup(func() { user32.NewProc("DestroyWindow").Call(hwnd) })
	return hwnd
}

// A new cover goes to DWM as it comes, not when DWM asks: the taskbar
// stretched it to the window's wide proportions the first time the pointer
// came after a song changed (#89, #223). Asked through the window, it makes
// one for the room asked for, and the next cover too.
func TestNewCoverGivenAtOnce(t *testing.T) {
	lockThread(t)
	var d dwmRecord
	d.install(t)
	hwnd := thumbWindow(t)
	send := user32.NewProc("SendMessageW")
	var c coverThumb
	c.set(hwnd, thumbImage(redCover(t)))
	if len(d.given) != 1 || d.given[0] != [2]int{101, 101} || d.invalidated != 0 {
		t.Fatalf("given %v, invalidated %d: want one 101×101 for the first room", d.given, d.invalidated)
	}
	if d.pixel != [4]byte{10, 30, 200, 255} {
		t.Errorf("first pixel %d, want BGRA 10 30 200 255", d.pixel)
	}
	send.Call(hwnd, wmDwmSendIconicThumbnail, 0, 300<<16|160)
	ready := c.ready
	send.Call(hwnd, wmDwmSendIconicThumbnail, 0, 300<<16|160)
	if c.ready != ready || ready == nil {
		t.Error("asked again for the same room, the thumbnail was made again")
	}
	c.set(hwnd, thumbImage(redCover(t)))
	if len(d.given) != 4 || d.given[1] != d.given[3] || d.given[1][0] != d.given[1][1] || d.invalidated != 0 {
		t.Fatalf("given %v, invalidated %d: want three more of one square size", d.given, d.invalidated)
	}
}

// Without a cover the window answers for itself again, its other messages
// always reach it, and once it is gone nothing is kept of it.
func TestCoverThumbLeavesTheWindowAlone(t *testing.T) {
	lockThread(t)
	var d dwmRecord
	d.install(t)
	hwnd := thumbWindow(t)
	setText, send := user32.NewProc("SetWindowTextW"), user32.NewProc("SendMessageW")
	var c coverThumb
	c.set(hwnd, thumbImage(redCover(t)))
	title, _ := syscall.UTF16PtrFromString("歌名")
	setText.Call(hwnd, uintptr(unsafe.Pointer(title)))
	if n, _, _ := procWindowTitleLength.Call(hwnd); n != 2 {
		t.Errorf("the title is %d long, want 2: messages don't reach the window", n)
	}
	c.set(hwnd, nil)
	given := len(d.given)
	send.Call(hwnd, wmDwmSendIconicThumbnail, 0, 300<<16|160)
	if len(d.given) != given {
		t.Error("the cover was given after it was taken off")
	}
	user32.NewProc("DestroyWindow").Call(hwnd)
	if thumbHooks[hwnd] != nil || c.hwnd != 0 {
		t.Error("the window is gone and still hooked")
	}
}

// A size DWM refuses is made smaller until it takes one; when it takes none,
// it is left to ask.
func TestCoverRefusedSmaller(t *testing.T) {
	lockThread(t)
	d := dwmRecord{refuseOver: 80}
	d.install(t)
	var c coverThumb
	c.set(thumbWindow(t), thumbImage(redCover(t)))
	if len(d.given) != 1 || d.given[0][0] > 80 || d.invalidated != 0 {
		t.Fatalf("given %v, invalidated %d", d.given, d.invalidated)
	}
	d = dwmRecord{refuseOver: 10}
	c = coverThumb{}
	c.set(thumbWindow(t), thumbImage(redCover(t)))
	if len(d.given) != 0 || d.invalidated != 1 {
		t.Fatalf("given %v, invalidated %d: want none given, invalidated once", d.given, d.invalidated)
	}
}

// The room a thumbnail is made in is one pixel less high than DWM asks for,
// and no more than thumbMaxArea: Windows 11 24H2 refused the sizes it asked
// for (#52). A cover keeps its proportions in it.
func TestThumbRoomWithinWhatDWMTakes(t *testing.T) {
	for _, c := range []struct{ w, h, ww, wh int }{
		{200, 102, 200, 101},
		{400, 203, 200, 101},
		{100, 50, 100, 49},
	} {
		if w, h := thumbRoom(c.w, c.h); w != c.ww || h != c.wh {
			t.Errorf("room %d×%d: %d×%d, want %d×%d", c.w, c.h, w, h, c.ww, c.wh)
		}
	}
	for _, c := range []struct{ w, h, mw, mh, ww, wh int }{
		{600, 600, 200, 120, 120, 120}, // a square cover in a wide space
		{800, 400, 200, 200, 200, 100},
		{400, 800, 200, 200, 100, 200},
		{10, 10, 0, 100, 0, 0},
	} {
		if w, h := fitThumb(c.w, c.h, c.mw, c.mh); w != c.ww || h != c.wh {
			t.Errorf("fitThumb(%d, %d, %d, %d) = %d×%d, want %d×%d", c.w, c.h, c.mw, c.mh, w, h, c.ww, c.wh)
		}
	}
}

// lockThread keeps the test on the thread its windows belong to.
func lockThread(t *testing.T) {
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
}
