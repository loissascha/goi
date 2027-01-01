//go:build !ios && !sdl3

package cocoa

import (
	"github.com/ebitengine/purego/objc"
	"github.com/loissascha/goi/internal/backend"
)

type Event struct {
	Start, Length                           int
	Code                                    uint32
	Pen                                     backend.PenState
	Target                                  string
	Paths                                   []string
	Kind                                    int
	X, Y                                    float32
	ScrollX, ScrollY                        float32
	Control                                 bool
	Text                                    string
	Shift, Command, Option, Repeat, Precise bool
}

// NSEventType values.
const (
	Down       = 1
	Up         = 2
	RightDown  = 3
	RightUp    = 4
	MiddleDown = 25
	MiddleUp   = 26
	Move       = 5
	Drag       = 6
	Key        = 10
	KeyUp      = 11
	Scroll     = 22
)

// Synthetic event kinds outside the NSEventType range.
const (
	Leave = 100 + iota
	Blur
	Paste
	EditMenu
	BackPress
	ForwardPress
	Preedit
	Commit
)

func nativeEvent(e id, kind int) Event {
	flags := msg(e, "modifierFlags")
	return Event{Kind: kind, Shift: flags&(1<<17) != 0, Control: flags&(1<<18) != 0,
		Option: flags&(1<<19) != 0, Command: flags&(1<<20) != 0}
}

func trackPointer(_ id, action objc.SEL, e id) {
	w := windows[msg(e, "window")]
	if w == nil || w.closed || w.blocked() {
		return
	}
	if action == sel("mouseExited:") {
		w.events = append(w.events, nativeEvent(e, Leave))
		return
	}
	p := objc.Send[point](e, sel("locationInWindow"))
	b := objc.Send[rect](w.view, sel("bounds"))
	ev := nativeEvent(e, Move)
	ev.X, ev.Y = float32(p.X), float32(b.H-p.Y)
	w.events = append(w.events, ev)
}

func (w *Window) input(e id) bool {
	ev := nativeEvent(e, int(msg(e, "type")))
	if len(w.browsers) > 0 && (ev.Kind == Key || ev.Kind == KeyUp) && w.browserFocused() {
		return false
	}
	switch ev.Kind {
	case 12: // flagsChanged
		w.events = append(w.events, ev)
		return false
	case Down, Up, RightDown, RightUp, MiddleDown, MiddleUp, 7, 27, Move, Drag, Scroll:
		if ev.Kind != Scroll && objc.Send[int16](e, sel("subtype")) == 1 { // NSEventSubtypeTabletPoint
			ev.Pen = backend.PenState{ID: uint64(msg(e, "deviceID")), InRange: true,
				HasPressure: true, Pressure: min(1, max(0, objc.Send[float32](e, sel("pressure")))),
				Buttons: uint32(msg(e, "buttonMask")) >> 1}
		}
		if ev.Kind >= MiddleDown && msg(e, "buttonNumber") != 2 {
			if button := msg(e, "buttonNumber"); w.Routing && ev.Kind == MiddleDown && (button == 3 || button == 4) {
				ev.Kind = BackPress
				if button == 4 {
					ev.Kind = ForwardPress
				}
				w.events = append(w.events, ev)
				return true
			}
			return false
		}
		if ev.Kind == 7 || ev.Kind == 27 {
			ev.Kind = Drag
		}
		p := objc.Send[point](e, sel("locationInWindow"))
		if len(w.browsers) > 0 && !w.dragging {
			for _, browser := range w.browsers {
				c := browser.clip
				if p.X >= c.X && p.Y >= c.Y && p.X < c.X+c.W && p.Y < c.Y+c.H {
					return false
				}
			}
			if ev.Kind == Down && w.browserFocused() {
				msg(w.obj, "makeFirstResponder:", 0)
			}
		}
		b := objc.Send[rect](w.view, sel("bounds"))
		if !w.dragging && ev.Kind != Drag && ev.Kind != MiddleUp && ev.Kind != RightUp && (p.X < 0 || p.Y < 0 || p.X >= b.W || p.Y >= b.H) {
			return false
		}
		ev.X, ev.Y = float32(p.X), float32(b.H-p.Y)
		if ev.Kind == Down {
			// Goi consumes the click before AppKit's normal ordering path.
			if keyWindow() != w {
				msg(w.obj, "makeKeyAndOrderFront:", 0)
			}
			// Start a system drag synchronously, while AppKit still owns
			// the original mouse-down event. Never retain it across frames.
			if w.dragArea != nil && !w.fullscreen() && w.dragArea(ev.X, ev.Y) {
				if msg(e, "clickCount") == 2 {
					if msg(w.obj, "styleMask")&8 != 0 {
						msg(w.obj, "zoom:", 0)
					}
				} else {
					msg(w.obj, "performWindowDragWithEvent:", e)
				}
				return true
			}
			w.dragging = true
		} else if ev.Kind == Drag && w.dragging && msg(e, "type") == Drag {
			// A file drag is declared during layout. Keep only the most
			// recent leftMouseDragged event for AppKit's dragging session.
			if w.dragEvent != 0 {
				msg(w.dragEvent, "release")
			}
			w.dragEvent = msg(e, "retain")
		} else if ev.Kind == Up {
			if !w.dragging {
				return false
			}
			w.dragging = false
			if w.dragEvent != 0 {
				msg(w.dragEvent, "release")
				w.dragEvent = 0
			}
		} else if ev.Kind == Scroll {
			ev.ScrollX = -float32(objc.Send[float64](e, sel("scrollingDeltaX")))
			ev.ScrollY = -float32(objc.Send[float64](e, sel("scrollingDeltaY")))
			ev.Precise = flag(e, "hasPreciseScrollingDeltas")
		}
	case KeyUp:
		ev.Code = uint32(objc.Send[uint16](e, sel("keyCode")))
		w.events = append(w.events, ev)
		return false
	case Key:
		ev.Code = uint32(objc.Send[uint16](e, sel("keyCode")))
		ev.Repeat = flag(e, "isARepeat")
		ev.Text = text(msg(e, "characters"))
		if !ev.Command && !ev.Control && w.interpret(e, ev) {
			return true
		}
		if ev.Option || ev.Command {
			// Option can change the character produced by Delete. Use
			// virtual key codes only for these non-printing editing keys.
			switch objc.Send[uint16](e, sel("keyCode")) {
			case 51:
				ev.Text = "\x7f"
			case 117:
				ev.Text = "\uf728"
			case 123:
				ev.Text = "\uf702"
			case 124:
				ev.Text = "\uf703"
			default:
				if ev.Command {
					ev.Text = text(msg(e, "charactersIgnoringModifiers"))
				}
			}
		}
		if ev.Command {
			switch ev.Text {
			case "w":
				if ev.Repeat {
					return true
				}
				if ev.Shift || ev.Option || ev.Control || w.HandlesCloseKey != nil && w.HandlesCloseKey() {
					w.events = append(w.events, ev)
				} else {
					msg(w.obj, "performClose:", 0)
				}
				return true
			case "q", "m", "h", ",":
				return false
			case "a", "c", "x", "v", "\uf702", "\uf703", "\x7f", "\uf728":
			default:
				w.events = append(w.events, ev)
				return false // also let AppKit process its menu equivalents
			}
		}
	default:
		return false
	}
	w.events = append(w.events, ev)
	// AppKit also needs mouse movement to manage native cursor rectangles.
	return ev.Kind != Move
}

var editCommands = []struct{ title, action, key string }{
	{"Cut", "cut:", "x"}, {"Copy", "copy:", "c"},
	{"Paste", "paste:", "v"}, {"Select All", "selectAll:", "a"},
}

func (w *Window) SetEditor(focused, selected bool) {
	w.editing, w.selected = focused, selected
}

func validateMenuItem(_ id, _ objc.SEL, item id) bool {
	action := objc.Send[objc.SEL](item, sel("action"))
	for _, entry := range editCommands {
		if action == sel(entry.action) {
			w := keyWindow()
			if w != nil && !w.closed && !w.blocked() && len(w.browsers) > 0 && w.browserFocused() {
				receiver := msg(app, "targetForAction:", action)
				return receiver != 0 && receiver != target
			}
			return w != nil && !w.closed && !w.blocked() && w.editing &&
				(w.selected || entry.key == "v" || entry.key == "a")
		}
	}
	return true
}

func editAction(_ id, action objc.SEL, _ id) {
	w := keyWindow()
	if w != nil && !w.closed && !w.blocked() && len(w.browsers) > 0 && w.browserFocused() {
		// The application delegate is also Goi's Edit menu target. Don't
		// route an unhandled action back into this method.
		if receiver := msg(app, "targetForAction:", action); receiver != 0 && receiver != target {
			msg(app, "sendAction:to:from:", action, receiver, 0)
		}
		return
	}
	if w == nil || w.closed || w.blocked() || !w.editing {
		return
	}
	for _, entry := range editCommands {
		if action == sel(entry.action) {
			w.events = append(w.events, Event{Kind: EditMenu, Text: entry.key})
			Wake()
			return
		}
	}
}

func Copy(s string) bool {
	p := msg(class("NSPasteboard"), "generalPasteboard")
	msg(p, "clearContents")
	return objc.Send[bool](p, sel("setString:forType:"), str(s), str("public.utf8-plain-text"))
}
