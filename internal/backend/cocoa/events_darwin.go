//go:build !ios && !sdl3

package cocoa

import (
	"unicode"
	"unicode/utf8"

	"github.com/loissascha/goi/internal/backend"
)

var cocoaKeys = map[string]backend.Key{
	"\uf700": backend.KeyUp, "\uf701": backend.KeyDown,
	"\r": backend.KeyEnter, "\x03": backend.KeyEnter, " ": backend.KeySpace, "\x7f": backend.KeyBackspace,
	"\uf728": backend.KeyDelete, "\uf702": backend.KeyLeft, "\uf703": backend.KeyRight, "\uf729": backend.KeyHome, "\uf72b": backend.KeyEnd,
}

var cocoaCommandKeys = map[string]backend.Key{
	"a": backend.KeySelectAll, "c": backend.KeyCopy, "x": backend.KeyCut,
	"\uf702": backend.KeyHome, "\uf703": backend.KeyEnd, "\x7f": backend.KeyDeleteToStart, "\uf728": backend.KeyDeleteToEnd,
}

var cocoaOptionKeys = map[string]backend.Key{
	"\uf702": backend.KeyWordLeft, "\uf703": backend.KeyWordRight, "\x7f": backend.KeyDeleteWordLeft, "\uf728": backend.KeyDeleteWordRight,
}

func (e Event) RequestsPaste() bool {
	if e.Text != "v" {
		return false
	}
	return e.Kind == EditMenu || e.Kind == Key && e.Command && !e.Control && !e.Shift && !e.Option && !e.Repeat
}

func Deliver(in *backend.Input, e Event, zoom, height float32) {
	// Paste completions and menu actions have no physical key transition
	// or modifier snapshot. Keep the last native state intact.
	switch e.Kind {
	case Preedit, Commit:
		if in.EditorID != nil {
			if id, _ := in.EditorID(); id != "" && id == e.Target {
				if e.Kind == Preedit {
					in.Preedit(e.Text, e.Start, e.Length)
				} else {
					in.Text(e.Text)
				}
			}
		}
		return
	case Paste:
		in.PasteTo(e.Target, e.Text)
		return
	case EditMenu:
		if k := cocoaCommandKeys[e.Text]; k != backend.KeyNone {
			in.Key(k, false)
		}
		return
	}
	mods := backend.Mods(e.Shift, e.Control, e.Option, e.Command)
	in.SetMods(mods)
	if in.Pen != nil {
		switch e.Kind {
		case Down, Up, RightDown, RightUp, MiddleDown, MiddleUp, Move, Drag, Leave:
			in.Pen(e.Pen)
		}
	}
	switch e.Kind {
	case BackPress, ForwardPress:
		if in.Navigate != nil {
			in.Navigate(e.Kind == ForwardPress)
		}
		return
	case Leave, Blur:
		// A drag may continue outside the view until mouse-up.
		in.SetPosition(-1, -1)
		if e.Kind == Blur {
			in.Blur()
		}
	case Down, Up:
		in.Button(e.X/zoom, e.Y/zoom, e.Kind == Down)
	case RightDown, RightUp, MiddleDown, MiddleUp:
		in.Auxiliary(e.X/zoom, e.Y/zoom, e.Kind == MiddleDown || e.Kind == MiddleUp, e.Kind == MiddleDown || e.Kind == RightDown)
	case Move, Drag:
		in.Motion(e.X/zoom, e.Y/zoom)
	case Scroll:
		in.SetPosition(e.X/zoom, e.Y/zoom)
		if e.Precise {
			in.Scroll(e.ScrollX/zoom, e.ScrollY/zoom)
		} else {
			in.ScrollSteps(e.ScrollX*in.LineHeight, e.ScrollY*in.LineHeight)
		}
	case KeyUp:
		in.Track(e.Code, 0, 0, false, false)
	case Key:
		var logical rune
		if ch, n := utf8.DecodeRuneInString(e.Text); n > 0 && n == len(e.Text) {
			in.Command(ch, mods, e.Repeat)
			logical = ch
		}
		switch e.Text {
		case "\t", "\x19":
			logical = backend.Tab
		case "\x1b":
			logical = backend.Escape
		}
		in.Track(e.Code, logical, cocoaKeys[e.Text], true, e.Repeat)
		if in.NavigateKey(cocoaKeys[e.Text], mods, e.Repeat) {
			return
		}
		if e.Command {
			if len(e.Text) == 1 && e.Text[0] >= 'a' && e.Text[0] <= 'z' && !backend.EditChord(mods, e.Repeat) {
				return
			}
			if k := cocoaCommandKeys[e.Text]; k != backend.KeyNone {
				in.Key(k, e.Shift)
			}
			return
		}
		if k := cocoaOptionKeys[e.Text]; e.Option && k != backend.KeyNone {
			in.Key(k, e.Shift)
			return
		}
		switch e.Text {
		case "\t", "\x19":
			in.Tab(e.Shift, height)
		case "\x1b":
			in.Escape()
		default:
			if k := cocoaKeys[e.Text]; k != backend.KeyNone && !(e.Repeat && k == backend.KeySpace) {
				in.Key(k, e.Shift)
			}
			if ch, _ := utf8.DecodeRuneInString(e.Text); e.Text != "" && unicode.IsPrint(ch) {
				in.Text(e.Text)
			}
		}
	}
}
