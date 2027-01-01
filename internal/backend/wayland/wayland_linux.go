//go:build !android && !sdl3 && (goiwayland || !goix11)

package wayland

import (
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/loissascha/goi/internal/backend/linuxui"
	"golang.org/x/sys/unix"
)

type Options = linuxui.Options
type Frame = linuxui.Frame

type drawFrame func(Frame) (*image.RGBA, bool, error)

type client struct {
	*wire
	discovery                                                        *discovery
	registry, compositor, shm, wm, seat, decorations, icons, cursors uint32
	surface, shell, top, callback                                    uint32
	exporter, exported                                               uint32
	idleManager, inhibitor                                           uint32
	pointer, keyboard, cursor                                        uint32
	seatName, seatVersion, capabilities                              uint32
	oldKeyboards                                                     map[uint32]bool
	keys                                                             keyboardState
	keyboardFocused                                                  bool // guarded by session
	repeat                                                           keyRepeat
	clipboard                                                        clipboard
	ime                                                              textInput
	tablet                                                           tabletSeat
	axis                                                             scrollAxis
	enterSerial                                                      uint32
	shape                                                            Cursor
	inside                                                           bool
	pendingWidth, pendingHeight, pendingScale                        int
	fractionalManager, viewporter, fractional, viewport              uint32
	destWidth, destHeight                                            int
	outputs                                                          map[uint32]*output
	compositorVersion                                                uint32
	preferred                                                        bool
	normalWidth, normalHeight                                        int
	pendingState                                                     *State
	pendingSuspended, suspended                                      bool
	decoration, pendingMode                                          uint32
	clientSide                                                       bool
	geometry                                                         Options
	frame                                                            Frame
	buffers                                                          [2]buffer
	configured, closed                                               bool
	rgba                                                             bool
	damage                                                           image.Rectangle
	forcePresent                                                     bool
	pacer                                                            linuxui.Pacer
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
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	c := client{wire: conn, frame: Frame{Backend: "goiwayland", Width: o.Width, Height: o.Height, Scale: 1}}
	defer c.close()
	if err := c.open(o); err != nil {
		return err
	}
	c.frame.SetCursor = c.setCursor
	c.frame.TextInput = c.updateIME
	if c.idleManager != 0 {
		c.frame.InhibitIdle = c.inhibitIdle
	}
	c.frame.Damage = func(rect image.Rectangle) { c.damage = rect }
	c.frame.Copy = c.clipboard.copyText
	c.frame.Paste = c.clipboard.paste
	c.repeat.client = &c
	sources := []eventSource{&c.repeat, &c.clipboard.read, &c.clipboard.write, &c.clipboard.drop, &c.clipboard.desktop}
	if o.SetWake != nil {
		fd, err := unix.Eventfd(0, unix.EFD_CLOEXEC|unix.EFD_NONBLOCK)
		if err != nil {
			return err
		}
		defer unix.Close(fd)
		source := &appSource{fd: fd, c: &c, dispatch: o.Dispatch}
		defer source.attachClipboard()()
		o.SetWake(source.wake)
		defer o.SetWake(nil)
		sources = append(sources, source)
	}
	return c.loop(draw, sources...)
}

func (c *client) inhibitIdle(active bool) {
	if active && !c.suspended && c.idleManager != 0 {
		if c.inhibitor == 0 {
			c.inhibitor = c.id()
			c.send(c.idleManager, 1, c.inhibitor, c.surface)
		}
	} else if c.inhibitor != 0 {
		c.destroy(c.inhibitor, 0)
		c.inhibitor = 0
	}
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
	var lastFrame time.Time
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
		wake := deadline
		at := c.nextFrame(lastFrame)
		if b := c.readyBuffer(); b != nil && !c.pacer.Sleeping(&c.geometry) {
			// Only arm a timer when both compositor gates are open. Input
			// cancels idle throttling, but still respects the frame limit.
			if now := time.Now(); now.Before(at) {
				wake = at
			} else if err := c.present(b, draw); err != nil || c.closed {
				return err
			} else {
				lastFrame = now
			}
		}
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

func (c *client) nextFrame(last time.Time) time.Time {
	if c.forcePresent || len(c.frame.Events) > 0 {
		c.pacer.Wake()
	}
	return c.pacer.Next(last, &c.geometry, 0)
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
	full := image.Rect(0, 0, b.width, b.height)
	c.damage = full
	pixels, done, err := draw(c.frame)
	if done {
		c.closed = true
	}
	if done || err != nil {
		return err
	}
	clear(c.frame.Events) // pasted text can be substantially larger than a key event
	c.frame.Events = c.frame.Events[:0]
	c.bindTablet()
	if c.geometry.ReadPixels == nil && (pixels == nil || pixels.Rect.Dx() != b.width || pixels.Rect.Dy() != b.height) {
		return errors.New("Wayland frame size does not match presentation buffer")
	}
	c.callback = c.id()
	c.send(c.surface, 3, c.callback) // frame
	dirty := c.damage.Intersect(full)
	if c.forcePresent {
		dirty = full
		c.forcePresent = false
	}
	c.pacer.Presented(!dirty.Empty())
	if !dirty.Empty() {
		if err := c.updateBuffer(b, pixels, dirty); err != nil {
			return err
		}
		c.send(c.surface, 1, b.id, 0, 0) // attach
		if c.frame.Scale120 != 0 && c.compositorVersion >= 4 {
			c.send(c.surface, 9, dirty.Min.X, dirty.Min.Y, dirty.Dx(), dirty.Dy()) // damage_buffer
		} else if c.frame.Scale120 != 0 {
			c.send(c.surface, 2, 0, 0, c.frame.Width, c.frame.Height)
		} else {
			// wl_surface.damage takes logical coordinates, rounded outward.
			scale := c.frame.Scale
			x, y := dirty.Min.X/scale, dirty.Min.Y/scale
			c.send(c.surface, 2, x, y, (dirty.Max.X+scale-1)/scale-x, (dirty.Max.Y+scale-1)/scale-y)
		}
		b.busy = true
	}
	c.send(c.surface, 6) // commit
	return c.err
}

func (c *client) updateBuffer(b *buffer, pixels *image.RGBA, dirty image.Rectangle) error {
	// A released buffer may be several frames behind. Never write into a
	// busy mapping: carry forward its missing pixels until it is selected.
	for i := range c.buffers {
		other := &c.buffers[i]
		if other.width == b.width && other.height == b.height {
			other.stale = other.stale.Union(dirty)
		}
	}
	if read := c.geometry.ReadPixels; read != nil {
		offset := 4 * (b.stale.Min.Y*b.width + b.stale.Min.X)
		if err := read(b.stale, b.data[offset:], 4*b.width, !b.rgba); err != nil {
			return err
		}
	} else {
		b.copyRegion(pixels, b.stale)
	}
	b.stale = image.Rectangle{}
	return nil
}

func (c *client) open(o Options) error {
	c.registry = c.id()
	c.send(1, 1, c.registry) // get_registry
	if err := c.roundtrip(); err != nil {
		return err
	}
	return c.openTop(o)
}

func (c *client) roundtrip() error {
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
	return c.err
}

func (c *client) openTop(o Options) error {
	if c.compositor == 0 || c.shm == 0 || c.wm == 0 {
		return errors.New("Wayland requires wl_compositor, wl_shm and xdg_wm_base")
	}
	c.surface, c.shell, c.top = c.id(), c.id(), c.id()
	c.send(c.compositor, 0, c.surface)  // create_surface
	c.send(c.wm, 2, c.shell, c.surface) // get_xdg_surface
	c.send(c.shell, 1, c.top)           // get_toplevel
	c.bindScale(c)
	c.send(c.top, 2, o.Title)
	c.send(c.top, 3, o.AppID)
	c.initToplevel(o)
	if c.exporter != 0 {
		c.exported = c.id()
		c.send(c.exporter, 1, c.exported, c.surface) // export_toplevel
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
	case "wp_fractional_scale_manager_v1":
		target = &c.fractionalManager
	case "wp_viewporter":
		target = &c.viewporter
	case "zwlr_layer_shell_v1":
		if c.discovery == nil {
			return nil
		}
		target = &c.discovery.manager
		version = min(4, m.word(len(m)/4-1))
		if *target == 0 {
			c.discovery.version = version
		}
	case "zxdg_output_manager_v1":
		if c.discovery == nil {
			return nil
		}
		target = &c.discovery.xdg
		version = min(3, m.word(len(m)/4-1))
		if *target == 0 {
			c.discovery.xdgVersion = version
		}
	case "wl_compositor":
		target = &c.compositor
		version = min(6, m.word(len(m)/4-1))
		if *target == 0 {
			c.compositorVersion = version
		}
	case "wl_output":
		version = min(3, m.word(len(m)/4-1))
		if c.discovery != nil {
			version = min(4, m.word(len(m)/4-1))
		}
		if version < 2 {
			return nil
		}
		if c.outputs == nil {
			c.outputs = make(map[uint32]*output)
		}
		id := c.id()
		c.outputs[id] = &output{name: m.word(0), version: version, scale: 1}
		c.send(c.registry, 0, m.word(0), name, version, id)
		if c.discovery != nil {
			c.trackOutput(id, c.outputs[id])
		}
		return c.err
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
	case "zwp_text_input_manager_v3":
		target = &c.ime.manager
	case "zwp_tablet_manager_v2":
		target = &c.tablet.manager
	case "xdg_wm_base":
		target = &c.wm
		version = min(6, m.word(len(m)/4-1)) // xdg_toplevel.state.suspended
		if c.discovery != nil && *target == 0 {
			c.discovery.wmVersion = version
		}
	case "zxdg_exporter_v2":
		target = &c.exporter
	case "zxdg_decoration_manager_v1":
		target = &c.decorations
	case "xdg_toplevel_icon_manager_v1":
		target = &c.icons
	case "wp_cursor_shape_manager_v1":
		target = &c.cursors
	case "zwp_idle_inhibit_manager_v1":
		target = &c.idleManager
	default:
		return nil
	}
	if *target == 0 {
		if version == 0 {
			return fmt.Errorf("invalid %s version", name)
		}
		*target = c.id()
		c.send(c.registry, 0, m.word(0), name, version, *target)
		if name == "zxdg_output_manager_v1" {
			for id, o := range c.outputs {
				c.trackOutput(id, o)
			}
		}
		c.clipboard.bind(c)
		if c.seat != 0 && c.ime.manager != 0 && c.ime.id == 0 {
			c.ime.id = c.id()
			c.send(c.ime.manager, 1, c.ime.id, c.seat)
		}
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
			for id, o := range c.outputs {
				if o.name == m.word(0) {
					if c.discovery != nil {
						if o.info.xdg != 0 {
							c.destroy(o.info.xdg, 0)
						}
						c.discovery.changed = true
					}
					if o.version >= 3 {
						c.destroy(id, 0)
					}
					delete(c.outputs, id)
					c.outputScale()
					break
				}
			}
		}
	case c.exported:
		if op == 0 {
			handle, err := m.str(0)
			if err != nil {
				return err
			}
			c.frame.DesktopParent = "wayland:" + handle
		}
	case c.shm:
		if op == 0 && len(m) == 4 && m.word(0) == shmABGR8888 {
			c.rgba = true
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
			c.closed = c.geometry.AllowClose == nil || c.geometry.AllowClose()
			c.pacer.Wake()
		}
	case c.shell:
		if op == 0 {
			if len(m) != 4 {
				return io.ErrUnexpectedEOF
			}
			c.send(id, 4, m.word(0)) // ack_configure
			c.forcePresent = true
			c.applyConfigure()
		}
	case c.fractional:
		if op != 0 || len(m) != 4 || m.word(0) == 0 || m.word(0) > 64*120 {
			return errors.New("invalid fractional buffer scale")
		}
		if scale := int(m.word(0)); c.frame.Scale120 != scale {
			c.frame.Scale120 = scale
			c.preferred, c.forcePresent = true, true
			c.pacer.Wake()
		}
	case c.surface:
		if op <= 1 && len(m) == 4 {
			if o := c.outputs[m.word(0)]; o != nil {
				o.inside = op == 0
				c.outputScale()
			}
		}
		if op == 2 && c.frame.Scale120 == 0 {
			if len(m) != 4 || int32(m.word(0)) <= 0 {
				return errors.New("invalid preferred buffer scale")
			}
			c.preferred = true
			c.pendingScale = int(m.word(0))
			c.pacer.Wake()
			c.forcePresent = true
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
	case c.ime.id:
		return c.imeEvent(op, m)
	case c.seat, c.pointer, c.keyboard:
		return c.input(id, op, m)
	default:
		if o := c.outputs[id]; o != nil {
			return c.outputEvent(o, op, m)
		}
		if c.discovery != nil {
			for _, o := range c.outputs {
				if o.info.xdg == id {
					return c.outputMetadata(o, op, m, true)
				}
			}
		}
		if id == c.tablet.id || c.tablet.tools[id] != nil || c.tablet.devices[id] {
			return c.tabletEvent(id, op, m)
		}
		return c.clipboard.event(id, op, m)
	}
	return c.err
}
