//go:build amd64 && !sdl3

package webview

import (
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Exercise the x64 ABI without requiring an installed browser or a window.
// Index the mock by SDK slot, independently of the Go field offsets.
func TestEdgeCalls(t *testing.T) {
	var methods [49]uintptr
	v := (*edgeView)(unsafe.Pointer(&struct{ table *[49]uintptr }{&methods}))
	var script string
	methods[29] = syscall.NewCallback(func(this *edgeView, text *uint16, handler uintptr) uintptr {
		if this != v || handler != 0 {
			return 0x80070057
		}
		script = windows.UTF16PtrToString(text)
		return 0
	})
	methods[38] = syscall.NewCallback(func(this *edgeView, result *int32) uintptr {
		*result = 1
		return 0
	})
	methods[31] = syscall.NewCallback(func(this *edgeView) uintptr { return 0x80004005 })
	if err := v.sendText(v.methods.executeScript, "title='λ'"); err != nil || script != "title='λ'" {
		t.Fatal(script, err)
	}
	if !v.flag(v.methods.canBack) {
		t.Fatal("missing history")
	}
	if err := v.action(v.methods.reload); err != syscall.Errno(0x80004005) {
		t.Fatal(err)
	}
}

func BenchmarkEdgeHistory(b *testing.B) {
	var methods [49]uintptr
	v := (*edgeView)(unsafe.Pointer(&struct{ table *[49]uintptr }{&methods}))
	methods[38] = syscall.NewCallback(func(this *edgeView, result *int32) uintptr {
		*result = 1
		return 0
	})
	for b.Loop() {
		v.flag(v.methods.canBack)
	}
}
