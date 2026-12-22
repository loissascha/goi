//go:build (js || (darwin && !ios)) && !sdl3

package video

import (
	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/backend"
)

func presentSurface(_ *Player, _ *goi.UI, r *goi.Renderer, c backend.Video) backend.VideoState {
	return r.PresentVideo(c)
}
