//go:build !sdl3

package software

import (
	"image"

	"github.com/loissascha/goi/internal/render"
)

func Redraw(r *render.Frame, h *render.History) image.Rectangle {
	region := h.Damage(r)
	rasterizeRegion(r, region)
	h.Save(r)
	return region
}
