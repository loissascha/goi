//go:build !ios && !sdl3 && !gogpu

package cocoa

import "github.com/ebitengine/purego/objc"

type Event struct {
	Target                                  string
	Paths                                   []string
	Kind                                    int
	X, Y                                    float32
	ScrollY                                 float32
	Text                                    string
	Shift, Command, Option, Repeat, Precise bool
}

// NSEventType values.
const (
	Down      = 1
	Up        = 2
	RightDown = 3
	Move      = 5
	Drag      = 6
	Key       = 10
	Scroll    = 22
)

// Synthetic event kinds outside the NSEventType range.
const (
	Leave = 100 + iota
	Blur
	Paste
)

func trackPointer(_ id, action objc.SEL, e id) {
	w := activeWindow
	if w == nil || w.closed || msg(e, "window") != w.obj || activePanel != nil {
		return
	}
	if action == sel("mouseExited:") {
		w.events = append(w.events, Event{Kind: Leave})
		return
	}
	p := objc.Send[point](e, sel("locationInWindow"))
	b := objc.Send[rect](w.view, sel("bounds"))
	w.events = append(w.events, Event{Kind: Move, X: float32(p.X), Y: float32(b.H - p.Y)})
}

func (w *Window) input(e id) bool {
	ev := Event{Kind: int(msg(e, "type"))}
	switch ev.Kind {
	case Down, Up, RightDown, Move, Drag, Scroll:
		p := objc.Send[point](e, sel("locationInWindow"))
		b := objc.Send[rect](w.view, sel("bounds"))
		if !w.dragging && (p.X < 0 || p.Y < 0 || p.X >= b.W || p.Y >= b.H) {
			return false
		}
		ev.X, ev.Y = float32(p.X), float32(b.H-p.Y)
		if ev.Kind == Down {
			msg(w.obj, "makeKeyWindow")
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
		} else if ev.Kind == Up {
			if !w.dragging {
				return false
			}
			w.dragging = false
		} else if ev.Kind == Scroll {
			ev.ScrollY = -float32(objc.Send[float64](e, sel("scrollingDeltaY")))
			ev.Precise = flag(e, "hasPreciseScrollingDeltas")
		}
	case Key:
		flags := msg(e, "modifierFlags")
		ev.Shift, ev.Command = flags&(1<<17) != 0, flags&(1<<20) != 0
		ev.Option = flags&(1<<19) != 0
		ev.Repeat = flag(e, "isARepeat")
		ev.Text = text(msg(e, "characters"))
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
				msg(w.obj, "performClose:", 0)
				return true
			case "a", "c", "x", "v", "\uf702", "\uf703", "\x7f", "\uf728":
			default:
				return false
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
			w := activeWindow
			return w != nil && !w.closed && activePanel == nil && w.editing &&
				(w.selected || entry.key == "v" || entry.key == "a")
		}
	}
	return true
}

func editAction(_ id, action objc.SEL, _ id) {
	w := activeWindow
	if w == nil || w.closed || activePanel != nil || !w.editing {
		return
	}
	for _, entry := range editCommands {
		if action == sel(entry.action) {
			w.events = append(w.events, Event{Kind: Key, Command: true, Text: entry.key})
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
