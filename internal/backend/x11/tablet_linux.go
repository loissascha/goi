//go:build !android && !sdl3 && !gogpu && (goix11 || !goiwayland)

package x11

import (
	"strings"
	"time"

	"github.com/jezek/xgb"
	x "github.com/jezek/xgb/xproto"
	"github.com/loissascha/goi/internal/backend"
	ui "github.com/loissascha/goi/internal/backend/linuxui"
)

// XGB handles core pointer events but cannot decode variable-length XI2
// events. Query the active master pointer's source once per input frame,
// only for opt-in applications. Never send XI2 event selections to XGB.
type tablet struct {
	checked, active bool
	opcode          byte
	pressure        uint32
	nextProbe       time.Time
}

func (t *tablet) query(conn *xgb.Conn, minor byte, arg uint16) []byte {
	req := []byte{t.opcode, minor, 0, 0, 0, 0, 0, 0}
	xgb.Put16(req[2:], 2)
	xgb.Put16(req[4:], arg)
	cookie := conn.NewCookie(true, true)
	conn.NewRequest(req, cookie)
	reply, err := cookie.Reply()
	if err != nil || len(reply) < 32 {
		return nil
	}
	return reply
}

func (t *tablet) init(conn *xgb.Conn) {
	t.checked = true
	const ext = "XInputExtension"
	info, err := x.QueryExtension(conn, uint16(len(ext)), ext).Reply()
	if err != nil || !info.Present {
		return
	}
	t.opcode = info.MajorOpcode
	if version := t.query(conn, 47, 2); version == nil || xgb.Get16(version[8:]) < 2 {
		t.opcode = 0
	}
}

func (c *client) updateTablet() {
	t := &c.tablet
	if c.opts.WantPen == nil || !c.opts.WantPen() {
		if t.active {
			c.opts.Pen(backend.PenState{})
			t.active = false
		}
		return
	}
	if !c.frame.State.Focused || time.Now().Before(t.nextProbe) {
		return
	}
	for _, e := range c.frame.Events {
		switch e.Kind {
		case ui.Leave, ui.Blur:
			c.opts.Pen(backend.PenState{})
			return
		case ui.Motion, ui.Press, ui.Release, ui.RightPress, ui.RightRelease, ui.MiddlePress, ui.MiddleRelease:
		default:
			continue
		}
		if !t.checked {
			t.init(c.conn)
		}
		if t.opcode == 0 {
			return
		}
		if t.pressure == 0 {
			const name = "Abs Pressure"
			atom, err := x.InternAtom(c.conn, true, uint16(len(name)), name).Reply()
			if err != nil || atom.Atom == 0 {
				t.nextProbe = time.Now().Add(3 * time.Second)
				return
			}
			t.pressure = uint32(atom.Atom)
		}
		p, available := tabletState(t.query(c.conn, 48, 0), t.pressure)
		if !available {
			t.nextProbe = time.Now().Add(3 * time.Second)
		}
		c.opts.Pen(p)
		t.active = p.InRange
		return
	}
}

func fixed3232(b []byte) float64 {
	return float64(int32(xgb.Get32(b))) + float64(xgb.Get32(b[4:]))/(1<<32)
}

// The master copies classes from the last active slave. Match its source
// to an actual stylus, excluding touchpads that also expose Abs Pressure.
func tabletState(reply []byte, pressure uint32) (backend.PenState, bool) {
	var zero backend.PenState
	if len(reply) < 32 {
		return zero, false
	}
	body := reply[32:]
	var source uint16
	var available bool
	// Device order isn't guaranteed: identify the master's source first.
	for pass := range 2 {
		b := body
		for range xgb.Get16(reply[8:]) {
			if len(b) < 12 {
				return zero, false
			}
			id, use, count := xgb.Get16(b), xgb.Get16(b[2:]), xgb.Get16(b[6:])
			n := int(xgb.Get16(b[8:]))
			offset := 12 + ((n + 3) &^ 3)
			if offset > len(b) {
				return zero, false
			}
			var pen, eraser bool
			if pass == 1 && use == 3 && b[10] != 0 {
				name := strings.ToLower(string(b[12 : 12+n]))
				eraser = strings.Contains(name, "eraser")
				pen = eraser || strings.Contains(name, "stylus") || strings.Contains(name, " pen") || strings.HasPrefix(name, "pen ")
			}
			b = b[offset:]
			var p backend.PenState
			for range count {
				if len(b) < 8 {
					return zero, false
				}
				size := 4 * int(xgb.Get16(b[2:]))
				if size < 8 || size > len(b) {
					return zero, false
				}
				class := b[:size]
				b = b[size:]
				// XI button indices are one-based; button one is the tip.
				if pen && xgb.Get16(class) == 1 && size >= 12 && xgb.Get16(class[6:]) > 0 {
					p.Buttons = uint32(class[8]>>2) & 3
				}
				if xgb.Get16(class) != 2 || size < 44 || xgb.Get32(class[8:]) != pressure {
					continue
				}
				if pass == 0 && use == 1 {
					source = xgb.Get16(class[4:])
				}
				if !pen {
					continue
				}
				available = true
				if id != source {
					continue
				}
				lo, hi, value := fixed3232(class[12:]), fixed3232(class[20:]), fixed3232(class[28:])
				p.ID, p.InRange, p.Eraser = uint64(id), true, eraser
				if hi > lo {
					p.Pressure, p.HasPressure = float32(min(1, max(0, (value-lo)/(hi-lo)))), true
				}
			}
			if p.InRange {
				return p, true
			}
		}
	}
	return zero, available
}
