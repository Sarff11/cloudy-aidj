//go:build !windows

package app

// flatMaterialOf is Windows' alone.
func flatMaterialOf(uintptr) flatMaterial { return flatMaterial{} }

func displayOf(uintptr) uintptr { return 0 }
