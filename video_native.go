//go:build (js || android || (darwin && !ios)) && !gogpu && !sdl3

package goi

import "image"

// ClipPixels returns the current canvas clip in framebuffer pixels.
func (r *Renderer) ClipPixels() image.Rectangle { return r.commands.Clip }
