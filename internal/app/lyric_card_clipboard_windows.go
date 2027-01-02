//go:build windows

package app

import (
	"bytes"
	"fmt"
	"image/png"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	lyricCardCFDIB        = 8
	lyricCardGMEMMoveable = 0x0002
)

var (
	lyricCardUser32   = windows.NewLazySystemDLL("user32.dll")
	lyricCardKernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procLyricCardOpenClipboard    = lyricCardUser32.NewProc("OpenClipboard")
	procLyricCardEmptyClipboard   = lyricCardUser32.NewProc("EmptyClipboard")
	procLyricCardSetClipboardData = lyricCardUser32.NewProc("SetClipboardData")
	procLyricCardCloseClipboard   = lyricCardUser32.NewProc("CloseClipboard")

	procLyricCardGlobalAlloc   = lyricCardKernel32.NewProc("GlobalAlloc")
	procLyricCardGlobalLock    = lyricCardKernel32.NewProc("GlobalLock")
	procLyricCardGlobalUnlock  = lyricCardKernel32.NewProc("GlobalUnlock")
	procLyricCardGlobalFree    = lyricCardKernel32.NewProc("GlobalFree")
	procLyricCardRtlMoveMemory = lyricCardKernel32.NewProc("RtlMoveMemory")
)

func copyLyricCardImage(pngBytes []byte) error {
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return fmt.Errorf("解析图片失败：%w", err)
	}
	dib, err := encodeLyricCardDIB(img)
	if err != nil {
		return err
	}

	var opened uintptr
	var openErr error
	for range 5 {
		opened, _, openErr = procLyricCardOpenClipboard.Call(0)
		if opened != 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if opened == 0 {
		return fmt.Errorf("无法打开剪贴板：%v", openErr)
	}
	defer procLyricCardCloseClipboard.Call()

	if r, _, err := procLyricCardEmptyClipboard.Call(); r == 0 {
		return fmt.Errorf("无法清空剪贴板：%v", err)
	}

	hMem, _, err := procLyricCardGlobalAlloc.Call(lyricCardGMEMMoveable, uintptr(len(dib)))
	if hMem == 0 {
		return fmt.Errorf("分配剪贴板内存失败：%v", err)
	}
	// Release hMem on any error before SetClipboardData assumes ownership.
	transferred := false
	defer func() {
		if !transferred {
			procLyricCardGlobalFree.Call(hMem)
		}
	}()

	ptr, _, err := procLyricCardGlobalLock.Call(hMem)
	if ptr == 0 {
		return fmt.Errorf("锁定剪贴板内存失败：%v", err)
	}
	procLyricCardRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&dib[0])), uintptr(len(dib)))
	runtime.KeepAlive(dib)
	procLyricCardGlobalUnlock.Call(hMem)

	if r, _, err := procLyricCardSetClipboardData.Call(lyricCardCFDIB, hMem); r == 0 {
		return fmt.Errorf("写入剪贴板图片失败：%v", err)
	}
	transferred = true
	return nil
}
