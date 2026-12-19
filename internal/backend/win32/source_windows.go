//go:build !sdl3 && !gogpu

package win32

import (
	"path/filepath"
	"syscall"
	"unsafe"

	"github.com/loissascha/goi/internal/fileuri"
	"golang.org/x/sys/windows"
)

type dragObject struct{ methods *[4]uintptr }

func (o *dragObject) release() { syscall.SyscallN(o.methods[2], uintptr(unsafe.Pointer(o))) }

// Let the shell provide IDataObject and IDropSource. SHDoDragDrop pumps
// messages on this window's STA until the drop or cancellation.
func (w *Window) dragFiles(data []byte) bool {
	if !w.captured || !pressed(1) {
		return false
	}
	ole := windows.NewLazySystemDLL("ole32.dll")
	hr, _, _ := ole.NewProc("OleInitialize").Call(0)
	if int32(hr) < 0 {
		return false
	}
	defer ole.NewProc("OleUninitialize").Call()
	parse := shell.NewProc("SHParseDisplayName")
	var ids []unsafe.Pointer
	defer func() {
		for _, p := range ids {
			windows.CoTaskMemFree(p)
		}
	}()
	for _, p := range fileuri.List(string(data)) {
		if len(p) < 4 || p[2] != ':' || p[3] != '/' {
			return false
		}
		name, err := windows.UTF16PtrFromString(filepath.FromSlash(p[1:]))
		if err != nil {
			return false
		}
		var id unsafe.Pointer
		hr, _, _ = parse.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&id)), 0, 0)
		if int32(hr) < 0 || id == nil {
			return false
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return false
	}
	var array, obj *dragObject
	hr, _, _ = shell.NewProc("SHCreateShellItemArrayFromIDLists").Call(uintptr(len(ids)), uintptr(unsafe.Pointer(&ids[0])), uintptr(unsafe.Pointer(&array)))
	if int32(hr) < 0 || array == nil {
		return false
	}
	defer array.release()
	handler, _ := windows.GUIDFromString("{B8C0BD9F-ED24-455C-83E6-D5390C4FE8C4}") // BHID_DataObject
	iid, _ := windows.GUIDFromString("{0000010E-0000-0000-C000-000000000046}")
	hr, _, _ = syscall.SyscallN(array.methods[3], uintptr(unsafe.Pointer(array)), 0, uintptr(unsafe.Pointer(&handler)), uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&obj)))
	if int32(hr) < 0 || obj == nil {
		return false
	}
	defer obj.release()
	w.captured, w.contentDrag = false, false
	releaseCapture.Call()
	var effect uint32
	hr, _, _ = shell.NewProc("SHDoDragDrop").Call(w.hwnd, uintptr(unsafe.Pointer(obj)), 0, 1, uintptr(unsafe.Pointer(&effect)))
	return int32(hr) >= 0
}
