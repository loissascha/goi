//go:build darwin && !ios && (sdl3 || goicocoa)

package sound

import (
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func loadAVFoundation() error {
	_, err := purego.Dlopen(avFoundation, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	return err
}

func class(name string) uintptr { return uintptr(objc.GetClass(name)) }

func send(id uintptr, name string, args ...uintptr) uintptr {
	values := make([]any, len(args))
	for i, a := range args {
		values[i] = a
	}
	return uintptr(objc.ID(id).Send(objc.RegisterName(name), values...))
}

func setVolume(id uintptr, v float32) {
	objc.ID(id).Send(objc.RegisterName("setVolume:"), v)
}
