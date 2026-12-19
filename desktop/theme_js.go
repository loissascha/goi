package desktop

import "syscall/js"

// PrefersDark reads the browser preference at window creation.
func PrefersDark() bool {
	g := js.Global()
	return !g.Get("matchMedia").Truthy() || g.Call("matchMedia", "(prefers-color-scheme: dark)").Get("matches").Bool()
}
