//go:build !android && !sdl3

// Package linuxui shares frame and input semantics between X11 and Wayland.
package linuxui

import (
	"image"
	"time"

	"github.com/loissascha/goi/internal/backend"
)

type Toplevel interface {
	Move(uint32)
	Resize(uint32, Edge)
	SetTitle(string) error
	Minimize() error
	Maximize() error
	Restore() error
	SetFullscreen(bool) error
}

// Host lends the existing synchronous platform renderer to a surface owner.
type Host func(Options, func(Frame) (*image.RGBA, bool, error)) error

// RunUI is installed by Goi to avoid importing the widget package here.
var RunUI func(Host, any, any, bool) error

type Options struct {
	Suspend func(bool)
	// With a retained GPU surface, read only the pixels needed by the
	// available presentation buffer. dst starts at region.Min.
	ReadPixels                               func(region image.Rectangle, dst []byte, stride int, bgra bool) error
	SetWake                                  func(func())
	Dispatch                                 func() bool
	AllowClose                               func() bool
	WantSamples                              func() bool
	WantPen                                  func() bool
	Pen                                      func(backend.PenState)
	FrameInterval, IdleInterval              time.Duration
	OnDemand                                 bool
	Title, AppID                             string
	Width, Height                            int
	MinWidth, MinHeight, MaxWidth, MaxHeight int
	Maximized, Fullscreen                    bool
	ForceClient                              bool
	FileDrops                                bool
	BarHeight                                int
	Icon                                     image.Image
}

type Frame struct {
	Backend              string
	DesktopParent        string
	Width, Height, Scale int
	Scale120             int // Wayland fractional preference, zero until advertised
	// CoordinateScale is the number of window units per logical unit when
	// the server uses physical coordinates (X11). Zero means one.
	CoordinateScale float32
	BarHeight       int // included in Height; zero for server decorations or fullscreen
	State           State
	Window          Toplevel
	// Window operations are valid only inside the draw callback.
	SetCursor    func(Cursor)
	ScreenOrigin func() (int32, int32, bool)
	TextInput    func(id string, password, multiline bool, caret [4]int)
	InhibitIdle  func(bool)            // nil without a surface-specific idle inhibitor
	Damage       func(image.Rectangle) // changed physical pixels; defaults to full frame
	Copy         func(string) bool
	Paste        func(string)
	DragFiles    func([]byte) bool
	// Events is borrowed for the duration of the draw callback only.
	Events []Event
}

// Pixels rounds the entire extent once, including any client decoration.
func (f Frame) Pixels(n int) int {
	if f.Scale120 != 0 && n > 0 {
		return max(1, (n*f.Scale120+60)/120)
	}
	return n * f.Scale
}

type Kind uint8

const (
	Motion Kind = iota
	Press
	Release
	Scroll
	Leave
	Blur
	Key
	Paste
	Drop
	RightPress
	RightRelease
	MiddlePress
	MiddleRelease
	Modifiers
	KeyRelease
	BackPress
	ForwardPress
	Preedit
	Commit
)

type Event struct {
	Start, Length        int
	Code                 uint32
	Pen                  backend.PenState
	WithPen              bool
	Kind                 Kind
	X, Y                 float32
	Sym                  uint32
	Rune                 rune
	Shift, Ctrl, Repeat  bool
	Alt, Super, WithMods bool
	Horizontal           float32
	Lines                float32
	Target, Text         string
	Serial, Time         uint32 // pointer button serial and milliseconds
}

// Values from wp_cursor_shape_device_v1.shape.
type Cursor uint32

const (
	Hidden           Cursor = ^Cursor(0) // private sentinel, never sent as a shape
	Default          Cursor = 1
	Pointer          Cursor = 4
	Text             Cursor = 9
	ResizeHorizontal Cursor = 26
)

type State struct {
	Maximized, Fullscreen, Focused bool
}

type Edge uint32

const (
	Top    Edge = 1
	Bottom Edge = 2
	Left   Edge = 4
	Right  Edge = 8
)

func (e Edge) Cursor() Cursor {
	switch e {
	case Top, Bottom:
		return 27
	case Left, Right:
		return ResizeHorizontal
	case Top | Right, Bottom | Left:
		return 28
	case Top | Left, Bottom | Right:
		return 29
	}
	return Default
}
