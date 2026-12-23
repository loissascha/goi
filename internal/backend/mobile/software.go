//go:build !sdl3 && ((!android && !ios) || !cgo)

package mobile

import "errors"

const gpuAPI = "gles"

func openGPU() (graphicsDevice, error) {
	return nil, errors.New("goi mobile: GLES requires Android with cgo")
}
