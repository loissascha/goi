//go:build !ios && (sdl3 || !gogpu)

package camera

import "github.com/ebitengine/purego"

var symbols = map[string]uintptr{}

func loadSymbols(path string, names ...string) error {
	lib, err := purego.Dlopen(path, purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return err
	}
	for _, name := range names {
		addr, err := purego.Dlsym(lib, name)
		if err != nil {
			return err
		}
		symbols[name] = addr
	}
	return nil
}

func constant(name string) uintptr { return *(*uintptr)(nativePointer(symbols[name])) }
func frameCallback() uintptr       { return purego.NewCallback(macFrame) }

//go:uintptrescapes
func native(name string, args ...uintptr) uintptr {
	r, _, _ := purego.SyscallN(symbols[name], args...)
	return r
}
