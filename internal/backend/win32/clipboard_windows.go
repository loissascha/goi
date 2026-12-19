//go:build !sdl3 && !gogpu

package win32

import (
	"context"
	"errors"
	"runtime"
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
	return bytesHandle(unsafe.Slice((*byte)(unsafe.Pointer(&s[0])), len(s)*2))
}

func bytesHandle(data []byte) uintptr {
	if len(data) == 0 || len(data) > 64<<20 {
		return 0
	}
	size := uintptr(len(data))
	h, _, _ := globalAlloc.Call(0x42, size) // GMEM_MOVEABLE | GMEM_ZEROINIT
	if h == 0 {
		return 0
	}
	p, _, _ := globalLock.Call(h)
	if p == 0 {
		globalFree.Call(h)
		return 0
	}
	err := windows.WriteProcessMemory(windows.CurrentProcess(), p, &data[0], size, nil)
	globalUnlock.Call(h)
	if err != nil {
		globalFree.Call(h)
		return 0
	}
	return h
}

var ErrNoFormat = errors.New("Win32 clipboard format unavailable")

// Clipboard publishes eager data from a temporary owner on the calling
// worker thread. Never use OpenClipboard(NULL) when replacing clipboard data.
func Clipboard(ctx context.Context, mime string, write bool, data, dib []byte) ([]byte, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var format uintptr
	switch mime {
	case "DIBV5":
		format = 17
	case "DIB":
		format = 8
	case "text/plain;charset=utf-8":
		format = unicodeText
	case "text/uri-list":
		format = 15 // CF_HDROP
	case "image/png":
		name, _ := windows.UTF16PtrFromString("PNG")
		id, _, err := user.NewProc("RegisterClipboardFormatW").Call(uintptr(unsafe.Pointer(name)))
		if id == 0 {
			return nil, err
		}
		format = id
	default:
		return nil, ErrNoFormat
	}
	var owner, h, bitmap uintptr
	if write {
		w, close, err := NewShellWindow("Goi clipboard", func(_, _, _, _ uintptr) bool { return false })
		if err != nil {
			return nil, err
		}
		defer close()
		owner = w
		if format == unicodeText {
			h = textHandle(string(data))
		} else {
			h = bytesHandle(data)
		}
		if h == 0 {
			return nil, errors.New("invalid or oversized clipboard payload")
		}
		if len(dib) > 0 {
			bitmap = bytesHandle(dib)
		}
		defer func() {
			if bitmap != 0 {
				globalFree.Call(bitmap)
			}
			if h != 0 {
				globalFree.Call(h)
			}
		}()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if ok, _, err := openClipboard.Call(owner); ok == 0 {
		return nil, err
	}
	defer closeClipboard.Call()
	if write {
		if ok, _, err := emptyClipboard.Call(); ok == 0 {
			return nil, err
		}
		if ok, _, err := setData.Call(format, h); ok == 0 {
			return nil, err
		}
		h = 0
		if bitmap != 0 {
			if ok, _, _ := setData.Call(17, bitmap); ok != 0 {
				bitmap = 0
			}
		}
		return nil, nil
	}
	if ok, _, _ := user.NewProc("IsClipboardFormatAvailable").Call(format); ok == 0 {
		return nil, ErrNoFormat
	}
	value, _, err := getData.Call(format)
	if value == 0 {
		return nil, err
	}
	if format == unicodeText {
		s, err := handleText(value)
		return []byte(s), err
	}
	n, _, _ := globalSize.Call(value)
	if n == 0 || n > 64<<20 {
		return nil, errors.New("invalid clipboard size")
	}
	p, _, err := globalLock.Call(value)
	if p == 0 {
		return nil, err
	}
	defer globalUnlock.Call(value)
	buf := make([]byte, n)
	if err := windows.ReadProcessMemory(windows.CurrentProcess(), p, &buf[0], n, nil); err != nil {
		return nil, err
	}
	return buf, ctx.Err()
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
