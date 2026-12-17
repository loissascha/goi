//go:build !sdl3 && (gogpu || (!linux && !darwin) || android || ios)

package titlebar

// GoGPU uses system decorations and needs no gesture state.
type titleBarInput struct{}
