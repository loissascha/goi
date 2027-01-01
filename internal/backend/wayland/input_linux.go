//go:build !android && !sdl3 && (goiwayland || !goix11)

package wayland

import (
	"errors"
	"io"
	"time"
	"unicode/utf8"

	"github.com/ebitengine/purego"
	"github.com/loissascha/goi/internal/backend/linuxui"
	"golang.org/x/sys/unix"
)

type Kind = linuxui.Kind
type Event = linuxui.Event
type Cursor = linuxui.Cursor

const (
	Motion           = linuxui.Motion
	Press            = linuxui.Press
	Release          = linuxui.Release
	Scroll           = linuxui.Scroll
	Leave            = linuxui.Leave
	Blur             = linuxui.Blur
	Key              = linuxui.Key
	Paste            = linuxui.Paste
	Drop             = linuxui.Drop
	RightPress       = linuxui.RightPress
	Default          = linuxui.Default
	Pointer          = linuxui.Pointer
	Text             = linuxui.Text
	ResizeHorizontal = linuxui.ResizeHorizontal
)

func (c *client) setCursor(shape Cursor) {
	if c.cursor != 0 && c.inside && shape != c.shape {
		if shape == linuxui.Hidden {
			c.send(c.pointer, 0, c.enterSerial, 0, 0, 0) // wl_pointer.set_cursor(NULL)
		} else {
			c.send(c.cursor, 1, c.enterSerial, uint32(shape))
		}
		c.shape = shape
	}
}

type scrollAxis struct{ pixels, lines, x, horizontal float32 }

func (a *scrollAxis) finish() Event {
	e := Event{Kind: Scroll, Lines: a.lines}
	e.Horizontal = a.horizontal
	if a.horizontal == 0 {
		e.X = a.x
	}
	if a.lines == 0 {
		e.Y = a.pixels
	}
	*a = scrollAxis{}
	return e
}

func (c *client) keyboardLost() {
	c.setKeyboardFocus(false)
	c.repeat.stop()
	c.clipboard.serial = 0
	c.clipboard.read.close()
	c.clipboard.desktop.close()
}

func (k *keyboardState) event(code uint32) Event {
	const effective = 1 << 3 // XKB_STATE_MODS_EFFECTIVE
	e := Event{Kind: Key, Code: code, Sym: k.symbol(k.state, code), Rune: rune(k.character(k.state, code)),
		Alt: k.active(k.state, "Mod1", effective) > 0, Super: k.active(k.state, "Mod4", effective) > 0,
		Shift: k.active(k.state, "Shift", effective) > 0, Ctrl: k.active(k.state, "Control", effective) > 0}
	if !utf8.ValidRune(e.Rune) {
		e.Rune = 0
	}
	return e
}

// A hidden surface may not get a frame callback for a long time. Collapse
// consecutive motion, but never move it across a button or focus transition.
func (c *client) enqueue(e Event) error {
	events := c.frame.Events
	if n := len(events); n > 0 && e.Kind == Motion && events[n-1].Kind == Motion && (n >= 4096 || c.geometry.WantSamples == nil || !c.geometry.WantSamples()) {
		events[n-1] = e
		return nil
	}
	if len(events) >= 16384 {
		return errors.New("Wayland input queue full while waiting for a frame")
	}
	c.frame.Events = append(events, e)
	return nil
}

const (
	hasPointer  = 1
	hasKeyboard = 2
)

func (c *client) updateSeat(caps uint32) error {
	lost := c.capabilities &^ caps
	c.capabilities = caps
	if lost&hasPointer != 0 {
		c.clipboard.press = 0
		c.inside = false
		c.axis = scrollAxis{}
		if err := c.enqueue(Event{Kind: Leave}); err != nil {
			return err
		}
		if c.cursor != 0 {
			c.destroy(c.cursor, 0)
			c.cursor = 0
		}
		if c.seatVersion >= 3 && c.pointer != 0 {
			c.destroy(c.pointer, 1)
			c.pointer = 0
		}
	}
	if lost&hasKeyboard != 0 {
		c.keyboardLost()
		if err := c.enqueue(Event{Kind: Blur}); err != nil {
			return err
		}
		c.keys.close()
		if c.seatVersion >= 3 && c.keyboard != 0 {
			c.forgetKeyboard()
			c.destroy(c.keyboard, 0)
			c.keyboard = 0
		}
	}
	// Before v3 the device objects have no release request. Keep them
	// dormant until capabilities return instead of leaking one per hotplug.
	if caps&hasPointer != 0 {
		if c.pointer == 0 {
			c.pointer = c.id()
			c.send(c.seat, 0, c.pointer)
		}
		if c.cursors != 0 && c.cursor == 0 {
			c.cursor = c.id()
			c.send(c.cursors, 1, c.cursor, c.pointer)
		}
	}
	if caps&hasKeyboard != 0 && c.keyboard == 0 {
		c.keyboard = c.id()
		// Pre-v4 keyboards never send repeat_info.
		if c.seatVersion < 4 {
			c.repeat.configure(25, 600)
		} else {
			c.repeat.configure(0, 0)
		}
		c.send(c.seat, 1, c.keyboard)
	}
	return c.err
}

func (c *client) forgetKeyboard() {
	if c.oldKeyboards == nil {
		c.oldKeyboards = make(map[uint32]bool)
	}
	c.oldKeyboards[c.keyboard] = true
}

func (c *client) removeSeat() error {
	if c.ime.id != 0 {
		c.destroy(c.ime.id, 0)
		c.ime = textInput{manager: c.ime.manager}
	}
	if c.tablet.id != 0 {
		for id := range c.tablet.tools {
			c.send(id, 1)
		}
		for id := range c.tablet.devices {
			c.send(id, 0)
		}
		c.destroy(c.tablet.id, 0)
		c.tablet = tabletSeat{manager: c.tablet.manager}
		if err := c.enqueue(Event{Kind: Leave, WithPen: true}); err != nil {
			return err
		}
	}
	c.clipboard.detach()
	if err := c.updateSeat(0); err != nil {
		return err
	}
	if c.keyboard != 0 {
		c.forgetKeyboard()
	}
	if c.seatVersion >= 5 {
		c.destroy(c.seat, 3)
	}
	c.seat, c.seatName, c.seatVersion, c.pointer, c.keyboard = 0, 0, 0, 0, 0
	return c.err
}

func (c *client) input(id, op uint32, m message) error {
	var e Event
	switch id {
	case c.seat:
		if op != 0 {
			return nil
		}
		if len(m) != 4 {
			return io.ErrUnexpectedEOF
		}
		return c.updateSeat(m.word(0))
	case c.pointer:
		if c.capabilities&hasPointer == 0 {
			return nil
		}
		switch op {
		case 0: // enter
			if len(m) < 16 {
				return io.ErrUnexpectedEOF
			}
			c.enterSerial, c.inside, c.shape = m.word(0), true, 0
			c.setCursor(Default)
			e = Event{Kind: Motion, X: m.fixed(2), Y: m.fixed(3)}
		case 1:
			c.inside = false
			c.clipboard.press = 0
			c.axis = scrollAxis{}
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
			if button := m.word(2); button >= 0x113 && button <= 0x116 {
				if m.word(3) == 0 {
					return nil
				}
				e.Kind = linuxui.BackPress
				if button == 0x114 || button == 0x115 {
					e.Kind = linuxui.ForwardPress
				}
				break
			}
			if m.word(2) == 0x111 || m.word(2) == 0x112 {
				e.Kind = linuxui.RightRelease
				if m.word(3) != 0 {
					e.Kind = RightPress
				}
				if m.word(2) == 0x112 {
					e.Kind = linuxui.MiddleRelease
					if m.word(3) != 0 {
						e.Kind = linuxui.MiddlePress
					}
				}
				break
			}
			if m.word(2) != 0x110 {
				return nil
			} // BTN_LEFT
			e.Kind = Release
			c.clipboard.press = 0
			e.Serial, e.Time = m.word(0), m.word(1)
			if m.word(3) != 0 {
				e.Kind = Press
				c.clipboard.serial = e.Serial
				c.clipboard.press = e.Serial
				c.repeat.stop()
			}
		case 4:
			if len(m) < 12 {
				return io.ErrUnexpectedEOF
			}
			if m.word(1) == 1 {
				if c.seatVersion >= 5 {
					c.axis.x += m.fixed(2)
					return nil
				}
				return c.enqueue(Event{Kind: Scroll, X: m.fixed(2)})
			}
			if c.seatVersion >= 5 {
				c.axis.pixels += m.fixed(2)
				return nil
			}
			e = Event{Kind: Scroll, Y: m.fixed(2)}
		case 5: // frame: prefer wheel steps over duplicate axis distances
			e = c.axis.finish()
			if e.Lines == 0 && e.Y == 0 && e.X == 0 && e.Horizontal == 0 {
				return nil
			}
		case 8, 9: // axis_discrete, axis_value120
			if len(m) < 8 {
				return io.ErrUnexpectedEOF
			}
			if m.word(0) <= 1 {
				lines := float32(int32(m.word(1)))
				if op == 9 {
					lines /= 120
				}
				if m.word(0) == 0 {
					c.axis.lines += lines
				} else {
					c.axis.horizontal += lines
				}
			}
			return nil
		default:
			return nil
		}
	case c.keyboard:
		if c.capabilities&hasKeyboard == 0 && op != 0 {
			return nil
		}
		k := &c.keys
		switch op {
		case 0: // keymap
			c.repeat.stop()
			if len(m) < 8 || len(c.fds) == 0 {
				return io.ErrUnexpectedEOF
			}
			fd := c.fds[0]
			c.fds = c.fds[1:]
			defer unix.Close(fd)
			if c.capabilities&hasKeyboard == 0 {
				return nil
			}
			if m.word(0) != 1 {
				return errors.New("expected an XKB keymap")
			}
			return k.load(fd, int(m.word(1)))
		case 1: // enter
			c.setKeyboardFocus(true)
			return nil
		case 2:
			c.keyboardLost()
			e.Kind = Blur
		case 3:
			if len(m) < 16 {
				return io.ErrUnexpectedEOF
			}
			code := m.word(2) + 8 // evdev to XKB keycode
			if m.word(3) == 0 {
				if code == c.repeat.code {
					c.repeat.stop()
				}
				return c.enqueue(Event{Kind: linuxui.KeyRelease, Code: code})
			}
			if k.state == 0 {
				return nil
			}
			c.clipboard.serial = m.word(0)
			e = k.event(code)
			c.repeat.start(code, e, time.Now(), k.repeats(k.keymap, code) != 0)
		case 4:
			if len(m) < 20 {
				return io.ErrUnexpectedEOF
			}
			if k.state != 0 {
				k.update(k.state, m.word(1), m.word(2), m.word(3), 0, 0, m.word(4))
				const effective = 1 << 3
				return c.enqueue(Event{Kind: linuxui.Modifiers, Shift: k.active(k.state, "Shift", effective) > 0, Ctrl: k.active(k.state, "Control", effective) > 0, Alt: k.active(k.state, "Mod1", effective) > 0, Super: k.active(k.state, "Mod4", effective) > 0})
			}
			return nil
		case 5: // repeat_info: characters per second, delay in milliseconds
			if len(m) != 8 {
				return io.ErrUnexpectedEOF
			}
			c.repeat.configure(int32(m.word(0)), int32(m.word(1)))
			return nil
		default:
			return nil
		}
	}
	if id == c.pointer && c.tablet.id != 0 && e.Kind == Motion {
		e.WithPen = true
	}
	return c.enqueue(e)
}

// Load the compositor's layout using the desktop's XKB runtime. The state
// retains the compiled keymap; no Go pointers are retained by the library.
type keyboardState struct {
	lib, state, keymap uintptr
	freeMap            func(uintptr)
	repeats            func(uintptr, uint32) int32
	active             func(uintptr, string, uint32) int32
	unref              func(uintptr)
	update             func(uintptr, uint32, uint32, uint32, uint32, uint32, uint32) uint32
	symbol, character  func(uintptr, uint32) uint32
}

func (k *keyboardState) close() {
	if k.state != 0 {
		k.unref(k.state)
	}
	if k.keymap != 0 {
		k.freeMap(k.keymap)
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
	var freeContext func(uintptr)
	purego.RegisterLibFunc(&context, lib, "xkb_context_new")
	purego.RegisterLibFunc(&freeContext, lib, "xkb_context_unref")
	purego.RegisterLibFunc(&compile, lib, "xkb_keymap_new_from_buffer")
	purego.RegisterLibFunc(&k.freeMap, lib, "xkb_keymap_unref")
	purego.RegisterLibFunc(&k.repeats, lib, "xkb_keymap_key_repeats")
	purego.RegisterLibFunc(&k.active, lib, "xkb_state_mod_name_is_active")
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
	k.keymap = keymap
	k.state = state(keymap)
	if k.state == 0 {
		return errors.New("cannot initialize XKB state")
	}
	return nil
}
