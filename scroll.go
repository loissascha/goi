package goi

import "time"

// ScrollbarStyle is shared by all scrolling widgets. Width includes padding.
type ScrollbarStyle struct {
	Track                                Paint
	Thumb, HoverThumb                    Color
	Width, Padding, Radius, MinThumbSize float32
	Hidden                               bool // Omit track, hit area and gutter while retaining scrolling on both axes.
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
	grid                 *gridHeights
	wheelMotion          wheelMotion
	textLayout           *areaLayout
	horizontal           bool
	autoHeight           bool
	disabled             bool
	keepGutter           bool
	revealY              float32
	xAxis                *viewport
	prefix               string
	searchAt             time.Time
	bar                  ScrollbarStyle
	revealH, fitHeight   float32
	id                   string
	parent               *viewport
	box, clip            Rect
	start, offset, limit float32
	focusReveal          bool // pending grid navigation, superseded when focus moves
	rowIndex             int  // list selection, pending grid item, or one-based horizontal cursor hint
}

func (u *UI) visible(b Rect) Rect {
	if u.view == nil {
		return b
	}
	clip := u.view.clip
	if x := u.view.xAxis; x != nil {
		clip = intersectRect(clip, x.box)
	}
	return intersectRect(clip, b)
}

func intersectRect(c, b Rect) Rect {
	x, y := max(b.X, c.X), max(b.Y, c.Y)
	return Rect{X: x, Y: y, W: max(0, min(b.X+b.W, c.X+c.W)-x), H: max(0, min(b.Y+b.H, c.Y+c.H)-y)}
}

const wheelDuration = 120 * time.Millisecond

type wheelMotion struct {
	at       time.Time
	from, to float32
}

func (m *wheelMotion) active() bool { return m.from != m.to }

func (m *wheelMotion) sample(now time.Time) float32 {
	left := 1 - min(1, max(0, float32(now.Sub(m.at))/float32(wheelDuration)))
	return m.to + (m.from-m.to)*left*left
}

// Reserve distance against the destination so only excess input reaches
// the parent, even when several wheel events arrive before the next draw.
func (m *wheelMotion) move(offset *float32, limit, delta float32, at *time.Time) float32 {
	from, base := *offset, *offset
	continuing := at != nil && m.active() && (m.to-from)*delta > 0
	if continuing {
		from, base = m.sample(*at), m.to
	}
	requested := base + delta
	to := min(limit, max(0, requested))
	if at == nil {
		*m = wheelMotion{}
		*offset = to
	} else if !continuing || base != to {
		// Reversals start at the last displayed position. Repeated input
		// against an edge must not restart the animation.
		*m = wheelMotion{at: *at, from: from, to: to}
	}
	return requested - to
}

func (m *wheelMotion) clamp(offset *float32, limit float32) {
	*offset = min(*offset, limit)
	if m.active() && m.to > limit {
		*m = wheelMotion{}
		*offset = limit
	}
}

func (m *wheelMotion) advance(offset *float32, now time.Time) {
	*offset = m.sample(now)
	if *offset == m.to {
		*m = wheelMotion{}
	}
}

func (s *windowState) wheelSteps(dx, dy float32) {
	// Canvas tools (e.g. zoom) and menus use the original line units.
	// Browsers already report a platform-adjusted line or page distance.
	if s.canvasScroll(dx, dy) {
		return
	}
	if s.popup == nil && Backend != "goiweb" && s.theme.Height > 0 {
		dx, dy = dx/s.theme.Height*120, dy/s.theme.Height*120
	}
	now := s.now()
	if dx != 0 && s.popup == nil {
		s.horizontalWheel(dx, &now)
	}
	if dy != 0 {
		s.verticalWheel(dy, &now)
	}
}

func (s *windowState) wheel(dy float32) { s.verticalWheel(dy, nil) }

func (s *windowState) verticalWheel(dy float32, at *time.Time) (moved bool) {
	s.hoverID = ""
	if m := s.popup; m != nil {
		if contains(m.box, s.x, s.y) {
			m.scroll += dy
			moved = true
		}
		return
	}
	// Children are registered after parents. Pass excess motion up at edges.
	if s.canvasScroll(0, dy) {
		return true
	}
	if s.mods.Shift() {
		if used, changed := s.horizontalWheel(dy, at); used {
			return changed
		}
	}
	for j := len(s.views) - 1; j >= 0 && dy != 0; j-- {
		v := s.views[j]
		if !v.disabled && contains(v.clip, s.x, s.y) {
			before := v.offset
			dy = v.wheelMotion.move(&v.offset, v.limit, dy, at)
			moved = moved || before != v.offset
		}
	}
	if dy != 0 && s.modalID == "" && s.panel == nil {
		before := s.scroll
		s.wheelMotion.move(&s.scroll, s.limit, dy, at)
		moved = moved || before != s.scroll
	}
	return moved
}

// Report actual movement so a fling at the outermost edge releases the next tap.
func (s *windowState) scrollPrecise(dx, dy float32) bool {
	if s.canvasScroll(dx, dy) {
		return true
	}
	var moved bool
	if dx != 0 && s.popup == nil {
		_, moved = s.horizontalWheel(dx, nil)
	}
	if dy != 0 {
		moved = s.verticalWheel(dy, nil) || moved
	}
	return moved
}

// Route both axes before the backend falls back to vertical scrolling.
// A canvas that explicitly captures the wheel takes precedence.
func (s *windowState) scrollAxes(dx, dy float32) bool {
	if dx == 0 || s.popup != nil {
		return s.canvasScroll(dx, dy)
	}
	s.scrollPrecise(dx, dy)
	return true
}

func (s *windowState) horizontalWheel(dx float32, at *time.Time) (used, moved bool) {
	for j := len(s.views) - 1; j >= 0 && dx != 0; j-- {
		v := s.views[j]
		x := v.xAxis
		if x == nil || v.disabled || x.limit <= 0 || !contains(x.clip, s.x, s.y) {
			continue
		}
		before := x.offset
		dx = x.wheelMotion.move(&x.offset, x.limit, dx, at)
		moved = moved || before != x.offset
		used = true
	}
	return used, moved
}

func (v *viewport) axisLength() float32 {
	if v.horizontal {
		return v.box.W
	}
	return v.box.H
}

func (v *viewport) reveal(y, h float32) {
	if v.autoHeight {
		// Ancestors don't know their scroll limits until layout finishes.
		v.revealY, v.revealH = y, h
		return
	}
	v.wheelMotion = wheelMotion{}
	v.offset = min(v.limit, max(0, min(y, max(v.offset, y+h-v.axisLength()))))
}

const gutter = 12

func (v *viewport) track() Rect {
	width := positive(v.bar.Width, gutter)
	if v.horizontal {
		return Rect{X: v.box.X, Y: v.box.Y + v.box.H - width, W: v.box.W, H: width}
	}
	return Rect{X: v.box.X + v.box.W - width, Y: v.box.Y, W: width, H: v.box.H}
}

func (v *viewport) thumb() Rect {
	if v.horizontal {
		b := v.track()
		b.Y += v.bar.Padding
		b.H -= 2 * v.bar.Padding
		if v.limit > 0 {
			b.W = min(b.W, max(v.bar.MinThumbSize, b.W*b.W/(b.W+v.limit)))
			b.X += (v.box.W - b.W) * v.offset / v.limit
		}
		return b
	}
	b := inset(v.track(), v.bar.Padding)
	if v.limit > 0 {
		b.H = min(b.H, max(positive(v.bar.MinThumbSize, 18), b.H*b.H/(b.H+v.limit)))
		b.Y += (v.box.H - b.H) * v.offset / v.limit
	}
	return b
}

func (u *UI) restoreScroll(v, old *viewport) {
	v.offset = old.offset
	if !v.disabled && old.wheelMotion.active() {
		v.wheelMotion = old.wheelMotion
		v.wheelMotion.advance(&v.offset, u.Now())
	}
}

func (u *UI) beginView(id string, b Rect, offset *float32) *viewport {
	v := &viewport{id: id, box: b, clip: u.visible(b), parent: u.view, bar: u.scrollbarStyle(), disabled: u.disabled}
	if offset != nil {
		v.offset = max(0, *offset)
	}
	for _, old := range u.input.views {
		if old.id == id {
			v.prefix, v.searchAt = old.prefix, old.searchAt
			v.textLayout = old.textLayout
			if old.focusReveal && (u.input.focus != id || u.input.gridFocus == id) {
				old.clearGridReveal()
			}
			v.rowIndex, v.focusReveal = old.rowIndex, old.focusReveal
			v.limit = old.limit
			if old.box.W == b.W && old.box.H == b.H {
				v.keepGutter, v.fitHeight = old.keepGutter, old.fitHeight
			}
			if offset == nil || *offset == old.start {
				u.restoreScroll(v, old)
			}
			break
		}
	}
	u.views = append(u.views, v)
	return v
}

func (v *viewport) measure(height float32) {
	if v.autoHeight {
		v.box.H = height
	}
	v.limit = max(0, height-v.axisLength())
	v.wheelMotion.clamp(&v.offset, v.limit)
}

func (v *viewport) hasScrollbar() bool {
	return v.showScrollbar(v.limit > 0)
}

func (v *viewport) showScrollbar(overflow bool) bool {
	if v.bar.Hidden || !overflow {
		return false
	}
	if v.horizontal {
		return v.box.H >= v.bar.Width
	}
	return v.box.W >= v.bar.Width
}

func (v *viewport) contentWidth() float32 {
	if v.hasScrollbar() {
		return v.box.W - v.bar.Width
	}
	return v.box.W
}

func (u *UI) scrollbar(v *viewport) {
	v.start = v.offset
	if v.wheelMotion.active() {
		u.RequestRedraw()
	}
	if !v.hasScrollbar() {
		if u.input.scrollDrag == v.id && u.input.scrollX == v.horizontal {
			u.input.scrollDrag = ""
		}
		return
	}
	u.paintBox(v.track(), v.bar.Track, v.bar.Radius)
	color := v.bar.Thumb
	if u.input.scrollDrag == v.id && u.input.scrollX == v.horizontal || contains(u.visible(v.track()), u.input.x, u.input.y) {
		color = v.bar.HoverThumb
	}
	u.rounded(v.thumb(), v.bar.Radius, color)
}

// ScrollState is owned by the application. Offset and Reveal use logical
// content coordinates. Visible and ContentHeight are updated after layout.
type ScrollState struct {
	Offset        Point
	Reveal        *Rect // One-shot request; cleared after consumption.
	Visible       Rect
	ContentHeight float32
}

// ScrollArea2D gives its child at least contentWidth logical units, with
// overflow on either axis. Pass nil for automatic offset storage.
func (u *UI) ScrollArea2D(id string, height, contentWidth float32, state *ScrollState, layout func(*UI), style ...ScrollbarStyle) {
	id = u.widgetID(id)
	b := u.next(max(0, height))
	if !u.reserve(id) {
		return
	}
	var horizontal, y *float32
	if state != nil {
		horizontal = &state.Offset.X
		y = &state.Offset.Y
	}
	v := u.beginView(id, b, y)
	if len(style) > 0 {
		v.bar = styled(u.styles().Scrollbar, style).resolve(u.Theme)
	}
	// As with ScrollArea, the last measured height supplies the vertical
	// gutter. Never run application layout twice to settle scrollbar widths.
	x := u.horizontalAxis(v, contentWidth, horizontal)
	var reveal *Rect
	if state != nil && state.Reveal != nil {
		reveal = state.Reveal
		r := *reveal
		x.reveal(r.X, r.W)
		// The height is unknown on the first frame; clamp after measuring.
		v.limit = max(v.limit, r.Y+r.H)
		v.reveal(r.Y, r.H)
		state.Reveal = nil
	}
	width := max(contentWidth, x.box.W)
	top := b.Y - v.offset
	body := u.child(b.X-x.offset, top, width, top+v.box.H, v)
	layout(&body)
	body.finishColumns()
	body.finished = true
	measured := max(0, body.y-top-body.Theme.Gap)
	// Resolve both gutters from the new extent. Starting without gutters
	// lets both disappear together when the content shrinks to fit.
	v.box = b
	wide := x.showScrollbar(contentWidth > b.W)
	if wide {
		v.box.H -= v.bar.Width
	}
	x.box.W = b.W
	if v.showScrollbar(measured > v.box.H) {
		x.box.W -= v.bar.Width
	}
	x.measure(contentWidth)
	if !wide && x.hasScrollbar() {
		v.box.H -= v.bar.Width
	}
	v.measure(measured)
	v.clip, x.clip = u.visible(v.box), u.visible(x.box)
	if reveal != nil {
		x.reveal(reveal.X, reveal.W)
		v.reveal(reveal.Y, reveal.H)
	}
	if width != max(contentWidth, x.box.W) || top != b.Y-v.offset || body.x != b.X-x.offset {
		u.RequestRedraw()
	}
	if state != nil {
		state.Offset = Point{X: x.offset, Y: v.offset}
		state.ContentHeight = measured
		state.Visible = Rect{X: x.offset, Y: v.offset, W: x.box.W, H: v.box.H}
	}
	u.scrollbar(v)
	u.scrollbar(x)
}

func (u *UI) horizontalAxis(v *viewport, width float32, offset *float32) *viewport {
	x := &viewport{id: v.id, horizontal: true, box: v.box, bar: v.bar, disabled: v.disabled}
	v.xAxis = x
	if offset != nil {
		x.offset = max(0, *offset)
	}
	for _, old := range u.input.views {
		if old.id == v.id && old.xAxis != nil && (offset == nil || *offset == old.xAxis.start) {
			u.restoreScroll(x, old.xAxis)
			x.rowIndex = old.xAxis.rowIndex
			break
		}
	}
	x.box.W = v.contentWidth()
	x.clip = u.visible(x.box)
	x.measure(width)
	if x.hasScrollbar() {
		v.box.H -= v.bar.Width
		v.clip = u.visible(v.box)
	}
	return x
}

// ScrollArea lays out a vertical stack inside a fixed-height viewport.
// Before moving focus outside, D-pad Up and Down scroll any remaining
// content in that direction by up to one viewport per press.
// offset is the scroll distance in logical units. Pass nil for automatic
// storage while the area is present. The child is valid only during layout.
func (u *UI) ScrollArea(id string, height float32, offset *float32, layout func(*UI), style ...ScrollbarStyle) {
	id = u.widgetID(id)
	b := u.next(max(0, height))
	if !u.reserve(id) {
		return
	}
	v := u.beginView(id, b, offset)
	if len(style) > 0 {
		v.bar = styled(u.styles().Scrollbar, style).resolve(u.Theme)
	}
	// Use the last measurement so layout callbacks with side effects run only once.
	width := v.contentWidth()
	if v.keepGutter && v.showScrollbar(true) {
		width = b.W - v.bar.Width
	}
	top := b.Y - v.offset
	child := u.child(b.X, top, width, top+b.H, v)
	layout(&child)
	child.finishColumns()
	child.finished = true
	measured := child.y - top - child.Theme.Gap
	v.measure(measured)
	// A narrower poster can fit only with the gutter. Try full width once;
	// if it overflows and the same narrow height returns, keep that width
	// until the content or available space changes.
	v.keepGutter = width < b.W && v.limit == 0 && measured > 0 && measured == v.fitHeight
	if width < b.W {
		v.fitHeight = measured
	} else if v.limit == 0 {
		v.fitHeight = 0
	}
	if (!v.keepGutter && width != v.contentWidth()) || top != b.Y-v.offset {
		u.RequestRedraw()
	}
	if offset != nil {
		*offset = v.offset
	}
	u.scrollbar(v)
}
