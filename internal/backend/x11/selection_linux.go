//go:build !android && !sdl3 && !gogpu && (goix11 || !goiwayland)

package x11

import (
	"slices"
	"time"
	"unicode/utf8"

	"github.com/jezek/xgb"
	x "github.com/jezek/xgb/xproto"
	ui "github.com/loissascha/goi/internal/backend/linuxui"
	"github.com/loissascha/goi/internal/fileuri"
)

const selectionLimit = 4 << 20
const selectionTimeout = 5 * time.Second

// INCR uses property deletion as acknowledgement. Keep only one outgoing
// snapshot so a stalled requestor cannot pin unbounded clipboard history.
type transfer struct {
	window         x.Window
	property, kind x.Atom
	remaining      []byte
	deadline       time.Time
}

func (c *client) expireTransfers(now time.Time) {
	if !c.source.deadline.IsZero() && !now.Before(c.source.deadline) {
		c.endDrag()
	}
	if !c.pasteDeadline.IsZero() && !now.Before(c.pasteDeadline) {
		c.cancelPaste()
	}
	if !c.dropDeadline.IsZero() && !now.Before(c.dropDeadline) {
		c.finishDrop(false)
	}
	if !c.outgoing.deadline.IsZero() && !now.Before(c.outgoing.deadline) {
		c.stopSending()
	}
}

func (c *client) stopSending() {
	if w := c.outgoing.window; w != 0 && w != c.win {
		x.ChangeWindowAttributesChecked(c.conn, w, x.CwEventMask, []uint32{0}).Check()
	}
	c.outgoing = transfer{}
}

func (c *client) sendChunk() {
	s := &c.outgoing
	n := min(len(s.remaining), 4*(c.buffer.maxWords-6))
	err := x.ChangePropertyChecked(c.conn, x.PropModeReplace, s.window, s.property, s.kind, 8, uint32(n), s.remaining[:n]).Check()
	if err != nil || n == 0 {
		c.stopSending()
		return
	}
	s.remaining = s.remaining[n:]
}

func (c *client) startSending(win x.Window, property, kind x.Atom, data []byte) bool {
	if c.outgoing.window != 0 {
		return false
	}
	if win != c.win && x.ChangeWindowAttributesChecked(c.conn, win, x.CwEventMask, []uint32{x.EventMaskPropertyChange}).Check() != nil {
		return false
	}
	c.outgoing = transfer{win, property, kind, data, time.Now().Add(selectionTimeout)}
	size := make([]byte, 4)
	xgb.Put32(size, uint32(len(data)))
	if x.ChangePropertyChecked(c.conn, x.PropModeReplace, win, property, c.atoms["INCR"], 32, 1, size).Check() != nil {
		c.stopSending()
		return false
	}
	return true
}

func (c *client) atomList(win x.Window, prop x.Atom) map[uint32]bool {
	r, err := x.GetProperty(c.conn, false, win, prop, x.AtomAtom, 0, 256).Reply()
	if err != nil || r.Format != 32 {
		return nil
	}
	list := make(map[uint32]bool)
	for i := 0; i+4 <= len(r.Value); i += 4 {
		list[xgb.Get32(r.Value[i:])] = true
	}
	return list
}

func (c *client) copyText(text string) bool {
	if len(text) > selectionLimit {
		return false
	}
	if !c.claim() {
		return false
	}
	c.clipboard = text
	return true
}

func (c *client) claim() bool {
	selection := c.atoms["CLIPBOARD"]
	x.SetSelectionOwner(c.conn, c.win, selection, x.TimeCurrentTime)
	r, err := x.GetSelectionOwner(c.conn, selection).Reply()
	if err != nil || r.Owner != c.win {
		return false
	}
	return true
}

func (c *client) paste(target string) {
	if c.target != "" && time.Now().Before(c.pasteDeadline) {
		return
	}
	c.target = target
	c.pasteTime = c.keyTime
	c.pasteDeadline = time.Now().Add(selectionTimeout)
	a := c.atoms
	c.pasteType = a["UTF8_STRING"]
	x.ConvertSelection(c.conn, c.win, a["CLIPBOARD"], c.pasteType, a["GOI_PASTE"], c.pasteTime)
}

func (c *client) cancelPaste() {
	c.target = ""
	c.incoming = nil
	c.pasteDeadline = time.Time{}
}

func (c *client) readPaste() {
	data, done, err := c.readSelection(selectionLimit)
	if err != nil {
		c.cancelPaste()
		return
	}
	if !done {
		return
	}
	if utf8.Valid(data) {
		c.push(ui.Event{Kind: ui.Paste, Target: c.target, Text: string(data)})
	}
	c.cancelPaste()
}

func (c *client) readSelection(limit int) ([]byte, bool, error) {
	a := c.atoms
	r, err := x.GetProperty(c.conn, true, c.win, a["GOI_PASTE"], x.AtomAny, 0, uint32((limit-len(c.incoming)+3)/4)).Reply()
	if err != nil || r.BytesAfter != 0 {
		x.DeleteProperty(c.conn, c.win, a["GOI_PASTE"])
		if err != nil {
			return nil, false, err
		}
		return nil, false, errSelectionData
	}
	if c.incoming == nil && r.Type == a["INCR"] && r.Format == 32 {
		// The initial size is a lower bound, not a trusted allocation size.
		c.incoming = []byte{}
		return nil, false, nil
	}
	if r.Type != c.pasteType || r.Format != 8 || len(r.Value) > limit-len(c.incoming) {
		return nil, false, errSelectionData
	}
	data := r.Value
	if c.incoming != nil {
		if len(data) > 0 {
			c.incoming = append(c.incoming, data...)
			return nil, false, nil
		}
		data = c.incoming
	}
	return data, true, nil
}

func (c *client) serve(e x.SelectionRequestEvent) {
	a := c.atoms
	reply := x.SelectionNotifyEvent{Requestor: e.Requestor, Time: e.Time, Selection: e.Selection, Target: e.Target}
	prop := e.Property
	if prop == 0 {
		prop = e.Target
	}
	drag := e.Selection == a["XdndSelection"] && c.source.data != nil && c.source.target != 0
	if e.Selection == a["CLIPBOARD"] || drag {
		var data []byte
		format, kind := byte(8), e.Target
		offer := c.offer
		if drag {
			offer = map[x.Atom][]byte{a["text/uri-list"]: c.source.data}
		} else if offer == nil {
			text := []byte(c.clipboard)
			offer = map[x.Atom][]byte{a["UTF8_STRING"]: text, a["text/plain;charset=utf-8"]: text}
		}
		if e.Target == a["TARGETS"] {
			format, kind = 32, x.AtomAtom
			data = make([]byte, 4*(1+len(offer)))
			xgb.Put32(data, c.atom("TARGETS"))
			at := 4
			for target := range offer {
				xgb.Put32(data[at:], uint32(target))
				at += 4
			}
		} else {
			data = offer[e.Target]
		}
		if len(data) > 4*(c.buffer.maxWords-6) {
			if c.startSending(e.Requestor, prop, kind, data) {
				reply.Property = prop
			}
		} else if data != nil && x.ChangePropertyChecked(c.conn, x.PropModeReplace, e.Requestor, prop, kind, format, uint32(len(data)/int(format/8)), data).Check() == nil {
			reply.Property = prop
		}
	}
	// The other application may have disappeared in the meantime.
	x.SendEventChecked(c.conn, false, e.Requestor, 0, string(reply.Bytes())).Check()
}

func (c *client) receive(e x.SelectionNotifyEvent) {
	a := c.atoms
	if e.Requestor != c.win {
		return
	}
	switch e.Selection {
	case a["CLIPBOARD"]:
		if c.target == "" || c.incoming != nil || e.Target != c.pasteType || e.Time != c.pasteTime || time.Now().After(c.pasteDeadline) {
			return
		}
		if e.Property == 0 && e.Target == a["UTF8_STRING"] {
			c.pasteType = a["text/plain;charset=utf-8"]
			x.ConvertSelection(c.conn, c.win, e.Selection, c.pasteType, a["GOI_PASTE"], c.pasteTime)
		} else if e.Property == a["GOI_PASTE"] {
			c.readPaste()
		} else {
			c.cancelPaste()
		}
		return
	case a["XdndSelection"]:
		if !c.dropAccepted || c.dropDeadline.IsZero() || e.Time != c.dropTime || e.Target != a["text/uri-list"] {
			return
		}
		if e.Property != a["GOI_DROP"] {
			c.finishDrop(false)
			return
		}
	default:
		return
	}
	r, err := x.GetProperty(c.conn, true, c.win, e.Property, e.Target, 0, 1<<20).Reply()
	ok := err == nil && r.Type == e.Target && r.Format == 8 && r.BytesAfter == 0 && utf8.Valid(r.Value) && len(fileuri.List(string(r.Value))) > 0
	if ok {
		c.push(ui.Event{Kind: ui.Drop, Text: string(r.Value)})
	} else {
		x.DeleteProperty(c.conn, c.win, e.Property)
	}
	c.finishDrop(ok)
}

func (c *client) drag(e x.ClientMessageEvent) {
	a, d := c.atoms, e.Data.Data32
	src := x.Window(d[0])
	if src == 0 || (src != c.dropSource && e.Type != a["XdndEnter"]) {
		return
	}
	switch e.Type {
	case a["XdndEnter"]:
		if !c.dropDeadline.IsZero() {
			c.finishDrop(false)
		}
		c.dropSource = src
		uri := c.atom("text/uri-list")
		c.dropAccepted = slices.Contains(d[2:], uri)
		if d[1]&1 != 0 {
			c.dropAccepted = c.atomList(src, a["XdndTypeList"])[uri]
		}
		c.dropAccepted = c.dropAccepted && d[1]>>24 >= 3
	case a["XdndLeave"]:
		c.dropSource, c.dropAccepted = 0, false
		c.dropDeadline = time.Time{}
	case a["XdndPosition"]:
		msg := [5]uint32{uint32(c.win), 2}
		if c.dropAccepted {
			msg[1] |= 1
			msg[4] = c.atom("XdndActionCopy")
		}
		c.message(src, "XdndStatus", msg)
	case a["XdndDrop"]:
		if !c.dropAccepted {
			c.finishDrop(false)
			return
		}
		c.dropTime = x.Timestamp(d[2])
		c.dropDeadline = time.Now().Add(selectionTimeout)
		x.ConvertSelection(c.conn, c.win, a["XdndSelection"], a["text/uri-list"], a["GOI_DROP"], c.dropTime)
	}
}

func (c *client) finishDrop(ok bool) {
	msg := [5]uint32{uint32(c.win)}
	if ok {
		msg[1], msg[2] = 1, c.atom("XdndActionCopy")
	}
	c.message(c.dropSource, "XdndFinished", msg)
	c.dropSource, c.dropAccepted = 0, false
	c.dropDeadline = time.Time{}
}
