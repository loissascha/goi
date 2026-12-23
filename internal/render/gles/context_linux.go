//go:build !sdl3 && (!android || cgo)

// Package gles renders offscreen without creating or borrowing Wayland objects.
package gles

import (
	"fmt"
	"image"
	"runtime"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
)

const eglNone = 0x3038

type eglAPI struct {
	getDisplay           func(uintptr) uintptr
	getPlatformDisplay   func(uint32, uintptr, uintptr) uintptr
	initialize           func(uintptr, uintptr, uintptr) uint32
	bindAPI              func(uint32) uint32
	chooseConfig         func(uintptr, *int32, *uintptr, int32, *int32) uint32
	createContext        func(uintptr, uintptr, uintptr, *int32) uintptr
	createPbufferSurface func(uintptr, uintptr, *int32) uintptr
	makeCurrent          func(uintptr, uintptr, uintptr, uintptr) uint32
	destroySurface       func(uintptr, uintptr) uint32
	destroyContext       func(uintptr, uintptr) uint32
	terminate            func(uintptr) uint32
	releaseThread        func() uint32
	getError             func() uint32
}

type Device struct {
	egl                               eglAPI
	gl                                glAPI
	eglLib, glLib                     uintptr
	display, config, context, surface uintptr
	width, height                     int
	sizeLocation                      int32
	filterLocation                    int32
	videoLocation                     int32
	texture, videoTexture             uint32
	videoSize                         image.Point
	name                              string
	readBGRA                          bool
}

// Open pins the calling goroutine until Close. Only load the graphics
// libraries when explicitly requested; a missing entry point is an error.
func Open() (*Device, error) {
	runtime.LockOSThread()
	d := new(Device)
	if err := d.init(); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

func bind(lib uintptr, symbols map[string]any) error {
	for name, fn := range symbols {
		addr, err := purego.Dlsym(lib, name)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		purego.RegisterFunc(fn, addr)
	}
	return nil
}

// EGL initialization isn't reference counted. All devices use the same
// surfaceless display, but each owns its context and thread binding.
var surfaceless struct {
	sync.Mutex
	display uintptr
	users   int
}

func (e *eglAPI) acquireDisplay() uintptr {
	surfaceless.Lock()
	defer surfaceless.Unlock()
	if surfaceless.users == 0 {
		// EGL_PLATFORM_SURFACELESS_MESA avoids connecting to X11 or Wayland.
		var display uintptr
		if runtime.GOOS == "android" {
			display = e.getDisplay(0) // EGL_DEFAULT_DISPLAY
		} else {
			display = e.getPlatformDisplay(0x31dd, 0, 0)
		}
		if display == 0 || e.initialize(display, 0, 0) == 0 {
			return 0
		}
		surfaceless.display = display
	}
	surfaceless.users++
	return surfaceless.display
}

func (e *eglAPI) releaseDisplay() {
	surfaceless.Lock()
	defer surfaceless.Unlock()
	surfaceless.users--
	if surfaceless.users == 0 {
		e.terminate(surfaceless.display)
		surfaceless.display = 0
	}
}

func (d *Device) init() error {
	var err error
	egl, gl := "libEGL.so.1", "libGLESv2.so.2"
	if runtime.GOOS == "android" {
		egl, gl = "libEGL.so", "libGLESv3.so"
	}
	d.eglLib, err = purego.Dlopen(egl, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return err
	}
	e := &d.egl
	symbols := map[string]any{
		"eglInitialize": &e.initialize,
		"eglBindAPI":    &e.bindAPI, "eglChooseConfig": &e.chooseConfig, "eglCreateContext": &e.createContext,
		"eglCreatePbufferSurface": &e.createPbufferSurface, "eglMakeCurrent": &e.makeCurrent,
		"eglDestroySurface": &e.destroySurface, "eglDestroyContext": &e.destroyContext,
		"eglTerminate": &e.terminate, "eglReleaseThread": &e.releaseThread, "eglGetError": &e.getError,
	}
	if runtime.GOOS == "android" {
		symbols["eglGetDisplay"] = &e.getDisplay
	} else {
		symbols["eglGetPlatformDisplay"] = &e.getPlatformDisplay
	}
	if err = bind(d.eglLib, symbols); err != nil {
		return err
	}
	d.glLib, err = purego.Dlopen(gl, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return err
	}
	if err = d.gl.load(d.glLib); err != nil {
		return err
	}
	d.display = e.acquireDisplay()
	if d.display == 0 {
		code := e.getError()
		e.releaseThread()
		return fmt.Errorf("EGL initialization: %#x", code)
	}
	if e.bindAPI(0x30a0) == 0 {
		return fmt.Errorf("eglBindAPI: %#x", e.getError())
	}
	// Pbuffer, OpenGL ES 3, RGBA8.
	attrs := []int32{0x3033, 1, 0x3040, 0x40, 0x3024, 8, 0x3023, 8, 0x3022, 8, 0x3021, 8, eglNone}
	var count int32
	if e.chooseConfig(d.display, &attrs[0], &d.config, 1, &count) == 0 || count == 0 {
		return fmt.Errorf("no EGL ES3 pbuffer config: %#x", e.getError())
	}
	ctx := [...]int32{0x3098, 3, eglNone}
	d.context = e.createContext(d.display, d.config, 0, &ctx[0])
	if d.context == 0 {
		return fmt.Errorf("eglCreateContext: %#x", e.getError())
	}
	if err = d.resize(1, 1); err != nil {
		return err
	}
	d.name = d.gl.getString(0x1f01)
	d.readBGRA = strings.Contains(" "+d.gl.getString(0x1f03)+" ", " GL_EXT_read_format_bgra ")
	return d.pipeline()
}

func (d *Device) Name() string { return d.name }

func (d *Device) resize(w, h int) error {
	// The viewport and scissor use the exact frame dimensions. Keep a
	// slightly larger backing surface during interactive resize.
	if d.width >= w && d.height >= h && w >= d.width/2 && h >= d.height/2 {
		return nil
	}
	e := &d.egl
	pw, ph := w, h
	if d.width > 1 && w >= 128 {
		pw = (w + 127) &^ 127
	}
	if d.height > 1 && h >= 64 {
		ph = (h + 63) &^ 63
	}
	attrs := [...]int32{0x3057, int32(pw), 0x3056, int32(ph), eglNone}
	next := e.createPbufferSurface(d.display, d.config, &attrs[0])
	if next == 0 && (pw != w || ph != h) {
		// Near the driver's surface limit, retry without rounding.
		e.getError()
		pw, ph = w, h
		attrs[1], attrs[3] = int32(w), int32(h)
		next = e.createPbufferSurface(d.display, d.config, &attrs[0])
	}
	if next == 0 {
		return fmt.Errorf("eglCreatePbufferSurface %dx%d: %#x", w, h, e.getError())
	}
	if e.makeCurrent(d.display, next, next, d.context) == 0 {
		code := e.getError()
		e.destroySurface(d.display, next)
		return fmt.Errorf("eglMakeCurrent: %#x", code)
	}
	if d.surface != 0 {
		e.destroySurface(d.display, d.surface)
	}
	d.surface, d.width, d.height = next, pw, ph
	return nil
}

func (d *Device) Close() {
	e := &d.egl
	if d.surface != 0 {
		e.makeCurrent(d.display, 0, 0, 0)
		e.destroySurface(d.display, d.surface)
	}
	// Destroying the unshared context releases its GL objects.
	if d.context != 0 {
		e.destroyContext(d.display, d.context)
	}
	if d.display != 0 {
		e.releaseDisplay()
		// The Go runtime can reuse this OS thread after UnlockOSThread.
		// Drop EGL's thread-local state before unloading its entry points.
		e.releaseThread()
	}
	if d.glLib != 0 {
		purego.Dlclose(d.glLib)
	}
	if d.eglLib != 0 {
		purego.Dlclose(d.eglLib)
	}
	runtime.UnlockOSThread()
}
