package goi

// WidgetBounds returns the visible hit box of a control already declared
// in this scope, in logical window coordinates. Use it to anchor popups.
func (u *UI) WidgetBounds(id string) (Rect, bool) {
	if !u.valid() {
		return Rect{}, false
	}
	id = u.widgetID(id)
	for i := len(u.targets) - 1; i >= 0; i-- {
		if t := u.targets[i]; t.id == id {
			b := intersectRect(t.box, Rect{W: u.windowWidth, H: u.Height})
			return b, b.W > 0 && b.H > 0
		}
	}
	return Rect{}, false
}

// Badge adds a small trailing count or an empty-text notification dot.
// The original control keeps its hit box and keyboard focus. Use Describe
// on that control to give the status a meaningful accessible description.
func (u *UI) Badge(id, text string, background ...Color) {
	b, ok := u.WidgetBounds(id)
	if !ok {
		return
	}
	bg := colorOr(option(background), u.Theme.Accent)
	h := min(b.H, b.W, u.Theme.FontSize+3)
	w := h
	if text == "" {
		h = min(h, 8)
		w = h
	} else {
		w = min(b.W, max(h, u.textWidth(text)+8))
	}
	x := b.X
	if u.Direction != RightToLeft {
		x += b.W - w
	}
	box := Rect{X: x, Y: b.Y, W: w, H: h}
	u.rounded(box, h/2, bg)
	if text != "" {
		u.alignedLabel(box, text, contrast(bg), AlignCenter)
	}
}
