//go:build !android && !sdl3

package linuxui

import (
	"unicode"

	"github.com/loissascha/goi/internal/backend"
)

func Deliver(in *backend.Input, e Event, zoom, height float32) {
	if e.WithPen && in.Pen != nil {
		in.Pen(e.Pen)
	}
	mods := backend.Mods(e.Shift, e.Ctrl, e.Alt, e.Super)
	switch e.Kind {
	case Preedit, Commit:
		if in.EditorID == nil {
			return
		}
		if id, _ := in.EditorID(); id == "" || id != e.Target {
			return
		}
		if e.Kind == Preedit {
			in.Preedit(e.Text, e.Start, e.Length)
		} else {
			in.Text(e.Text)
		}
	case BackPress, ForwardPress:
		if in.Navigate != nil {
			in.Navigate(e.Kind == ForwardPress)
		}
	case Modifiers:
		in.SetMods(mods)
	case Motion:
		if e.WithMods {
			in.SetMods(mods)
		}
		in.Motion(e.X/zoom, e.Y/zoom)
	case Press, Release:
		x, y := in.Position()
		in.Button(x, y, e.Kind == Press)
	case RightPress, RightRelease, MiddlePress, MiddleRelease:
		x, y := in.Position()
		in.Auxiliary(x, y, e.Kind == MiddlePress || e.Kind == MiddleRelease, e.Kind == MiddlePress || e.Kind == RightPress)
	case Scroll:
		if e.X == 0 && e.Y == 0 {
			in.ScrollSteps(e.Horizontal*in.LineHeight, e.Lines*in.LineHeight)
		} else {
			in.Scroll(e.X/zoom+e.Horizontal*in.LineHeight, e.Y/zoom+e.Lines*in.LineHeight)
		}
	case Paste:
		in.PasteTo(e.Target, e.Text)
	case Leave:
		in.SetPosition(-1, -1)
		in.CancelDrag()
	case Blur:
		in.Blur()
	case KeyRelease:
		in.Track(e.Code, 0, 0, false, false)
	case Key:
		ch := e.Rune
		if e.Sym != 0 && e.Sym <= 255 {
			ch = rune(e.Sym)
		}
		in.Command(ch, mods, e.Repeat)
		switch e.Sym {
		case 0xff09, 0xfe20:
			ch = backend.Tab
		case 0xff1b:
			ch = backend.Escape
		}
		in.Track(e.Code, ch, keys[e.Sym], true, e.Repeat)
		if in.NavigateKey(keys[e.Sym], mods, e.Repeat) || in.EditMotion(keys[e.Sym], mods) {
			return
		}
		if e.Ctrl || e.Super {
			if !backend.EditChord(mods, e.Repeat) {
				return
			}
			switch e.Sym {
			case 'a', 'A':
				in.Key(backend.KeySelectAll, false)
			case 'c', 'C':
				in.Key(backend.KeyCopy, false)
			case 'x', 'X':
				in.Key(backend.KeyCut, false)
			}
			return
		}
		switch e.Sym {
		case 0xff09, 0xfe20: // Tab, ISO_Left_Tab
			in.Tab(e.Sym == 0xfe20, height)
		case 0xff1b:
			in.Escape()
		default:
			if k := keys[e.Sym]; k != backend.KeyNone && !(e.Repeat && k == backend.KeySpace) {
				in.Key(k, e.Shift)
			}
			if unicode.IsPrint(e.Rune) {
				in.Text(string(e.Rune))
			}
		}
	}
}

// XKB keysyms independent of the physical keyboard layout.
var keys = map[uint32]backend.Key{
	0xff52: backend.KeyUp, 0xff54: backend.KeyDown,
	0xff0d: backend.KeyEnter, 0xff8d: backend.KeyEnter, 0x20: backend.KeySpace, 0xff08: backend.KeyBackspace,
	0xffff: backend.KeyDelete, 0xff51: backend.KeyLeft, 0xff53: backend.KeyRight, 0xff50: backend.KeyHome, 0xff57: backend.KeyEnd,
}
