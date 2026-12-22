//go:build linux && (amd64 || arm64)

package gl

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"sync"
	"syscall"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/legacy/internal/scene"
)

// ErrNoGPU is NewWindow's error where frames are better drawn in memory:
// OpenGL draws in software, or cannot share what it draws with GTK.
var ErrNoGPU = errors.New("gl: no GPU to draw GTK's DMA-BUFs with")

// The functions of GTK and EGL a Window calls.
var (
	windowOnce sync.Once
	errWindow  error

	gtkWidgetGetDisplay     func(widget uintptr) uintptr
	gdkDisplayCreateContext func(display uintptr, err *uintptr) uintptr
	gdkContextRealize       func(context uintptr, err *uintptr) bool
	gdkContextMakeCurrent   func(context uintptr)
	gdkContextClearCurrent  func()
	gObjectUnref            func(object uintptr)
	gErrorFree              func(err uintptr)

	glFinish             func()
	eglGetCurrentDisplay func() uintptr
	eglGetCurrentContext func() uintptr
	eglGetProcAddress    func(name string) uintptr
	eglQueryString       func(display uintptr, name int32) uintptr
	eglCreateImage       func(display, context uintptr, target uint32, buffer uintptr, attribs *int32) uintptr
	eglDestroyImage      func(display, image uintptr) uint32
	eglExportQuery       func(display, image uintptr, fourcc, planes *int32, modifiers *uint64) uint32
	eglExport            func(display, image uintptr, fds, strides, offsets *int32) uint32
)

const (
	eglExtensions   = 0x3055
	eglGLTexture2D  = 0x30B1 // EGL_GL_TEXTURE_2D_KHR
	maxDMABUFPlanes = 4
)

func loadWindow() error {
	windowOnce.Do(func() {
		if errWindow = load(); errWindow != nil {
			return
		}
		bind := func(lib uintptr, fns map[string]any) {
			for name, f := range fns {
				sym, err := purego.Dlsym(lib, name)
				if err != nil || sym == 0 {
					errWindow = fmt.Errorf("gl: no %s", name)
					return
				}
				purego.RegisterFunc(f, sym)
			}
		}
		bind(purego.RTLD_DEFAULT, map[string]any{
			"gtk_widget_get_display": &gtkWidgetGetDisplay, "gdk_display_create_gl_context": &gdkDisplayCreateContext,
			"gdk_gl_context_realize": &gdkContextRealize, "gdk_gl_context_make_current": &gdkContextMakeCurrent,
			"gdk_gl_context_clear_current": &gdkContextClearCurrent, "g_object_unref": &gObjectUnref, "g_error_free": &gErrorFree,
		})
		lib, err := purego.Dlopen("libEGL.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			errWindow = fmt.Errorf("gl: no EGL: %w", err)
			return
		}
		if errWindow != nil {
			return
		}
		bind(lib, map[string]any{
			"eglGetCurrentDisplay": &eglGetCurrentDisplay, "eglGetCurrentContext": &eglGetCurrentContext,
			"eglGetProcAddress": &eglGetProcAddress, "eglQueryString": &eglQueryString,
		})
		if errWindow != nil {
			return
		}
		for name, f := range map[string]any{
			"glFinish": &glFinish, "eglCreateImageKHR": &eglCreateImage, "eglDestroyImageKHR": &eglDestroyImage,
			"eglExportDMABUFImageQueryMESA": &eglExportQuery, "eglExportDMABUFImageMESA": &eglExport,
		} {
			p := eglGetProcAddress(name)
			if p == 0 {
				errWindow = fmt.Errorf("%w: no %s", ErrNoGPU, name)
				return
			}
			purego.RegisterFunc(f, p)
		}
	})
	return errWindow
}

// Window draws a surface's frames with OpenGL in a context of GDK's, which
// is of the GPU GTK draws with, and shows them as DMA-BUFs, which GTK
// composites without copying them. Frames are drawn into a framebuffer that
// keeps the last one, so that only what changed is drawn, then copied, their
// rows turned to go down, into a buffer GTK does not show. Its methods run on
// the main thread.
type Window struct {
	*Renderer
	out              platform.DMABUFPresenter
	formats          []platform.DMABUFFormat
	context, display uintptr // GDK's context, EGL's display
	frame            target
	w, h             int
	buffers          []*sharedBuffer
	// owed tells that the last frame was not shown, as GTK held every
	// buffer: it is once one is let go. closed tells that Release ran.
	owed, closed bool
}

// sharedBuffer is a texture GTK shows by its DMA-BUF.
type sharedBuffer struct {
	target
	image uintptr
	buf   platform.DMABUF
	// shown is set until GTK lets go of the buffer; stale has it freed
	// then, as one of another size.
	shown, stale bool
}

// maxBuffers is one GTK shows, one it composites next, and two to draw.
const maxBuffers = 4

// refused is set once GTK refused a DMA-BUF of a format it told it takes:
// windows draw in memory from then on.
var refused bool

// NewWindow returns a renderer for the surface of a GTK widget, or
// ErrNoGPU.
func NewWindow(widget uintptr, out platform.DMABUFPresenter) (*Window, error) {
	if err := loadWindow(); err != nil {
		return nil, err
	}
	if refused {
		return nil, ErrNoGPU
	}
	w := &Window{out: out, formats: out.DMABUFFormats()}
	if len(w.formats) == 0 {
		return nil, ErrNoGPU
	}
	var gerr uintptr
	w.context = gdkDisplayCreateContext(gtkWidgetGetDisplay(widget), &gerr)
	if w.context == 0 || !gdkContextRealize(w.context, &gerr) {
		if gerr != 0 {
			gErrorFree(gerr)
		}
		if w.context != 0 {
			gObjectUnref(w.context)
		}
		return nil, fmt.Errorf("%w: GDK makes no context", ErrNoGPU)
	}
	gdkContextMakeCurrent(w.context)
	defer gdkContextClearCurrent()
	w.display = eglGetCurrentDisplay()
	extensions := ""
	if w.display != 0 {
		extensions = goString(eglQueryString(w.display, eglExtensions))
	}
	if !hasContext() || softwareRenderer(rendererString()) || !hasWord(extensions, "EGL_MESA_image_dma_buf_export") {
		gObjectUnref(w.context)
		return nil, ErrNoGPU
	}
	r, err := New()
	if err != nil {
		gObjectUnref(w.context)
		return nil, err
	}
	r.Partial = true
	w.Renderer = r
	// A buffer that GTK cannot show tells now, not once a frame is drawn.
	b, err := w.newBuffer(64, 64)
	if err != nil {
		r.Release()
		gObjectUnref(w.context)
		return nil, err
	}
	w.free(b)
	return w, nil
}

// hasWord reports whether word is one of those of s, apart by spaces.
func hasWord(s, word string) bool {
	for len(s) > 0 {
		i := 0
		for i < len(s) && s[i] != ' ' {
			i++
		}
		if s[:i] == word {
			return true
		}
		s = s[min(i+1, len(s)):]
	}
	return false
}

// Render draws s and shows it.
func (w *Window) Render(s *scene.Scene) error {
	if s.Width <= 0 || s.Height <= 0 {
		return nil
	}
	gdkContextMakeCurrent(w.context)
	defer gdkContextClearCurrent()
	if !hasContext() {
		return errNoContext
	}
	if s.Width != w.w || s.Height != w.h {
		if err := w.resize(s.Width, s.Height); err != nil {
			return err
		}
	}
	glBindFramebuffer(glFramebuffer, w.frame.fb)
	defer glBindFramebuffer(glFramebuffer, 0)
	if err := w.Renderer.Render(s); err != nil {
		return err
	}
	if w.owed {
		return w.show(nil)
	}
	switch w.redrew {
	case redrewNothing:
		return nil // GTK shows it already
	case redrewPart:
		damage := make([]image.Rectangle, 0, len(w.part.Rects))
		for _, r := range w.part.Rects {
			damage = append(damage, image.Rect(int(r.Left), int(r.Top), int(r.Right), int(r.Bottom)))
		}
		return w.show(damage)
	}
	return w.show(nil)
}

// show has GTK show the frame drawn, which differs from the one it shows
// within damage, or anywhere where nil. Where GTK holds every buffer the
// frame is owed until it lets go of one.
func (w *Window) show(damage []image.Rectangle) error {
	b := w.unused()
	if b == nil {
		if w.owed = len(w.buffers) >= maxBuffers; w.owed {
			return nil
		}
		var err error
		if b, err = w.newBuffer(w.w, w.h); err != nil {
			w.Invalidate()
			return err
		}
		w.buffers = append(w.buffers, b)
	}
	w.owed = false
	copyFlipped(w.frame.fb, b.fb, w.w, w.h)
	if e := glGetError(); e != glNoError {
		w.Invalidate()
		return fmt.Errorf("gl: copying the frame failed (error %#x)", e)
	}
	// GTK takes only what the GPU is done with.
	glFinish()
	b.shown = true
	if !w.out.PresentDMABUF(b.buf, damage, func() { w.released(b) }) {
		refused = true
		return errors.New("gl: GTK refused a DMA-BUF")
	}
	return nil
}

// copyFlipped copies the w×h framebuffer from into to, upside down: the rows
// of OpenGL's go up, those of a DMA-BUF down.
func copyFlipped(from, to uint32, w, h int) {
	glDisable(glScissorTest) // which blits heed
	glBindFramebuffer(glReadFramebuffer, from)
	glBindFramebuffer(glDrawFramebuffer, to)
	glBlitFramebuffer(0, 0, int32(w), int32(h), 0, int32(h), int32(w), 0, glColorBufferBit, glNearest)
}

// resize makes the framebuffer frames are drawn into, and drops the buffers
// of the size before.
func (w *Window) resize(width, height int) error {
	w.Invalidate()
	w.dropBuffers()
	deleteTarget(&w.frame)
	w.w, w.h, w.owed = 0, 0, false
	t, err := newTarget(width, height)
	if err != nil {
		return err
	}
	w.frame, w.w, w.h = t, width, height
	return nil
}

// newTarget makes a texture to draw into.
func newTarget(w, h int) (t target, err error) {
	t.tex, t.w, t.h = newTexture(glRGBA8, glRGBA, w, h, nil, 0), w, h
	glGenFramebuffers(1, &t.fb)
	glBindFramebuffer(glFramebuffer, t.fb)
	defer glBindFramebuffer(glFramebuffer, 0)
	glFramebufferTexture2D(glFramebuffer, glColorAttachment0, glTexture2D, t.tex, 0)
	if status := glCheckFramebufferState(glFramebuffer); status != glFramebufferDone {
		deleteTarget(&t)
		return t, fmt.Errorf("gl: framebuffer of %d×%d incomplete: %#x", w, h, status)
	}
	return t, nil
}

func deleteTarget(t *target) {
	if t.fb != 0 {
		glDeleteFramebuffers(1, &t.fb)
	}
	if t.tex != 0 {
		glDeleteTextures(1, &t.tex)
	}
	*t = target{}
}

// unused returns a buffer GTK does not show, nil to make one.
func (w *Window) unused() *sharedBuffer {
	for _, b := range w.buffers {
		if !b.shown {
			return b
		}
	}
	return nil
}

// newBuffer makes a texture and shares it.
func (w *Window) newBuffer(width, height int) (*sharedBuffer, error) {
	t, err := newTarget(width, height)
	if err != nil {
		return nil, err
	}
	b := &sharedBuffer{target: t}
	if err := w.export(b); err != nil {
		w.free(b)
		return nil, err
	}
	return b, nil
}

// export makes the DMA-BUF of b's texture. What it made of it, free frees.
func (w *Window) export(b *sharedBuffer) error {
	none := int32(eglNone)
	b.image = eglCreateImage(w.display, eglGetCurrentContext(), eglGLTexture2D, uintptr(b.tex), &none)
	if b.image == 0 {
		return fmt.Errorf("%w: textures make no EGL image", ErrNoGPU)
	}
	var fourcc, planes int32
	if eglExportQuery(w.display, b.image, &fourcc, &planes, nil) == 0 || planes < 1 || planes > maxDMABUFPlanes {
		return fmt.Errorf("%w: textures export no DMA-BUF", ErrNoGPU)
	}
	var modifiers [maxDMABUFPlanes]uint64
	if eglExportQuery(w.display, b.image, nil, nil, &modifiers[0]) == 0 {
		return fmt.Errorf("%w: textures tell no modifier", ErrNoGPU)
	}
	f := platform.DMABUFFormat{Fourcc: uint32(fourcc), Modifier: modifiers[0]}
	if !slices.Contains(w.formats, f) {
		return fmt.Errorf("%w: GTK takes no format %#x with modifier %#x", ErrNoGPU, f.Fourcc, f.Modifier)
	}
	fds := [maxDMABUFPlanes]int32{-1, -1, -1, -1}
	var strides, offsets [maxDMABUFPlanes]int32
	if eglExport(w.display, b.image, &fds[0], &strides[0], &offsets[0]) == 0 {
		return fmt.Errorf("%w: exporting a texture failed", ErrNoGPU)
	}
	b.buf = platform.DMABUF{Fourcc: f.Fourcc, Modifier: f.Modifier, Width: b.w, Height: b.h}
	for i := range planes {
		fd := fds[i]
		if fd < 0 {
			fd = fds[0] // planes of one buffer may share its descriptor
		}
		if fd < 0 {
			return fmt.Errorf("%w: a plane has no descriptor", ErrNoGPU)
		}
		b.buf.Planes = append(b.buf.Planes, platform.DMABUFPlane{FD: int(fd), Offset: uint32(offsets[i]), Stride: uint32(strides[i])})
	}
	return nil
}

// free frees a buffer GTK does not show, in the window's context.
func (w *Window) free(b *sharedBuffer) {
	for i, p := range b.buf.Planes {
		if !slices.ContainsFunc(b.buf.Planes[:i], func(q platform.DMABUFPlane) bool { return q.FD == p.FD }) {
			syscall.Close(p.FD)
		}
	}
	b.buf = platform.DMABUF{}
	if b.image != 0 {
		eglDestroyImage(w.display, b.image)
		b.image = 0
	}
	deleteTarget(&b.target)
}

// dropBuffers frees the buffers, those GTK shows once it lets go of them.
func (w *Window) dropBuffers() {
	w.buffers = slices.DeleteFunc(w.buffers, func(b *sharedBuffer) bool {
		if b.shown {
			b.stale = true
			return false
		}
		w.free(b)
		return true
	})
}

// released tells that GTK let go of a buffer.
func (w *Window) released(b *sharedBuffer) {
	b.shown = false
	switch {
	case b.stale:
		gdkContextMakeCurrent(w.context)
		w.free(b)
		w.buffers = slices.DeleteFunc(w.buffers, func(o *sharedBuffer) bool { return o == b })
		gdkContextClearCurrent()
		w.close()
	case w.owed:
		gdkContextMakeCurrent(w.context)
		_ = w.show(nil) // a failure draws the next frame whole
		gdkContextClearCurrent()
	}
}

// Idle frees the buffers GTK does not show, once frames stop.
func (w *Window) Idle() {
	gdkContextMakeCurrent(w.context)
	defer gdkContextClearCurrent()
	w.buffers = slices.DeleteFunc(w.buffers, func(b *sharedBuffer) bool {
		if b.shown {
			return false
		}
		w.free(b)
		return true
	})
}

// Release frees the renderer, and its context once GTK shows none of its
// buffers.
func (w *Window) Release() {
	if w.closed {
		return
	}
	gdkContextMakeCurrent(w.context)
	w.dropBuffers()
	deleteTarget(&w.frame)
	w.Renderer.Release()
	gdkContextClearCurrent()
	w.closed, w.owed = true, false
	w.close()
}

func (w *Window) close() {
	if w.closed && len(w.buffers) == 0 && w.context != 0 {
		gObjectUnref(w.context)
		w.context = 0
	}
}
