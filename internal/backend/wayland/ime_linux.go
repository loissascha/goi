//go:build !android && !sdl3 && (!goix11 || goiwayland)

package wayland

import (
	"io"
	"unicode/utf8"

	"github.com/loissascha/goi/internal/backend/linuxui"
)

// zwp_text_input_v3 batches input until done. No surrounding document
// is sent to the compositor, including when a password field is focused.
type textInput struct {
	manager, id, serial, enabledAt uint32
	entered, password, multiline   bool
	target                         string
	caret                          [4]int
	pending                        imeBatch
}

type imeBatch struct {
	preedit, commit string
	start, length   int
}

func (c *client) updateIME(target string, password, multiline bool, caret [4]int) {
	t := &c.ime
	if !t.entered || t.id == 0 {
		return
	}
	change := target != t.target || password != t.password || multiline != t.multiline
	if change && t.target != "" {
		c.send(t.id, 2) // disable
		c.send(t.id, 7)
		t.serial++
		t.pending = imeBatch{}
	}
	t.target, t.password, t.multiline = target, password, multiline
	if target == "" || !change && caret == t.caret {
		return
	}
	if change {
		c.send(t.id, 1)
		hint, purpose := 0, 0
		if password {
			hint, purpose = 0xc0, 8
		}
		if multiline {
			hint |= 0x200
		}
		c.send(t.id, 5, hint, purpose)
		t.enabledAt = t.serial + 1
	}
	t.caret = caret
	c.send(t.id, 6, caret[0], caret[1], caret[2], caret[3])
	c.send(t.id, 7)
	t.serial++
}

func (c *client) imeEvent(op uint32, m message) error {
	t := &c.ime
	if len(m) < 4 {
		return io.ErrUnexpectedEOF
	}
	switch op {
	case 0: // enter
		t.entered = m.word(0) == c.surface
		c.forcePresent = true
	case 1: // leave
		target := t.target
		t.entered, t.target, t.pending = false, "", imeBatch{}
		if target != "" {
			return c.enqueue(Event{Kind: linuxui.Preedit, Target: target})
		}
	case 2, 3:
		var text string
		if m.word(0) != 0 {
			var err error
			text, err = m.str(0)
			if err != nil {
				return err
			}
		}
		if op == 3 {
			t.pending.commit = text
			return nil
		}
		i := 1 + (int(m.word(0))+3)/4
		if i < 1 || len(m)/4 < i+2 {
			return io.ErrUnexpectedEOF
		}
		a, b := int(int32(m.word(i))), int(int32(m.word(i+1)))
		if a < 0 || b < 0 {
			a, b = len(text), len(text)
		}
		a, b = min(len(text), a, b), min(len(text), max(a, b))
		t.pending.preedit = text
		t.pending.start = utf8.RuneCountInString(text[:a])
		t.pending.length = utf8.RuneCountInString(text[a:b])
	case 5: // done
		p := t.pending
		t.pending = imeBatch{}
		if t.target == "" || int32(m.word(0)-t.enabledAt) < 0 {
			return nil
		}
		if p.commit != "" {
			if err := c.enqueue(Event{Kind: linuxui.Commit, Target: t.target, Text: p.commit}); err != nil {
				return err
			}
		}
		return c.enqueue(Event{Kind: linuxui.Preedit, Target: t.target, Text: p.preedit, Start: p.start, Length: p.length})
	}
	return nil
}
