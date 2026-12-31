//go:build !windows

package app

// Only Windows has a taskbar the lyrics can go in (taskbar_host_windows.go).

const tbSupported = false

var tbPointer = func() int32 { return 0 }

type tbScanner struct{}

func startTaskbarScan(func(tbLayout), func()) *tbScanner { return nil }
func (s *tbScanner) wake()                               {}
func (s *tbScanner) stop()                               {}
func tbMove(hwnd, taskbar uintptr, x, y, w, h int32)     {}
func tbClip(uintptr, tbSpan, int32)                      {}
func tbKeepOver(hwnd, taskbar uintptr)                   {}
func tbHostBlocked(uintptr, uintptr, uintptr, bool) bool { return false }
