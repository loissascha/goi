//go:build cgo && !gogpu && !sdl3

package desktop

/*
#include <stdlib.h>
int GoiClipboard(const void *src, int length, void **out, int limit);
*/
import "C"

import (
	"context"
	"unsafe"

	"github.com/loissascha/goi/internal/iosui"
)

func init() { nativeClipboard = iosClipboard }

func iosClipboard(ctx context.Context, mime string, write bool, data []byte) ([]byte, error) {
	if mime != "text/plain;charset=utf-8" {
		return nil, ErrUnsupported
	}
	length := C.int(-1)
	if write {
		length = C.int(len(data))
	}
	var result []byte
	err := iosui.Do(ctx, func() error {
		var out unsafe.Pointer
		n := C.GoiClipboard(unsafe.Pointer(unsafe.SliceData(data)), length, &out, clipboardLimit)
		defer C.free(out)
		switch {
		case n == -2:
			return ErrClipboardFormat
		case n < 0:
			return ErrUnavailable
		case n > 0:
			result = C.GoBytes(out, n)
		}
		return nil
	})
	return result, err
}
