package goi

import "time"

// Tabs draws one focusable tab strip and reports a change of selection.
// Render the selected page after calling Tabs. Left and Right wrap around.
func (u *UI) Tabs(id string, labels []string, selected *int) bool {
	if len(labels) == 0 {
		return false
	}
	b := u.next(u.Theme.Height)
	events := u.control(id, b, false)
	n := len(labels)
	w := b.W / float32(n)
	before := *selected
	*selected = min(n-1, max(0, before))
	for _, e := range events {
		switch {
		case e.click && w > 0 && contains(b, e.x, e.y):
			*selected = min(n-1, int((e.x-b.X)/w))
		case e.key == keyLeft:
			*selected = (*selected + n - 1) % n
		case e.key == keyRight:
			*selected = (*selected + 1) % n
		case e.key == keyHome:
			*selected = 0
		case e.key == keyEnd:
			*selected = n - 1
		}
	}
	for j, label := range labels {
		tab := Rect{X: b.X + float32(j)*w, Y: b.Y, W: w, H: b.H}
		c := u.Theme.Muted
		if j == *selected {
			c = u.Theme.Text
			u.fill(Rect{X: tab.X + 3, Y: tab.Y + tab.H - 3, W: w - 6, H: 3}, u.Theme.Accent)
		} else if contains(u.visible(tab), u.input.x, u.input.y) {
			c = u.Theme.Accent
		}
		u.label(inset(tab, max(4, (w-u.font.width(label, u.scale))/2)), label, c, 0)
	}
	return *selected != before
}

// Tooltip attaches single-line help to an interactive widget already
// declared in this frame. It draws above the page after a short hover.
func (u *UI) Tooltip(id, text string) {
	if !u.valid() {
		return
	}
	for j := len(u.targets) - 1; j >= 0; j-- {
		t := u.targets[j]
		if t.id == id {
			if contains(t.box, u.input.x, u.input.y) {
				u.tipID, u.tipText = id, text
			}
			return
		}
	}
}

func (u *UI) drawTooltip() {
	s := u.window
	if u.tipID != "" && (s.capture != "" || s.scrollDrag != "" || s.hit(s.x, s.y) != u.tipID) {
		u.tipID = ""
	}
	if s.hoverID != u.tipID || u.tipID != "" && (s.x != s.hoverX || s.y != s.hoverY) {
		s.hoverX, s.hoverY = s.x, s.y
		s.hoverID, s.hoverSince = u.tipID, time.Now()
	}
	if u.tipID == "" || time.Since(s.hoverSince) < 450*time.Millisecond {
		return
	}
	w := min(u.Width, u.font.width(u.tipText, u.scale)+24)
	h := u.Theme.Height
	y := s.y + 18
	if y+h > u.Height {
		y = max(0, s.y-h-8)
	}
	b := Rect{X: min(s.x, u.Width-w), Y: y, W: w, H: h}
	u.rounded(b, u.Theme.Radius, u.Theme.Text)
	u.label(inset(b, 10), u.tipText, u.Theme.Background, 0)
}
