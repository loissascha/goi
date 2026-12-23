//go:build cgo && !sdl3

package icons

/*
#cgo LDFLAGS: -framework UIKit -framework Foundation
#include <stdlib.h>
int goiSystemSymbol(const char *name,int size,void *dst);
*/
import "C"

import (
	"github.com/loissascha/goi"
	"image"
	"unsafe"
)

func init() {
	native = func(q Request) *goi.Icon {
		name := catalog[q.Name].symbol
		if name == "" {
			return nil
		}
		c := C.CString(name)
		defer C.free(unsafe.Pointer(c))
		img := image.NewRGBA(image.Rect(0, 0, q.Size, q.Size))
		if C.goiSystemSymbol(c, C.int(q.Size), unsafe.Pointer(&img.Pix[0])) == 0 {
			return nil
		}
		i, _ := goi.NewImageIcon(img)
		return i.Symbolic()
	}
}
