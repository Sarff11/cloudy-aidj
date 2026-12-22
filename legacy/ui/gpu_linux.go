//go:build linux && (amd64 || arm64)

package ui

import (
	"errors"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/legacy/internal/gpu/gl"
)

// newGPURenderer returns an OpenGL renderer whose frames GTK composites
// from the GPU's memory (gl.Window). Surfaces draw in memory where OpenGL
// does not run on a GPU, or shares nothing with GTK.
func newGPURenderer(n platform.SurfaceNative) (gpuRenderer, error) {
	if n.DMABUF == nil {
		return nil, nil
	}
	w, err := gl.NewWindow(n.Widget, n.DMABUF)
	if errors.Is(err, gl.ErrNoGPU) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return w, nil
}
