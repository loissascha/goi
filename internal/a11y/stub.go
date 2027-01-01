//go:build (!linux && !js && (!ios || !cgo || sdl3) && ((!windows && !darwin) || ios || sdl3)) || (android && (!cgo || sdl3))

package a11y

func Open(func(id, action string) bool) Bridge { return nil }
