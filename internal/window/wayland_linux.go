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
)

type Options struct {
	Title, AppID  string
	Width, Height int
	Icon          image.Image
}

type Frame struct {
	Width, Height, Scale int
	Events               []Event
}

type client struct {
	*wire
	registry, compositor, shm, wm, seat, decorations, icons, cursors uint32
	surface, shell, top, callback                                    uint32
	pointer, keyboard, cursor                                        uint32
	keys                                                             keyboardState
	pendingWidth, pendingHeight, pendingScale                        int
	frame                                                            Frame
	buffers                                                          [2]buffer
	configured, closed                                               bool
}

// Run draws only when the compositor has configured the surface, completed
// the previous frame callback and released at least one backing buffer.
func Run(o Options, draw func(Frame) (*image.RGBA, bool, error)) error {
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
	defer conn.close()
	c := client{wire: conn, frame: Frame{Width: o.Width, Height: o.Height, Scale: 1}}
	defer c.keys.close()
	defer func() {
		for i := range c.buffers {
			c.buffers[i].unmap()
		}
	}()
	if err := c.open(o); err != nil {
		return err
	}
	for !c.closed {
		if c.configured && c.callback == 0 {
			for i := range c.buffers {
				b := &c.buffers[i]
				if b.busy {
					continue
				}
				if err := c.prepare(b); err != nil {
					return err
				}
				pixels, done, err := draw(c.frame)
				if err != nil || done {
					return err
				}
				c.frame.Events = c.frame.Events[:0]
				b.copyPixels(pixels)
				c.callback = c.id()
				c.send(c.surface, 3, c.callback)                          // frame
				c.send(c.surface, 1, b.id, 0, 0)                          // attach
				c.send(c.surface, 2, 0, 0, c.frame.Width, c.frame.Height) // damage
				c.send(c.surface, 6)                                      // commit
				b.busy = true
				break
			}
		}
		id, op, m, err := c.receive()
		if err != nil {
			return err
		}
		if err = c.dispatch(id, op, m); err != nil {
			return err
		}
	}
	return nil
}

func (c *client) open(o Options) error {
	c.registry = c.id()
	c.send(1, 1, c.registry) // get_registry
	sync := c.id()
	c.send(1, 0, sync)
	for {
		id, op, m, err := c.receive()
		if err != nil {
			return err
		}
		if id == sync {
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
	if c.decorations != 0 {
		dec := c.id()
		c.send(c.decorations, 1, dec, c.top)
		c.send(dec, 1, 2) // prefer server-side decorations
	}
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
		*target = c.id()
		c.send(c.registry, 0, m.word(0), name, version, *target)
	}
	return c.err
}

func (c *client) dispatch(id, op uint32, m message) error {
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
		if op == 1 && len(m) >= 4 {
			c.free = append(c.free, m.word(0))
		}
	case c.registry:
		if op == 0 {
			return c.bind(m)
		}
	case c.wm:
		if op == 0 && len(m) >= 4 {
			c.send(id, 3, m.word(0)) // pong
		}
	case c.top:
		switch op {
		case 0:
			if len(m) < 12 {
				return io.ErrUnexpectedEOF
			}
			c.pendingWidth = int(int32(m.word(0)))
			c.pendingHeight = int(int32(m.word(1)))
		case 1:
			c.closed = true
		}
	case c.shell:
		if op == 0 && len(m) >= 4 {
			c.send(id, 4, m.word(0)) // ack_configure
			if c.pendingWidth > 0 {
				c.frame.Width = c.pendingWidth
			}
			if c.pendingHeight > 0 {
				c.frame.Height = c.pendingHeight
			}
			c.configured = true
		}
	case c.surface:
		if op == 2 && len(m) >= 4 {
			c.pendingScale = int(m.word(0))
		}
	case c.callback:
		c.callback = 0
	case c.buffers[0].id:
		c.buffers[0].busy = false
	case c.buffers[1].id:
		c.buffers[1].busy = false
	case c.seat, c.pointer, c.keyboard:
		return c.input(id, op, m)
	}
	return c.err
}
