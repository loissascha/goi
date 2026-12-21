//go:build (js || android || (windows && amd64) || (darwin && !ios)) && !gogpu && !sdl3

package goi

import "image"

// ClipPixels returns the current canvas clip in framebuffer pixels.
func (r *Renderer) ClipPixels() image.Rectangle { return r.commands.Clip }

// ClearVideo reveals the native video layer below subsequent Goi drawing.
func (r *Renderer) ClearVideo(box image.Rectangle) { r.commands.ClearVideo(box) }
