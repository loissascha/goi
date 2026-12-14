//go:build goicocoa && !sdl3

package goi

import "github.com/loissascha/goi/internal/cocoa"

type titleBarInput struct {
	consumed bool
}

// Keep option heights in content points. AppKit's full-size content view
// includes the bar, so it needs extra room in both startup and size limits.
func (b *titleBar) configure(opts *cocoa.Options, height int, zoom float32, state WindowState) {
	opts.Height += height
	opts.MinHeight = max(1, opts.MinHeight) + height
	if opts.MaxHeight > 0 {
		opts.MaxHeight += height
	}
	b.layout(float32(opts.Width)/zoom, float32(height)/zoom, state)
	opts.DragArea = func(x, y float32) bool {
		return y < float32(height) && b.buttonAt(x/zoom, y/zoom) == 0
	}
}

// Consume a button's entire gesture even if the pointer leaves the bar.
// The reverse is also important: content drags retain their capture.
func (b *titleBar) input(e cocoa.Event, s *windowState, zoom float32) (handled, closed bool, err error) {
	if b.bounds.H == 0 {
		return false, false, nil
	}
	switch e.Kind {
	case cocoa.Down, cocoa.Up, cocoa.Move, cocoa.Drag, cocoa.Scroll:
	default:
		return false, false, nil
	}
	b.x, b.y = e.X/zoom, e.Y/zoom
	b.inside = contains(b.bounds, b.x, b.y) && s.capture == ""
	if !b.inside && !b.consumed {
		return false, false, nil
	}
	s.x, s.y = -1, -1
	switch e.Kind {
	case cocoa.Down:
		b.consumed = true
		b.pressed = b.hit()
	case cocoa.Up:
		pressed := b.pressed
		b.consumed, b.pressed = false, 0
		if pressed != 0 && pressed == b.hit() {
			switch pressed {
			case CloseButton:
				return true, true, nil
			case MinimizeButton:
				return true, false, s.driver.minimize()
			case MaximizeButton:
				if s.window.Maximized {
					return true, false, s.driver.restore()
				}
				return true, false, s.driver.maximize()
			}
		}
	}
	return true, false, nil
}
