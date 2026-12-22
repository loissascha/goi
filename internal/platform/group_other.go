//go:build !darwin || ios || sdl3

package platform

// Backends with independent window threads need no main-thread event pump.
type Group struct{}

func (*Group) Wait(done <-chan struct{}) { <-done }
