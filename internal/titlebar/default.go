//go:build !sdl3 && (gogpu || (!linux && !darwin && (!windows || !goiwin32)) || android || ios)

package titlebar

// GoGPU uses system decorations and needs no gesture state.
type titleBarInput struct{}
