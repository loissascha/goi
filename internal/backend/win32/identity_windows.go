//go:build goiwin32 && !gogpu && !sdl3

package win32

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Scope PKEY_AppUserModel_ID to this HWND. Setting a process-wide ID would
// also regroup unrelated or subsequently reopened windows.
func setIdentity(h uintptr, id string) (func(), error) {
	if id == "" {
		return func() {}, nil
	}
	value, err := windows.UTF16PtrFromString(id)
	if err != nil {
		return nil, err
	}
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(1) {
		return nil, err
	}
	iid, _ := windows.GUIDFromString("{886D8EEB-8CF2-4446-8D02-CDBA1DBDCF99}")
	var store *struct{ methods *[8]uintptr }
	hr, _, _ := shell.NewProc("SHGetPropertyStoreForWindow").Call(h, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&store)))
	if int32(hr) < 0 {
		windows.CoUninitialize()
		return nil, fmt.Errorf("SHGetPropertyStoreForWindow: %#x", uint32(hr))
	}
	guid, _ := windows.GUIDFromString("{9F4C2855-9F79-4B39-A8D0-E1D42DE1D5F3}")
	key := struct {
		fmtid windows.GUID
		pid   uint32
	}{guid, 5}
	variant := struct {
		kind     uint16
		reserved [3]uint16
		str      *uint16
		extra    uintptr
	}{kind: 31, str: value} // VT_LPWSTR
	set := func() uintptr {
		hr, _, _ := syscall.SyscallN(store.methods[6], uintptr(unsafe.Pointer(store)), uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&variant)))
		runtime.KeepAlive(variant.str)
		return hr
	}
	release := func() {
		syscall.SyscallN(store.methods[2], uintptr(unsafe.Pointer(store)))
		windows.CoUninitialize()
	}
	if hr := set(); int32(hr) < 0 {
		release()
		return nil, fmt.Errorf("set AppUserModelID: %#x", uint32(hr))
	}
	return func() {
		variant.kind, variant.str = 0, nil // VT_EMPTY before DestroyWindow
		set()
		release()
	}, nil
}
