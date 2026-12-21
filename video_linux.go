//go:build !android && !sdl3 && !gogpu

package goi

import "github.com/loissascha/goi/internal/render"

// VideoFrame lends an opaque picture to the renderer until the next layout.
func (r *Renderer) VideoFrame(v render.VideoFrame) {
	r.commands.Frame.Video = v
}

// VideoAvailable reports whether a window owns this frame's video layer.
func (r *Renderer) VideoAvailable() bool { return !r.headless && !r.commands.Frame.Bounds.Empty() }
