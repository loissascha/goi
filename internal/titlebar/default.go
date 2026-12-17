//go:build !sdl3 && !goiwayland && !(linux && goix11) && !(darwin && goicocoa)

package titlebar

// GoGPU uses system decorations and needs no gesture state.
type titleBarInput struct{}
