package goi

import (
	"math"
	"sync"
)

// HorizontalScroll belongs to one HorizontalCollection. Keep it across frames.
// Queue moves before declaring the row. Layout updates Offset and MaxOffset
// in logical units. [First, End) includes partial tiles within the clipped row,
// or is empty when the row is offscreen.
type HorizontalScroll struct {
	Offset, MaxOffset float32
	First, End        int
	distance          float32
	absolute, instant bool
}

func (s HorizontalScroll) CanScrollLeft() bool  { return s.Offset > 0 }
func (s HorizontalScroll) CanScrollRight() bool { return s.Offset < s.MaxOffset }

// ScrollBy queues a smooth relative move. Positive distances move right.
func (s *HorizontalScroll) ScrollBy(distance float32) { s.distance += distance }

// ScrollTo replaces any queued move with a smooth move to offset.
func (s *HorizontalScroll) ScrollTo(offset float32) {
	s.distance, s.absolute, s.instant = offset, true, false
}

// JumpTo sets the position at the next layout without animation.
func (s *HorizontalScroll) JumpTo(offset float32) {
	s.distance, s.absolute, s.instant = offset, true, true
}

// ScrollArrows adds buttons to a horizontal collection when its tiles overflow.
// By default they occupy the sides of the row and move by one tile per click.
type ScrollArrows struct {
	OnHover             bool        // Overlay available directions while hovering instead.
	Step                float32     // Logical units per click; defaults to CellWidth.
	LeftIcon, RightIcon *Icon       // Optional replacements for the default chevrons.
	Style               ButtonStyle // Height sets the square button size.
}

func scrollChevron(path string) func() *Icon {
	return sync.OnceValue(func() *Icon {
		icon, err := NewSVGIcon([]byte(`<svg viewBox="0 0 24 24"><path fill="currentColor" d="` + path + `"/></svg>`))
		if err != nil {
			panic(err)
		}
		return icon
	})
}

var (
	leftChevron  = scrollChevron("M16 4 L8 12 L16 20 L14 22 L4 12 L14 2 Z")
	rightChevron = scrollChevron("M8 4 L16 12 L8 20 L10 22 L20 12 L10 2 Z")
)

// Use the same easing and accumulation as wheel steps. Absolute commands
// replace an in-flight destination, including when targeting the current frame.
func (u *UI) moveHorizontal(x *viewport, distance float32, absolute, instant bool) {
	if absolute {
		x.wheelMotion = wheelMotion{}
		distance -= x.offset
	}
	if instant || u.accessibility.ReducedMotion {
		x.wheelMotion.move(&x.offset, x.limit, distance, nil)
	} else {
		now := u.Now()
		x.wheelMotion.move(&x.offset, x.limit, distance, &now)
	}
}

func (u *UI) horizontalRow(v *viewport, local string, count int, o *CollectionOptions) float32 {
	width := float32(count) * o.CellWidth
	var size float32
	if a := o.Arrows; a != nil && width > v.box.W {
		size = min(positive(a.Style.Height, positive(u.styles().Button.Height, u.Theme.Height)), v.box.W/3, v.box.H)
		if !a.OnHover {
			v.box.X += size
			v.box.W -= 2 * size
		}
	}
	v.measure(v.box.H)
	var offset *float32
	if o.Scroll != nil {
		offset = &o.Scroll.Offset
	}
	x := u.horizontalAxis(v, width, offset, o.HideScrollbar)
	u.clipCollection(v)
	x.clip = intersectRect(Rect{W: u.windowWidth, H: u.Height}, x.clip)
	if s := o.Scroll; s != nil && (s.absolute || s.distance != 0) {
		u.moveHorizontal(x, s.distance, s.absolute, s.instant)
		s.distance, s.absolute, s.instant = 0, false, false
	}
	// Consume clicks before layout, even if the pointer has left since release.
	if size > 0 && !u.disabled && len(u.input.actions) > 0 {
		prefix := u.scope + scopeKey(local) + ":"
		step := positive(o.Arrows.Step, o.CellWidth)
		click := func(name string, delta float32) {
			for _, e := range u.input.actions[prefix+name] {
				if e.click {
					u.moveHorizontal(x, delta, false, false)
				}
			}
		}
		click("left", -step)
		click("right", step)
	}
	return size
}

func (u *UI) drawScrollArrows(v *viewport, local string, size float32, o *CollectionOptions) {
	a := o.Arrows
	x := v.xAxis
	if v.clip.W <= 0 || v.clip.H <= 0 || a.OnHover && !u.input.hovered(x.clip) {
		return
	}
	b := v.box
	if !a.OnHover {
		b.X -= size
		b.W += 2 * size
		b.H = x.box.H
	} else {
		size = min(size, b.H)
	}
	style := a.Style
	style.Height = size
	scope := u.scope + scopeKey(local)
	button := func(name string, left, delta float32, enabled bool, icon *Icon, fallback func() *Icon) {
		if !enabled && a.OnHover {
			return
		}
		if icon == nil {
			icon = fallback()
		}
		top := b.Y + (b.H-size)/2
		child := u.child(left, top, size, top+size, u.view)
		child.scope = scope
		child.disabled = u.disabled || !enabled
		n := len(u.targets)
		clicked := child.IconButton(name, icon, "", style)
		if u.semantics != nil {
			child.Describe(name, Accessible{Name: "Scroll " + name})
		}
		// Screen reader activation can be generated during IconButton itself.
		if clicked && !child.disabled {
			for _, e := range u.input.actions[child.widgetID(name)] {
				if e.key == keyEnter || e.key == keySpace {
					u.moveHorizontal(x, delta, false, false)
					u.RequestRedraw()
				}
			}
		}
		if len(u.targets) > n {
			u.targets[n].skipTab = true
			u.targets[n].scrollArrow = true
		}
	}
	step := positive(a.Step, o.CellWidth)
	button("left", b.X, -step, x.offset > 0, a.LeftIcon, leftChevron)
	button("right", b.X+b.W-size, step, x.offset < x.limit, a.RightIcon, rightChevron)
}

func (s *HorizontalScroll) update(v *viewport, count int, width float32) {
	x := v.xAxis
	s.Offset, s.MaxOffset = x.offset, x.limit
	s.First, s.End = 0, 0
	if v.clip.W > 0 && v.clip.H > 0 {
		left := x.offset + (v.clip.X - v.box.X)
		s.First = min(count, max(0, int(left/width)))
		s.End = min(count, int(math.Ceil(float64(left+v.clip.W)/float64(width))))
	}
}
