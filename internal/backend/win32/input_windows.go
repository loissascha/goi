//go:build goiwin32 && !gogpu && !sdl3

package win32

import (
	"strings"
	"unicode/utf16"
	"unsafe"

	"github.com/loissascha/goi/internal/backend"
)

var (
	setCapture     = user.NewProc("SetCapture")
	releaseCapture = user.NewProc("ReleaseCapture")
	trackMouse     = user.NewProc("TrackMouseEvent")
	setCursor      = user.NewProc("SetCursor")
	keyState       = user.NewProc("GetKeyState")
	screenToClient = user.NewProc("ScreenToClient")
)

const (
	wmBlur      = 0x08
	wmCancel    = 0x1f
	wmCursor    = 0x20
	wmKey       = 0x100
	wmChar      = 0x102
	wmUniChar   = 0x109
	wmMoveMouse = 0x200
	wmDown      = 0x201
	wmUp        = 0x202
	wmRight     = 0x204
	wmWheel     = 0x20a
	wmLost      = 0x215
	wmLeave     = 0x2a3
)

type event struct {
	id, wp, lp  uintptr
	x, y        int32
	shift, ctrl bool
}

type inputState struct {
	pending, spare     []event
	tracking, captured bool
	contentDrag        bool
	high               uint16
}

func pressed(vk uintptr) bool {
	v, _, _ := keyState.Call(vk)
	return v&0x8000 != 0
}

func (w *Window) applyCursor() {
	id := [...]uintptr{32512, 32649, 32513, 32644}[w.cursor] // arrow, hand, I-beam, size WE
	c, _, _ := loadCursor.Call(0, id)
	setCursor.Call(c)
}

func (w *Window) SetCursor(cursor int) {
	if cursor != w.cursor {
		w.cursor = cursor
		if w.tracking && !w.captured {
			w.applyCursor()
		}
	}
}

// Keep reentrant Win32 notifications away from widget and frame callbacks.
// TranslateMessage + DefWindowProc own layout/dead keys and default IME
// composition; accept committed WM_CHAR only, never the IME result twice.
func (w *Window) inputMessage(id, wp, lp uintptr) (uintptr, bool) {
	e := event{id: id, wp: wp, lp: lp}
	switch id {
	case wmCursor:
		if uint16(lp) != 1 {
			return 0, false
		}
		w.applyCursor()
		return 1, true
	case wmMoveMouse, wmDown, wmUp, wmRight, wmWheel:
		e.x, e.y = int32(int16(lp)), int32(int16(lp>>16))
		switch id {
		case wmMoveMouse:
			if !w.tracking {
				t := struct {
					size, flags uint32
					hwnd        uintptr
					hover       uint32
				}{flags: 2, hwnd: w.hwnd}
				t.size = uint32(unsafe.Sizeof(t))
				ok, _, _ := trackMouse.Call(uintptr(unsafe.Pointer(&t)))
				w.tracking = ok != 0
			}
		case wmDown:
			setCapture.Call(w.hwnd)
			w.captured = true
		case wmUp:
			if !w.captured {
				return 0, true
			}
			w.captured = false
			releaseCapture.Call()
		case wmWheel:
			screenToClient.Call(w.hwnd, uintptr(unsafe.Pointer(&e.x)))
		}
	case wmLeave:
		w.tracking = false
		if w.captured {
			return 0, true
		}
	case wmBlur, wmLost, wmCancel:
		if id == wmLost && !w.captured {
			return 0, false
		}
		if w.captured {
			w.captured = false
			if id != wmLost {
				releaseCapture.Call()
			}
		}
	case wmKey:
		e.shift = pressed(0x10)
		e.ctrl = pressed(0x11) && !pressed(0x12) // AltGr also sets Ctrl
	case wmUniChar:
		if wp == 0xffff {
			return 1, true
		}
	case wmChar:
	default:
		return 0, false
	}
	w.active = true
	w.pending = append(w.pending, e)
	return 0, id != wmBlur && id != wmCancel && id != wmLost
}

var keys = map[uintptr]backend.Key{
	8: backend.KeyBackspace, 13: backend.KeyEnter, 32: backend.KeySpace,
	35: backend.KeyEnd, 36: backend.KeyHome, 37: backend.KeyLeft, 38: backend.KeyUp,
	39: backend.KeyRight, 40: backend.KeyDown, 46: backend.KeyDelete,
}
var shortcuts = map[uintptr]backend.Key{
	'A': backend.KeySelectAll, 'C': backend.KeyCopy, 'X': backend.KeyCut,
	37: backend.KeyWordLeft, 39: backend.KeyWordRight, 8: backend.KeyDeleteWordLeft, 46: backend.KeyDeleteWordRight,
}

func (w *Window) deliver(scale, height float32) {
	events := w.pending
	w.pending = w.spare[:0]
	in := &w.Input
	for _, e := range events {
		x, y := float32(e.x)/scale, float32(e.y)/scale
		if w.barInput(e.id, x, y) {
			in.SetPosition(-1, -1)
			continue
		}
		y -= float32(w.Top()) / scale
		switch e.id {
		case wmMoveMouse:
			in.Motion(x, y)
		case wmDown, wmUp:
			w.contentDrag = e.id == wmDown
			in.Button(x, y, e.id == wmDown)
		case wmRight:
			in.ContextClick(x, y)
		case wmWheel:
			in.SetPosition(x, y)
			in.Wheel(-float32(int16(e.wp>>16)) / 120 * in.LineHeight)
		case wmLeave:
			in.SetPosition(-1, -1)
		case wmBlur:
			w.contentDrag = false
			w.high = 0
			in.Blur()
			in.SetPosition(-1, -1)
		case wmCancel, wmLost:
			w.contentDrag = false
			in.CancelDrag()
		case wmKey:
			for range max(1, int(uint16(e.lp))) {
				switch {
				case e.ctrl && e.wp == 'V':
					in.Paste(readText)
				case e.ctrl:
					if k := shortcuts[e.wp]; k != 0 {
						in.Key(k, e.shift)
					}
				case e.wp == 9:
					in.Tab(e.shift, height)
				case e.wp == 27:
					in.Escape()
				default:
					if k := keys[e.wp]; k != 0 && !(k == backend.KeySpace && e.lp&(1<<30) != 0) {
						in.Key(k, e.shift)
					}
				}
			}
		case wmChar, wmUniChar:
			r := rune(e.wp)
			if e.id == wmChar && r >= 0xd800 && r <= 0xdbff {
				w.high = uint16(r)
				continue
			}
			if w.high != 0 && r >= 0xdc00 && r <= 0xdfff {
				r = utf16.DecodeRune(rune(w.high), r)
			}
			w.high = 0
			if r >= 32 && r != 127 {
				in.Text(strings.Repeat(string(r), max(1, int(uint16(e.lp)))))
			}
		}
	}
	w.spare = events[:0]
}
