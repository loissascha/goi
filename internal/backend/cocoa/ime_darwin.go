//go:build !ios && !sdl3

package cocoa

import (
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ebitengine/purego/objc"
)

// Use AppKit's own text input client for marked text and candidate
// placement. Its buffer only holds the draft, never the Goi document.
func (w *Window) endInput() {
	if w.imeView != 0 {
		msg(msg(w.imeView, "inputContext"), "discardMarkedText")
		msg(w.imeView, "removeFromSuperview")
		msg(w.imeView, "release")
		w.imeView = 0
	}
	w.imeTarget = ""
}

func (w *Window) InputCaret(target string, x, y, h float32) {
	if target != w.imeTarget {
		w.endInput()
	}
	if target == "" || h <= 0 {
		return
	}
	w.imeTarget = target
	b := objc.Send[rect](w.view, sel("bounds"))
	frame := rect{float64(x), b.H - float64(y+h), 1, float64(h)}
	if w.imeView == 0 {
		v := msg(msg(class("NSTextView"), "alloc"), "initWithFrame:", frame)
		msg(v, "setDrawsBackground:", false)
		msg(v, "setRichText:", false)
		msg(v, "setAllowsUndo:", false)
		msg(v, "setAutomaticTextReplacementEnabled:", false)
		msg(v, "setAutomaticSpellingCorrectionEnabled:", false)
		msg(v, "setAccessibilityElement:", false)
		msg(v, "setAlphaValue:", float64(0))
		msg(w.view, "addSubview:", v)
		w.imeView = v
	} else {
		msg(w.imeView, "setFrame:", frame)
	}
}

type textRange struct{ Location, Length uintptr }

func (w *Window) interpret(e id, ev Event) bool {
	v := w.imeView
	if v == 0 {
		return false
	}
	active := flag(v, "hasMarkedText")
	ch, _ := utf8.DecodeRuneInString(ev.Text)
	if !active && (ch >= 0xf700 && ch <= 0xf8ff || ev.Text != "" && !unicode.IsPrint(ch) || ch == ' ') {
		return false
	}
	msg(v, "interpretKeyEvents:", msg(class("NSArray"), "arrayWithObject:", e))
	value := text(msg(v, "string"))
	if flag(v, "hasMarkedText") {
		marked := objc.Send[textRange](v, sel("markedRange"))
		selected := objc.Send[textRange](v, sel("selectedRange"))
		units := utf16.Encode([]rune(value))
		if marked.Location > uintptr(len(units)) {
			return true
		}
		start := int(marked.Location)
		end := min(len(units), start+int(marked.Length))
		if start > 0 {
			w.events = append(w.events, Event{Kind: Commit, Target: w.imeTarget, Text: string(utf16.Decode(units[:start]))})
			msg(msg(v, "textStorage"), "deleteCharactersInRange:", textRange{0, marked.Location})
		}
		a := max(start, min(end, int(selected.Location)))
		z := max(a, min(end, a+int(selected.Length)))
		w.events = append(w.events, Event{Kind: Preedit, Target: w.imeTarget, Text: string(utf16.Decode(units[start:end])), Start: len(utf16.Decode(units[start:a])), Length: len(utf16.Decode(units[a:z]))})
		return true
	}
	msg(v, "setString:", str(""))
	if !active && value == ev.Text {
		return false
	} // normal tracking and shortcuts
	if value != "" {
		w.events = append(w.events, Event{Kind: Commit, Target: w.imeTarget, Text: value})
	} else if active {
		w.events = append(w.events, Event{Kind: Preedit, Target: w.imeTarget})
	} else {
		return false
	}
	return true
}
