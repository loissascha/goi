//go:build goix11 && !sdl3

package x11

import (
	"slices"
	"time"
	"unicode/utf8"

	"github.com/jezek/xgb"
	x "github.com/jezek/xgb/xproto"
	ui "github.com/loissascha/goi/internal/backend/linuxui"
)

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
	if len(text) > 4*(c.buffer.maxWords-6) {
		return false
	}
	selection := c.atoms["CLIPBOARD"]
	x.SetSelectionOwner(c.conn, c.win, selection, x.TimeCurrentTime)
	r, err := x.GetSelectionOwner(c.conn, selection).Reply()
	if err != nil || r.Owner != c.win {
		return false
	}
	c.clipboard = text
	return true
}

func (c *client) paste(target string) {
	if c.target != "" && time.Now().Before(c.pasteDeadline) {
		return
	}
	c.target = target
	c.pasteTime = c.keyTime
	c.pasteDeadline = time.Now().Add(5 * time.Second)
	a := c.atoms
	x.ConvertSelection(c.conn, c.win, a["CLIPBOARD"], a["UTF8_STRING"], a["GOI_PASTE"], c.pasteTime)
}

func (c *client) serve(e x.SelectionRequestEvent) {
	a := c.atoms
	reply := x.SelectionNotifyEvent{Requestor: e.Requestor, Time: e.Time, Selection: e.Selection, Target: e.Target}
	prop := e.Property
	if prop == 0 {
		prop = e.Target
	}
	if e.Selection == a["CLIPBOARD"] {
		var data []byte
		format, kind := byte(8), e.Target
		switch e.Target {
		case a["TARGETS"]:
			format, kind = 32, x.AtomAtom
			data = make([]byte, 8)
			xgb.Put32(data, c.atom("TARGETS"))
			xgb.Put32(data[4:], c.atom("UTF8_STRING"))
		case a["UTF8_STRING"]:
			data = []byte(c.clipboard)
		}
		if data != nil && x.ChangePropertyChecked(c.conn, x.PropModeReplace, e.Requestor, prop, kind, format, uint32(len(data)/int(format/8)), data).Check() == nil {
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
	var event ui.Event
	switch e.Selection {
	case a["CLIPBOARD"]:
		if c.target == "" || e.Target != a["UTF8_STRING"] || e.Time != c.pasteTime || time.Now().After(c.pasteDeadline) {
			return
		}
		event = ui.Event{Kind: ui.Paste, Target: c.target}
		c.target = ""
		if e.Property != a["GOI_PASTE"] {
			return
		}
	case a["XdndSelection"]:
		if !c.dropAccepted || e.Target != a["text/uri-list"] {
			return
		}
		event.Kind = ui.Drop
		if e.Property != a["GOI_DROP"] {
			c.finishDrop(false)
			return
		}
	default:
		return
	}
	r, err := x.GetProperty(c.conn, true, c.win, e.Property, e.Target, 0, 1<<20).Reply()
	ok := err == nil && r.Type == e.Target && r.Format == 8 && r.BytesAfter == 0 && utf8.Valid(r.Value)
	if ok {
		event.Text = string(r.Value)
		c.push(event)
	} else {
		x.DeleteProperty(c.conn, c.win, e.Property)
	}
	if event.Kind == ui.Drop {
		c.finishDrop(ok)
	}
}

func (c *client) drag(e x.ClientMessageEvent) {
	a, d := c.atoms, e.Data.Data32
	src := x.Window(d[0])
	if src == 0 || (src != c.dropSource && e.Type != a["XdndEnter"]) {
		return
	}
	switch e.Type {
	case a["XdndEnter"]:
		c.dropSource = src
		uri := c.atom("text/uri-list")
		c.dropAccepted = slices.Contains(d[2:], uri)
		if d[1]&1 != 0 {
			c.dropAccepted = c.atomList(src, a["XdndTypeList"])[uri]
		}
	case a["XdndLeave"]:
		c.dropSource, c.dropAccepted = 0, false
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
		x.ConvertSelection(c.conn, c.win, a["XdndSelection"], a["text/uri-list"], a["GOI_DROP"], x.Timestamp(d[2]))
	}
}

func (c *client) finishDrop(ok bool) {
	msg := [5]uint32{uint32(c.win)}
	if ok {
		msg[1], msg[2] = 1, c.atom("XdndActionCopy")
	}
	c.message(c.dropSource, "XdndFinished", msg)
	c.dropSource, c.dropAccepted = 0, false
}
