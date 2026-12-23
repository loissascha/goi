//go:build !ios

package icons

import (
	"image"
	"mime"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/loissascha/goi"
)

func init() { native = macIcon }

var appKit = sync.OnceValue(func() bool {
	_, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	return err == nil
})

func send(o objc.ID, name string, args ...any) objc.ID {
	return o.Send(objc.RegisterName(name), args...)
}
func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }
func str(value string) objc.ID  { return send(class("NSString"), "stringWithUTF8String:", value) }

// Use a private, thread-local offscreen context. No window/view operations
// and no wait on the AppKit event loop from a resolver worker.
func macIcon(q Request) *goi.Icon {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if !appKit() {
		return nil
	}
	pool := send(class("NSAutoreleasePool"), "new")
	defer send(pool, "drain")
	ws := send(class("NSWorkspace"), "sharedWorkspace")
	var src objc.ID
	switch {
	case q.App != "":
		url := send(ws, "URLForApplicationWithBundleIdentifier:", str(q.App))
		if url != 0 {
			src = send(ws, "iconForFile:", send(url, "path"))
		}
	case q.Path != "":
		src = send(ws, "iconForFile:", str(q.Path))
	case q.MIME != "":
		if ext, _ := mime.ExtensionsByType(q.MIME); len(ext) > 0 {
			src = send(ws, "iconForFileType:", str(strings.TrimPrefix(ext[0], ".")))
		}
	}
	symbol := src == 0
	if symbol {
		name := catalog[q.Name].symbol
		const selector = "imageWithSystemSymbolName:accessibilityDescription:"
		if name == "" || !objc.Send[bool](class("NSImage"), objc.RegisterName("respondsToSelector:"), objc.RegisterName(selector)) {
			return nil
		}
		src = send(class("NSImage"), selector, str(name), 0)
	}
	if src == 0 {
		return nil
	}
	n := q.Size
	rep := send(send(class("NSBitmapImageRep"), "alloc"), "initWithBitmapDataPlanes:pixelsWide:pixelsHigh:bitsPerSample:samplesPerPixel:hasAlpha:isPlanar:colorSpaceName:bytesPerRow:bitsPerPixel:",
		0, n, n, 8, 4, true, false, str("NSDeviceRGBColorSpace"), 4*n, 32)
	if rep == 0 {
		return nil
	}
	defer send(rep, "release")
	ptr := objc.Send[*byte](rep, objc.RegisterName("bitmapData"))
	ctx := send(class("NSGraphicsContext"), "graphicsContextWithBitmapImageRep:", rep)
	if ptr == nil || ctx == 0 {
		return nil
	}
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	data := unsafe.Slice(ptr, len(img.Pix))
	clear(data)
	g := class("NSGraphicsContext")
	send(g, "saveGraphicsState")
	defer send(g, "restoreGraphicsState")
	send(g, "setCurrentContext:", ctx)
	type point struct{ X, Y float64 }
	type rect struct{ X, Y, W, H float64 }
	size := objc.Send[point](src, objc.RegisterName("size"))
	if size.X <= 0 || size.Y <= 0 {
		return nil
	}
	k := float64(n) / max(size.X, size.Y)
	w, h := size.X*k, size.Y*k
	send(src, "drawInRect:", rect{(float64(n) - w) / 2, (float64(n) - h) / 2, w, h})
	copy(img.Pix, data)
	icon, _ := goi.NewImageIcon(img)
	if symbol {
		return icon.Symbolic()
	}
	return icon
}
