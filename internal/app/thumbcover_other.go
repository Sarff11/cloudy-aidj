//go:build !windows

package app

import "image"

// Only Windows shows a cover as a window's thumbnail (thumbcover_windows.go).

type coverThumb struct{}

func (*coverThumb) set(hwnd uintptr, img image.Image) {}

func thumbImage(cover []byte) image.Image { return nil }
