//go:build !windows

package app

// Only Windows has a taskbar the lyrics can go in (taskbar_host_windows.go).

const tbSupported = false

var tbPointer = func() int32 { return 0 }

type tbScanner struct{}

func startTaskbarScan(func(tbLayout)) *tbScanner { return nil }
func (s *tbScanner) wake()                       {}
func (s *tbScanner) stop()                       {}
func tbAttach(hwnd, taskbar uintptr) bool        { return false }
func tbParent(uintptr) uintptr                   { return 0 }
func tbMove(hwnd uintptr, x, y, w, h int32)      {}
func tbClip(uintptr, tbSpan, int32)              {}
