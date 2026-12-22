package goi

// Remote navigation uses the active layer's last layout, just like Tab.
// Focus on a text field is separate from entering it with Select.
func (s *windowState) dpad(k key, height float32) {
	s.activity++
	s.keyboardFocus, s.remoteFocus = true, true
	s.textClicks = clickSequence{}
	s.tabResume = ""
	if k == keyNone {
		return
	}
	if s.popup != nil {
		s.send(s.popup.owner, action{key: k})
		return
	}
	for _, t := range s.targets {
		if t.id != s.focus || t.skipTab {
			continue
		}
		if t.collection != nil && t.collection.grid {
			// Resolve grid edges alongside queued moves, using the current layout.
			s.send(t.id, action{key: k, dpad: true})
			return
		}
		if k == keyEnter {
			if t.edit {
				s.remoteFocus = false
			} else {
				s.send(t.id, action{key: keyEnter})
			}
			return
		}
		// Keep the slider's own axis for adjustments. The other axis
		// navigates out, even when the value is at a limit.
		horizontal := k == keyLeft || k == keyRight
		if t.slider && horizontal != (t.canvas.Cursor == CursorResizeVertical) {
			s.send(t.id, action{key: k})
			return
		}
		s.focus = directionalStop(s.targets, t, k)
		s.revealFocus(height)
		return
	}
	s.focus = nextTabStop(s.targets, "", false)
	s.revealFocus(height)
}

// Keep horizontal movement in the same grid row. At an edge, let the
// remote move focus to a neighboring control.
func (r collectionRows) dpadNext(i *input, from, cols int, k key) int {
	move := k
	if from < 0 {
		move = keyHome
	}
	next := r.next(from, cols, move)
	if next >= 0 && (move != keyLeft && move != keyRight || next/cols == from/cols) {
		return next
	}
	for _, t := range i.targets {
		if t.id == i.focus {
			i.focus = directionalStop(i.targets, t, k)
			break
		}
	}
	return -1
}

// Prefer controls in the same row or column, then the smallest weighted
// distance. Use unclipped bounds so an offscreen neighbor can scroll into view.
func directionalStop(targets []target, from target, k key) string {
	axes := func(b Rect) (start, end, low, high float32) {
		start, end, low, high = b.X, b.X+b.W, b.Y, b.Y+b.H
		if k == keyUp || k == keyDown {
			start, end, low, high = low, high, start, end
		}
		if k == keyLeft || k == keyUp {
			start, end = -end, -start
		}
		return
	}
	_, edge, lo, hi := axes(from.full)
	best := from.id
	var aligned bool
	var distance float32
	for _, t := range targets {
		if t.skipTab || t.id == from.id {
			continue
		}
		start, _, low, high := axes(t.full)
		if start < edge {
			continue
		}
		match := low < hi && high > lo
		gap, cross := start-edge, (low+high-lo-hi)/2
		score := 13*gap*gap + cross*cross
		if best == from.id || match && !aligned || match == aligned && score < distance {
			best, aligned, distance = t.id, match, score
		}
	}
	return best
}

func (s *windowState) back() bool {
	if s.popup != nil || s.composing() {
		s.escape()
		return true
	}
	if s.keyboardFocus && !s.remoteFocus && s.editing() {
		s.remoteFocus = true
		return true
	}
	// Browsing an editor is not editing it. Escape would otherwise cancel
	// a numeric draft or release an indenting editor instead of the layer.
	if s.panel != nil {
		s.panel.cancel = true
		s.cancelDrag()
		return true
	}
	if s.modalID != "" {
		s.dismissEscape = true
		return true
	}
	return false
}
