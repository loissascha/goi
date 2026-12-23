//go:build cgo && !sdl3

package mobile

import "github.com/loissascha/goi/internal/render/gles"

func openGPU() (graphicsDevice, error) {
	return gles.Open()
}
