//go:build !sdl3

package platform

import (
	"fmt"
	"time"

	"github.com/loissascha/goi/desktop"
	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/titlebar"
)

type Cursor uint8

const (
	Default Cursor = iota
	Pointer
	Text
	ResizeHorizontal
)

type Target struct {
	Box    titlebar.Rect
	Cursor Cursor
}

// Window is valid for one synchronous Run. Draw receives framebuffer pixels
// separately from logical dimensions, which may have fractional scaling.
type Window struct {
	backend.Config
	App                         *App
	AppID                       string
	FrameInterval, IdleInterval time.Duration
	OnDemand                    bool
	OnDrop                      func([]string)
	OnDropDocuments             func([]desktop.Document)
	ClientDecorations           bool
	Bar                         *titlebar.Bar
	BarHeight                   int
	Graphics                    *Graphics
	Frame                       *render.Frame
	Draw                        func(pixelWidth, pixelHeight int, width, height, scale float32) (closed bool, err error)
	Close                       func()

	// Platforms with client decorations also manage cursor and editor state.
	PaintBar        func(top int) error
	DecorationState func(parent string, client bool)
	Captured        func() bool
	Editor          func() (editing, selected bool)
	PasteTarget     func() string
	Cursor          func() Cursor
	Target          func(int) (Target, bool)
}

func (o *Window) checkRenderer(accelerated string) error {
	switch o.Renderer {
	case "", "auto", "software", accelerated:
		return nil
	}
	return fmt.Errorf("goi: %s supports auto, software or %s, got %q", Backend, accelerated, o.Renderer)
}

// Call after checkRenderer. Only device creation may fall back: retrying
// a window after drawing could repeat application callbacks.
func openDesktopGPU[T any](o *Window, open func() (*T, error)) (*T, error) {
	if o.Renderer == "" || o.Renderer == "software" {
		return nil, nil
	}
	gpu, err := open()
	if err != nil {
		if o.Renderer == "auto" {
			return nil, nil
		}
		return nil, err
	}
	o.Frame.LinearImages = true
	return gpu, nil
}
