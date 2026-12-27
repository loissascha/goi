package goi

type remoteTab struct {
	index    int
	box      Rect
	selected bool
}

// Keep the snapshot with the queued actions: Select, adjustments, Back
// and even entry into another slider can all arrive before the next draw.
type remoteSliderEdit struct {
	id    string
	start [2]float32
}

func (i *input) finishRemoteSlider(cancel bool) bool {
	edit := i.remoteSlider
	if edit == nil {
		return false
	}
	i.remoteSlider = nil
	i.send(edit.id, action{sliderEdit: edit, cancel: cancel})
	return true
}

// Fall back to the active page on vertical entry or if the browsed tab vanished.
func (i *input) tabPosition(t target) int {
	pos := 0
	for j, tab := range t.tabs {
		if i.remoteFocus && i.remoteTabID == t.id && i.remoteTabIndex == tab.index {
			return j
		}
		if tab.selected {
			pos = j
		}
	}
	return pos
}

func (s *windowState) moveRemoteFocus(from target, k key, height float32) {
	next, scrolled := directionalStop(s.targets, from, from.parent, k)
	if scrolled {
		return // Revealing the focused control could undo the scroll.
	}
	if next != from.id {
		s.remoteTabID = ""
		if k == keyLeft || k == keyRight {
			for _, t := range s.targets {
				if t.id == next && len(t.tabs) > 0 {
					pos := 0
					if k == keyLeft {
						pos = len(t.tabs) - 1
					}
					s.remoteTabID, s.remoteTabIndex = next, t.tabs[pos].index
					break
				}
			}
		}
	}
	s.focus = next
	s.revealFocus(height)
}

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
		horizontal := k == keyLeft || k == keyRight
		if t.remoteAdjust {
			switch {
			case k == keyEnter:
				if !s.finishRemoteSlider(false) {
					s.remoteSlider = &remoteSliderEdit{id: t.id}
					s.send(t.id, action{sliderEdit: s.remoteSlider, press: true})
				}
			case s.remoteSlider != nil:
				s.send(t.id, action{key: k, dpad: true})
			default:
				s.moveRemoteFocus(t, k, height)
			}
			return
		}
		if len(t.tabs) > 0 && (horizontal || k == keyEnter) {
			pos := s.tabPosition(t)
			if k == keyEnter {
				// Snapshot the choice: more directions may arrive before draw.
				s.send(t.id, action{key: k, dpad: true, tabIndex: t.tabs[pos].index})
				return
			}
			if k == keyLeft {
				pos--
			} else {
				pos++
			}
			if pos >= 0 && pos < len(t.tabs) {
				s.remoteTabID, s.remoteTabIndex = t.id, t.tabs[pos].index
				return
			}
		}
		if k == keyEnter {
			if t.edit {
				s.remoteFocus = false
			} else {
				s.send(t.id, action{key: keyEnter})
			}
			return
		}
		// Other draggable controls (such as splitters) keep their own axis.
		if t.slider && horizontal != (t.canvas.Cursor == CursorResizeVertical) {
			s.send(t.id, action{key: k})
			return
		}
		s.moveRemoteFocus(t, k, height)
		return
	}
	s.focus = nextTabStop(s.targets, "", false)
	s.revealFocus(height)
}

// Keep horizontal movement in the same grid row. At an edge, let the
// remote move focus to a neighboring control.
func (r collectionRows) dpadNext(i *input, parent *viewport, from, cols int, k key) int {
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
			i.focus, _ = directionalStop(i.targets, t, parent, k)
			break
		}
	}
	return -1
}

// For vertical moves, prefer aligned neighbors in the innermost shared
// scroll area. A fixed header can be closer on screen than the previous
// row once that row has scrolled out of view.
func scrollExits(from, to *viewport) int {
	exits := 0
	for v := from; v != nil; v = v.parent {
		if v.horizontal || v.limit <= 0 {
			continue
		}
		for p := to; p != nil; p = p.parent {
			if p == v {
				return exits
			}
		}
		exits++
	}
	return exits
}

// Use unclipped bounds so an offscreen neighbor can scroll into view.
// Grid actions run during layout, so scroll the live parent even though
// the candidate bounds and their parents come from the previous frame.
func directionalStop(targets []target, from target, parent *viewport, k key) (string, bool) {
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
	var destination *viewport
	var aligned bool
	var bestExits int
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
		exits := 0
		if match && (k == keyUp || k == keyDown) {
			exits = scrollExits(from.parent, t.parent)
		}
		gap, cross := start-edge, (low+high-lo-hi)/2
		score := 13*gap*gap + cross*cross
		if best == from.id || match && !aligned || match == aligned &&
			(exits < bestExits || exits == bestExits && score < distance) {
			best, aligned, bestExits, distance = t.id, match, exits, score
			destination = t.parent
		}
	}
	// Reveal non-focusable content (such as a section heading) before
	// leaving each scroll area, including when there is no next control.
	if k == keyUp || k == keyDown {
		for v := parent; v != nil; v = v.parent {
			if v.horizontal || v.limit <= 0 || v.box.H <= 0 {
				continue
			}
			for p := destination; p != nil; p = p.parent {
				if p.id == v.id {
					return best, false
				}
			}
			offset := max(0, v.offset-v.box.H)
			if k == keyDown {
				offset = min(v.limit, v.offset+v.box.H)
			}
			if offset != v.offset {
				v.offset, v.wheelMotion = offset, wheelMotion{}
				return from.id, true
			}
		}
	}
	return best, false
}

func (s *windowState) back() bool {
	if s.dismissBack() {
		return true
	}
	if s.router != nil && s.router.CanBack() {
		s.router.Back()
		return true // a guard veto must not fall through to closing the app
	}
	return false
}

func (s *windowState) dismissBack() bool {
	if s.popup != nil || s.composing() {
		s.escape()
		return true
	}
	if s.finishRemoteSlider(true) {
		return true
	}
	if (s.keyboardFocus || s.router != nil) && !s.remoteFocus && s.editing() {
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
