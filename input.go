package goi

type key uint8

const (
	keyNone key = iota
	keyEnter
	keySpace
	keyBackspace
	keyDelete
	keyLeft
	keyRight
	keyUp
	keyDown
	keyHome
	keyEnd
	keySelectAll
	keyCopy
	keyCut
	keyWordLeft
	keyWordRight
	keyDeleteWordLeft
	keyDeleteWordRight
	keyDeleteToStart
	keyDeleteToEnd
)

func contains(r Rect, x, y float32) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

type target struct {
	context bool
	parent  *viewport
	full    Rect
	id      string
	box     Rect
	edit    bool
	slider  bool
}

type action struct {
	key          key
	text         string
	click, drag  bool
	press, shift bool
	x, y         float32
}

type input struct {
	popup                 *popup
	numberID, numberDraft string
	numberValue           int
	views                 []*viewport
	scrollDrag            string
	grab                  float32
	targets               []target
	actions               map[string][]action
	focus, capture        string
	x, y                  float32
	editor                string
	selection             selection
	copyText              func(string) bool
}

func (i *input) hit(x, y float32) string {
	for n := len(i.targets) - 1; n >= 0; n-- {
		t := i.targets[n]
		if contains(t.box, x, y) {
			return t.id
		}
	}
	return ""
}

func (i *input) send(id string, a action) {
	if m := i.popup; m != nil && id == m.owner && !a.drag {
		m.events = append(m.events, a)
		return
	}
	if id != "" {
		if i.actions == nil {
			i.actions = make(map[string][]action)
		}
		i.actions[id] = append(i.actions[id], a)
	}
}

func (i *input) button(x, y float32, down bool) {
	i.x, i.y = x, y
	if m := i.popup; m != nil {
		if down {
			if contains(m.box, x, y) {
				m.pressed = true
				return
			}
			i.popup = nil
			if m.context || contains(m.heading, x, y) || i.hit(x, y) != m.owner {
				return
			}
		} else if m.pressed {
			m.pressed = false
			if contains(m.box, x, y) {
				m.events = append(m.events, action{click: true, x: x, y: y})
			} else {
				i.popup = nil
			}
			return
		}
	}
	if down {
		i.scrollDrag = ""
		for _, v := range i.views {
			if v.limit > 0 && contains(v.clip, x, y) && contains(v.track(), x, y) {
				i.scrollDrag = v.id
				thumb := v.thumb()
				i.grab = y - thumb.Y
				if !contains(thumb, x, y) {
					i.grab = thumb.H / 2
					i.motion(x, y)
				}
				return
			}
		}
	} else if i.scrollDrag != "" {
		i.motion(x, y)
		i.scrollDrag = ""
		return
	}
	id := i.hit(x, y)
	if down {
		i.capture, i.focus = id, id
		i.send(id, action{drag: true, press: true, x: x, y: y})
		return
	}
	i.send(i.capture, action{drag: true, x: x, y: y, click: id == i.capture})
	i.capture = ""
}

func (i *input) motion(x, y float32) {
	i.x, i.y = x, y
	if i.scrollDrag != "" {
		for _, v := range i.views {
			if v.id == i.scrollDrag {
				if travel := v.box.H - v.thumb().H; travel > 0 {
					v.offset = min(v.limit, max(0, (y-v.box.Y-i.grab)*v.limit/travel))
				}
				return
			}
		}
		return
	}
	i.send(i.capture, action{drag: true, x: x, y: y})
}

func (i *input) cancelDrag() {
	i.capture, i.scrollDrag = "", ""
}

func (i *input) tab(reverse bool) {
	i.popup = nil
	if len(i.targets) == 0 {
		return
	}
	n := -1
	if reverse {
		n = 0
	}
	for j, t := range i.targets {
		if t.id == i.focus {
			n = j
			break
		}
	}
	if reverse {
		n--
	} else {
		n++
	}
	i.focus = i.targets[(n+len(i.targets))%len(i.targets)].id
}
