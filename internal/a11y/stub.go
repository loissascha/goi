//go:build (!linux && !js) || android

package a11y

func Open(func(id, action string) bool) Bridge { return nil }
