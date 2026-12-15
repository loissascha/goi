//go:build !darwin || !goicocoa || sdl3

package platform

func (a *App) StartLoop() (wait, stop func(), err error) {
	return func() { <-a.Wake }, func() {}, nil
}
