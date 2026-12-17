package goi

// ScrollbarStyle is shared by all scrolling widgets. Width includes padding.
type ScrollbarStyle struct {
	Track                                Paint
	Thumb, HoverThumb                    Color
	Width, Padding, Radius, MinThumbSize float32
}

func (u *UI) scrollbarStyle() ScrollbarStyle {
	return u.styles().Scrollbar.resolve(u.Theme)
}

func (s ScrollbarStyle) resolve(t Theme) ScrollbarStyle {
	s.Width = positive(s.Width, gutter)
	s.Padding = min(s.Width/3, dimension(s.Padding, 3))
	s.Radius = dimension(s.Radius, 3)
	s.MinThumbSize = positive(s.MinThumbSize, 18)
	s.Thumb = colorOr(s.Thumb, t.Muted)
	s.HoverThumb = colorOr(s.HoverThumb, t.Accent)
	return s
}

// Keep the last drawn geometry for hit testing. Input can change offset
// several times before the next draw; start is the offset on screen.
type viewport struct {
	bar                  ScrollbarStyle
	disabled             bool
	id                   string
	parent               *viewport
	box, clip            Rect
	start, offset, limit float32
	selected             int
}

func (u *UI) visible(b Rect) Rect {
	if u.view == nil {
		return b
	}
	c := u.view.clip
	x, y := max(b.X, c.X), max(b.Y, c.Y)
	return Rect{X: x, Y: y, W: max(0, min(b.X+b.W, c.X+c.W)-x), H: max(0, min(b.Y+b.H, c.Y+c.H)-y)}
}

func (s *windowState) wheel(dy float32) {
	s.hoverID = ""
	if m := s.popup; m != nil {
		if contains(m.box, s.x, s.y) {
			m.scroll += dy
		}
		return
	}
	// Children are registered after parents. Pass excess motion up at edges.
	for j := len(s.views) - 1; j >= 0 && dy != 0; j-- {
		v := s.views[j]
		if !v.disabled && contains(v.clip, s.x, s.y) {
			old := v.offset
			v.offset = min(v.limit, max(0, old+dy))
			dy -= v.offset - old
		}
	}
	if s.modalID == "" {
		s.scrollBy(dy)
	}
}

func (v *viewport) reveal(y, h float32) {
	v.offset = min(v.limit, max(0, min(y, max(v.offset, y+h-v.box.H))))
}

const gutter = 12

func (v *viewport) track() Rect {
	width := positive(v.bar.Width, gutter)
	return Rect{X: v.box.X + v.box.W - width, Y: v.box.Y, W: width, H: v.box.H}
}

func (v *viewport) thumb() Rect {
	b := inset(v.track(), v.bar.Padding)
	if v.limit > 0 {
		b.H = min(b.H, max(positive(v.bar.MinThumbSize, 18), b.H*b.H/(b.H+v.limit)))
		b.Y += (v.box.H - b.H) * v.offset / v.limit
	}
	return b
}

func (u *UI) beginView(id string, b Rect, offset *float32) *viewport {
	v := &viewport{id: id, box: b, clip: u.visible(b), parent: u.view, bar: u.scrollbarStyle(), disabled: u.disabled}
	if offset != nil {
		v.offset = max(0, *offset)
	}
	for _, old := range u.input.views {
		if old.id == id {
			v.selected = old.selected
			if offset == nil || *offset == old.start {
				v.offset = old.offset
			}
			break
		}
	}
	u.views = append(u.views, v)
	return v
}

func (v *viewport) measure(height float32) {
	v.limit = max(0, height-v.box.H)
	v.offset = min(v.offset, v.limit)
}

func (u *UI) scrollbar(v *viewport) {
	v.start = v.offset
	if v.limit <= 0 || v.box.W < v.bar.Width {
		return
	}
	u.paintBox(v.track(), v.bar.Track, v.bar.Radius)
	color := v.bar.Thumb
	if u.input.scrollDrag == v.id || contains(u.visible(v.track()), u.input.x, u.input.y) {
		color = v.bar.HoverThumb
	}
	u.rounded(v.thumb(), v.bar.Radius, color)
}

// ScrollArea lays out a vertical stack inside a fixed-height viewport.
// offset is the scroll distance in logical units. Pass nil for automatic
// storage while the area is present. The child is valid only during layout.
func (u *UI) ScrollArea(id string, height float32, offset *float32, layout func(*UI), style ...ScrollbarStyle) {
	b := u.next(max(0, height))
	if !u.reserve(id) {
		return
	}
	v := u.beginView(id, b, offset)
	if len(style) > 0 {
		v.bar = styled(u.styles().Scrollbar, style).resolve(u.Theme)
	}
	width := max(0, b.W-v.bar.Width)
	top := b.Y - v.offset
	child := UI{Theme: u.Theme, Width: width, Height: u.Height, x: b.X, y: top, w: width, view: v, frameState: u.frameState, input: u.input, disabled: u.disabled}
	layout(&child)
	child.finishColumns()
	child.finished = true
	v.measure(child.y - top - child.Theme.Gap)
	if offset != nil {
		*offset = v.offset
	}
	u.scrollbar(v)
}
