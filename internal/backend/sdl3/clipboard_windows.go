//go:build sdl3

package sdl3

import "golang.org/x/sys/windows"

func clipboardSymbols(path string) (uintptr, uintptr, func()) {
	h, err := windows.LoadLibrary(path)
	if err != nil {
		return 0, 0, func() {}
	}
	get, _ := windows.GetProcAddress(h, "SDL_GetClipboardData")
	free, _ := windows.GetProcAddress(h, "SDL_free")
	return get, free, func() { windows.FreeLibrary(h) }
}
