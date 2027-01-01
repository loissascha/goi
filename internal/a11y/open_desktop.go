//go:build (windows || (darwin && !ios)) && !sdl3

package a11y

func Open(request func(string, string) bool) Bridge { return &Desktop{Request: request} }
