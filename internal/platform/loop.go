//go:build (!darwin && !windows) || ios || sdl3

package platform

func (a *App) StartLoop() (wait, stop func(), err error) {
	return func() { <-a.Wake }, func() {}, nil
}
