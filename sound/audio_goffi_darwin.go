//go:build darwin && !ios && !sdl3 && gogpu

package sound

import (
	"unsafe"

	"github.com/go-webgpu/goffi/ffi"
	"github.com/go-webgpu/goffi/types"
)

// Keep purego out of GoGPU builds. All calls use integer or pointer arguments.
func bindAudio() error {
	lib, err := ffi.LoadLibrary(audioToolbox)
	if err != nil {
		return err
	}
	var fn [5]unsafe.Pointer
	var cif [5]types.CallInterface
	ptr := types.PointerTypeDescriptor
	u32 := types.UInt32TypeDescriptor
	signatures := [][]*types.TypeDescriptor{
		{ptr, ptr, ptr, ptr, ptr, u32, ptr}, {ptr, u32, ptr}, {ptr, ptr, u32, ptr}, {ptr, ptr}, {ptr, types.UInt8TypeDescriptor},
	}
	for i, name := range []string{"AudioQueueNewOutput", "AudioQueueAllocateBuffer", "AudioQueueEnqueueBuffer", "AudioQueueStart", "AudioQueueDispose"} {
		if fn[i], err = ffi.GetSymbol(lib, name); err != nil {
			return err
		}
		if err = ffi.PrepareCallInterface(&cif[i], types.DefaultCall, types.SInt32TypeDescriptor, signatures[i]); err != nil {
			return err
		}
	}
	call := func(index int, args ...unsafe.Pointer) int32 {
		var result uintptr
		if _, err := ffi.CallFunction(&cif[index], fn[index], unsafe.Pointer(&result), args); err != nil {
			return -1
		}
		return int32(result)
	}
	create = func(a *audioFormat, b, c, d, e uintptr, f uint32, g *uintptr) int32 {
		return call(0, unsafe.Pointer(&a), unsafe.Pointer(&b), unsafe.Pointer(&c), unsafe.Pointer(&d), unsafe.Pointer(&e), unsafe.Pointer(&f), unsafe.Pointer(&g))
	}
	allocate = func(a uintptr, b uint32, c **audioBuffer) int32 {
		return call(1, unsafe.Pointer(&a), unsafe.Pointer(&b), unsafe.Pointer(&c))
	}
	enqueue = func(a uintptr, b *audioBuffer, c uint32, d uintptr) int32 {
		return call(2, unsafe.Pointer(&a), unsafe.Pointer(&b), unsafe.Pointer(&c), unsafe.Pointer(&d))
	}
	start = func(a, b uintptr) int32 { return call(3, unsafe.Pointer(&a), unsafe.Pointer(&b)) }
	dispose = func(a uintptr, b uint8) int32 { return call(4, unsafe.Pointer(&a), unsafe.Pointer(&b)) }
	callback = ffi.NewCallback(returned)
	return nil
}
