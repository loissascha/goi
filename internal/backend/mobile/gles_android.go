//go:build cgo && !sdl3

package mobile

import "github.com/loissascha/goi/internal/render/gles"

const gpuAPI = "gles"

func openGPU() (graphicsDevice, error) {
	d, err := gles.Open()
	if err != nil {
		return nil, err
	}
	return bitmapGPU{d}, nil
}
