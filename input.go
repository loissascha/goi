package goi

import (
	"time"

	"github.com/loissascha/goi/internal/backend"
)

type key = backend.Key

const (
	keyNone            = backend.KeyNone
	keyEnter           = backend.KeyEnter
	keySpace           = backend.KeySpace
	keyBackspace       = backend.KeyBackspace
	keyDelete          = backend.KeyDelete
	keyLeft            = backend.KeyLeft
	keyRight           = backend.KeyRight
	keyUp              = backend.KeyUp
	keyDown            = backend.KeyDown
	keyHome            = backend.KeyHome
	keyEnd             = backend.KeyEnd
	keySelectAll       = backend.KeySelectAll
	keyCopy            = backend.KeyCopy
	keyCut             = backend.KeyCut
	keyWordLeft        = backend.KeyWordLeft
	keyWordRight       = backend.KeyWordRight
	keyDeleteWordLeft  = backend.KeyDeleteWordLeft
	keyDeleteWordRight = backend.KeyDeleteWordRight
	keyDeleteToStart   = backend.KeyDeleteToStart
	keyDeleteToEnd     = backend.KeyDeleteToEnd
)

func contains(r Rect, x, y float32) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

func (i *input) hovered(visible Rect) bool {
	return contains(visible, i.x, i.y) && (i.popup == nil || !i.popup.covers(i.x, i.y))
}

type target struct {
	route         string
	preview       *viewerPreview
	indent        bool
	form          uint32 // frame-local group for editable single-line fields
	documents     *documentStrip
	tabs          []remoteTab // enabled tabs in visual left-to-right order
	keyboardFocus FocusIndicator
	rangeSlider   bool
	remoteAdjust  bool // Slider or RangeSlider; slider also marks other draggable controls.
	collection    *collectionHits
	skipTab       bool
	scrollArrow   bool
	numeric       bool
	canvas        CanvasOptions
	custom        bool
	context       bool
	parent        *viewport
	full          Rect
	id            string
	box           Rect
	edit          bool
	multiline     bool
	selectable    bool
	slider        bool
}

type action struct {
	imeRange                           *[2]int
	deletion                           *surroundingDelete
	handle                             int   // -1 start, 1 end, 2 insertion
	clicks                             uint8 // press count for text selection
	indent                             bool
	marker                             bool
	item                               string
	sliderEdit                         *remoteSliderEdit
	drop                               *collectionDrop
	undo, redo, paste, release, cancel bool
	mods                               Modifiers
	double, right, middle              bool
	key                                key
	dpad                               bool
	tabIndex                           int
	text                               string
	click, drag                        bool
	press, shift                       bool
	x, y                               float32
}

type input struct {
	activity                 uint64
	clock                    *time.Time // fixed per headless window; nil uses the desktop clock
	keyboardFocus            bool
	remoteFocus              bool // browse controls without opening the soft keyboard
	remoteTabID              string
	remoteTabIndex           int
	remoteSlider             *remoteSliderEdit
	tabResume                string
	textClicks               clickSequence
	textDrag                 textDrag
	pressX, pressY           float32
	preedit                  Composition
	preeditID                string
	passwordEditor           string
	textCaret                Rect
	handles                  backend.TextHandles
	imePreview               backend.EditorText
	wantHandles              bool
	grids                    map[string]*gridInteraction
	dateDrafts               map[string]dateDraft
	sliderRelative           bool
	numberDrag               numberDrag
	itemDrag                 *itemDrag
	lastItem                 string
	pickers                  map[string]*pickerState
	panel                    *popupPanel
	histories                map[string]*editHistory
	numbers                  map[string]numberDraft
	sliderID                 string
	sliderStart              [2]float32
	sliderPos, sliderPointer float32
	rangeUpper               map[string]bool
	keyboardState
	pointerInput
	shortcuts                     []keyPress
	bindings, nextBindings        map[keyPress]bool
	lastClickID                   string
	lastClickTime                 time.Time
	lastClickX, lastClickY        float32
	hexDrafts                     map[string]colorDraft
	modalID, restoreFocus         string
	palette                       *paletteState
	modalBox                      Rect
	dismissOutside, dismissEscape bool
	popup                         *popup
	views                         []*viewport
	scrollDrag                    string
	scrollX                       bool
	grab                          float32
	targets                       []target
	actions                       map[string][]action
	focus, capture                string
	gridFocus                     string // resolve the cursor against the next layout
	gridFocusAutomatic            bool
	x, y                          float32
	editor                        string
	selection                     selection
	copyText                      func(string) bool
}

// InputActivity changes with primary pointer movement or clicks, keyboard
// transitions and remote navigation. Compare across frames for idle timers.
func (u *UI) InputActivity() uint64 { return u.input.activity }

func (i *input) hit(x, y float32) string {
	if t := i.targetAt(x, y); t != nil {
		return t.id
	}
	return ""
}

func (i *input) targetAt(x, y float32) *target {
	for n := len(i.targets) - 1; n >= 0; n-- {
		t := &i.targets[n]
		if contains(t.box, x, y) {
			return t
		}
	}
	return nil
}

func (i *input) send(id string, a action) {
	if a.key != keyNone || a.text != "" || a.right || a.undo || a.redo {
		i.textClicks = clickSequence{}
	}
	a.mods = i.mods
	if a.click || a.right {
		if c := i.collectionAt(id); c != nil {
			hit := c.hit(a.x, a.y)
			a.item, a.marker = hit.id, contains(hit.marker, a.x, a.y)
			if a.click {
				a.double = a.double && i.lastItem == a.item
				i.lastItem = a.item
			}
		}
	}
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
	i.pointerButton(x, y, down, false)
}

func (i *input) pointerButton(x, y float32, down, word bool) {
	i.activity++
	i.x, i.y = x, y
	if down {
		i.finishRemoteSlider(false)
		i.keyboardFocus, i.remoteFocus = false, false
		i.gridFocus = ""
		i.tabResume = ""
	}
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
	if p := i.panel; p != nil && down && !contains(p.box, x, y) && !contains(p.anchor, x, y) {
		p.done = true
		return
	}
	if i.panel == nil && i.modalID != "" && down && !contains(i.modalBox, x, y) {
		i.dismissOutside = true
		return
	}
	t := i.targetAt(x, y)
	arrow := t != nil && t.scrollArrow
	if down {
		i.scrollDrag = ""
		// Keep the pressed item under the pointer until the click is handled.
		for _, v := range i.views {
			if contains(v.clip, x, y) {
				v.wheelMotion = wheelMotion{}
				if v.xAxis != nil && !arrow {
					v.xAxis.wheelMotion = wheelMotion{}
				}
			}
		}
		for _, view := range i.views {
			v := view
			if ax := view.xAxis; ax != nil && contains(ax.track(), x, y) {
				v = ax
			}
			if !view.disabled && v.hasScrollbar() && contains(v.clip, x, y) && contains(v.track(), x, y) {
				i.scrollDrag = v.id
				v.wheelMotion = wheelMotion{}
				i.scrollX = v.horizontal
				thumb := v.thumb()
				i.grab = y - thumb.Y
				if v.horizontal {
					i.grab = x - thumb.X
				}
				if !contains(thumb, x, y) {
					i.grab = thumb.H / 2
					if v.horizontal {
						i.grab = thumb.W / 2
					}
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
	id := ""
	if t != nil {
		id = t.id
	}
	if down {
		i.capture = id
		if !arrow {
			i.focus = id
		}
		i.pressX, i.pressY = x, y
		i.startItemDrag(id, x, y)
		i.transition(id, LeftButton, true)
		count := i.textClicks.press(id, x, y, i.now(), i.mods.Shift())
		if word {
			count = 2
			i.textClicks = clickSequence{}
		}
		i.send(id, action{drag: true, press: true, clicks: count, x: x, y: y})
		return
	}
	a := action{drag: true, release: true, x: x, y: y, click: id != "" && id == i.capture}
	if i.finishItemDrag(id, x, y) {
		a.click = false
	}
	if a.click {
		now := i.now()
		dx, dy := x-i.lastClickX, y-i.lastClickY
		a.double = id == i.lastClickID && now.Sub(i.lastClickTime) <= 500*time.Millisecond && dx*dx+dy*dy <= 16
		i.lastClickID, i.lastClickTime, i.lastClickX, i.lastClickY = id, now, x, y
	}
	if !a.click || a.double {
		i.lastClickID = ""
	}
	if !a.click || !i.textClicks.near(x, y) {
		i.textClicks = clickSequence{}
	}
	i.transition(i.capture, LeftButton, false)
	i.send(i.capture, a)
	i.capture = ""
}

func (i *input) motion(x, y float32) {
	if x != i.x || y != i.y {
		i.activity++
	}
	if i.capture != "" && !i.textClicks.near(x, y) {
		i.textClicks = clickSequence{}
	}
	dx, dy := x-i.x, y-i.y
	i.x, i.y = x, y
	if d := i.itemDrag; d != nil {
		d.move(x, y)
	}
	if i.scrollDrag != "" {
		for _, v := range i.views {
			if v.id == i.scrollDrag {
				if i.scrollX {
					if ax := v.xAxis; ax != nil {
						if travel := ax.box.W - ax.thumb().W; travel > 0 {
							ax.offset = min(ax.limit, max(0, (x-ax.box.X-i.grab)*ax.limit/travel))
						}
					}
					return
				}
				if travel := v.box.H - v.thumb().H; travel > 0 {
					v.offset = min(v.limit, max(0, (y-v.box.Y-i.grab)*v.limit/travel))
				}
				return
			}
		}
		return
	}
	i.pointerMotion(dx, dy)
	if t := i.customTarget(i.capture); t == nil || t.edit {
		i.send(i.capture, action{drag: true, x: x, y: y})
	}
}

func (i *input) cancelDrag() {
	i.textClicks = clickSequence{}
	i.itemDrag = nil
	if i.capture != "" {
		for _, t := range i.targets {
			if t.id == i.capture && (t.slider || t.documents != nil) {
				i.send(t.id, action{cancel: true})
				break
			}
		}
	}
	i.cancelPointers()
	i.capture, i.scrollDrag = "", ""
}

func (i *input) tab(reverse bool) {
	i.finishRemoteSlider(false)
	i.remoteFocus = false
	i.textClicks = clickSequence{}
	i.popup = nil
	i.keyboardFocus = true
	from := i.focus
	if from == "" {
		from = i.tabResume
	}
	i.tabResume = ""
	i.focus = nextTabStop(i.targets, from, reverse)
}

func nextTabStop(targets []target, from string, reverse bool) string {
	n := -1
	if reverse {
		n = 0
	}
	for j, t := range targets {
		if t.id == from {
			n = j
			break
		}
	}
	for range targets {
		if reverse {
			n--
		} else {
			n++
		}
		n = (n + len(targets)) % len(targets)
		if !targets[n].skipTab {
			return targets[n].id
		}
	}
	return ""
}

func (s *windowState) backendInput() backend.Input {
	s.wantHandles = Backend == "goiandroid" || Backend == "goiios"
	in := backend.Input{
		RevealFocus: s.revealFocus,
		DirectTouch: func(x, y float32) bool {
			for _, v := range s.views {
				if v.hasScrollbar() && contains(v.track(), x, y) || v.xAxis != nil && v.xAxis.hasScrollbar() && contains(v.xAxis.track(), x, y) {
					return true
				}
			}
			for j := len(s.targets) - 1; j >= 0; j-- {
				t := s.targets[j]
				if contains(t.box, x, y) {
					return t.custom || t.slider || t.rangeSlider
				}
			}
			return false
		},
		DPad: s.dpad, Back: s.back,
		MediaActivity: func() { s.activity++ },
		Editing:       func() bool { return !s.remoteFocus && s.editing() },
		SelectUTF16: func(start, end int) {
			if s.focus != "" && s.focus == s.editor && s.imePreview.Available && s.editing() {
				s.send(s.focus, action{imeRange: &[2]int{start, end}})
			}
		},
		EditorText: func() backend.EditorText {
			if s.focus == "" || s.focus != s.editor || s.popup != nil || s.remoteFocus {
				return backend.EditorText{}
			}
			return s.imePreview
		},
		TextHandles: func() backend.TextHandles {
			if s.focus == "" || s.focus != s.editor || s.popup != nil {
				return backend.TextHandles{}
			}
			return s.handles
		},
		MoveHandle: func(which int, x, y float32) {
			if s.focus != "" && s.focus == s.editor && s.popup == nil {
				s.textDrag = textDrag{}
				s.textClicks = clickSequence{}
				s.send(s.focus, action{drag: true, handle: which, x: x, y: y})
			}
		},
		FormFields: s.formFields,
		NextField:  s.nextField,
		Multiline: func() bool {
			for _, t := range s.targets {
				if t.id == s.focus && t.multiline {
					return true
				}
			}
			return false
		},
		PressWord: func(x, y float32) bool {
			if s.popup != nil {
				return false
			}
			id := s.hit(x, y)
			for _, t := range s.targets {
				if t.id == id && (t.edit || t.selectable) && !t.numeric {
					s.pointerButton(x, y, true, true)
					return s.capture == id
				}
			}
			return false
		},
		HandlesCloseKey: func() bool {
			k := Shortcut{Key: 'W', Mods: ModShortcut}
			return s.popup != nil || s.panel != nil || s.modalID != "" || s.bindings[keyPress{k, ""}] || s.bindings[keyPress{k, s.focus}]
		},
		WantPen:     func() bool { return s.wantPen },
		WantSamples: func() bool { return s.wantSamples },
		LineHeight:  s.theme.Height,
		Position:    func() (float32, float32) { return s.x, s.y },
		SetPosition: func(x, y float32) { s.x, s.y = x, y },
		Motion:      s.motion, ContextClick: s.contextClick, Button: s.button,
		CancelDrag: s.cancelDrag, Blur: func() {
			s.finishRemoteSlider(false)
			s.tabResume = ""
			s.keyboardFocus, s.remoteFocus = false, false
			s.clearComposition()
			s.focus = ""
			s.cancelDrag()
			s.mods = 0
			s.pen = PenState{}
			s.resetKeyboard()
		},
		KeyState: s.keyState,
		Aux:      s.auxiliary, Modifiers: func(m backend.Modifiers) { s.mods = m }, Shortcut: s.keyPress,
		CanvasScroll: s.scrollAxes,
		Fling:        s.scrollPrecise,
		WheelSteps:   s.wheelSteps,
		Pen:          func(p backend.PenState) { s.pen = p },
		Wheel:        s.wheel, Tab: s.tab, Escape: func() {
			if !s.repeatActivation {
				s.escape()
			}
		},
		Key: func(k backend.Key, shift bool) {
			if s.repeatActivation && (k == keySpace || k == keyEnter) && !s.editing() {
				return
			}
			s.send(s.focus, action{key: k, shift: shift})
		},
		Composing: s.composing,
		Preedit:   s.setPreedit,
		TextCaret: func() (float32, float32, float32, float32) { b := s.textCaret; return b.X, b.Y, b.W, b.H },
		EditorID: func() (string, bool) {
			if !s.editing() || s.remoteFocus {
				return "", false
			}
			return s.focus, s.passwordEditor == s.focus
		},
		Text: func(text string) { s.clearComposition(); s.send(s.focus, action{text: text}) },
		DeleteSurrounding: func(before, after int, codePoints bool) {
			if before < 0 || after < 0 || before == 0 && after == 0 || !s.editing() {
				return
			}
			s.clearComposition()
			s.textClicks = clickSequence{}
			s.send(s.focus, action{deletion: &surroundingDelete{before, after, codePoints}})
		},
		Paste: s.paste,
		PasteTo: func(target, text string) {
			if s.focus == target && s.editing() {
				s.send(s.focus, action{text: text, paste: true})
			}
		},
	}
	if r := s.router; r != nil {
		in.OpenURL, in.CanBack = r.OpenURL, r.CanBack
		in.Navigate = func(forward bool) {
			if !forward {
				s.back()
			} else if s.popup == nil && s.panel == nil && s.modalID == "" && !s.composing() {
				r.Forward()
			}
		}
		if r.web != nil {
			in.OpenLink = func(x, y float32) bool {
				t := s.targetAt(x, y)
				if s.popup != nil || t == nil || t.route == "" {
					return false
				}
				r.web.open(t.route)
				return true
			}
		}
	}
	return in
}
