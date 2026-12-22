//go:build (!linux && !js && (!ios || !cgo || sdl3 || gogpu)) || android

package a11y

func Open(func(id, action string) bool) Bridge { return nil }
