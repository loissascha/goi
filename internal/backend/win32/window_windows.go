//go:build !sdl3

// Package win32 owns one HWND and its message queue on the calling thread.
package win32

import (
	"fmt"
	"image"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/titlebar"
	"golang.org/x/sys/windows"
)

var (
	user             = windows.NewLazySystemDLL("user32.dll")
	registerClass    = user.NewProc("RegisterClassW")
	createWindow     = user.NewProc("CreateWindowExW")
	destroyWindow    = user.NewProc("DestroyWindow")
	defWindowProc    = user.NewProc("DefWindowProcW")
	loadCursor       = user.NewProc("LoadCursorW")
	showWindow       = user.NewProc("ShowWindow")
	setTitle         = user.NewProc("SetWindowTextW")
	getClientRect    = user.NewProc("GetClientRect")
	getFocus         = user.NewProc("GetFocus")
	isZoomed         = user.NewProc("IsZoomed")
	isIconic         = user.NewProc("IsIconic")
	isVisible        = user.NewProc("IsWindowVisible")
	setDPI           = user.NewProc("SetThreadDpiAwarenessContext")
	getDPI           = user.NewProc("GetDpiForWindow")
	adjustRect       = user.NewProc("AdjustWindowRectExForDpi")
	setPos           = user.NewProc("SetWindowPos")
	peekMessage      = user.NewProc("PeekMessageW")
	translateMessage = user.NewProc("TranslateMessage")
	dispatchMessage  = user.NewProc("DispatchMessageW")
	postMessage      = user.NewProc("PostMessageW")
	waitMessages     = user.NewProc("MsgWaitForMultipleObjectsEx")
)

type windowClass struct {
	style                    uint32
	proc                     uintptr
	classExtra, windowExtra  int32
	instance                 windows.Handle
	icon, cursor, background uintptr
	menu, name               *uint16
}

type message struct {
	hwnd    uintptr
	id      uint32
	wp, lp  uintptr
	time    uint32
	x, y    int32
	private uint32
}

// Callback slots cannot be released. Register once, without retaining any
// per-window data in the class or passing Go pointers through GWLP_USERDATA.
var class = sync.OnceValues(func() (windowClass, error) {
	var c windowClass
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &c.instance); err != nil {
		return c, err
	}
	c.name, _ = windows.UTF16PtrFromString("Goi.Win32.Window")
	c.proc = windows.NewCallback(wndProc)
	c.cursor, _, _ = loadCursor.Call(0, 32512)
	if atom, _, err := registerClass.Call(uintptr(unsafe.Pointer(&c))); atom == 0 {
		return c, fmt.Errorf("RegisterClass: %w", err)
	}
	return c, nil
})

var live sync.Map // HWND -> *Window or ShellProc; accessed by the owning thread

// ShellProc handles messages for a hidden shell window on its owning thread.
type ShellProc func(h, id, wp, lp uintptr) bool

func NewShellWindow(title string, proc ShellProc) (uintptr, func(), error) {
	c, err := class()
	if err != nil {
		return 0, nil, err
	}
	label, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return 0, nil, err
	}
	h, _, e := createWindow.Call(0x80, uintptr(unsafe.Pointer(c.name)), uintptr(unsafe.Pointer(label)), 0x80000000, 0, 0, 0, 0, 0, 0, uintptr(c.instance), 0)
	if h == 0 {
		return 0, nil, e
	}
	live.Store(h, proc)
	return h, func() { live.Delete(h); destroyWindow.Call(h) }, nil
}

func PumpShell() {
	get := user.NewProc("GetMessageW")
	var m message
	for {
		ok, _, _ := get.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ok) <= 0 {
			return
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&m)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

type Window struct {
	readerTree *automationTree
	backend.Config
	FrameInterval, IdleInterval time.Duration
	OnDemand                    bool
	SetWake                     func(func())
	AppID                       string
	DarkCaption                 bool
	clearID                     func()
	OnDrop                      func([]string)
	drops                       [][]string
	Bar                         *titlebar.Bar
	BarHeight                   int
	placement                   placement
	full                        bool
	cursor                      int
	hwnd, oldDPI, icon, style   uintptr
	dpi                         uintptr
	closed, active, resizing    bool
	closeRequested              bool
	inputState
	err error
	surface
	Video        VideoLayer
	ReleaseMedia func() // optional package runtime, retained across source changes
	Direct       bool   // renderer presents its own DirectComposition tree
	videoVisible bool
}

// VideoLayer is implemented by the optional video package. Only the UI
// bitmap crosses this boundary, in premultiplied BGRA client pixels.
type VideoLayer interface {
	Overlay([]byte, int, image.Rectangle) error
	Clip() image.Rectangle
	AppCommand(uint16) bool
	DispatchMedia() bool
	Hidden() (keep, ticking bool)
	Close()
}

func (w *Window) CloseVideo() {
	if w.Video != nil {
		w.Video.Close()
		w.Video = nil
		invalidate.Call(w.hwnd, 0, 0)
	}
}

func (w *Window) ShowVideo(v VideoLayer) {
	w.Video = v
	w.videoVisible = true
}

// Wake posts to the owning thread. The handle can outlive a media callback.
func Wake(h uintptr) { postMessage.Call(h, wmWake, 0, 0) }

const (
	wmWake           = 0x8001
	overlappedWindow = 0xcf0000
)

func (w *Window) Create() (err error) {
	runtime.LockOSThread()
	defer func() {
		if err != nil {
			w.Destroy()
		}
	}()
	if setDPI.Find() != nil || getDPI.Find() != nil || adjustRect.Find() != nil {
		return fmt.Errorf("Per-Monitor V2 requires Windows 10 version 1703 or later")
	}
	old, _, e := setDPI.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2
	if old == 0 {
		return fmt.Errorf("SetThreadDpiAwarenessContext: %w", e)
	}
	w.oldDPI = old
	c, err := class()
	if err != nil {
		return err
	}
	title, err := windows.UTF16PtrFromString(w.Title)
	if err != nil {
		return err
	}
	w.style = overlappedWindow
	if w.FixedSize {
		w.style &^= 0x50000 // thick frame and maximize box
	}
	// Create hidden on the OS-selected monitor, then size for its actual DPI.
	h, _, e := createWindow.Call(0, uintptr(unsafe.Pointer(c.name)), uintptr(unsafe.Pointer(title)), w.style, 0x80000000, 0, 640, 480, 0, 0, uintptr(c.instance), 0)
	if h == 0 {
		return fmt.Errorf("CreateWindowEx: %w", e)
	}
	w.hwnd = h
	live.Store(h, w)
	// DWM can cache the first caption background until the next frame
	// change. Set its theme while hidden, before SWP_FRAMECHANGED below.
	w.captionTheme(w.DarkCaption)
	w.clearID, err = setIdentity(h, w.AppID)
	if err != nil {
		return err
	}
	w.dpi, _, _ = getDPI.Call(h)
	if w.dpi == 0 {
		return fmt.Errorf("GetDpiForWindow failed")
	}
	width, height, err := w.outer(w.Width, w.Height)
	if err != nil {
		return err
	}
	if ok, _, e := setPos.Call(h, 0, 0, 0, width, height, 0x36); ok == 0 {
		return fmt.Errorf("SetWindowPos: %w", e)
	}
	if w.Icon != nil {
		if err := w.installIcon(); err != nil {
			return err
		}
	}
	if w.SetWake != nil {
		w.SetWake(func() { postMessage.Call(h, wmWake, 0, 0) })
	}
	if w.OnDrop != nil {
		dragAccept.Call(h, 1)
	}
	w.Open(backend.Driver{DragFiles: w.dragFiles, Backend: "goiwin32", Title: w.title, Minimize: w.show(6), Maximize: w.show(3), Restore: w.restore, Fullscreen: w.fullscreen}, w.copyText)
	if w.Fullscreen {
		if err := w.fullscreen(true); err != nil {
			return err
		}
	}
	if w.Maximized {
		showWindow.Call(h, 3)
	} else {
		showWindow.Call(h, 1)
	}
	return nil
}

func (w *Window) outer(width, height int) (uintptr, uintptr, error) {
	x, y := (int64(width)*int64(w.dpi)+48)/96, (int64(height)*int64(w.dpi)+48)/96
	if x > 1<<30 || y > 1<<30 {
		return 0, 0, fmt.Errorf("client dimensions too large")
	}
	r := windows.Rect{Right: int32(x), Bottom: int32(y)}
	if w.Bar != nil {
		return uintptr(x), uintptr(y) + uintptr(w.barPixels()), nil
	}
	if ok, _, e := adjustRect.Call(uintptr(unsafe.Pointer(&r)), w.style, 0, 0, w.dpi); ok == 0 {
		return 0, 0, e
	}
	return uintptr(r.Right - r.Left), uintptr(r.Bottom - r.Top), nil
}

func (w *Window) Destroy() {
	if w.readerTree != nil {
		w.readerTree.close()
		w.readerTree = nil
	}
	w.CloseVideo()
	if w.ReleaseMedia != nil {
		w.ReleaseMedia()
		w.ReleaseMedia = nil
	}
	if w.hwnd != 0 {
		if w.SetWake != nil {
			w.SetWake(nil)
		}
		if w.clearID != nil {
			w.clearID()
		}
		destroyWindow.Call(w.hwnd)
		live.Delete(w.hwnd)
	}
	w.surface.release()
	if w.icon != 0 {
		destroyIcon.Call(w.icon)
	}
	if w.oldDPI != 0 {
		setDPI.Call(w.oldDPI)
	}
	runtime.UnlockOSThread()
}

func (w *Window) title(s string) error {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return err
	}
	if ok, _, e := setTitle.Call(w.hwnd, uintptr(unsafe.Pointer(p))); ok == 0 {
		return e
	}
	return nil
}

func (w *Window) show(cmd uintptr) func() error {
	return func() error { showWindow.Call(w.hwnd, cmd); return nil }
}

func wndProc(h, id, wp, lp uintptr) uintptr {
	v, _ := live.Load(h)
	switch w := v.(type) {
	case ShellProc:
		if w(h, id, wp, lp) {
			return 0
		}
	case *Window:
		if id == 0x003d && int32(lp) == -25 && w.readerTree != nil { // WM_GETOBJECT, UiaRootObjectId
			return w.readerTree.provider(wp, lp)
		}
		if result, handled := w.windowMessage(id, wp, lp); handled {
			return result
		}
		if result, handled := w.inputMessage(id, wp, lp); handled {
			return result
		}
		switch id {
		case 0x319: // WM_APPCOMMAND (including dedicated keyboard buttons)
			if w.Video != nil && w.Video.AppCommand(uint16(lp>>16)&0xfff) {
				w.active = true
				return 1
			}
		case 0x233: // WM_DROPFILES
			if w.OnDrop != nil {
				w.drop(wp)
				return 0
			}
		case 0x10, 0x02: // WM_CLOSE, WM_DESTROY: unwind Run, never leave WM_QUIT behind
			if id == 0x02 {
				w.closed = true
			} else {
				w.closeRequested = true
			}
			w.active = true
			return 0
		case 0x14: // WM_ERASEBKGND
			return 1
		case 0x0f:
			w.paint()
			return 0
		case 0x231: // WM_ENTERSIZEMOVE
			w.resizing = true
		case 0x232: // WM_EXITSIZEMOVE
			w.resizing = false
			invalidate.Call(h, 0, 0)
			w.active = true
		case 0x05:
			if w.resizing {
				invalidate.Call(h, 0, 0)
			}
			w.active = true
		case 0x07, 0x08, wmWake: // focus, application
			w.active = true
		}
	}
	r, _, _ := defWindowProc.Call(h, id, wp, lp)
	return r
}

type drawFrame func(int, int, float32) (*image.RGBA, image.Rectangle, bool, error)

func (w *Window) Run(draw drawFrame) error {
	var clock frameClock
	defer clock.active(false)
	var last time.Duration
	quiet := 0
	for {
		var m message
		for range 128 {
			ok, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1)
			if ok == 0 {
				break
			}
			if m.id == 0x12 {
				return nil
			}
			translateMessage.Call(uintptr(unsafe.Pointer(&m)))
			dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
			if w.closed || w.err != nil {
				break
			}
		}
		if w.closeRequested && !w.closed {
			w.closeRequested = false
			w.closed = w.AllowClose == nil || w.AllowClose()
		}
		if w.closed || w.err != nil || w.Dispatch() {
			return w.err
		}
		if w.active {
			quiet = 0
			w.active = false
		}
		delay := w.FrameInterval
		if delay <= 0 {
			delay = time.Second / 60
		}
		iconic, _, _ := isIconic.Call(w.hwnd)
		visible, _, _ := isVisible.Call(w.hwnd)
		if w.Video != nil {
			if w.Video.DispatchMedia() && w.Input.MediaActivity != nil {
				w.Input.MediaActivity()
			}
			if iconic != 0 || visible == 0 {
				keep, ticking := w.Video.Hidden()
				if !keep {
					w.CloseVideo()
				} else if ticking {
					// Keep the clock and system controls current without laying
					// out a hidden window or requesting high resolution timers.
					clock.active(false)
					if err := wait(250 * time.Millisecond); err != nil {
						return err
					}
					continue
				}
			}
		}
		if w.OnDemand && quiet >= 2 {
			clock.active(false)
			if err := wait(0); err != nil {
				return err
			}
			continue
		}
		if !w.OnDemand && quiet > 0 && w.IdleInterval > 0 {
			delay = max(delay, w.IdleInterval)
		} else if quiet >= 8 && w.FrameInterval <= 0 && w.IdleInterval == 0 {
			delay = 100 * time.Millisecond
		}
		var remaining time.Duration
		if iconic == 0 && visible != 0 {
			left := delay - (frameTime() - last)
			if last == 0 {
				left = 0
			}
			if left <= 0 {
				var r windows.Rect
				if ok, _, e := getClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
					return e
				}
				top := w.Top()
				if r.Right > 0 && int(r.Bottom) > top {
					if int64(r.Right)*int64(r.Bottom) > 1<<26 {
						return fmt.Errorf("goiwin32: framebuffer exceeds 256 MiB")
					}
					last = frameTime()
					maximized, _, _ := isZoomed.Call(w.hwnd)
					focus, _, _ := getFocus.Call()
					w.State(maximized != 0 && !w.full, w.full, focus == w.hwnd)
					scale := w.Scale * float32(w.dpi) / 96
					if w.Bar != nil {
						w.Bar.Layout(float32(r.Right)/scale, float32(top)/scale, !w.FixedSize, maximized != 0)
					}
					height := int(r.Bottom) - top
					if len(w.drops) > 0 {
						drops := w.drops
						w.drops = nil
						for _, paths := range drops {
							w.OnDrop(paths)
						}
					}
					w.deliver(scale, float32(height)/scale)
					if w.closed || w.err != nil {
						return w.err
					}
					w.videoVisible = false
					pixels, dirty, closed, err := draw(int(r.Right), height, scale)
					if !closed && err == nil {
						w.positionIME(scale)
					}
					if !closed && err == nil && w.Reader != nil {
						w.updateAutomation(scale)
					}
					if !w.videoVisible {
						w.CloseVideo()
					}
					if closed || err != nil {
						return err
					}
					if w.Video != nil && len(w.dib) > 0 && dirty.Empty() {
						if err := w.Video.Overlay(w.dib, int(w.info.width), dirty); err != nil {
							return err
						}
					}
					if dirty.Empty() {
						quiet = min(quiet+1, 8)
					} else {
						quiet = 0
						if !w.Direct {
							if err := w.present(pixels, dirty); err != nil {
								return err
							}
						}
					}
					continue
				}
			} else {
				remaining = left
			}
		}
		clock.active(remaining > 0 && delay < 50*time.Millisecond)
		if err := wait(remaining); err != nil {
			return err
		}
	}
}
