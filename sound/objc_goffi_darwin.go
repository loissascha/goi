//go:build darwin && !ios && !sdl3 && !goicocoa

package sound

// Use the same foreign-call runtime as the default graphics backend. Linking
// both goffi and purego would install two sets of runtime hooks without cgo.
import (
	"runtime"
	"unsafe"

	"github.com/go-webgpu/goffi/ffi"
	"github.com/go-webgpu/goffi/types"
)

var getClass, registerName, msgSend unsafe.Pointer

func loadAVFoundation() error {
	if _, err := ffi.LoadLibrary(avFoundation); err != nil {
		return err
	}
	lib, err := ffi.LoadLibrary("/usr/lib/libobjc.A.dylib")
	if err != nil {
		return err
	}
	for name, dst := range map[string]*unsafe.Pointer{
		"objc_getClass": &getClass, "sel_registerName": &registerName, "objc_msgSend": &msgSend,
	} {
		*dst, err = ffi.GetSymbol(lib, name)
		if err != nil {
			return err
		}
	}
	return nil
}

// All messages here use machine-word arguments except setVolume:'s float.
func call(fn unsafe.Pointer, volume *float32, words ...uintptr) uintptr {
	var cif types.CallInterface
	var result uintptr
	ret := types.PointerTypeDescriptor
	args := make([]unsafe.Pointer, len(words))
	desc := make([]*types.TypeDescriptor, len(words))
	for i := range words {
		args[i] = unsafe.Pointer(&words[i])
		desc[i] = types.PointerTypeDescriptor
	}
	if volume != nil {
		args = append(args, unsafe.Pointer(volume))
		desc = append(desc, types.FloatTypeDescriptor)
		ret = types.VoidTypeDescriptor
	}
	if err := ffi.PrepareCallInterface(&cif, types.DefaultCall, ret, desc); err != nil {
		panic(err)
	}
	if _, err := ffi.CallFunction(&cif, fn, unsafe.Pointer(&result), args); err != nil {
		panic(err)
	}
	return result
}

func lookup(fn unsafe.Pointer, name string) uintptr {
	b := append([]byte(name), 0)
	var pin runtime.Pinner
	pin.Pin(&b[0])
	defer pin.Unpin()
	return call(fn, nil, uintptr(unsafe.Pointer(&b[0])))
}

func class(name string) uintptr { return lookup(getClass, name) }

func send(id uintptr, name string, args ...uintptr) uintptr {
	return call(msgSend, nil, append([]uintptr{id, lookup(registerName, name)}, args...)...)
}

func setVolume(id uintptr, v float32) {
	call(msgSend, &v, id, lookup(registerName, "setVolume:"))
}
