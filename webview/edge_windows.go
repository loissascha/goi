//go:build amd64 && !sdl3

package webview

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/webhost"
	"github.com/wailsapp/go-webview2/pkg/combridge"
	loader "github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

const interactive = false

var user32 = windows.NewLazySystemDLL("user32.dll")
var moveWindow = user32.NewProc("MoveWindow")

// WebView2 creates its controller asynchronously on the window STA. Let the
// ordinary Goi message pump deliver callbacks, including during shutdown.
type edge struct {
	mask       uintptr
	controller *edgeController
	web        *edgeView
	state      State
	pending    []webhost.Command
	closed     bool
}

type controllerHandler interface {
	controllerReady(uintptr, *edgeController)
}
type startHandler interface{ started() }
type finishHandler interface {
	finished(*edgeNavigation)
}

func init() {
	combridge.RegisterVTable[combridge.IUnknown, controllerHandler]("{6C4819F3-C9B7-4260-8127-C9F5BDE7F68C}",
		func(this, hr uintptr, c *edgeController) uintptr {
			combridge.Resolve[controllerHandler](this).controllerReady(hr, c)
			return 0
		})
	combridge.RegisterVTable[combridge.IUnknown, startHandler]("{9ADBE429-F36D-432B-9DDC-F8881FBD76E3}",
		func(this, sender, args uintptr) uintptr { combridge.Resolve[startHandler](this).started(); return 0 })
	combridge.RegisterVTable[combridge.IUnknown, finishHandler]("{D33A35DC-2A55-4A2D-B1AB-BB6090BB4FF1}",
		func(this, sender uintptr, args *edgeNavigation) uintptr {
			combridge.Resolve[finishHandler](this).finished(args)
			return 0
		})
}

func open(r *goi.Renderer, _ int64, _ goi.Waker) (driver, error) {
	win := r.VideoWindow()
	if win == nil {
		return nil, ErrUnsupported
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	if err = windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(1) {
		return nil, err
	}
	// A STATIC child clips the browser without resizing the page on scroll.
	class, _ := windows.UTF16PtrFromString("STATIC")
	h, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0x46000000, 0, 0, 1, 1, win.Handle(), 0, 0, 0)
	if h == 0 {
		windows.CoUninitialize()
		return nil, err
	}
	b := &edge{mask: h, state: State{Loading: true}}
	path := filepath.Join(dir, filepath.Base(os.Args[0]), "GoiWebView2")
	if err = loader.CreateCoreWebView2EnvironmentWithOptions(b, loader.WithUserDataFolder(path)); err != nil {
		b.close()
		return nil, fmt.Errorf("webview: WebView2 runtime: %w", err)
	}
	return b, nil
}

func (b *edge) EnvironmentCompleted(code loader.HRESULT, env *loader.ICoreWebView2Environment) loader.HRESULT {
	if b.closed {
		return 0
	}
	if code < 0 || env == nil {
		b.state = State{Err: fmt.Errorf("WebView2 environment: %#x", uint32(code))}
		return 0
	}
	h := combridge.New[controllerHandler](b)
	defer h.Close()
	e := (*edgeEnvironment)(unsafe.Pointer(env))
	hr, _, _ := syscall.SyscallN(e.methods.createController, uintptr(unsafe.Pointer(e)), b.mask, h.Ref())
	if err := edgeError(hr); err != nil {
		b.state = State{Err: err}
	}
	return 0
}

func (b *edge) controllerReady(hr uintptr, c *edgeController) {
	if b.closed {
		if c != nil {
			syscall.SyscallN(c.methods.close, uintptr(unsafe.Pointer(c)))
		}
		return
	}
	if int32(hr) < 0 || c == nil {
		b.state = State{Err: fmt.Errorf("WebView2 controller: %#x", hr)}
		return
	}
	syscall.SyscallN(c.methods.addRef, uintptr(unsafe.Pointer(c)))
	b.controller = c
	b.state.Loading = false
	var view *edgeView
	hr, _, _ = syscall.SyscallN(c.methods.getView, uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(&view)))
	if b.state.Err = edgeError(hr); b.state.Err != nil || view == nil {
		return
	}
	b.web = view
	start := combridge.New[startHandler](b)
	defer start.Close()
	end := combridge.New[finishHandler](b)
	defer end.Close()
	var token int64
	for _, event := range [...]struct{ proc, ref uintptr }{{view.methods.addStarting, start.Ref()}, {view.methods.addCompleted, end.Ref()}} {
		result, _, _ := syscall.SyscallN(event.proc, uintptr(unsafe.Pointer(view)), event.ref, uintptr(unsafe.Pointer(&token)))
		if b.state.Err = edgeError(result); b.state.Err != nil {
			return
		}
	}
}

func (b *edge) started() { b.state.Loading = true; b.state.Err = nil }
func (b *edge) finished(args *edgeNavigation) {
	b.state.Loading = false
	var ok, code int32
	hr, _, _ := syscall.SyscallN(args.methods.success, uintptr(unsafe.Pointer(args)), uintptr(unsafe.Pointer(&ok)))
	if int32(hr) >= 0 && ok == 0 {
		syscall.SyscallN(args.methods.status, uintptr(unsafe.Pointer(args)), uintptr(unsafe.Pointer(&code)))
		if code != 14 {
			b.state.Err = fmt.Errorf("WebView2 navigation failed: %d", code)
		}
	}
}

func (b *edge) close() {
	b.closed = true
	if b.controller != nil {
		syscall.SyscallN(b.controller.methods.close, uintptr(unsafe.Pointer(b.controller)))
		if b.web != nil {
			syscall.SyscallN(b.web.methods.release, uintptr(unsafe.Pointer(b.web)))
		}
		syscall.SyscallN(b.controller.methods.release, uintptr(unsafe.Pointer(b.controller)))
	}
	user32.NewProc("DestroyWindow").Call(b.mask)
	windows.CoUninitialize()
}
func (b *edge) hide() { user32.NewProc("ShowWindow").Call(b.mask, 0) }

func (b *edge) text(proc uintptr) string {
	var p *uint16
	hr, _, _ := syscall.SyscallN(proc, uintptr(unsafe.Pointer(b.web)), uintptr(unsafe.Pointer(&p)))
	if int32(hr) < 0 || p == nil {
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(p))
	return windows.UTF16PtrToString(p)
}

func (b *edge) update(_ *goi.UI, r *goi.Renderer, f webhost.Frame, _ goi.Rect, _ goi.Pointer) State {
	b.pending = append(b.pending, f.Commands...)
	v := b.web
	if v == nil {
		return b.state
	}
	c := f.Clip
	box := f.Box.Sub(c.Min)
	moveWindow.Call(b.mask, uintptr(c.Min.X), uintptr(c.Min.Y+r.VideoWindow().Top()), uintptr(c.Dx()), uintptr(c.Dy()), 1)
	// Windows x64 passes a 16-byte RECT by reference.
	bounds := windows.Rect{Left: int32(box.Min.X), Top: int32(box.Min.Y), Right: int32(box.Max.X), Bottom: int32(box.Max.Y)}
	hr, _, _ := syscall.SyscallN(b.controller.methods.putBounds, uintptr(unsafe.Pointer(b.controller)), uintptr(unsafe.Pointer(&bounds)))
	if err := edgeError(hr); err != nil {
		return State{Err: err}
	}
	user32.NewProc("ShowWindow").Call(b.mask, 8)
	for _, cmd := range b.pending {
		var err error
		switch cmd.Kind {
		case "url":
			b.started()
			err = v.sendText(v.methods.navigate, cmd.Data)
		case "html":
			b.started()
			err = v.sendText(v.methods.navigateToString, cmd.Data)
		case "reload":
			err = v.action(v.methods.reload)
		case "stop":
			err = v.action(v.methods.stop)
		case "forward":
			err = v.action(v.methods.forward)
		case "back":
			err = v.action(v.methods.back)
		case "eval":
			err = v.sendText(v.methods.executeScript, cmd.Data)
		}
		if err != nil {
			b.state.Loading = false
			b.state.Err = err
		}
	}
	b.pending = nil
	b.state.URL = b.text(v.methods.source)
	b.state.Title = b.text(v.methods.title)
	b.state.CanGoBack = v.flag(v.methods.canBack)
	b.state.CanGoForward = v.flag(v.methods.canForward)
	return b.state
}
