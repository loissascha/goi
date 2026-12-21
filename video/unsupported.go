//go:build !android || !cgo || gogpu || sdl3

package video

import "github.com/loissascha/goi"

const supported = false

func (*Player) present(*goi.Renderer, goi.Rect, float32) {}
