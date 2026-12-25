package app

import (
	"bytes"
	"image"
	"math"
	"syscall"
	"unsafe"

	xdraw "golang.org/x/image/draw"
)

// A cover as a window's taskbar thumbnail in place of the window, as media
// players show it. DWM asks for it with WM_DWMSENDICONICTHUMBNAIL, giving
// the largest size it takes, and the window answers with a bitmap that fits.
// The messages come to the window's procedure, which is the framework's: one
// of ours goes before it, once the window has shown a cover.
//
// DWM gets each new cover as it comes rather than as it asks (#89, #223).
// The taskbar lays its thumbnail out with the bitmap DWM holds as the
// pointer comes over the button. Without one, it asks the window and waits
// only for an answer given at once: answered even 30 ms later, it lays the
// thumbnail out at the window's wide proportions and stretches the square
// cover into them, until the next time the pointer comes. A window busy with
// frames on the thread the request comes to answers later than that.

const (
	wmNCDestroy                      = 0x0082
	wmDwmSendIconicThumbnail         = 0x0323
	wmDwmSendIconicLivePreviewBitmap = 0x0326

	dwmwaForceIconicRepresentation = 7
	dwmwaExtendedFrameBounds       = 9
	dwmwaHasIconicBitmap           = 10
)

var (
	procCallWindowProcThumb  = user32.NewProc("CallWindowProcW")
	procDefWindowProcThumb   = user32.NewProc("DefWindowProcW")
	procPrintWindowThumb     = user32.NewProc("PrintWindow")
	procDwmSetIconicThumb    = dwmapi.NewProc("DwmSetIconicThumbnail")
	procDwmInvalidateIconic  = dwmapi.NewProc("DwmInvalidateIconicBitmaps")
	procDwmSetIconicLivePeek = dwmapi.NewProc("DwmSetIconicLivePreviewBitmap")
)

// dwmSetIconicThumbnail and dwmInvalidateIconicBitmaps call DWM; tests put
// their own in to see what it is given.
var (
	dwmSetIconicThumbnail = func(hwnd, bmp uintptr) bool {
		hr, _, _ := procDwmSetIconicThumb.Call(hwnd, bmp, 0)
		return int32(hr) >= 0
	}
	dwmInvalidateIconicBitmaps = func(hwnd uintptr) { procDwmInvalidateIconic.Call(hwnd) }
)

// coverThumb is the thumbnail of one window. It is used on the main thread,
// as the window's messages are.
type coverThumb struct {
	hwnd uintptr
	next uintptr // the procedure ours goes before, 0 until it does
	img  image.Image
	// room is what DWM last asked a thumbnail to fit in, zero before it
	// asks, and ready the thumbnail it last took, given again at once.
	room  [2]int
	ready *thumbPixels
}

// thumbHooks are the windows whose messages come through thumbProc, which
// is made once: Windows never gives a callback back.
var (
	thumbHooks = map[uintptr]*coverThumb{}
	thumbProc  uintptr
)

// set shows img, as thumbImage makes it, as the thumbnail of the window
// hwnd, and with nil the window again.
func (c *coverThumb) set(hwnd uintptr, img image.Image) {
	if hwnd == 0 || procDwmSetIconicThumb.Find() != nil {
		return
	}
	had := c.img != nil
	c.hwnd, c.img, c.ready = hwnd, img, nil
	if img != nil && c.next == 0 && !c.hook() {
		c.img = nil // DWM would ask and hear nothing
		return
	}
	if (img != nil) != had {
		var on uint32
		if img != nil {
			on = 1
		}
		for _, attr := range []uintptr{dwmwaForceIconicRepresentation, dwmwaHasIconicBitmap} {
			procDwmSetWindowAttrFly.Call(hwnd, attr, uintptr(unsafe.Pointer(&on)), 4)
		}
	}
	if img != nil {
		c.push()
	}
}

// thumbKept is how many pixels wide or high the cover kept for thumbnails
// is at most: twice what the largest shows (thumbMaxArea), which scale from
// it as they do from the picture, of 2000 pixels and more, whose pixels
// would take megabytes for as long as the song plays.
const thumbKept = 400

// thumbImage decodes cover, a picture's file, to make thumbnails of; nil
// where it doesn't decode. It takes tens of milliseconds, and is called off
// the main thread.
func thumbImage(cover []byte) image.Image {
	img, _, err := image.Decode(bytes.NewReader(cover))
	if err != nil || img.Bounds().Empty() {
		return nil
	}
	b := img.Bounds()
	if b.Dx() <= thumbKept && b.Dy() <= thumbKept {
		return img
	}
	w, h := fitThumb(b.Dx(), b.Dy(), thumbKept, thumbKept)
	small := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(small, small.Bounds(), img, b, xdraw.Src, nil)
	return small
}

// hook puts thumbProc before the window's procedure.
func (c *coverThumb) hook() bool {
	if thumbProc == 0 {
		thumbProc = syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
			c := thumbHooks[hwnd]
			if c == nil {
				r, _, _ := procDefWindowProcThumb.Call(hwnd, msg, wp, lp)
				return r
			}
			return c.message(msg, wp, lp)
		})
	}
	thumbHooks[c.hwnd] = c
	c.next, _, _ = procSetWindowLongPtrTb.Call(c.hwnd, gwlpWndProc, thumbProc)
	if c.next == 0 {
		delete(thumbHooks, c.hwnd)
	}
	return c.next != 0
}

// gwlpWndProc is GWLP_WNDPROC, -4.
const gwlpWndProc = ^uintptr(3)

// message answers what DWM asks, and leaves the rest to the window.
func (c *coverThumb) message(msg, wp, lp uintptr) uintptr {
	hwnd, next := c.hwnd, c.next
	switch {
	case msg == wmDwmSendIconicThumbnail && c.img != nil:
		// The largest width is in the high word, the height in the low one.
		c.room = [2]int{int(lp >> 16 & 0xffff), int(lp & 0xffff)}
		c.give(c.room)
		return 0
	case msg == wmDwmSendIconicLivePreviewBitmap && c.img != nil:
		c.peek()
		return 0
	case msg == wmNCDestroy:
		// The window's last message: another may get its handle.
		delete(thumbHooks, hwnd)
		procSetWindowLongPtrTb.Call(hwnd, gwlpWndProc, next)
		*c = coverThumb{}
	}
	r, _, _ := procCallWindowProcThumb.Call(next, hwnd, msg, wp, lp)
	return r
}

// thumbFirstRoom is the room a thumbnail is made for before DWM has asked
// for one: the smallest it has been seen to ask for (200×102 at 175% on
// Windows 11 24H2, #52), which it takes everywhere. A larger room makes no
// larger cover, held to thumbMaxArea.
var thumbFirstRoom = [2]int{200, 102}

// push gives DWM the cover before the pointer next comes, made for the room
// it last asked for, else the first room. Only when it takes none is it left
// to ask.
func (c *coverThumb) push() {
	room := c.room
	if room == ([2]int{}) {
		room = thumbFirstRoom
	}
	if !c.give(room) {
		dwmInvalidateIconicBitmaps(c.hwnd)
	}
}

// give gives DWM the thumbnail made for the room it asks for, reporting
// whether it took one: the one made for it already if there is, as DWM waits
// for no slower answer.
func (c *coverThumb) give(room [2]int) bool {
	if r := c.ready; r != nil && r.room == room && r.give(c.hwnd) {
		return true
	}
	c.ready = nil
	maxW, maxH := thumbRoom(room[0], room[1])
	// Windows 11 24H2 refuses some sizes within the room it asks for, and
	// shows the app's icon instead (#52): smaller again until it takes one.
	for _, k := range []float64{1, 0.7, 0.5} {
		p := scaleThumb(c.img, int(float64(maxW)*k), int(float64(maxH)*k))
		if p == nil {
			return false
		}
		if p.give(c.hwnd) {
			p.room, c.ready = room, p
			return true
		}
	}
	return false
}

// peek gives DWM what Aero Peek shows as the pointer rests on the thumbnail,
// which it asks of a window with a thumbnail of its own, and shows a blank
// screen and a spinner without: the window as it is, which PrintWindow draws
// with what DirectComposition shows. A minimized window has nothing to show,
// and gives an empty bitmap.
func (c *coverThumb) peek() {
	var r tbRect
	procGetWindowRect.Call(c.hwnd, uintptr(unsafe.Pointer(&r)))
	w, h := int(r.w()), int(r.h())
	iconic, _, _ := procIsIconicDesk.Call(c.hwnd)
	shown := iconic == 0 && w > 0 && h > 0
	if !shown {
		w, h = 1, 1
	}
	bmp, px := newDIB(w, h)
	if bmp == 0 {
		return
	}
	defer procDeleteObject.Call(bmp)
	if shown {
		dc, _, _ := procCreateCompatibleDC.Call(0)
		old, _, _ := procSelectObject.Call(dc, bmp)
		const pwRenderFullContent = 2
		procPrintWindowThumb.Call(c.hwnd, dc, pwRenderFullContent)
		procSelectObject.Call(dc, old)
		procDeleteDC.Call(dc)
		// GDI leaves alpha 0, which DWM would show as nothing: the visible
		// frame is opaque, the invisible resize border around it clear.
		var f tbRect
		if hr, _, _ := procDwmGetWindowAttrTray.Call(c.hwnd, dwmwaExtendedFrameBounds, uintptr(unsafe.Pointer(&f)), unsafe.Sizeof(f)); int32(hr) < 0 {
			f = r
		}
		frame := image.Rect(int(f.L-r.L), int(f.T-r.T), int(f.R-r.L), int(f.B-r.T))
		for y := range h {
			for x := range w {
				p := px[(y*w+x)*4:][:4]
				if (image.Point{X: x, Y: y}).In(frame) {
					p[3] = 255
				} else {
					clear(p)
				}
			}
		}
	}
	procDwmSetIconicLivePeek.Call(c.hwnd, bmp, 0, 0)
}

// thumbMaxArea is the most pixels a thumbnail has: Windows 11 24H2's DWM
// refuses larger ones at some display scales (175%: 200×200 fails, 142×142
// and 200×101 go), within the room it asks for.
const thumbMaxArea = 200 * 101

// thumbRoom is the room a thumbnail is made to fit in when DWM asks for
// maxW×maxH: one pixel less high, as 24H2 takes the height it asks for as a
// bound not reached (200×102 asked, 200×102 refused, 200×101 taken), and no
// more than thumbMaxArea, the proportions kept.
func thumbRoom(maxW, maxH int) (int, int) {
	maxH--
	if maxW <= 0 || maxH <= 0 {
		return 0, 0
	}
	if area := maxW * maxH; area > thumbMaxArea {
		k := math.Sqrt(float64(thumbMaxArea) / float64(area))
		maxW, maxH = int(float64(maxW)*k), int(float64(maxH)*k)
	}
	return maxW, maxH
}

// thumbPixels is a cover scaled for the room DWM asked for, room: w×h pixels
// of premultiplied BGRA, top down, as DWM takes them.
type thumbPixels struct {
	room [2]int
	w, h int
	pix  []byte
}

// scaleThumb scales img to fit maxW×maxH, keeping its proportions; nil when
// nothing fits.
func scaleThumb(img image.Image, maxW, maxH int) *thumbPixels {
	w, h := fitThumb(img.Bounds().Dx(), img.Bounds().Dy(), maxW, maxH)
	if w <= 0 || h <= 0 {
		return nil
	}
	rgba := image.NewRGBA(image.Rect(0, 0, w, h)) // premultiplied
	xdraw.CatmullRom.Scale(rgba, rgba.Bounds(), img, img.Bounds(), xdraw.Src, nil)
	pix := rgba.Pix
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+2] = pix[i+2], pix[i]
	}
	return &thumbPixels{w: w, h: h, pix: pix}
}

// give gives DWM p as hwnd's thumbnail, reporting whether it took it.
func (p *thumbPixels) give(hwnd uintptr) bool {
	bmp, px := newDIB(p.w, p.h)
	if bmp == 0 {
		return false
	}
	defer procDeleteObject.Call(bmp)
	copy(px, p.pix)
	return dwmSetIconicThumbnail(hwnd, bmp)
}

// newDIB makes a bitmap of w×h pixels of 32 bits, top down, and returns it
// with its pixels, which are its own memory; 0 when none is made.
func newDIB(w, h int) (bmp uintptr, px []byte) {
	hdr := struct {
		size                 uint32
		width, height        int32
		planes, bitCount     uint16
		compression, sizeImg uint32
		xppm, yppm           int32
		clrUsed, clrImp      uint32
	}{width: int32(w), height: -int32(h), planes: 1, bitCount: 32}
	hdr.size = uint32(unsafe.Sizeof(hdr))
	var bits unsafe.Pointer
	bmp, _, _ = procCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&hdr)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return 0, nil
	}
	return bmp, unsafe.Slice((*byte)(bits), w*h*4)
}

// fitThumb is the largest size of w×h's proportions within maxW×maxH.
func fitThumb(w, h, maxW, maxH int) (int, int) {
	if w <= 0 || h <= 0 || maxW <= 0 || maxH <= 0 {
		return 0, 0
	}
	if w*maxH > h*maxW { // wider than the space: as wide as it
		return maxW, max(h*maxW/w, 1)
	}
	return max(w*maxH/h, 1), maxH
}
