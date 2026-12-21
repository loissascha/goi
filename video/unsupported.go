//go:build (!js && (!windows || !amd64) && (!android || !cgo) && (!darwin || ios)) || gogpu || sdl3

package video

import "github.com/loissascha/goi"

const supported = false

func (*Player) present(*goi.UI, *goi.Renderer, goi.Rect) {}
