//go:build !sdl3

package web

import (
	"fmt"
	"math"
	"syscall/js"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/loissascha/goi/internal/backend"
)

func (w *Window) updateCursor() {
	names := [...]string{"auto", "pointer", "text", "ew-resize", "crosshair", "ns-resize", "nwse-resize", "nesw-resize", "grab", "grabbing", "move", "not-allowed", "wait", "default"}
	if i := int(w.Cursor()); i < len(names) {
		w.canvas.Get("style").Set("cursor", names[i])
	}
}

func (w *Window) focus() {
	target := w.canvas
	if w.Input.Editing() {
		target = w.editor
		target.Call("removeAttribute", "aria-hidden")
	}
	target.Call("focus", map[string]any{"preventScroll": true})
	if target.Equal(w.canvas) {
		w.editor.Call("setAttribute", "aria-hidden", "true")
	}
}

// A frame can request focus or remove the focused editor without a DOM
// event. Only transfer focus within Goi; leave other page controls alone.
func (w *Window) syncEditor(doc, rect js.Value) {
	active := doc.Get("activeElement")
	if !active.Equal(w.canvas) && !active.Equal(w.editor) {
		return
	}
	editing := w.Input.Editing()
	if editing != active.Equal(w.editor) {
		w.focus()
	}
	if editing {
		x, y, _, h := w.Input.TextCaret()
		left := rect.Get("left").Float() + float64(x*w.Scale)
		top := rect.Get("top").Float() + float64((y+h)*w.Scale)
		w.editor.Get("style").Set("transform", fmt.Sprintf("translate(%.1fpx,%.1fpx)", left, top))
	}
}

func (w *Window) bindInput(doc js.Value) {
	// A real editable element receives composed text, virtual keyboard input
	// and paste. The application string and selection stay in Goi.
	t := doc.Call("createElement", "textarea")
	w.editor = t
	t.Set("id", "goi-input")
	t.Set("tabIndex", -1)
	t.Set("spellcheck", false)
	t.Set("autocapitalize", "off")
	t.Set("autocomplete", "off")
	t.Call("setAttribute", "autocorrect", "off")
	t.Call("setAttribute", "aria-label", w.Title)
	t.Get("style").Set("cssText", "position:fixed;left:0;top:0;width:1px;height:1px;opacity:0;pointer-events:none;font-size:16px")
	doc.Get("body").Call("appendChild", t)
	w.cleanup = append(w.cleanup, func() { t.Call("remove") })
	in := &w.Input
	for _, el := range []js.Value{t, w.canvas} {
		w.listen(el, "focus", func(js.Value) { w.setFocused(true) })
		w.listen(el, "blur", func(e js.Value) {
			to := e.Get("relatedTarget")
			if !to.Equal(t) && !to.Equal(w.canvas) {
				w.touch.Reset()
				w.composing = false
				t.Set("value", "")
				in.Blur()
				w.setFocused(false)
			}
		})
		w.listen(el, "keydown", w.key)
		w.listen(el, "keyup", w.key)
		w.listen(el, "paste", func(e js.Value) {
			e.Call("preventDefault")
			text := e.Get("clipboardData").Call("getData", "text/plain").String()
			in.Paste(func() (string, error) { return text, nil })
		})
	}
	w.listen(t, "compositionstart", func(js.Value) { w.composing = true })
	w.listen(t, "compositionupdate", func(e js.Value) {
		s := e.Get("data").String()
		in.Preedit(s, utf8.RuneCountInString(s), 0)
	})
	w.listen(t, "compositionend", func(e js.Value) {
		if w.composing {
			in.Preedit("", 0, 0)
			if s := e.Get("data").String(); s != "" {
				in.Text(s)
			}
		}
		w.composing = false
		t.Set("value", "")
	})
	w.listen(t, "beforeinput", func(e js.Value) {
		if w.composing {
			return
		}
		switch e.Get("inputType").String() {
		case "deleteWordBackward":
			in.Key(backend.KeyDeleteWordLeft, false)
		case "deleteWordForward":
			in.Key(backend.KeyDeleteWordRight, false)
		case "deleteContentBackward":
			in.Key(backend.KeyBackspace, false)
		case "deleteContentForward":
			in.Key(backend.KeyDelete, false)
		case "insertLineBreak", "insertParagraph":
			in.Key(backend.KeyEnter, false)
		default:
			return
		}
		e.Call("preventDefault")
	})
	w.listen(t, "input", func(e js.Value) {
		if !w.composing {
			if s := t.Get("value").String(); s != "" && e.Get("inputType").String() != "insertFromComposition" {
				in.Text(s)
			}
			t.Set("value", "")
		}
	})
	for _, name := range []string{"pointerdown", "pointermove", "pointerup", "pointercancel", "pointerleave", "wheel"} {
		w.listen(w.canvas, name, w.pointer)
	}
	w.listen(w.canvas, "contextmenu", func(e js.Value) { e.Call("preventDefault") })
	w.focus()
}

func modifiers(e js.Value) backend.Modifiers {
	return backend.Mods(e.Get("shiftKey").Bool(), e.Get("ctrlKey").Bool() || e.Get("metaKey").Bool(), e.Get("altKey").Bool(), false)
}

// Chromium reports ordinary mouse wheels in pixel mode too. A single
// notch typically has deltaY=100 and wheelDeltaY=-120. Keep small,
// fractional and diagonal trackpad gestures on the direct path.
func pixelWheelStep(e js.Value, x, y float64) bool {
	if x != 0 && y != 0 || e.Get("ctrlKey").Truthy() {
		return false
	}
	delta, legacy := math.Abs(y), "wheelDeltaY"
	if x != 0 {
		delta, legacy = math.Abs(x), "wheelDeltaX"
	}
	if delta < 48 || math.Trunc(delta) != delta {
		return false
	}
	if v := e.Get(legacy); v.Type() == js.TypeNumber && v.Float() != 0 {
		ticks := math.Abs(v.Float())
		if ticks == 3*delta {
			return false // Chromium's continuous pixel-to-wheel conversion
		}
		if math.Mod(ticks, 120) == 0 {
			return true
		}
	}
	return math.Mod(delta, 100) == 0 || math.Mod(delta, 120) == 0
}

func (w *Window) pointer(e js.Value) {
	kind := e.Get("type").String()
	touch := e.Get("pointerType").String() == "touch"
	if !touch && kind != "wheel" && !e.Get("isPrimary").Bool() {
		return
	}
	in := &w.Input
	in.SetMods(modifiers(e))
	r := w.canvas.Call("getBoundingClientRect")
	x := float32(e.Get("clientX").Float()-r.Get("left").Float()) / w.Scale
	y := float32(e.Get("clientY").Float()-r.Get("top").Float()) / w.Scale
	if touch {
		if kind == "pointerleave" {
			return
		}
		e.Call("preventDefault")
		if kind == "pointerdown" && e.Get("isTrusted").Bool() {
			w.canvas.Call("setPointerCapture", e.Get("pointerId"))
		}
		w.touch.Handle(&w.Config, w.focus, kind, e.Get("pointerId").Int(), x*w.Scale, y*w.Scale, time.Now())
		return
	}
	if kind == "wheel" || kind == "pointerdown" {
		w.touch.Coasting = false
	}
	switch kind {
	case "pointercancel":
		in.CancelDrag()
	case "pointerleave":
		in.Motion(-1, -1)
	case "pointermove":
		in.Motion(x, y)
	case "wheel":
		e.Call("preventDefault")
		in.SetPosition(x, y)
		unit := 1 / w.Scale
		scroll := in.Scroll
		mode := e.Get("deltaMode").Int()
		dx, dy := e.Get("deltaX").Float(), e.Get("deltaY").Float()
		switch mode {
		case 0:
			if pixelWheelStep(e, dx, dy) {
				scroll = in.ScrollSteps
			}
		case 1:
			unit = in.LineHeight
			scroll = in.ScrollSteps
		case 2:
			unit = w.logicalHeight
			scroll = in.ScrollSteps
		}
		if w.touch.Reduced {
			scroll = in.Scroll
		}
		scroll(float32(dx)*unit, float32(dy)*unit)
	default:
		if in.OpenLink != nil && e.Get("button").Int() >= 3 {
			return // let the browser traverse its own history
		}
		e.Call("preventDefault")
		down := kind == "pointerdown"
		if button := e.Get("button").Int(); down && in.OpenLink != nil && (button == 1 || button == 0 && modifiers(e).Ctrl()) && in.OpenLink(x, y) {
			return
		}
		if down && e.Get("isTrusted").Bool() {
			w.canvas.Call("setPointerCapture", e.Get("pointerId"))
		}
		switch button := e.Get("button").Int(); button {
		case 0:
			in.Button(x, y, down)
		case 1, 2:
			in.Auxiliary(x, y, button == 1, down)
		}
		if down {
			w.focus()
		}
	}
}

var keys = map[string]backend.Key{
	"ArrowLeft": backend.KeyLeft, "ArrowRight": backend.KeyRight,
	"ArrowUp": backend.KeyUp, "ArrowDown": backend.KeyDown,
	"Home": backend.KeyHome, "End": backend.KeyEnd,
	"Backspace": backend.KeyBackspace, "Delete": backend.KeyDelete,
	"Enter": backend.KeyEnter, " ": backend.KeySpace,
}

func (w *Window) key(e js.Value) {
	if w.composing || e.Get("isComposing").Bool() {
		return
	}
	in := &w.Input
	m := modifiers(e)
	in.SetMods(m)
	name := e.Get("key").String()
	k := keys[name]
	down, repeat := e.Get("type").String() == "keydown", e.Get("repeat").Bool()
	var ch rune
	switch name {
	case "Tab":
		ch = backend.Tab
	case "Escape":
		ch = backend.Escape
	default:
		if utf8.RuneCountInString(name) == 1 {
			ch, _ = utf8.DecodeRuneInString(name)
			ch = unicode.ToUpper(ch)
			if down {
				in.Command(ch, m, repeat)
			}
		}
	}
	in.Track(uint32(e.Get("keyCode").Int()), ch, k, down, repeat)
	if !down {
		return
	}
	switch {
	case in.OpenLink != nil && m == backend.Alt && (k == backend.KeyLeft || k == backend.KeyRight):
		return // browser Back/Forward, including leaving the application
	case in.NavigateKey(k, m, repeat):
	case in.EditMotion(k, m):
	case name == "Tab":
		in.Tab(m.Shift(), w.logicalHeight)
		w.focus()
	case name == "Escape":
		in.Escape()
	case m.Ctrl():
		if !in.Editing() || m.Alt() {
			return
		}
		switch ch {
		case 'A':
			in.Key(backend.KeySelectAll, false)
		case 'C':
			if !repeat {
				in.Key(backend.KeyCopy, false)
			}
		case 'X':
			if !repeat {
				in.Key(backend.KeyCut, false)
			}
		case 'Z', 'Y':
			// Handled by Command.
		default:
			return // including browser paste
		}
	case k == backend.KeySpace && in.Editing():
		return // textarea input inserts the space
	case k != backend.KeyNone:
		in.Key(k, m.Shift())
	default:
		return
	}
	e.Call("preventDefault")
}

func (w *Window) copyText(s string) bool {
	// Goi deletes a cut selection only on synchronous success. A pending
	// Clipboard API promise alone can't provide that guarantee.
	doc := js.Global().Get("document")
	if doc.Get("activeElement").Equal(w.editor) && doc.Get("execCommand").Truthy() && !w.composing {
		w.editor.Set("value", s)
		w.editor.Call("select")
		copied := doc.Call("execCommand", "copy").Bool()
		w.editor.Set("value", "")
		if copied {
			return true
		}
	}
	c := js.Global().Get("navigator").Get("clipboard")
	if c.Truthy() && c.Get("writeText").Truthy() {
		c.Call("writeText", s).Call("catch", js.Global().Get("console").Get("warn"))
	}
	// An asynchronous write cannot confirm success for destructive cut.
	return false
}
