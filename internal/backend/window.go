// Package backend defines the window operations and input shared by adapters.
package backend

import "image"

type Driver struct {
	Backend                     string // concrete backend for a runtime-selected window
	Title                       func(string) error
	Minimize, Maximize, Restore func() error
	Fullscreen                  func(bool) error
}

// Config carries shared window options and the UI callbacks for one window.
type Config struct {
	Title, Renderer                  string
	Icon                             image.Image
	Width, Height                    int
	MinWidth, MinHeight              int
	MaxWidth, MaxHeight              int
	FixedSize, Maximized, Fullscreen bool
	Scale                            float32
	Input                            Input
	Open                             func(Driver, func(string) bool)
	Dispatch                         func() bool
	State                            func(maximized, fullscreen, focused bool)
}

// Input delivers logical coordinates and editing commands synchronously.
// The UI owns focus, capture and action queues across updates.
type Input struct {
	LineHeight               float32
	Position                 func() (float32, float32)
	SetPosition              func(x, y float32)
	Motion, ContextClick     func(x, y float32)
	Button                   func(x, y float32, down bool)
	CancelDrag, Blur, Escape func()
	Wheel                    func(float32)
	Tab                      func(reverse bool, height float32)
	Key                      func(Key, bool)
	Text                     func(string)
	Paste                    func(func() (string, error))
	PasteTo                  func(target, text string)
}
