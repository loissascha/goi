//go:build cgo && !sdl3

package mobile

import "C"

import (
	"image"
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/loissascha/goi/internal/a11y"
	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/iosui"
)

func init() { mainCalls = iosui.Calls }

// Edit state shared with GoiView. Only bounded non-secret previews leave Go.
const (
	selected = 1 << (8 + iota)
	hasText
	password
	readOnly
	composing
	canGoBack
)

//export GoiWait
func GoiWait() { <-redraw }

//export GoiBrowserFrames
func GoiBrowserFrames() *C.char { return C.CString(string(browserFrames(false))) }

//export GoiBrowserReport
func GoiBrowserReport(data unsafe.Pointer, n C.int) { browserReport(C.GoBytes(data, n)) }

//export GoiAccessibleAction
func GoiAccessibleAction(id *C.char, n C.int, action *C.char) C.int {
	if a11y.MobileAction(C.GoStringN(id, n), C.GoString(action)) {
		return 1
	}
	return 0
}

var accessibilityScale float32 // published to UIKit by synchronous draw

//export GoiAccessibility
func GoiAccessibility(scale *C.float) *C.char {
	data := a11y.MobileSnapshot(accessibilityScale != float32(*scale))
	*scale = C.float(accessibilityScale)
	if len(data) == 0 {
		return nil
	}
	return C.CString(string(data))
}

// UIKit can supply preferences before the Go window is registered.
var preferences struct {
	reduced bool
	scale   float32
}

//export GoiPreferences
func GoiPreferences(reduced C.int, scale C.float) {
	preferences.reduced = reduced != 0
	preferences.scale = min(2, max(.8, float32(scale)))
}

//export GoiOpenURL
func GoiOpenURL(raw *C.char) {
	receiveURL(C.GoString(raw))
}

//export GoiControllerButton
func GoiControllerButton(button C.int) {
	dispatch(func(w *Window) (bool, error) {
		if button == 0 {
			if !w.Input.Back() {
				w.Fullscreen = false
			}
			return false, nil
		}
		closed, err := w.event(12, int(button), 0, 0, "")
		w.showKeyboard = button == 23 && w.Input.Editing()
		return closed, err
	})
}

// USB HID keyboard usages from UIKey. Printable input and clipboard
// commands still go through UIKit so a key cannot insert text twice.
//
//export GoiKey
func GoiKey(usage, mods C.int) C.int {
	var handled C.int
	dispatch(func(w *Window) (bool, error) {
		in := &w.Input
		m := backend.Modifiers(mods)
		shift := m&backend.Shift != 0
		switch usage {
		case 41:
			in.Escape()
		case 43:
			in.Tab(shift, w.height)
		case 40, 44, 88:
			if in.Editing() {
				if usage != 44 && w.editorFlags&formEditor != 0 {
					in.Key(backend.KeyEnter, shift)
					break
				}
				return false, nil
			}
			in.DPad(backend.KeyEnter, w.height)
		case 79, 80, 81, 82:
			key := [...]backend.Key{backend.KeyRight, backend.KeyLeft, backend.KeyDown, backend.KeyUp}[usage-79]
			if in.NavigateKey(key, m, false) {
				break
			}
			if !in.Editing() {
				in.DPad(key, w.height)
			} else if !in.EditMotion(key, m) {
				in.Key(key, shift)
			}
		case 42, 76:
			if !in.Editing() {
				return false, nil
			}
			key := backend.KeyDelete
			if usage == 42 {
				key = backend.KeyBackspace
			}
			if !in.EditMotion(key, m) {
				in.Key(key, shift)
			}
		default:
			return false, nil
		}
		handled = 1
		w.revealCaret = true
		w.showKeyboard = in.Editing()
		return false, nil
	})
	return handled
}

// Scene inactivity interrupts gestures, but is not a request to leave the
// editor. Reopen the keyboard only if UIKit was editing before suspension
// and the same window still has an editable target on its next frame.
//
//export GoiSuspend
func GoiSuspend(editing C.int) {
	dispatch(func(w *Window) (bool, error) {
		w.touch.Reset()
		w.Input.CancelDrag()
		w.showKeyboard = editing != 0 && w.Input.Editing()
		w.State(false, w.Fullscreen, false)
		return false, nil
	})
}

//export GoiPanEnded
func GoiPanEnded(id C.longlong, x, y, vx, vy C.float, rate C.double) {
	dispatch(func(w *Window) (bool, error) {
		if w.touch.PanEnded(&w.Config, int(id), float32(x), float32(y), float32(vx), float32(vy), float64(rate), time.Now()) {
			return false, nil
		}
		return w.event(1, int(id), float32(x), float32(y), "")
	})
}

//export GoiTouch
func GoiTouch(kind C.int, id C.longlong, x, y C.float) {
	dispatch(func(w *Window) (bool, error) {
		if kind == 10 || kind == 11 { // handle drag or edit menu
			w.revealCaret = true
		}
		return w.event(int(kind), int(id), float32(x), float32(y), "")
	})
}

//export GoiPreview
func GoiPreview(out *C.int) *C.char {
	var text backend.EditorText
	dispatch(func(w *Window) (bool, error) { text = w.preview; return false, nil })
	if !text.Available {
		return nil
	}
	// UIKit counts UTF-16 code units; the Go editor uses UTF-8 bytes.
	units := func(n int) C.int {
		var count C.int
		for _, r := range text.Text[:n] {
			count++
			if r > 0xffff {
				count++
			}
		}
		return count
	}
	dst := unsafe.Slice(out, 3)
	dst[0], dst[1], dst[2] = units(text.Anchor), units(text.Cursor), C.int(len(text.Text))
	return C.CString(text.Text)
}

//export GoiSelect
func GoiSelect(start, end C.int) {
	dispatch(func(w *Window) (bool, error) {
		w.Input.SelectUTF16(int(start), int(end))
		w.revealCaret = true
		return false, nil
	})
}

//export GoiMarked
func GoiMarked(data *C.char, length, start, end C.int) {
	text := C.GoStringN(data, length)
	runes := func(units C.int) int {
		for i, r := range text {
			if units <= 0 {
				return utf8.RuneCountInString(text[:i])
			}
			units--
			if r > 0xffff {
				units--
			}
		}
		return utf8.RuneCountInString(text)
	}
	a, b := runes(start), runes(end)
	dispatch(func(w *Window) (bool, error) {
		w.Input.Preedit(text, a, b-a)
		w.revealCaret = true
		return false, nil
	})
}

//export GoiText
func GoiText(data *C.char, length C.int) {
	text := C.GoStringN(data, length)
	dispatch(func(w *Window) (bool, error) {
		w.revealCaret = true
		switch text {
		case "\b":
			w.Input.Key(backend.KeyBackspace, false)
		case "\n":
			w.Input.Key(backend.KeyEnter, false)
		default:
			w.Input.Text(text)
		}
		return false, nil
	})
}

// UIKit owns the retained bitmap and takes a snapshot after the synchronous
// draw. Never keep a slice of this memory in the frame history.
//
//export GoiDraw
func GoiDraw(p unsafe.Pointer, width, height C.int, scale C.float, fresh C.int, handles *C.float) C.int {
	// Each endpoint is (x, top, height) in UIKit points. A zero height
	// hides a clipped endpoint. Start doubles as the menu anchor at a caret.
	points := unsafe.Slice(handles, 6)
	clear(points)
	w, h := int(width), int(height)
	if w <= 0 || h <= 0 || scale <= 0 || w > (256<<20)/4/h {
		return 0
	}
	dst := &image.RGBA{Rect: image.Rect(0, 0, w, h), Stride: 4 * w}
	if p != nil {
		dst.Pix = unsafe.Slice((*byte)(p), 4*w*h)
	}
	var flags int
	dispatch(func(win *Window) (bool, error) {
		if p == nil && win.gpu == nil {
			return false, nil
		}
		var closed bool
		var err error
		win.touch.Reduced = preferences.reduced
		if preferences.reduced {
			win.touch.Coasting = false
		}
		if win.systemScale == 0 {
			win.systemScale = 1
		}
		if preferences.scale > 0 && preferences.scale != win.systemScale {
			// Scale the entire control so larger text retains its hit area.
			// Preserve the application's scale and any pinch magnification.
			factor := preferences.scale / win.systemScale
			win.Scale *= factor
			win.touch.Base *= factor
			win.systemScale = preferences.scale
			win.touch.Reset()
			win.Input.CancelDrag()
			fresh = 1
		}
		flags, closed, err = win.frame(dst, float32(scale), fresh != 0, true, time.Now())
		if !closed && err == nil {
			if win.Input.CanBack != nil && win.Input.CanBack() {
				flags |= canGoBack
			}
			accessibilityScale = win.Scale
			h := win.Input.TextHandles()
			if win.Input.Composing() {
				flags |= composing
			}
			if h.Selected {
				flags |= selected
			}
			if h.HasText {
				flags |= hasText
			}
			if h.Password {
				flags |= password
			}
			if h.ReadOnly {
				flags |= readOnly
			}
			for i, v := range h.Start {
				points[i] = C.float(v * win.Scale)
				points[i+3] = C.float(h.End[i] * win.Scale)
			}
		}
		return closed, err
	})
	return C.int(flags)
}
