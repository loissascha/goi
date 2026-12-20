//go:build !ios && gogpu && !sdl3

package camera

import (
	"unsafe"

	"github.com/go-webgpu/goffi/ffi"
	"github.com/go-webgpu/goffi/types"
)

// GoGPU uses goffi instead of purego. All calls use integer/pointer registers
// only, including objc_msgSend. Prepare one signature per argument count.
var symbols = map[string]unsafe.Pointer{}
var signatures [5]types.CallInterface

func loadSymbols(path string, names ...string) error {
	if len(symbols) == 0 {
		var args []*types.TypeDescriptor
		for i := range signatures {
			if err := ffi.PrepareCallInterface(&signatures[i], types.DefaultCall, types.UInt64TypeDescriptor, args); err != nil {
				return err
			}
			args = append(args, types.UInt64TypeDescriptor)
		}
	}
	lib, err := ffi.LoadLibrary(path)
	if err != nil {
		return err
	}
	for _, name := range names {
		addr, err := ffi.GetSymbol(lib, name)
		if err != nil {
			return err
		}
		symbols[name] = addr
	}
	return nil
}

func constant(name string) uintptr { return *(*uintptr)(symbols[name]) }
func frameCallback() uintptr       { return ffi.NewCallback(macFrame) }

//go:uintptrescapes
func native(name string, args ...uintptr) uintptr {
	var out uintptr
	var ptrs [4]unsafe.Pointer
	for i := range args {
		ptrs[i] = unsafe.Pointer(&args[i])
	}
	if _, err := ffi.CallFunction(&signatures[len(args)], symbols[name], unsafe.Pointer(&out), ptrs[:len(args)]); err != nil {
		return 0
	}
	return out
}
