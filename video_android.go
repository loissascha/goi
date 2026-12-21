//go:build !gogpu && !sdl3

package goi

import "image"

// ClipPixels returns the current Android canvas clip in framebuffer pixels.
func (r *Renderer) ClipPixels() image.Rectangle { return r.commands.Clip }
