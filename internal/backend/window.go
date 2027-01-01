// Package backend defines the window operations and input shared by adapters.
package backend

import (
	"image"
	"runtime"

	"github.com/loissascha/goi/internal/a11y"
)

// EditChord keeps AltGr, shifted commands and auto-repeat out of clipboard actions.
func EditChord(m Modifiers, repeat bool) bool {
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" {
		return !repeat && m == Super
	}
	return !repeat && m == Control
}

// EditMotion routes modified navigation and deletion before clipboard
// filtering, so Shift selections and held keys work without accepting AltGr.
func (in *Input) EditMotion(k Key, m Modifiers) bool {
	mod := m &^ Shift
	word := Control
	if runtime.GOOS == "darwin" || runtime.GOOS == "ios" {
		word = Alt
	}
	if mod == word {
		switch k {
		case KeyLeft:
			k = KeyWordLeft
		case KeyRight:
			k = KeyWordRight
		case KeyBackspace:
			k = KeyDeleteWordLeft
		case KeyDelete:
			k = KeyDeleteWordRight
		default:
			return false
		}
	} else if (runtime.GOOS == "darwin" || runtime.GOOS == "ios") && mod == Super {
		switch k {
		case KeyLeft:
			k = KeyHome
		case KeyRight:
			k = KeyEnd
		case KeyBackspace:
			k = KeyDeleteToStart
		case KeyDelete:
			k = KeyDeleteToEnd
		default:
			return false
		}
	} else {
		return false
	}
	in.Key(k, m&Shift != 0)
	return true
}

type Driver struct {
	DragFiles                   func([]byte) bool
	Backend                     string // concrete backend for a runtime-selected window
	Title                       func(string) error
	Minimize, Maximize, Restore func() error
	Fullscreen                  func(bool) error
}

// Config carries shared window options and the UI callbacks for one window.
type Config struct {
	ReaderOrigin                     func(a11y.Origin)
	Reader                           *a11y.Desktop
	CursorHidden                     func() bool
	Cursor                           func() uint8
	Title, Renderer                  string
	Icon                             image.Image
	Width, Height                    int
	MinWidth, MinHeight              int
	MaxWidth, MaxHeight              int
	FixedSize, Maximized, Fullscreen bool
	PinchZoom                        bool
	Scale                            float32
	Input                            Input
	Open                             func(Driver, func(string) bool)
	Dispatch                         func() bool
	AllowClose                       func() bool
	State                            func(maximized, fullscreen, focused bool)
}

// TextHandles describes the focused editor without exporting its text.
// Each endpoint is (x, top, height) in logical units; zero height means hidden.
type TextHandles struct {
	Start, End                            [3]float32
	Selected, HasText, Password, ReadOnly bool
}

// EditorText is a bounded, non-password IME preview.
// Anchor and Cursor are UTF-8 byte offsets.
type EditorText struct {
	Text           string
	Anchor, Cursor int
	Available      bool
}

// Input delivers logical coordinates and editing commands synchronously.
// The UI owns focus, capture and action queues across updates.
type Input struct {
	TextHandles              func() TextHandles
	EditorText               func() EditorText
	SelectUTF16              func(start, end int)
	MoveHandle               func(which int, x, y float32)
	DirectTouch              func(x, y float32) bool // drag the control instead of scrolling
	PressWord                func(x, y float32) bool // begin a word selection, continuing as a drag
	Multiline                func() bool
	FormFields               func() (inForm, hasNext bool)
	NextField                func(height float32)
	RevealFocus              func(height float32)
	Editing                  func() bool                          // focused text target, including before the next draw
	Preedit                  func(text string, start, length int) // Character offsets, before commit.
	TextCaret                func() (x, y, w, h float32)
	EditorID                 func() (id string, password bool)
	Composing                func() bool
	KeyState                 func(code uint32, key rune, down, repeat bool)
	HeldLetters              [26]bool // for adapters without an explicit key repeat flag
	LineHeight               float32
	Position                 func() (float32, float32)
	SetPosition              func(x, y float32)
	Motion, ContextClick     func(x, y float32)
	Button                   func(x, y float32, down bool)
	CancelDrag, Blur, Escape func()
	Wheel                    func(float32)
	WheelSteps               func(float32, float32)
	CanvasScroll             func(float32, float32) bool
	Fling                    func(float32, float32) bool // false when neither axis can move farther
	Aux                      func(x, y float32, middle, down bool)
	Modifiers                func(Modifiers)
	Shortcut                 func(rune, Modifiers)
	HandlesCloseKey          func() bool // route the system close shortcut to an app binding
	Pen                      func(PenState)
	WantSamples              func() bool
	WantPen                  func() bool
	Tab                      func(reverse bool, height float32)
	DPad                     func(Key, float32) // KeyNone enables initial remote focus
	MediaActivity            func()
	Back                     func() bool        // true if the application consumed Back
	CanBack                  func() bool        // enables the iOS edge gesture
	Navigate                 func(forward bool) // nil without a router
	OpenLink                 func(x, y float32) bool
	OpenURL                  func(string) bool
	Key                      func(Key, bool)
	Text                     func(string)
	DeleteSurrounding        func(before, after int, codePoints bool)
	Paste                    func(func() (string, error))
	PasteTo                  func(target, text string)
}

type Modifiers uint8

const (
	Shift Modifiers = 1 << iota
	Control
	Alt
	Super
)

func Mods(shift, ctrl, alt, super bool) (m Modifiers) {
	if shift {
		m |= Shift
	}
	if ctrl {
		m |= Control
	}
	if alt {
		m |= Alt
	}
	if super {
		m |= Super
	}
	return
}

func (m Modifiers) Shift() bool { return m&Shift != 0 }

func (m Modifiers) Ctrl() bool  { return m&Control != 0 }
func (m Modifiers) Alt() bool   { return m&Alt != 0 }
func (m Modifiers) Super() bool { return m&Super != 0 }

func (in *Input) SetMods(m Modifiers) {
	if in.Modifiers != nil {
		in.Modifiers(m)
	}
}

func (in *Input) Command(key rune, m Modifiers, repeat bool) {
	in.SetMods(m)
	if in.Shortcut != nil && !repeat {
		in.Shortcut(key, m)
	}
}

func (in *Input) NavigateKey(k Key, mods Modifiers, repeat bool) bool {
	if in.Navigate == nil || mods != Alt || (k != KeyLeft && k != KeyRight) {
		return false
	}
	if (runtime.GOOS == "darwin" || runtime.GOOS == "ios") && in.Editing() {
		return false // Option+arrow moves by word
	}
	if !repeat {
		in.Navigate(k == KeyRight)
	}
	return true
}

func (in *Input) Auxiliary(x, y float32, middle, down bool) {
	if in.Aux != nil {
		in.Aux(x, y, middle, down)
	}
	if down && !middle {
		in.ContextClick(x, y)
	}
}

// ScrollSteps delivers discrete wheel motion in logical units. Precise
// gestures and touch momentum use Scroll directly.
func (in *Input) ScrollSteps(x, y float32) {
	if in.WheelSteps != nil {
		in.WheelSteps(x, y)
		return
	}
	in.Scroll(x, y)
}

func (in *Input) Scroll(x, y float32) {
	if in.CanvasScroll != nil && in.CanvasScroll(x, y) {
		return
	}
	if y != 0 {
		in.Wheel(y)
	}
}

type PenState struct {
	TiltX, TiltY                 float32 // degrees
	HasTilt                      bool
	ID                           uint64
	InRange, Eraser, HasPressure bool
	Pressure                     float32
	Buttons                      uint32
}

// Negative values are outside the Unicode range.
const (
	Space  rune = ' '
	Escape rune = -1 - iota
	Enter
	Left
	Right
	Up
	Down
	Backspace
	Delete
	Home
	End
	Tab
)

func (in *Input) Track(code uint32, ch rune, k Key, down, repeat bool) {
	if in.KeyState == nil {
		return
	}
	switch k {
	case KeySpace:
		ch = Space
	case KeyEnter:
		ch = Enter
	case KeyLeft:
		ch = Left
	case KeyRight:
		ch = Right
	case KeyUp:
		ch = Up
	case KeyDown:
		ch = Down
	case KeyBackspace:
		ch = Backspace
	case KeyDelete:
		ch = Delete
	case KeyHome:
		ch = Home
	case KeyEnd:
		ch = End
	}
	in.KeyState(code, ch, down, repeat)
}
