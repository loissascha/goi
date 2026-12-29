//go:build sdl3 || !(darwin || linux || js || (windows && amd64))

package webview

import "github.com/loissascha/goi"

type driver interface{}

func (v *View) layout(u *goi.UI, height float32) {
	if v.state.Err != ErrUnsupported {
		u.RequestRedraw()
	}
	v.state = State{Err: ErrUnsupported}
}
