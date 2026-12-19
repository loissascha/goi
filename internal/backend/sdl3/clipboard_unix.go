//go:build sdl3 && !windows

package sdl3

import "github.com/ebitengine/purego"

func clipboardSymbols(path string) (uintptr, uintptr, func()) {
	h, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return 0, 0, func() {}
	}
	get, _ := purego.Dlsym(h, "SDL_GetClipboardData")
	free, _ := purego.Dlsym(h, "SDL_free")
	return get, free, func() { purego.Dlclose(h) }
}
