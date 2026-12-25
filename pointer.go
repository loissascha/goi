package goi

import (
	"time"

	"github.com/loissascha/goi/internal/backend"
)

// CanvasOptions opts a custom control into input that would otherwise scroll
// its parent or require retaining motion history.
type CanvasOptions struct {
	Cursor       Cursor // zero uses the control's normal cursor
	UseSpace     bool   // reserve Space for a held tool instead of keyboard activation
	Pen          bool   // request X11 pressure polling and Wayland tablet events
	CaptureWheel bool   // consume scroll over the visible area, in logical pixels
	Samples      bool   // retain up to 4096 ordered samples per draw
}

type Cursor uint8

const (
	CursorAuto Cursor = iota
	CursorPointer
	CursorText
	CursorResizeHorizontal
	CursorCrosshair
	CursorResizeVertical
	CursorResizeNWSE
	CursorResizeNESW
	CursorGrab
	CursorGrabbing
	CursorMove
	CursorNotAllowed
	CursorWait
	CursorDefault
)

func (t target) cursor() Cursor {
	if c := t.canvas.Cursor; c != CursorAuto {
		if c >= CursorDefault {
			return 0
		}
		return c
	}
	if t.edit {
		return CursorText
	}
	if t.slider {
		return CursorResizeHorizontal
	}
	return CursorPointer
}

func (s *windowState) cursor() Cursor {
	id := s.capture
	if id == "" {
		id = s.middle
	}
	if id == "" {
		id = s.right
	}
	if id == "" {
		id = s.hit(s.x, s.y)
	}
	for _, t := range s.targets {
		if t.id == id {
			return t.cursor()
		}
	}
	return 0
}

type MouseButtons uint8

const (
	LeftButton MouseButtons = 1 << iota
	MiddleButton
	RightButton
)

func (p Pointer) Down(b MouseButtons) bool         { return p.Buttons&b != 0 }
func (p Pointer) JustPressed(b MouseButtons) bool  { return p.Pressed&b != 0 }
func (p Pointer) JustReleased(b MouseButtons) bool { return p.Released&b != 0 }

type PointerDevice uint8

const (
	DeviceMouse PointerDevice = iota
	DevicePen
	DeviceEraser
)

// PenState describes the active tool. Pressure is normalized to [0,1] only
// when HasPressure is true. ID is backend-local and may be zero if unknown.
type PenState = backend.PenState

type PointerEventKind uint8

const (
	PointerMove PointerEventKind = iota
	PointerPress
	PointerRelease
	PointerCancel
	PointerWheel
)

// PointerSample records delivery time, local coordinates and state after
// a movement or button transition. Times are not hardware timestamps.
type PointerSample struct {
	DeltaX, DeltaY float32 // Logical motion since the preceding pointer event.
	Kind           PointerEventKind
	Button         MouseButtons // changed button for press/release; canceled mask for cancel
	WheelX, WheelY float32      // logical pixels, positive right/down
	Time           time.Time
	X, Y           float32
	Buttons        MouseButtons
	Modifiers      Modifiers
	Pen            PenState
}

// Samples borrows the current frame's samples. Copy to retain them.
func (p Pointer) Samples() []PointerSample {
	if p.history == nil {
		return nil
	}
	return p.history.samples
}

type pointerInput struct {
	wantSamples, wantPen, hasCustom bool
	middle, right                   string
	middleItem                      string
	mods                            Modifiers
	pen                             PenState
	pointers                        map[string]*pointerFrame
}

type pointerFrame struct {
	wheelX, wheelY    float32
	dx, dy, wx, wy    float32
	pressed, released MouseButtons
	cancelled         bool
	samples           []PointerSample
}

func (u *UI) configurePointer(id string, o CanvasOptions) {
	if n := len(u.targets); n > 0 {
		t := &u.targets[n-1]
		if t.id == u.widgetID(id) {
			t.canvas, t.custom = o, true
		}
	}
}

func (i *input) customTarget(id string) *target {
	if i.hasCustom && id != "" {
		for j := len(i.targets) - 1; j >= 0; j-- {
			t := &i.targets[j]
			if t.id == id && t.custom {
				return t
			}
		}
	}
	return nil
}

func (i *input) pointerFrame(id string) *pointerFrame {
	if i.pointers == nil {
		i.pointers = make(map[string]*pointerFrame)
	}
	if i.pointers[id] == nil {
		i.pointers[id] = new(pointerFrame)
	}
	return i.pointers[id]
}

func (i *input) buttons(id string) (b MouseButtons) {
	if i.capture == id {
		b |= LeftButton
	}
	if i.middle == id {
		b |= MiddleButton
	}
	if i.right == id {
		b |= RightButton
	}
	return
}

func (i *input) populate(p *Pointer, id string) {
	p.Buttons, p.Modifiers = i.buttons(id), i.mods
	if i.pen.InRange {
		p.Device, p.DeviceID, p.Pen = DevicePen, i.pen.ID, i.pen
		if i.pen.Eraser {
			p.Device = DeviceEraser
		}
	}
	if f := i.pointers[id]; f != nil {
		p.DeltaX, p.DeltaY, p.WheelX, p.WheelY = f.dx, f.dy, f.wx, f.wy
		p.WheelAt = Point{X: f.wheelX, Y: f.wheelY}
		p.Pressed, p.Released, p.Cancelled, p.history = f.pressed, f.released, f.cancelled, f
	}
}

func (i *input) sample(t *target, f *pointerFrame, s PointerSample) {
	if !t.canvas.Samples {
		return
	}
	s.Time, s.X, s.Y = i.now(), i.x-t.full.X, i.y-t.full.Y
	s.Modifiers, s.Pen = i.mods, i.pen
	if len(f.samples) < 4096 {
		f.samples = append(f.samples, s)
	} else {
		f.samples[len(f.samples)-1] = s
	}
}

func (i *input) transition(id string, b MouseButtons, down bool) {
	if t := i.customTarget(id); t != nil {
		f := i.pointerFrame(id)
		buttons := i.buttons(id)
		if down {
			if buttons == b {
				f.dx, f.dy = 0, 0
			}
			f.pressed |= b
		} else {
			f.released |= b
			buttons &^= b
		}
		kind := PointerRelease
		if down {
			kind = PointerPress
		}
		i.sample(t, f, PointerSample{Kind: kind, Button: b, Buttons: buttons})
	}
}

func (i *input) auxiliary(x, y float32, middle, down bool) {
	i.x, i.y = x, y
	owner, b := &i.right, RightButton
	if middle {
		owner, b = &i.middle, MiddleButton
		if !down && i.middleItem != "" {
			t := i.targetAt(x, y)
			if i.popup == nil && t != nil && t.id == i.middle && t.collection != nil {
				if h := t.collection.hit(x, y); !h.disabled && h.id == i.middleItem {
					i.send(t.id, action{middle: true, item: h.id})
				}
			}
			i.middle, i.middleItem = "", ""
			return
		}
	}
	if down {
		if i.popup != nil {
			return
		}
		t := i.targetAt(x, y)
		if t == nil {
			return
		}
		if middle && t.collection != nil {
			if h := t.collection.hit(x, y); !h.disabled && h.id != "" {
				i.middle, i.middleItem = t.id, h.id
			}
			return
		}
		if !t.custom {
			return
		}
		*owner, i.focus = t.id, t.id
	}
	i.transition(*owner, b, down)
	if !down {
		*owner = ""
	}
}

func (i *input) pointerMotion(dx, dy float32) {
	if !i.hasCustom {
		return
	}
	ids := [3]string{i.capture, i.middle, i.right}
	if ids == [3]string{} && i.popup == nil {
		ids[0] = i.hit(i.x, i.y)
	}
	for j, id := range ids {
		if id == "" || j > 0 && id == ids[0] || j == 2 && id == ids[1] {
			continue
		}
		if t := i.customTarget(id); t != nil {
			f := i.pointerFrame(id)
			f.dx += dx
			f.dy += dy
			i.sample(t, f, PointerSample{Kind: PointerMove, Buttons: i.buttons(id), DeltaX: dx, DeltaY: dy})
		}
	}
}

func (i *input) canvasScroll(dx, dy float32) bool {
	if !i.hasCustom || i.popup != nil {
		return false
	}
	t := i.customTarget(i.hit(i.x, i.y))
	if t == nil || !t.canvas.CaptureWheel {
		return false
	}
	f := i.pointerFrame(t.id)
	f.wx += dx
	f.wy += dy
	f.wheelX, f.wheelY = i.x-t.full.X, i.y-t.full.Y
	i.sample(t, f, PointerSample{Kind: PointerWheel, Buttons: i.buttons(t.id), WheelX: dx, WheelY: dy})
	return true
}

func (i *input) cancelPointers() {
	ids := [3]string{i.capture, i.middle, i.right}
	for j, id := range ids {
		if j > 0 && id == ids[0] || j == 2 && id == ids[1] {
			continue
		}
		if t := i.customTarget(id); t != nil {
			f := i.pointerFrame(id)
			f.cancelled = true
			i.sample(t, f, PointerSample{Kind: PointerCancel, Button: i.buttons(id)})
		}
	}
	i.middle, i.middleItem, i.right = "", "", ""
}

func (i *input) finishPointers(seen map[string]bool) {
	i.wantSamples, i.wantPen, i.hasCustom = false, false, false
	for _, t := range i.targets {
		i.wantSamples = i.wantSamples || t.canvas.Samples
		i.wantPen = i.wantPen || t.canvas.Pen
		i.hasCustom = i.hasCustom || t.custom
	}
	if !seen[i.middle] {
		i.middle, i.middleItem = "", ""
	}
	if !seen[i.right] {
		i.right = ""
	}
	for id, f := range i.pointers {
		if !seen[id] {
			delete(i.pointers, id)
			continue
		}
		*f = pointerFrame{samples: f.samples[:0]}
	}
}
