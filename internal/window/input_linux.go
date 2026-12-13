//go:build goiwayland && !sdl3

package window

import (
	"errors"
	"io"
	"unicode/utf8"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

type Kind uint8

const (
	Motion Kind = iota
	Press
	Release
	Scroll
	Leave
	Blur
	Key
)

type Event struct {
	Kind Kind
	X, Y float32
	Sym  uint32
	Rune rune
}

func (c *client) input(id, op uint32, m message) error {
	var e Event
	switch id {
	case c.seat:
		if op != 0 || len(m) < 4 {
			return nil
		}
		caps := m.word(0)
		if caps&1 != 0 && c.pointer == 0 {
			c.pointer = c.id()
			c.send(id, 0, c.pointer)
			if c.cursors != 0 {
				c.cursor = c.id()
				c.send(c.cursors, 1, c.cursor, c.pointer)
			}
		}
		if caps&2 != 0 && c.keyboard == 0 {
			c.keyboard = c.id()
			c.send(id, 1, c.keyboard)
		}
		return c.err
	case c.pointer:
		switch op {
		case 0: // enter
			if len(m) < 16 {
				return io.ErrUnexpectedEOF
			}
			if c.cursor != 0 {
				c.send(c.cursor, 1, m.word(0), 1)
			}
			e = Event{Kind: Motion, X: m.fixed(2), Y: m.fixed(3)}
		case 1:
			e.Kind = Leave
		case 2:
			if len(m) < 12 {
				return io.ErrUnexpectedEOF
			}
			e = Event{Kind: Motion, X: m.fixed(1), Y: m.fixed(2)}
		case 3:
			if len(m) < 16 {
				return io.ErrUnexpectedEOF
			}
			if m.word(2) != 0x110 {
				return nil
			} // BTN_LEFT
			e.Kind = Release
			if m.word(3) != 0 {
				e.Kind = Press
			}
		case 4:
			if len(m) < 12 {
				return io.ErrUnexpectedEOF
			}
			if m.word(1) != 0 {
				return nil
			}
			e = Event{Kind: Scroll, Y: m.fixed(2)}
		default:
			return nil
		}
	case c.keyboard:
		k := &c.keys
		switch op {
		case 0: // keymap
			if len(m) < 8 || len(c.fds) == 0 {
				return io.ErrUnexpectedEOF
			}
			fd := c.fds[0]
			c.fds = c.fds[1:]
			defer unix.Close(fd)
			if m.word(0) != 1 {
				return errors.New("expected an XKB keymap")
			}
			return k.load(fd, int(m.word(1)))
		case 2:
			e.Kind = Blur
		case 3:
			if len(m) < 16 {
				return io.ErrUnexpectedEOF
			}
			if m.word(3) == 0 || k.state == 0 {
				return nil
			}
			code := m.word(2) + 8 // evdev to XKB keycode
			e = Event{Kind: Key, Sym: k.symbol(k.state, code), Rune: rune(k.character(k.state, code))}
			if !utf8.ValidRune(e.Rune) {
				e.Rune = 0
			}
		case 4:
			if len(m) < 20 {
				return io.ErrUnexpectedEOF
			}
			if k.state != 0 {
				k.update(k.state, m.word(1), m.word(2), m.word(3), 0, 0, m.word(4))
			}
			return nil
		default:
			return nil
		}
	}
	c.frame.Events = append(c.frame.Events, e)
	return nil
}

// Load the compositor's layout using the desktop's XKB runtime. The state
// retains the compiled keymap; no Go pointers are retained by the library.
type keyboardState struct {
	lib, state        uintptr
	unref             func(uintptr)
	update            func(uintptr, uint32, uint32, uint32, uint32, uint32, uint32) uint32
	symbol, character func(uintptr, uint32) uint32
}

func (k *keyboardState) close() {
	if k.state != 0 {
		k.unref(k.state)
	}
	if k.lib != 0 {
		purego.Dlclose(k.lib)
	}
	*k = keyboardState{}
}
func (k *keyboardState) load(fd, size int) error {
	if size < 2 || size > 16<<20 {
		return errors.New("invalid XKB keymap size")
	}
	data := make([]byte, size)
	for pos := 0; pos < size; {
		n, err := unix.Pread(fd, data[pos:], int64(pos))
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrUnexpectedEOF
		}
		pos += n
	}
	k.close()
	lib, err := purego.Dlopen("libxkbcommon.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return err
	}
	k.lib = lib
	var context func(uint32) uintptr
	var compile func(uintptr, *byte, uintptr, uint32, uint32) uintptr
	var state func(uintptr) uintptr
	var freeContext, freeMap func(uintptr)
	purego.RegisterLibFunc(&context, lib, "xkb_context_new")
	purego.RegisterLibFunc(&freeContext, lib, "xkb_context_unref")
	purego.RegisterLibFunc(&compile, lib, "xkb_keymap_new_from_buffer")
	purego.RegisterLibFunc(&freeMap, lib, "xkb_keymap_unref")
	purego.RegisterLibFunc(&state, lib, "xkb_state_new")
	purego.RegisterLibFunc(&k.unref, lib, "xkb_state_unref")
	purego.RegisterLibFunc(&k.update, lib, "xkb_state_update_mask")
	purego.RegisterLibFunc(&k.symbol, lib, "xkb_state_key_get_one_sym")
	purego.RegisterLibFunc(&k.character, lib, "xkb_state_key_get_utf32")
	ctx := context(0)
	if ctx == 0 {
		return errors.New("XKB context unavailable")
	}
	defer freeContext(ctx)
	keymap := compile(ctx, &data[0], uintptr(size-1), 1, 0)
	if keymap == 0 {
		return errors.New("cannot compile XKB keymap")
	}
	defer freeMap(keymap)
	k.state = state(keymap)
	if k.state == 0 {
		return errors.New("cannot initialize XKB state")
	}
	return nil
}
