//go:build darwin

package ui

import (
	"errors"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/legacy/internal/gpu/metal"
)

func newGPURenderer(n platform.SurfaceNative) (gpuRenderer, error) {
	if n.Layer == 0 {
		return nil, errors.New("the surface has no layer")
	}
	return metal.New(n.Layer)
}
