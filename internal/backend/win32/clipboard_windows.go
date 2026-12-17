//go:build !sdl3 && !gogpu

package win32

import (
	"errors"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const unicodeText = 13

var (
	openClipboard  = user.NewProc("OpenClipboard")
	closeClipboard = user.NewProc("CloseClipboard")
	emptyClipboard = user.NewProc("EmptyClipboard")
	setData        = user.NewProc("SetClipboardData")
	getData        = user.NewProc("GetClipboardData")
	kernel         = windows.NewLazySystemDLL("kernel32.dll")
	globalAlloc    = kernel.NewProc("GlobalAlloc")
	globalLock     = kernel.NewProc("GlobalLock")
	globalUnlock   = kernel.NewProc("GlobalUnlock")
	globalFree     = kernel.NewProc("GlobalFree")
	globalSize     = kernel.NewProc("GlobalSize")
)

// Prepare the entire payload before opening or clearing the system clipboard.
// The caller owns the HGLOBAL until SetClipboardData succeeds.
func textHandle(text string) uintptr {
	s, err := windows.UTF16FromString(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n"))
	if err != nil {
		return 0
	}
	size := uintptr(len(s) * 2)
	h, _, _ := globalAlloc.Call(2, size) // GMEM_MOVEABLE
	if h == 0 {
		return 0
	}
	p, _, _ := globalLock.Call(h)
	if p == 0 {
		globalFree.Call(h)
		return 0
	}
	err = windows.WriteProcessMemory(windows.CurrentProcess(), p, (*byte)(unsafe.Pointer(&s[0])), size, nil)
	globalUnlock.Call(h)
	if err != nil {
		globalFree.Call(h)
		return 0
	}
	return h
}

func (w *Window) copyText(text string) bool {
	h := textHandle(text)
	if h == 0 {
		return false
	}
	defer func() {
		if h != 0 {
			globalFree.Call(h)
		}
	}()
	if ok, _, _ := openClipboard.Call(w.hwnd); ok == 0 {
		return false
	}
	defer closeClipboard.Call()
	if ok, _, _ := emptyClipboard.Call(); ok == 0 {
		return false
	}
	if ok, _, _ := setData.Call(unicodeText, h); ok == 0 {
		return false
	}
	h = 0 // ownership transferred
	return true
}

func readText() (string, error) {
	if ok, _, e := openClipboard.Call(0); ok == 0 {
		return "", e
	}
	defer closeClipboard.Call()
	h, _, e := getData.Call(unicodeText)
	if h == 0 {
		return "", e
	}
	return handleText(h)
}

func handleText(h uintptr) (string, error) {
	n, _, _ := globalSize.Call(h)
	if n < 2 || n > 64<<20 {
		return "", errors.New("invalid clipboard size")
	}
	p, _, e := globalLock.Call(h)
	if p == 0 {
		return "", e
	}
	defer globalUnlock.Call(h)
	s := make([]uint16, n/2)
	if err := windows.ReadProcessMemory(windows.CurrentProcess(), p, (*byte)(unsafe.Pointer(&s[0])), uintptr(len(s)*2), nil); err != nil {
		return "", err
	}
	return strings.ReplaceAll(windows.UTF16ToString(s), "\r\n", "\n"), nil
}
