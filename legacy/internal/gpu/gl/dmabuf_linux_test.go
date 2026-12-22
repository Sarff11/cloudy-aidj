//go:build linux && (amd64 || arm64)

package gl

import (
	"bytes"
	"testing"
	"unsafe"
)

// The rows of the frame shared with GTK go down, those of OpenGL's up.
func TestCopyFlipped(t *testing.T) {
	const w, h = 2, 3
	offscreen(t, false, w, h)
	from, err := newTarget(w, h)
	if err != nil {
		t.Fatal(err)
	}
	to, err := newTarget(w, h)
	if err != nil {
		t.Fatal(err)
	}
	defer deleteTarget(&from)
	defer deleteTarget(&to)
	// A framebuffer's top row, y = h-1, is red, the others are blue. What
	// a frame clipped last must not clip the copy.
	glBindFramebuffer(glFramebuffer, from.fb)
	glDisable(glScissorTest)
	glClearColor(0, 0, 1, 1)
	glClear(glColorBufferBit)
	glEnable(glScissorTest)
	glScissor(0, h-1, w, 1)
	glClearColor(1, 0, 0, 1)
	glClear(glColorBufferBit)
	copyFlipped(from.fb, to.fb, w, h)

	glBindFramebuffer(glFramebuffer, to.fb)
	got := make([]byte, 4*w*h)
	glReadPixels(0, 0, w, h, glRGBA, glUnsignedByte, unsafe.Pointer(&got[0]))
	red, blue := []byte{255, 0, 0, 255}, []byte{0, 0, 255, 255}
	want := append(bytes.Repeat(red, w), bytes.Repeat(blue, w*(h-1))...)
	if !bytes.Equal(got, want) {
		t.Errorf("the copy holds %v, want %v", got, want)
	}
}

func TestHasWord(t *testing.T) {
	const s = "EGL_KHR_image EGL_MESA_image_dma_buf_export"
	for word, want := range map[string]bool{"EGL_KHR_image": true, "EGL_MESA_image_dma_buf_export": true, "EGL_MESA_image": false, "": false} {
		if got := hasWord(s, word); got != want {
			t.Errorf("hasWord(%q) = %v, want %v", word, got, want)
		}
	}
}
