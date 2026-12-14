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
	id     string
	box    Rect
	edit   bool
	slider bool
}

type action struct {
	key          key
	text         string
	click, drag  bool
	press, shift bool
	x            float32
}

type input struct {
	targets        []target
	actions        map[string][]action
	focus, capture string
	x, y           float32
	editor         string
	selection      selection
	copyText       func(string) bool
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
		if i.actions == nil {
			i.actions = make(map[string][]action)
		}
		i.actions[id] = append(i.actions[id], a)
	}
}

func (i *input) button(x, y float32, down bool) {
	i.x, i.y = x, y
	id := i.hit(x, y)
	if down {
		i.capture, i.focus = id, id
		i.send(id, action{drag: true, press: true, x: x})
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
