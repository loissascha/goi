//go:build !js || !wasm

package goi

import "image"

func browserImage([]byte, image.Config) *image.NRGBA { return nil }
