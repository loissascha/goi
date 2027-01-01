//go:build !sdl3

package win32

import (
	"strings"
	"unicode/utf16"
	"unsafe"

	"github.com/loissascha/goi/internal/backend"
)

var (
	setCapture        = user.NewProc("SetCapture")
	releaseCapture    = user.NewProc("ReleaseCapture")
	trackMouse        = user.NewProc("TrackMouseEvent")
	setCursor         = user.NewProc("SetCursor")
	keyState          = user.NewProc("GetKeyState")
	screenToClient    = user.NewProc("ScreenToClient")
	getPointerPenInfo = user.NewProc("GetPointerPenInfo")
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
	wmRightUp   = 0x205
	wmMiddle    = 0x207
	wmMiddleUp  = 0x208
	wmXDown     = 0x20b
	wmWheel     = 0x20a
	wmHWheel    = 0x20e
	wmLost      = 0x215
	wmLeave     = 0x2a3
)

type event struct {
	preedit          string
	pen              backend.PenState
	id, wp, lp       uintptr
	x, y             int32
	shift, ctrl, alt bool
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
	id := [...]uintptr{32512, 32649, 32513, 32644, 32515, 32645, 32642, 32643, 32649, 32646, 32646, 32648, 32514}[w.cursor]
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
	case 0x10f, 0x10e: // WM_IME_COMPOSITION, WM_IME_ENDCOMPOSITION
		if w.Input.Preedit != nil {
			if id == 0x10f {
				e.preedit, e.x, e.y = w.imeDraft()
			}
			w.active = true
			w.pending = append(w.pending, e)
		}
		// Let DefWindowProc generate the committed WM_CHAR exactly once.
		return 0, false
	case 0x245, 0x246, 0x247, 0x24a: // WM_POINTERUPDATE, DOWN, UP, LEAVE
		if w.Input.Pen == nil || getPointerPenInfo.Find() != nil {
			return 0, false
		}
		var info pointerPenInfo
		if ok, _, _ := getPointerPenInfo.Call(wp&0xffff, uintptr(unsafe.Pointer(&info))); ok == 0 {
			return 0, false
		}
		e.pen = backend.PenState{ID: uint64(info.id), InRange: info.flags&2 != 0, Eraser: info.penFlags&6 != 0, Buttons: info.penFlags & 1,
			TiltX: float32(info.tiltX), TiltY: float32(info.tiltY), HasTilt: info.mask&12 == 12,
			HasPressure: info.mask&1 != 0, Pressure: min(1, float32(info.pressure)/1024)}
		e.x, e.y = info.x, info.y
		screenToClient.Call(w.hwnd, uintptr(unsafe.Pointer(&e.x)))
		e.wp = uintptr(info.keys)
		// Handling the entire pointer sequence suppresses promoted mouse events.
		switch id {
		case 0x246:
			e.id = wmDown
		case 0x247:
			e.id = wmUp
		case 0x24a:
			e.id = wmLeave
			e.pen = backend.PenState{}
		default:
			e.id = wmMoveMouse
		}
	case wmCursor:
		if uint16(lp) != 1 {
			return 0, false
		}
		w.applyCursor()
		return 1, true
	case wmXDown:
		if w.Input.Navigate == nil {
			return 0, false
		}
		w.active = true
		w.pending = append(w.pending, e)
		return 1, true
	case wmMoveMouse, wmDown, wmUp, wmRight, wmRightUp, wmMiddle, wmMiddleUp, wmWheel, wmHWheel:
		e.alt = pressed(0x12)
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
		case wmDown, wmRight, wmMiddle:
			setCapture.Call(w.hwnd)
			w.captured = true
		case wmUp, wmRightUp, wmMiddleUp:
			if !w.captured {
				return 0, true
			}
			if wp&0x13 == 0 {
				w.captured = false
				releaseCapture.Call()
			}
		case wmWheel, wmHWheel:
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
	case wmKey, 0x101, 0x104, 0x105: // including WM_SYSKEYDOWN/UP
		e.shift = pressed(0x10)
		e.alt = pressed(0x12)
		e.ctrl = pressed(0x11) && !e.alt // AltGr also sets Ctrl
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
	return 0, id != wmBlur && id != wmCancel && id != wmLost && id != 0x104 && id != 0x105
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
		if e.id == 0x10f || e.id == 0x10e {
			in.Preedit(e.preedit, int(e.x), int(e.y))
			continue
		}
		x, y := float32(e.x)/scale, float32(e.y)/scale
		if w.barInput(e.id, x, y) {
			in.SetPosition(-1, -1)
			continue
		}
		y -= float32(w.Top()) / scale
		if in.Pen != nil && (e.id == wmMoveMouse || e.id == wmDown || e.id == wmUp || e.id == wmLeave) {
			in.Pen(e.pen)
		}
		if e.id >= wmMoveMouse && e.id <= wmHWheel {
			in.SetMods(backend.Mods(e.wp&4 != 0, e.wp&8 != 0, e.alt, false))
		}
		switch e.id {
		case wmMoveMouse:
			in.Motion(x, y)
		case wmDown, wmUp:
			w.contentDrag = e.id == wmDown || e.wp&0x13 != 0
			in.Button(x, y, e.id == wmDown)
		case wmRight, wmRightUp, wmMiddle, wmMiddleUp:
			down := e.id == wmRight || e.id == wmMiddle
			w.contentDrag = down || e.wp&0x13 != 0
			in.Auxiliary(x, y, e.id == wmMiddle || e.id == wmMiddleUp, down)
		case wmWheel, wmHWheel:
			in.SetPosition(x, y)
			raw := int16(e.wp >> 16)
			delta := float32(raw) / 120 * in.LineHeight
			scroll := in.Scroll
			if raw%120 == 0 {
				scroll = in.ScrollSteps
			}
			if e.id == wmHWheel {
				scroll(delta, 0)
			} else {
				scroll(0, -delta)
			}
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
		case wmXDown:
			in.Navigate(e.wp>>16 == 2)
		case 0x104:
			in.SetMods(backend.Mods(e.shift, e.ctrl, e.alt, false))
			in.NavigateKey(keys[e.wp], backend.Mods(e.shift, e.ctrl, e.alt, false), e.lp&(1<<30) != 0)
		case wmKey:
			in.SetMods(backend.Mods(e.shift, e.ctrl, e.alt, false))
			var ch rune
			switch e.wp {
			case 9:
				ch = backend.Tab
			case 27:
				ch = backend.Escape
			}
			if e.wp >= 'A' && e.wp <= 'Z' || e.wp >= '0' && e.wp <= '9' {
				ch = rune(e.wp)
				in.Command(rune(e.wp), backend.Mods(e.shift, e.ctrl, e.alt, false), e.lp&(1<<30) != 0)
			}
			in.Track(uint32(e.wp), ch, keys[e.wp], true, e.lp&(1<<30) != 0)
			if e.ctrl && e.wp >= 'A' && e.wp <= 'Z' && (e.alt || e.shift || e.lp&(1<<30) != 0) {
				continue
			}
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
		case 0x101, 0x105:
			in.SetMods(backend.Mods(e.shift, e.ctrl, e.alt, false))
			in.Track(uint32(e.wp), 0, 0, false, false)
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
