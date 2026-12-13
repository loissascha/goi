//go:build goiwayland && !sdl3

package window

import (
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

type Options struct {
	Title, AppID                             string
	Width, Height                            int
	MinWidth, MinHeight, MaxWidth, MaxHeight int
	Maximized, Fullscreen                    bool
	ForceClient                              bool
	BarHeight                                int
	Icon                                     image.Image
}

type Frame struct {
	Width, Height, Scale int
	BarHeight            int // included in Height; zero for server decorations or fullscreen
	State                State
	Window               Toplevel
	// Window operations are valid only inside the draw callback.
	SetCursor func(Cursor)
	Copy      func(string) bool
	Paste     func(string)
	// Events is borrowed for the duration of the draw callback only.
	Events []Event
}

type drawFrame func(Frame) (*image.RGBA, bool, error)

type client struct {
	*wire
	registry, compositor, shm, wm, seat, decorations, icons, cursors uint32
	surface, shell, top, callback                                    uint32
	pointer, keyboard, cursor                                        uint32
	seatName, seatVersion, capabilities                              uint32
	oldKeyboards                                                     map[uint32]bool
	keys                                                             keyboardState
	repeat                                                           keyRepeat
	clipboard                                                        clipboard
	axis                                                             scrollAxis
	enterSerial                                                      uint32
	shape                                                            Cursor
	inside                                                           bool
	pendingWidth, pendingHeight, pendingScale                        int
	normalWidth, normalHeight                                        int
	pendingState                                                     *State
	decoration, pendingMode                                          uint32
	clientSide                                                       bool
	geometry                                                         Options
	frame                                                            Frame
	buffers                                                          [2]buffer
	configured, closed                                               bool
}

// Run draws only when the compositor has configured the surface, completed
// the previous frame callback and released at least one backing buffer.
func Run(o Options, draw drawFrame) error {
	if o.AppID == "" {
		o.AppID = filepath.Base(os.Args[0])
	}
	if strings.ContainsRune(o.Title+o.AppID, 0) {
		return errors.New("invalid NUL in title or app ID")
	}
	conn, err := connect()
	if err != nil {
		return err
	}
	c := client{wire: conn, frame: Frame{Width: o.Width, Height: o.Height, Scale: 1}}
	defer c.close()
	if err := c.open(o); err != nil {
		return err
	}
	c.frame.SetCursor = c.setCursor
	c.frame.Copy = c.clipboard.copyText
	c.frame.Paste = c.clipboard.paste
	c.repeat.client = &c
	return c.loop(draw, &c.repeat, &c.clipboard.read, &c.clipboard.write)
}

func (c *client) close() {
	c.clipboard.close()
	c.keys.close()
	for i := range c.buffers {
		c.buffers[i].unmap()
	}
	c.wire.close()
}

// Keep dispatch, timers and presentation on one owner goroutine. Bound each
// batch so a busy input stream can't starve a ready frame or a deadline.
const eventBatch = 256
const startupTimeout = 10 * time.Second

func (c *client) loop(draw drawFrame, sources ...eventSource) error {
	deadline := time.Now().Add(startupTimeout)
	watches := newWatchSet(sources)
	for !c.closed {
		drained := false
		for range eventBatch {
			err := c.nextEvent()
			if err == unix.EAGAIN {
				drained = true
				break
			}
			if err != nil || c.closed {
				return err
			}
		}
		if c.configured {
			deadline = time.Time{}
		} else if !time.Now().Before(deadline) {
			return errors.New("Wayland timed out waiting for initial xdg_surface.configure")
		}
		if b := c.readyBuffer(); b != nil {
			if err := c.present(b, draw); err != nil || c.closed {
				return err
			}
		}
		wake := deadline
		if !drained {
			// More complete messages may already be buffered in userspace.
			wake = time.Now()
		}
		if err := watches.service(c.wire, wake); err != nil {
			return err
		}
	}
	return nil
}

func (c *client) nextEvent() error {
	id, op, m, err := c.receive()
	if err == unix.EAGAIN {
		return err
	}
	if err != nil {
		return fmt.Errorf("read Wayland display: %w", err)
	}
	if err := c.dispatch(id, op, m); err != nil {
		return fmt.Errorf("Wayland object %d event %d: %w", id, op, err)
	}
	return nil
}

func (c *client) readyBuffer() *buffer {
	if !c.configured || c.callback != 0 || c.closed {
		return nil
	}
	for i := range c.buffers {
		if !c.buffers[i].busy {
			return &c.buffers[i]
		}
	}
	return nil
}

func (c *client) present(b *buffer, draw drawFrame) error {
	if err := c.prepare(b); err != nil {
		return err
	}
	pixels, done, err := draw(c.frame)
	if done {
		c.closed = true
	}
	if done || err != nil {
		return err
	}
	clear(c.frame.Events) // pasted text can be substantially larger than a key event
	c.frame.Events = c.frame.Events[:0]
	if pixels == nil || pixels.Rect.Dx() != b.width || pixels.Rect.Dy() != b.height {
		return errors.New("Wayland frame size does not match presentation buffer")
	}
	b.copyPixels(pixels)
	c.callback = c.id()
	c.send(c.surface, 3, c.callback)                          // frame
	c.send(c.surface, 1, b.id, 0, 0)                          // attach
	c.send(c.surface, 2, 0, 0, c.frame.Width, c.frame.Height) // damage
	c.send(c.surface, 6)                                      // commit
	b.busy = true
	return c.err
}

func (c *client) open(o Options) error {
	c.registry = c.id()
	c.send(1, 1, c.registry) // get_registry
	sync := c.id()
	c.send(1, 0, sync)
	deadline := time.Now().Add(startupTimeout)
	for {
		if !time.Now().Before(deadline) {
			return errors.New("Wayland registry sync timed out")
		}
		id, op, m, err := c.receive()
		if err == unix.EAGAIN {
			if err = c.wait(deadline); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if id == sync {
			if op != 0 || len(m) != 4 {
				return errors.New("invalid Wayland registry sync callback")
			}
			c.retire(sync)
			break
		}
		if err = c.dispatch(id, op, m); err != nil {
			return err
		}
	}
	if c.compositor == 0 || c.shm == 0 || c.wm == 0 {
		return errors.New("Wayland requires wl_compositor, wl_shm and xdg_wm_base")
	}
	c.surface, c.shell, c.top = c.id(), c.id(), c.id()
	c.send(c.compositor, 0, c.surface)  // create_surface
	c.send(c.wm, 2, c.shell, c.surface) // get_xdg_surface
	c.send(c.shell, 1, c.top)           // get_toplevel
	c.send(c.top, 2, o.Title)
	c.send(c.top, 3, o.AppID)
	c.initToplevel(o)
	if o.Icon != nil && c.icons != 0 {
		if err := c.setIcon(o.Icon); err != nil {
			return err
		}
	}
	c.send(c.surface, 6) // initial commit must have no buffer
	return c.err
}

func (c *client) bind(m message) error {
	name, err := m.str(1)
	if err != nil {
		return err
	}
	padded := (len(name) + 4) &^ 3 // includes the terminating NUL
	if len(m) != 12+padded {
		return io.ErrUnexpectedEOF
	}
	var target *uint32
	version := uint32(1)
	switch name {
	case "wl_compositor":
		target = &c.compositor
		version = min(6, m.word(len(m)/4-1))
	case "wl_shm":
		target = &c.shm
	case "wl_seat":
		target = &c.seat
		if c.seat == 0 {
			version = min(8, m.word(len(m)/4-1))
			c.seatName, c.seatVersion = m.word(0), version
		}
	case "wl_data_device_manager":
		target = &c.clipboard.manager
		version = min(2, m.word(len(m)/4-1))
		if *target == 0 {
			c.clipboard.version = version
		}
	case "xdg_wm_base":
		target = &c.wm
	case "zxdg_decoration_manager_v1":
		target = &c.decorations
	case "xdg_toplevel_icon_manager_v1":
		target = &c.icons
	case "wp_cursor_shape_manager_v1":
		target = &c.cursors
	default:
		return nil
	}
	if *target == 0 {
		if version == 0 {
			return fmt.Errorf("invalid %s version", name)
		}
		*target = c.id()
		c.send(c.registry, 0, m.word(0), name, version, *target)
		c.clipboard.bind(c)
	}
	return c.err
}

func (c *client) dispatch(id, op uint32, m message) error {
	if c.retired[id] || c.oldKeyboards[id] {
		// In-flight keyboard.keymap and data_source.send own descriptors.
		_, oldSource := c.clipboard.sources[id]
		if (c.oldKeyboards[id] && op == 0) || (oldSource && op == 1) {
			if len(c.fds) == 0 {
				return io.ErrUnexpectedEOF
			}
			unix.Close(c.fds[0])
			c.fds = c.fds[1:]
		}
		return nil
	}
	switch id {
	case 0:
		return errors.New("invalid Wayland object")
	case 1:
		if op == 0 {
			text, err := m.str(2)
			if err != nil {
				return err
			}
			return fmt.Errorf("Wayland object %d error %d: %s", m.word(0), m.word(1), text)
		}
		if op == 1 {
			if len(m) != 4 {
				return io.ErrUnexpectedEOF
			}
			deleted := m.word(0)
			if !c.retired[deleted] {
				return fmt.Errorf("unexpected delete_id %d", deleted)
			}
			delete(c.retired, deleted)
			delete(c.oldKeyboards, deleted)
			delete(c.clipboard.sources, deleted)
			c.free = append(c.free, deleted)
		}
	case c.registry:
		if op == 0 {
			return c.bind(m)
		}
		if op == 1 {
			if len(m) != 4 {
				return io.ErrUnexpectedEOF
			}
			if c.seat != 0 && m.word(0) == c.seatName {
				return c.removeSeat()
			}
		}
	case c.wm:
		if op == 0 {
			if len(m) != 4 {
				return io.ErrUnexpectedEOF
			}
			c.send(id, 3, m.word(0)) // pong
		}
	case c.decoration:
		if op != 0 || len(m) != 4 || (m.word(0) != 1 && m.word(0) != 2) {
			return errors.New("invalid decoration mode")
		}
		c.pendingMode = m.word(0)
	case c.top:
		switch op {
		case 0:
			return c.configureTop(m)
		case 1:
			c.closed = true
		}
	case c.shell:
		if op == 0 {
			if len(m) != 4 {
				return io.ErrUnexpectedEOF
			}
			c.send(id, 4, m.word(0)) // ack_configure
			c.applyConfigure()
		}
	case c.surface:
		if op == 2 {
			if len(m) != 4 || int32(m.word(0)) <= 0 {
				return errors.New("invalid preferred buffer scale")
			}
			c.pendingScale = int(m.word(0))
		}
	case c.callback:
		if op != 0 || len(m) != 4 {
			return errors.New("invalid frame callback")
		}
		c.retire(id)
		c.callback = 0
	case c.buffers[0].id, c.buffers[1].id:
		if op != 0 || len(m) != 0 {
			return errors.New("invalid buffer release")
		}
		for i := range c.buffers {
			if c.buffers[i].id == id {
				c.buffers[i].busy = false
			}
		}
	case c.seat, c.pointer, c.keyboard:
		return c.input(id, op, m)
	default:
		return c.clipboard.event(id, op, m)
	}
	return c.err
}
