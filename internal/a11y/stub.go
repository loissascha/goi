//go:build !linux || android

package a11y

func Open(func(id, action string) bool) Bridge { return nil }
