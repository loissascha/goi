//go:build !ios && !sdl3 && !gogpu

package titlebar

import (
	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/backend/cocoa"
)

type titleBarInput struct {
	consumed bool
}

// Keep option heights in content points. AppKit's full-size content view
// includes the bar, so it needs extra room in both startup and size limits.
func (b *Bar) Configure(opts *cocoa.Options, height int, zoom float32, resizable, maximized bool) {
	opts.Height += height
	opts.MinHeight = max(1, opts.MinHeight) + height
	if opts.MaxHeight > 0 {
		opts.MaxHeight += height
	}
	b.Layout(float32(opts.Width)/zoom, float32(height)/zoom, resizable, maximized)
	opts.DragArea = func(x, y float32) bool {
		return y < float32(height) && b.buttonAt(x/zoom, y/zoom) == 0
	}
}

// Consume a button's entire gesture even if the pointer leaves the bar.
// The reverse is also important: content drags retain their capture.
func (b *Bar) Input(e cocoa.Event, driver backend.Driver, captured bool, zoom float32) (handled, closed bool, err error) {
	if b.Bounds.H == 0 {
		return false, false, nil
	}
	switch e.Kind {
	case cocoa.Down, cocoa.Up, cocoa.Move, cocoa.Drag, cocoa.Scroll:
	default:
		return false, false, nil
	}
	b.x, b.y = e.X/zoom, e.Y/zoom
	b.inside = contains(b.Bounds, b.x, b.y) && !captured
	if !b.inside && !b.consumed {
		return false, false, nil
	}

	switch e.Kind {
	case cocoa.Down:
		b.consumed = true
		b.Pressed = b.Hit()
	case cocoa.Up:
		pressed := b.Pressed
		b.consumed, b.Pressed = false, 0
		if pressed != 0 && pressed == b.Hit() {
			switch pressed {
			case CloseButton:
				return true, true, nil
			case MinimizeButton:
				return true, false, driver.Minimize()
			case MaximizeButton:
				if b.maximized {
					return true, false, driver.Restore()
				}
				return true, false, driver.Maximize()
			}
		}
	}
	return true, false, nil
}

func (b *Bar) Leave(blur bool) {
	b.inside = false
	if blur {
		b.consumed, b.Pressed = false, 0
	}
}
