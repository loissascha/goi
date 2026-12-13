package goi

import "github.com/Zyko0/go-sdl3/sdl"

// Rect is a rectangle in logical UI units, measured from the window's top left.
type Rect = sdl.FRect

func contains(r Rect, x, y float32) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

type target struct {
	id   string
	box  Rect
	edit bool
}

type action struct {
	key         sdl.Keycode
	mod         sdl.Keymod
	text        string
	click, drag bool
	x           float32
}

type input struct {
	targets        []target
	actions        map[string][]action
	focus, capture string
	x, y           float32
	editor         string
	cursor         int // UTF-8 byte offset within the active editor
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
	if id != "" {
		i.actions[id] = append(i.actions[id], a)
	}
}

func (i *input) button(x, y float32, down bool) {
	i.x, i.y = x, y
	id := i.hit(x, y)
	if down {
		i.capture, i.focus = id, id
		i.send(id, action{drag: true, x: x})
		return
	}
	i.send(i.capture, action{drag: true, x: x, click: id == i.capture})
	i.capture = ""
}

func (i *input) tab(reverse bool) {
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
