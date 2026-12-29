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
	wv "github.com/wailsapp/go-webview2/pkg/webview2"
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
	controller *wv.ICoreWebView2Controller
	web        *wv.ICoreWebView2
	state      State
	pending    []webhost.Command
	closed     bool
}

type controllerHandler interface {
	controllerReady(uintptr, *wv.ICoreWebView2Controller)
}
type startHandler interface{ started() }
type finishHandler interface {
	finished(*wv.ICoreWebView2NavigationCompletedEventArgs)
}

func init() {
	combridge.RegisterVTable[combridge.IUnknown, controllerHandler]("{6C4819F3-C9B7-4260-8127-C9F5BDE7F68C}",
		func(this, hr uintptr, c *wv.ICoreWebView2Controller) uintptr {
			combridge.Resolve[controllerHandler](this).controllerReady(hr, c)
			return 0
		})
	combridge.RegisterVTable[combridge.IUnknown, startHandler]("{9ADBE429-F36D-432B-9DDC-F8881FBD76E3}",
		func(this, sender, args uintptr) uintptr { combridge.Resolve[startHandler](this).started(); return 0 })
	combridge.RegisterVTable[combridge.IUnknown, finishHandler]("{D33A35DC-2A55-4A2D-B1AB-BB6090BB4FF1}",
		func(this, sender uintptr, args *wv.ICoreWebView2NavigationCompletedEventArgs) uintptr {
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
	e := (*wv.ICoreWebView2Environment)(unsafe.Pointer(env))
	hr, _, _ := e.Vtbl.CreateCoreWebView2Controller.Call(uintptr(unsafe.Pointer(e)), b.mask, h.Ref())
	if int32(hr) < 0 {
		b.state = State{Err: syscall.Errno(hr)}
	}
	return 0
}

func (b *edge) controllerReady(hr uintptr, c *wv.ICoreWebView2Controller) {
	if b.closed {
		if c != nil {
			c.Close()
		}
		return
	}
	if int32(hr) < 0 || c == nil {
		b.state = State{Err: fmt.Errorf("WebView2 controller: %#x", hr)}
		return
	}
	c.AddRef()
	b.controller = c
	b.state.Loading = false
	b.web, b.state.Err = c.GetCoreWebView2()
	if b.web == nil {
		return
	}
	start := combridge.New[startHandler](b)
	defer start.Close()
	end := combridge.New[finishHandler](b)
	defer end.Close()
	var token int64
	for proc, ref := range map[wv.ComProc]uintptr{b.web.Vtbl.AddNavigationStarting: start.Ref(), b.web.Vtbl.AddNavigationCompleted: end.Ref()} {
		result, _, _ := proc.Call(uintptr(unsafe.Pointer(b.web)), ref, uintptr(unsafe.Pointer(&token)))
		if int32(result) < 0 {
			b.state.Err = syscall.Errno(result)
			return
		}
	}
}

func (b *edge) started() { b.state.Loading = true; b.state.Err = nil }
func (b *edge) finished(args *wv.ICoreWebView2NavigationCompletedEventArgs) {
	b.state.Loading = false
	if ok, err := args.GetIsSuccess(); err == nil && !ok {
		code, _ := args.GetWebErrorStatus()
		if code != 14 {
			b.state.Err = fmt.Errorf("WebView2 navigation failed: %d", code)
		}
	}
}

func (b *edge) close() {
	b.closed = true
	if b.controller != nil {
		b.controller.Close()
		if b.web != nil {
			b.web.Vtbl.CallRelease(unsafe.Pointer(b.web))
		}
		b.controller.Vtbl.CallRelease(unsafe.Pointer(b.controller))
	}
	user32.NewProc("DestroyWindow").Call(b.mask)
	windows.CoUninitialize()
}
func (b *edge) hide() { user32.NewProc("ShowWindow").Call(b.mask, 0) }

// These getters require LPWSTR* (the binding's string wrappers pass LPWSTR).
func (b *edge) text(proc wv.ComProc) string {
	var p *uint16
	hr, _, _ := proc.Call(uintptr(unsafe.Pointer(b.web)), uintptr(unsafe.Pointer(&p)))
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
	if err := b.controller.PutBounds(wv.RECT{Left: int32(box.Min.X), Top: int32(box.Min.Y), Right: int32(box.Max.X), Bottom: int32(box.Max.Y)}); err != nil {
		return State{Err: err}
	}
	user32.NewProc("ShowWindow").Call(b.mask, 8)
	for _, cmd := range b.pending {
		var err error
		switch cmd.Kind {
		case "url":
			b.started()
			err = v.Navigate(cmd.Data)
		case "html":
			b.started()
			err = v.NavigateToString(cmd.Data)
		case "reload":
			err = v.Reload()
		case "stop":
			err = v.Stop()
		case "forward":
			err = v.GoForward()
		case "back":
			err = v.GoBack()
		case "eval":
			err = v.ExecuteScript(cmd.Data, nil)
		}
		if err != nil {
			b.state.Loading = false
			b.state.Err = err
		}
	}
	b.pending = nil
	b.state.URL = b.text(v.Vtbl.GetSource)
	b.state.Title = b.text(v.Vtbl.GetDocumentTitle)
	b.state.CanGoBack, _ = v.GetCanGoBack()
	b.state.CanGoForward, _ = v.GetCanGoForward()
	return b.state
}
