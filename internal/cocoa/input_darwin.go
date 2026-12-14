//go:build goicocoa && !sdl3

package cocoa

import "github.com/ebitengine/purego/objc"

type Event struct {
	Paths                           []string
	Kind                            int
	X, Y                            float32
	ScrollY                         float32
	Text                            string
	Shift, Command, Repeat, Precise bool
}

// NSEventType values.
const (
	Down   = 1
	Up     = 2
	Move   = 5
	Drag   = 6
	Key    = 10
	Scroll = 22
)

func (w *Window) input(e id) bool {
	ev := Event{Kind: int(msg(e, "type"))}
	switch ev.Kind {
	case Down, Up, Move, Drag, Scroll:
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
		ev.Repeat = flag(e, "isARepeat")
		ev.Text = text(msg(e, "characters"))
		if ev.Command {
			ev.Text = text(msg(e, "charactersIgnoringModifiers"))
			switch ev.Text {
			case "w":
				msg(w.obj, "performClose:", 0)
				return true
			case "a", "c", "x", "v":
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

func Copy(s string) bool {
	p := msg(class("NSPasteboard"), "generalPasteboard")
	msg(p, "clearContents")
	return objc.Send[bool](p, sel("setString:forType:"), str(s), str("public.utf8-plain-text"))
}

func Paste() (string, error) {
	p := msg(class("NSPasteboard"), "generalPasteboard")
	return text(msg(p, "stringForType:", str("public.utf8-plain-text"))), nil
}
