//go:build amd64 && !sdl3

package webview

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Keep the WebView2 loader and combridge, but avoid pkg/webview2: its init
// registers an unused callback with a Go string (two words) and panics.
// These prefixes follow the original, version-independent WebView2.h
// interfaces. Gaps are unused methods; slot numbers include IUnknown.
type edgeUnknown struct{ query, addRef, release uintptr }

type edgeEnvironment struct {
	methods *struct {
		edgeUnknown
		createController uintptr // 3
	}
}

type edgeController struct {
	methods *struct {
		edgeUnknown
		_              [3]uintptr
		putBounds      uintptr // 6
		_              [17]uintptr
		close, getView uintptr // 24, 25
	}
}

type edgeNavigation struct {
	methods *struct {
		edgeUnknown
		success, status uintptr // 3, 4
	}
}

type edgeView struct {
	methods *struct {
		edgeUnknown
		_                                               uintptr
		source, navigate, navigateToString, addStarting uintptr // 4–7
		_                                               [7]uintptr
		addCompleted                                    uintptr // 15
		_                                               [13]uintptr
		executeScript                                   uintptr // 29
		_                                               uintptr
		reload                                          uintptr // 31
		_                                               [6]uintptr
		canBack, canForward, back, forward              uintptr // 38–41
		_                                               uintptr
		stop                                            uintptr // 43
		_                                               [4]uintptr
		title                                           uintptr // 48
	}
}

func edgeError(hr uintptr) error {
	if int32(hr) < 0 {
		return syscall.Errno(uint32(hr))
	}
	return nil
}

func (v *edgeView) action(proc uintptr) error {
	hr, _, _ := syscall.SyscallN(proc, uintptr(unsafe.Pointer(v)))
	return edgeError(hr)
}

func (v *edgeView) flag(proc uintptr) bool {
	var result int32
	hr, _, _ := syscall.SyscallN(proc, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(&result)))
	return int32(hr) >= 0 && result != 0
}

func (v *edgeView) sendText(proc uintptr, text string) error {
	p, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return err
	}
	var hr uintptr
	if proc == v.methods.executeScript {
		hr, _, _ = syscall.SyscallN(proc, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(p)), 0)
	} else {
		hr, _, _ = syscall.SyscallN(proc, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(p)))
	}
	return edgeError(hr)
}
