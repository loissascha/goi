package goi

import "syscall/js"

func prefersTouch() bool {
	g := js.Global()
	return g.Get("matchMedia").Truthy() && g.Call("matchMedia", "(pointer: coarse)").Get("matches").Bool()
}
