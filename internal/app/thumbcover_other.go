//go:build !windows

package app

// Only Windows shows a cover as a window's thumbnail (thumbcover_windows.go).

type coverThumb struct{}

func (*coverThumb) set(hwnd uintptr, cover []byte) {}
