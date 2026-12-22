//go:build !sdl3 && ((!linux && !darwin && !windows) || android || ios)

package titlebar

// Platforms without client decorations need no gesture state.
type titleBarInput struct{}
