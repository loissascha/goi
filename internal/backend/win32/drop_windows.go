//go:build goiwin32 && !gogpu && !sdl3

package win32

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell      = windows.NewLazySystemDLL("shell32.dll")
	dragAccept = shell.NewProc("DragAcceptFiles")
	dragQuery  = shell.NewProc("DragQueryFileW")
	dragFinish = shell.NewProc("DragFinish")
)

func (w *Window) drop(h uintptr) {
	defer dragFinish.Call(h)
	n, _, _ := dragQuery.Call(h, 0xffffffff, 0, 0)
	var paths []string
	for i := range n {
		size, _, _ := dragQuery.Call(h, i, 0, 0)
		if size == 0 || size > 32768 {
			continue
		}
		buf := make([]uint16, size+1)
		if got, _, _ := dragQuery.Call(h, i, uintptr(unsafe.Pointer(&buf[0])), size+1); got == size {
			paths = append(paths, windows.UTF16ToString(buf))
		}
	}
	if len(paths) > 0 {
		w.drops = append(w.drops, paths)
		w.active = true
	}
}
