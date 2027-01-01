//go:build !sdl3

package win32

import (
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	imm               = windows.NewLazySystemDLL("imm32.dll")
	getContextIME     = imm.NewProc("ImmGetContext")
	releaseContextIME = imm.NewProc("ImmReleaseContext")
	getCompositionIME = imm.NewProc("ImmGetCompositionStringW")
	setCandidateIME   = imm.NewProc("ImmSetCandidateWindow")
)

func (w *Window) imeDraft() (string, int32, int32) {
	ctx, _, _ := getContextIME.Call(w.hwnd)
	if ctx == 0 {
		return "", 0, 0
	}
	defer releaseContextIME.Call(w.hwnd, ctx)
	n, _, _ := getCompositionIME.Call(ctx, 8, 0, 0) // GCS_COMPSTR
	if n == 0 || n > 64<<10 || n%2 != 0 {
		return "", 0, 0
	}
	buf := make([]uint16, n/2)
	got, _, _ := getCompositionIME.Call(ctx, 8, uintptr(unsafe.Pointer(&buf[0])), n)
	if got > n || got < 2 {
		return "", 0, 0
	}
	buf = buf[:got/2]
	// GCS_COMPATTR marks the clause currently targeted by the IME.
	attrs := make([]byte, len(buf))
	count, _, _ := getCompositionIME.Call(ctx, 0x10, uintptr(unsafe.Pointer(&attrs[0])), uintptr(len(attrs)))
	if count == uintptr(len(attrs)) {
		for i, a := range attrs {
			if a != 1 && a != 3 {
				continue
			}
			end := i + 1
			for end < len(attrs) && attrs[end] == a {
				end++
			}
			return string(utf16.Decode(buf)), int32(len(utf16.Decode(buf[:i]))), int32(len(utf16.Decode(buf[i:end])))
		}
	}
	pos, _, _ := getCompositionIME.Call(ctx, 0x80, 0, 0) // GCS_CURSORPOS
	return string(utf16.Decode(buf)), int32(len(utf16.Decode(buf[:min(pos, got/2)]))), 0
}

func (w *Window) positionIME(scale float32) {
	in := &w.Input
	if in.Composing == nil || !in.Composing() || in.TextCaret == nil {
		return
	}
	x, y, width, h := in.TextCaret()
	if h <= 0 {
		return
	}
	ctx, _, _ := getContextIME.Call(w.hwnd)
	if ctx == 0 {
		return
	}
	defer releaseContextIME.Call(w.hwnd, ctx)
	left, top := int32(x*scale), int32(y*scale)+int32(w.Top())
	bottom := top + int32(h*scale)
	// CANDIDATEFORM with CFS_EXCLUDE, in client pixels.
	form := [8]int32{0, 0x80, left, bottom, left, top, left + max(1, int32(width*scale)), bottom}
	setCandidateIME.Call(ctx, uintptr(unsafe.Pointer(&form)))
}
