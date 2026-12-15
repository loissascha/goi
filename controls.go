package goi

import "strconv"

// Toggle flips value on activation and reports the change.
func (u *UI) Toggle(id, label string, value *bool) bool {
	b := u.next(u.Theme.Height)
	hit := activated(u.control(id, b, false))
	if hit {
		*value = !*value
	}
	h := min(20, b.H-4, (b.W-16)/2)
	if h <= 4 {
		return hit
	}
	track := Rect{X: b.X + b.W - 2*h - 8, Y: b.Y + (b.H-h)/2, W: 2 * h, H: h}
	c := u.Theme.Muted
	knob := Rect{X: track.X + 2, Y: track.Y + 2, W: h - 4, H: h - 4}
	if *value {
		c = u.Theme.Accent
		knob.X += h
	}
	u.rounded(track, h/2, c)
	u.rounded(knob, h/2, u.Theme.Background)
	b.W -= track.W
	u.label(inset(b, 12), label, u.Theme.Text, 0)
	return hit
}

// NumberField edits an integer in [low, high]. The buttons and Up/Down
// step by one. Enter or leaving the field normalizes the draft.
// The IDs id+"/less" and id+"/more" are reserved.
func (u *UI) NumberField(id string, value *int, low, high int) bool {
	if low > high {
		panic("goi: inverted NumberField range")
	}
	before := *value
	*value = min(high, max(low, *value))
	i := u.input
	draft := strconv.Itoa(*value)
	if i.numberID == id && i.numberValue == *value {
		draft = i.numberDraft
	}
	parts := u.Split(Flex(1), Fixed(u.Theme.Height), Fixed(u.Theme.Height))
	step := 0
	for _, e := range i.actions[id] {
		switch e.key {
		case keyUp:
			step++
		case keyDown:
			step--
		}
	}
	submit := parts[0].textField(id, "", &draft, true)
	if n, err := strconv.Atoi(draft); err == nil {
		*value = min(high, max(low, n))
	}
	if parts[1].Button(id+"/less", "−") {
		step--
	}
	if parts[2].Button(id+"/more", "+") {
		step++
	}
	normalize := submit || step != 0
	for step > 0 && *value < high {
		(*value)++
		step--
	}
	for step < 0 && *value > low {
		(*value)--
		step++
	}
	if i.focus == id {
		if normalize {
			draft = strconv.Itoa(*value)
			i.selection = selection{cursor: len(draft), anchor: len(draft)}
		}
		i.numberID, i.numberDraft, i.numberValue = id, draft, *value
	} else if i.numberID == id {
		i.numberID = ""
	}
	return before != *value
}

// GroupBox surrounds a stack with a heading and a border. Its height
// follows the contents, including unfinished columns.
func (u *UI) GroupBox(title string, layout func(*UI)) {
	if !u.valid() {
		return
	}
	u.finishColumns()
	x, y, w, gap := u.x, u.y, u.w, u.Theme.Gap
	p := min(w/2, max(6, gap))
	width := w - 2*p
	body := UI{Theme: u.Theme, Width: width, Height: u.Height, x: x + p, y: y + gap, w: width, view: u.view, frameState: u.frameState}
	body.label(body.next(u.Theme.Height), title, u.Theme.Accent, 0)
	layout(&body)
	body.finishColumns()
	body.finished = true
	height := body.y - y
	for _, edge := range []Rect{
		{X: x, Y: y, W: w, H: 1}, {X: x, Y: y + height - 1, W: w, H: 1},
		{X: x, Y: y, W: 1, H: height}, {X: x + w - 1, Y: y, W: 1, H: height},
	} {
		u.fill(edge, u.Theme.Hover)
	}
	u.y = body.y + gap
}

// Splitter starts two columns separated by a draggable divider. height
// sets the minimum group height and the divider's hit area. The left
// fraction is clamped to 0.1–0.9. Left and Right adjust it by 2%.
func (u *UI) Splitter(id string, fraction *float32, height float32) []*UI {
	if !u.valid() {
		return nil
	}
	u.finishColumns()
	gap := u.Theme.Gap
	handle := max(10, gap)
	space := max(0, u.w-handle-2*gap)
	for _, e := range u.input.actions[id] {
		switch {
		case e.drag && space > 0:
			*fraction = (e.x - u.x - gap - handle/2) / space
		case e.key == keyLeft:
			*fraction -= 0.02
		case e.key == keyRight:
			*fraction += 0.02
		}
	}
	*fraction = min(float32(0.9), max(float32(0.1), *fraction))
	cols := u.Split(Flex(*fraction), Fixed(handle), Flex(1-*fraction))
	b := cols[1].next(max(0, height))
	n := len(u.targets)
	u.control(id, b, false)
	if len(u.targets) > n {
		u.targets[n].slider = true
	}
	u.fill(Rect{X: b.X + b.W/2 - 1, Y: b.Y + b.H/3, W: min(2, b.W), H: b.H / 3}, u.Theme.Muted)
	return []*UI{cols[0], cols[2]}
}
