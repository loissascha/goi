//go:build !darwin || !goicocoa || sdl3

package goi

func (a *App) startLoop() (wait, stop func(), err error) {
	return func() { <-a.wake }, func() {}, nil
}
