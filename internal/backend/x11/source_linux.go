//go:build !android && !sdl3 && !gogpu && (goix11 || !goiwayland)

package x11

import (
	"time"

	"github.com/jezek/xgb"
	x "github.com/jezek/xgb/xproto"
)

// Keep XdndSelection separate from CLIPBOARD. A target may request data
// after button release, until XdndFinished or the transfer deadline.
type dragSource struct {
	data                                        []byte
	target                                      x.Window
	waiting, dirty, accepted, released, dropped bool
	position                                    uint32
	at, owned                                   x.Timestamp
	deadline                                    time.Time
}

func (c *client) startDrag(data []byte) bool {
	if c.pressTime == 0 || c.source.data != nil {
		return false
	}
	a := c.atoms["XdndSelection"]
	x.SetSelectionOwner(c.conn, c.win, a, c.pressTime)
	owner, err := x.GetSelectionOwner(c.conn, a).Reply()
	if err != nil || owner.Owner != c.win {
		return false
	}
	c.source = dragSource{data: data, owned: c.pressTime}
	c.positionDrag(c.rootX, c.rootY, c.pressTime)
	return true
}

// Descend through window-manager frames to the first XDND-aware client.
func (c *client) targetAt(px, py int16) (x.Window, uint32) {
	root := c.screen.Root
	w := root
	for range 32 {
		p, err := x.TranslateCoordinates(c.conn, root, w, px, py).Reply()
		if err != nil || p.Child == 0 || p.Child == c.win {
			break
		}
		w = p.Child
		r, err := x.GetProperty(c.conn, false, w, c.atoms["XdndAware"], x.AtomAtom, 0, 1).Reply()
		if err == nil && r.Format == 32 && len(r.Value) == 4 {
			if v := xgb.Get32(r.Value); v >= 3 {
				return w, min(v, 5)
			}
		}
	}
	return 0, 0
}

func (c *client) positionDrag(px, py int16, at x.Timestamp) {
	s := &c.source
	if s.data == nil || s.released {
		return
	}
	w, v := c.targetAt(px, py)
	if w != s.target {
		if s.target != 0 {
			c.message(s.target, "XdndLeave", [5]uint32{uint32(c.win)})
		}
		*s = dragSource{data: s.data, target: w, owned: s.owned}
		if w != 0 {
			c.message(w, "XdndEnter", [5]uint32{uint32(c.win), v << 24, c.atom("text/uri-list")})
		}
	}
	pos := uint32(uint16(px))<<16 | uint32(uint16(py))
	if w != 0 && (s.at == 0 || pos != s.position) {
		s.position, s.at, s.dirty = pos, at, true
		c.advanceDrag()
	}
}

func (c *client) advanceDrag() {
	s := &c.source
	if s.waiting || s.dropped {
		return
	}
	if s.dirty {
		s.waiting, s.dirty = true, false
		c.message(s.target, "XdndPosition", [5]uint32{uint32(c.win), 0, s.position, uint32(s.at), c.atom("XdndActionCopy")})
	} else if s.released {
		if !s.accepted {
			c.endDrag()
			return
		}
		s.dropped = true
		c.message(s.target, "XdndDrop", [5]uint32{uint32(c.win), 0, uint32(s.at)})
	}
}

func (c *client) dragReply(e x.ClientMessageEvent) {
	s, d := &c.source, e.Data.Data32
	if s.target == 0 || x.Window(d[0]) != s.target {
		return
	}
	switch e.Type {
	case c.atoms["XdndStatus"]:
		if s.waiting {
			s.waiting = false
			s.accepted = d[1]&1 != 0 && d[4] == c.atom("XdndActionCopy")
			c.advanceDrag()
		}
	case c.atoms["XdndFinished"]:
		if s.dropped {
			c.endDrag()
		}
	}
}

func (c *client) endDrag() {
	s := c.source
	if s.data == nil {
		return
	}
	if s.target != 0 && !s.dropped {
		c.message(s.target, "XdndLeave", [5]uint32{uint32(c.win)})
	}
	// Use the original ownership timestamp so a newer owner is unaffected.
	x.SetSelectionOwner(c.conn, 0, c.atoms["XdndSelection"], s.owned)
	c.source = dragSource{}
}
