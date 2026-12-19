//go:build !sdl3 && !gogpu

package win32

import (
	"unsafe"

	"github.com/loissascha/goi/internal/titlebar"
	"golang.org/x/sys/windows"
)

var (
	getPlacement = user.NewProc("GetWindowPlacement")
	setPlacement = user.NewProc("SetWindowPlacement")
	// GWL_STYLE is a 32-bit value even on 64-bit Windows. SetWindowLongPtrW
	// is only a macro on 32-bit Windows.
	setStyle     = user.NewProc("SetWindowLongW")
	getMonitor   = user.NewProc("MonitorFromWindow")
	monitorInfo  = user.NewProc("GetMonitorInfoW")
	dwmAttribute = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
)

type monitor struct {
	size         uint32
	bounds, work windows.Rect
	flags        uint32
}

func (w *Window) monitor() (monitor, error) {
	m, _, _ := getMonitor.Call(w.hwnd, 2)
	var info monitor
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, e := monitorInfo.Call(m, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return info, e
	}
	return info, nil
}

// Older Windows 10 builds use attribute 19; unsupported versions keep the
// system caption color. Custom captions are painted by Goi.
func (w *Window) captionTheme(dark bool) {
	if w.Bar != nil || dwmAttribute.Find() != nil {
		return
	}
	var value int32
	if dark {
		value = 1
	}
	for _, id := range []uintptr{20, 19} {
		if hr, _, _ := dwmAttribute.Call(w.hwnd, id, uintptr(unsafe.Pointer(&value)), 4); int32(hr) >= 0 {
			return
		}
	}
}

type placement struct {
	size, flags, show      uint32
	minX, minY, maxX, maxY int32
	normal                 windows.Rect
}

func (w *Window) Handle() uintptr { return w.hwnd }
func (w *Window) barPixels() int  { return (w.BarHeight*int(w.dpi) + 48) / 96 }
func (w *Window) Top() int {
	if w.full {
		return 0
	}
	return w.barPixels()
}

func (w *Window) restore() error {
	if w.full {
		return w.fullscreen(false)
	}
	showWindow.Call(w.hwnd, 9)
	return nil
}

func (w *Window) fullscreen(enable bool) error {
	if enable == w.full {
		return nil
	}
	const (
		gwlStyle     = ^uintptr(15)
		frameChanged = 0x20
	)
	if enable {
		info, err := w.monitor()
		if err != nil {
			return err
		}
		w.placement.size = uint32(unsafe.Sizeof(w.placement))
		if ok, _, e := getPlacement.Call(w.hwnd, uintptr(unsafe.Pointer(&w.placement))); ok == 0 {
			return e
		}
		if w.placement.show == 3 {
			showWindow.Call(w.hwnd, 9)
		}
		w.full = true
		if prev, _, e := setStyle.Call(w.hwnd, gwlStyle, 0x90000000); uint32(prev) == 0 {
			return e
		}
		r := info.bounds
		if ok, _, e := setPos.Call(w.hwnd, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), frameChanged); ok == 0 {
			return e
		}
	} else {
		w.full = false
		if prev, _, e := setStyle.Call(w.hwnd, gwlStyle, w.style|0x10000000); uint32(prev) == 0 {
			return e
		}
		// A monitor may have been disconnected during fullscreen. Avoid
		// restoring the normal window entirely outside the virtual desktop.
		r := &w.placement.normal
		if m, _, _ := user.NewProc("MonitorFromRect").Call(uintptr(unsafe.Pointer(r)), 0); m == 0 {
			if info, err := w.monitor(); err == nil {
				width, height := min(r.Right-r.Left, info.work.Right-info.work.Left), min(r.Bottom-r.Top, info.work.Bottom-info.work.Top)
				r.Left, r.Top = info.bounds.Left, info.bounds.Top // WINDOWPLACEMENT uses workspace coordinates
				r.Right, r.Bottom = r.Left+width, r.Top+height
			}
		}
		if ok, _, e := setPlacement.Call(w.hwnd, uintptr(unsafe.Pointer(&w.placement))); ok == 0 {
			return e
		}
		if ok, _, e := setPos.Call(w.hwnd, 0, 0, 0, 0, 0, frameChanged|0x17); ok == 0 {
			return e
		}
	}
	return nil
}

func (w *Window) windowMessage(id, wp, lp uintptr) (uintptr, bool) {
	switch id {
	case 0x24: // WM_GETMINMAXINFO
		if w.full || w.dpi == 0 {
			return 0, false
		}
		var info struct{ reserved, maxSize, maxPos, minTrack, maxTrack [2]int32 }
		p, n := (*byte)(unsafe.Pointer(&info)), unsafe.Sizeof(info)
		if windows.ReadProcessMemory(windows.CurrentProcess(), lp, p, n, nil) != nil {
			return 0, false
		}
		// With the non-client area removed, the normal overscan of a
		// maximized thick frame would clip the top of the custom bar.
		if w.Bar != nil {
			if m, err := w.monitor(); err == nil {
				info.maxPos = [2]int32{m.work.Left - m.bounds.Left, m.work.Top - m.bounds.Top}
				info.maxSize = [2]int32{m.work.Right - m.work.Left, m.work.Bottom - m.work.Top}
			}
		}
		x, y, err := w.outer(max(1, w.MinWidth), max(1, w.MinHeight))
		if err != nil {
			w.err = err
			return 0, false
		}
		if w.MinWidth > 0 {
			info.minTrack[0] = int32(x)
		}
		if w.MinHeight > 0 || w.Bar != nil {
			info.minTrack[1] = int32(y)
		}
		x, y, err = w.outer(w.MaxWidth, w.MaxHeight)
		if err != nil {
			w.err = err
			return 0, false
		}
		if w.MaxWidth > 0 {
			info.maxTrack[0] = int32(x)
		}
		if w.MaxHeight > 0 {
			info.maxTrack[1] = int32(y)
		}
		return 0, windows.WriteProcessMemory(windows.CurrentProcess(), lp, p, n, nil) == nil
	case 0x2e0: // WM_DPICHANGED
		var r windows.Rect
		if wp&0xffff != 0 && windows.ReadProcessMemory(windows.CurrentProcess(), lp, (*byte)(unsafe.Pointer(&r)), unsafe.Sizeof(r), nil) == nil {
			w.dpi = wp & 0xffff
			w.active = true
			if ok, _, err := setPos.Call(w.hwnd, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0x14); ok == 0 {
				w.err = err
			}
		}
		return 0, true
	case 0x83: // WM_NCCALCSIZE: retain native style and let Goi draw the caption
		if w.Bar != nil && !w.full {
			return 0, true
		}
	case 0x84: // WM_NCHITTEST
		if w.Bar == nil || w.full {
			return 0, false
		}
		pt := [2]int32{int32(int16(lp)), int32(int16(lp >> 16))}
		screenToClient.Call(w.hwnd, uintptr(unsafe.Pointer(&pt)))
		x, y := pt[0], pt[1]
		zoomed, _, _ := isZoomed.Call(w.hwnd)
		if !w.FixedSize && zoomed == 0 {
			var r windows.Rect
			getClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
			margin := int32(6 * w.dpi / 96)
			row, col := 1, 1
			if x < margin {
				col = 0
			} else if x >= r.Right-margin {
				col = 2
			}
			if y < margin {
				row = 0
			} else if y >= r.Bottom-margin {
				row = 2
			}
			if hit := [3][3]uintptr{{13, 12, 14}, {10, 0, 11}, {16, 15, 17}}[row][col]; hit != 0 {
				return hit, true
			}
		}
		scale := w.Scale * float32(w.dpi) / 96
		if int(y) < w.Top() && w.Bar.ButtonAt(float32(x)/scale, float32(y)/scale) == 0 {
			return 2, true
		} // HTCAPTION
		return 1, true
	}
	return 0, false
}

func (w *Window) barInput(id uintptr, x, y float32) bool {
	b := w.Bar
	if b == nil || w.full {
		return false
	}
	if id == wmLeave || id == wmBlur || id == wmLost || id == wmCancel {
		b.Hover(-1, -1)
		if id != wmLeave {
			b.Pressed = 0
		}
		return false
	}
	if id < wmMoveMouse || id > wmWheel {
		return false
	}
	b.Hover(x, y)
	if b.Pressed == 0 && (y >= b.Bounds.H || w.contentDrag) {
		return false
	}
	switch id {
	case wmDown:
		b.Pressed = b.Hit()
	case wmUp:
		button := b.Pressed
		b.Pressed = 0
		if button == b.Hit() {
			switch button {
			case titlebar.CloseButton:
				// Like WM_CLOSE, defer application callbacks until we're out
				// of the potentially reentrant window procedure.
				w.closeRequested = true
			case titlebar.MinimizeButton:
				showWindow.Call(w.hwnd, 6)
			case titlebar.MaximizeButton:
				if z, _, _ := isZoomed.Call(w.hwnd); z != 0 {
					showWindow.Call(w.hwnd, 9)
				} else {
					showWindow.Call(w.hwnd, 3)
				}
			}
		}
	}
	return true
}
