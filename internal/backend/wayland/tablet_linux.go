//go:build !android && !sdl3 && !gogpu && (goiwayland || !goix11)

package wayland

import (
	"io"

	"github.com/loissascha/goi/internal/backend"
)

// zwp_tablet_manager_v2 version 1. Server-created IDs are released with
// send, never added to the client's delete_id free list.
type tabletSeat struct {
	manager, id uint32
	tools       map[uint32]*tabletTool
	devices     map[uint32]bool
}

type tabletTool struct {
	pen                    backend.PenState
	x, y                   float32
	serial                 uint32
	down, pressed, leaving bool
}

func (c *client) bindTablet() {
	s := &c.tablet
	if s.manager == 0 || c.seat == 0 || s.id != 0 || c.geometry.WantPen == nil || !c.geometry.WantPen() {
		return
	}
	s.id = c.id()
	s.tools = make(map[uint32]*tabletTool)
	s.devices = make(map[uint32]bool)
	c.send(s.manager, 0, s.id, c.seat)
}

func (c *client) tabletEvent(id, op uint32, m message) error {
	s := &c.tablet
	if id == s.id {
		if len(m) != 4 {
			return io.ErrUnexpectedEOF
		}
		object := m.word(0)
		switch op {
		case 0:
			s.devices[object] = true
		case 1:
			s.tools[object] = &tabletTool{pen: backend.PenState{ID: uint64(object)}}
		case 2:
			c.send(object, 1) // unused pad
		}
		return c.err
	}
	if s.devices[id] {
		if op == 4 {
			delete(s.devices, id)
			c.send(id, 0)
		}
		return c.err
	}
	t := s.tools[id]
	// All axes in a tool frame belong to the same point, even when
	// pressure arrives after motion or down.
	required := [...]int{4, 8, 8, 4, 0, 0, 12, 0, 4, 0, 8, 4, 4, 8, 4, 4, 8, 12, 4}
	if op >= uint32(len(required)) {
		return nil
	}
	if len(m) != required[op] {
		return io.ErrUnexpectedEOF
	}
	switch op {
	case 0:
		t.pen.Eraser = m.word(0) == 0x141
	case 1:
		if serial := uint64(m.word(0))<<32 | uint64(m.word(1)); serial != 0 {
			t.pen.ID = serial
		}
	case 3:
		if m.word(0) == 2 {
			t.pen.HasPressure = true
		}
	case 5:
		delete(s.tools, id)
		c.send(id, 1)
		if t.pen.InRange {
			return c.enqueue(Event{Kind: Leave, WithPen: true})
		}
	case 6:
		t.pen.InRange = m.word(2) == c.surface
		t.leaving = false
	case 7:
		t.leaving = true
	case 8:
		t.down, t.serial = true, m.word(0)
	case 9:
		t.down = false
	case 10:
		t.x, t.y = m.fixed(0), m.fixed(1)
	case 11:
		t.pen.Pressure, t.pen.HasPressure = min(1, float32(m.word(0))/65535), true
	case 13:
		t.pen.TiltX, t.pen.TiltY, t.pen.HasTilt = m.fixed(0), m.fixed(1), true
	case 17:
		var bit uint32
		switch m.word(1) {
		case 0x14b:
			bit = 1
		case 0x14c:
			bit = 2
		case 0x149:
			bit = 4
		}
		if m.word(2) != 0 {
			t.pen.Buttons |= bit
		} else {
			t.pen.Buttons &^= bit
		}
	case 18:
		if !t.pen.InRange {
			return nil
		}
		if err := c.enqueue(Event{Kind: Motion, X: t.x, Y: t.y, WithPen: true, Pen: t.pen}); err != nil {
			return err
		}
		if t.down != t.pressed {
			kind := Release
			if t.down {
				kind = Press
			}
			t.pressed = t.down
			if err := c.enqueue(Event{Kind: kind, Serial: t.serial, Time: m.word(0)}); err != nil {
				return err
			}
		}
		if t.leaving {
			t.pen.InRange, t.down, t.pressed = false, false, false
			t.pen.Buttons, t.pen.Pressure = 0, 0
			return c.enqueue(Event{Kind: Leave, WithPen: true})
		}
	}
	return c.err
}
