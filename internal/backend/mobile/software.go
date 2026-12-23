//go:build !sdl3 && (!android || !cgo)

package mobile

import "errors"

func openGPU() (graphicsDevice, error) {
	return nil, errors.New("goi mobile: GLES requires Android with cgo")
}
