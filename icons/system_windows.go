package icons

import (
	"image"
	"mime"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/loissascha/goi"
	"golang.org/x/sys/windows"
)

var (
	shell        = windows.NewLazySystemDLL("shell32.dll")
	user         = windows.NewLazySystemDLL("user32.dll")
	gdi          = windows.NewLazySystemDLL("gdi32.dll")
	getStock     = shell.NewProc("SHGetStockIconInfo")
	getFile      = shell.NewProc("SHGetFileInfoW")
	getList      = shell.NewProc("SHGetImageList")
	drawIcon     = user.NewProc("DrawIconEx")
	destroyIcon  = user.NewProc("DestroyIcon")
	drawText     = user.NewProc("DrawTextW")
	createDC     = gdi.NewProc("CreateCompatibleDC")
	deleteDC     = gdi.NewProc("DeleteDC")
	createBitmap = gdi.NewProc("CreateDIBSection")
	createFont   = gdi.NewProc("CreateFontW")
	selectObject = gdi.NewProc("SelectObject")
	deleteObject = gdi.NewProc("DeleteObject")
	getGlyph     = gdi.NewProc("GetGlyphIndicesW")
	setTextColor = gdi.NewProc("SetTextColor")
	setBkMode    = gdi.NewProc("SetBkMode")
	flush        = gdi.NewProc("GdiFlush")
)

func init() { native = windowsIcon }

var stocks = map[Name]uintptr{File: 0, Application: 2, Folder: 3, FolderOpen: 4, Drive: 8, Network: 17, Server: 15, Trash: 31, Print: 16, Info: 79}

func shellIcon(q Request) uintptr {
	flags := uintptr(0x100) // SHGFI_ICON / SHGSI_ICON
	if q.Size <= 16 {
		flags |= 1
	}
	var handle uintptr
	var index int32
	path := q.Path
	if q.App != "" {
		path = q.App
	}
	if path == "" && q.MIME != "" {
		if ext, _ := mime.ExtensionsByType(q.MIME); len(ext) > 0 {
			path = "file" + ext[0]
			flags |= 0x10
		} // USEFILEATTRIBUTES
	}
	if path != "" {
		p, err := windows.UTF16PtrFromString(path)
		if err != nil {
			return 0
		}
		var info struct {
			Icon       uintptr
			Index      int32
			Attributes uint32
			Display    [260]uint16
			Type       [80]uint16
		}
		ok, _, _ := getFile.Call(uintptr(unsafe.Pointer(p)), 0x80, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), flags|0x4000)
		if ok == 0 {
			return 0
		}
		handle, index = info.Icon, info.Index
	} else if stock, ok := stocks[q.Name]; ok {
		var info struct {
			Size            uint32
			Icon            uintptr
			Index, Resource int32
			Path            [260]uint16
		}
		info.Size = uint32(unsafe.Sizeof(info))
		hr, _, _ := getStock.Call(stock, flags|0x4000, uintptr(unsafe.Pointer(&info)))
		if int32(hr) < 0 {
			return 0
		}
		handle, index = info.Icon, info.Index
	} else {
		return 0
	}
	if q.Size > 32 && index >= 0 {
		// IImageList::GetIcon returns an owned HICON, never a thumbnail.
		iid := windows.GUID{Data1: 0x46eb5926, Data2: 0x582e, Data3: 0x4017, Data4: [8]byte{0x9f, 0xdf, 0xe8, 0x99, 0x8d, 0xaa, 0x09, 0x50}}
		var obj *struct{ vt *[11]uintptr }
		size := uintptr(2)
		if q.Size > 48 {
			size = 4
		}
		hr, _, _ := getList.Call(size, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&obj)))
		if int32(hr) >= 0 && obj != nil {
			var large uintptr
			syscall.SyscallN(obj.vt[10], uintptr(unsafe.Pointer(obj)), uintptr(index), 1, uintptr(unsafe.Pointer(&large)))
			syscall.SyscallN(obj.vt[2], uintptr(unsafe.Pointer(obj)))
			if large != 0 {
				if handle != 0 {
					destroyIcon.Call(handle)
				}
				handle = large
			}
		}
	}
	return handle
}

func windowsIcon(q Request) *goi.Icon {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil || err == windows.Errno(1) {
		defer windows.CoUninitialize()
	}
	h := shellIcon(q)
	if h != 0 {
		defer destroyIcon.Call(h)
	}
	glyph := catalog[q.Name].fluent
	if h == 0 && glyph == 0 {
		return nil
	}
	dc, _, _ := createDC.Call(0)
	if dc == 0 {
		return nil
	}
	defer deleteDC.Call(dc)
	n := uintptr(q.Size)
	header := [10]uint32{40, uint32(n), uint32(-n), 32<<16 | 1}
	var ptr *byte
	bm, _, _ := createBitmap.Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&ptr)), 0, 0)
	if bm == 0 {
		return nil
	}
	defer deleteObject.Call(bm)
	old, _, _ := selectObject.Call(dc, bm)
	defer selectObject.Call(dc, old)
	pixels := unsafe.Slice(ptr, 4*q.Size*q.Size)
	clear(pixels)
	img := image.NewRGBA(image.Rect(0, 0, q.Size, q.Size))
	if h != 0 {
		ok, _, _ := drawIcon.Call(dc, 0, 0, h, n, n, 0, 0, 3)
		if ok == 0 {
			return nil
		}
		flush.Call()
		var alpha byte
		for i := 0; i < len(pixels); i += 4 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = pixels[i+2], pixels[i+1], pixels[i], pixels[i+3]
			alpha |= pixels[i+3]
		}
		if alpha == 0 {
			// Legacy mask icons have no alpha. Compare against a white matte.
			for i := range pixels {
				pixels[i] = 255
			}
			drawIcon.Call(dc, 0, 0, h, n, n, 0, 0, 3)
			flush.Call()
			for i := 0; i < len(pixels); i += 4 {
				if pixels[i] == img.Pix[i+2] {
					img.Pix[i+3] = 255
				}
			}
		}
	} else {
		if !drawSymbol(dc, uint16(glyph), n) {
			return nil
		}
		flush.Call()
		for i := 0; i < len(pixels); i += 4 {
			img.Pix[i+3] = pixels[i]
		}
	}
	i, _ := goi.NewImageIcon(img)
	if h == 0 {
		return i.Symbolic()
	}
	return i
}

func drawSymbol(dc uintptr, ch uint16, n uintptr) bool {
	for _, family := range []string{"Segoe Fluent Icons", "Segoe MDL2 Assets"} {
		name, _ := windows.UTF16PtrFromString(family)
		font, _, _ := createFont.Call(-n, 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(name)))
		if font == 0 {
			continue
		}
		old, _, _ := selectObject.Call(dc, font)
		var index uint16
		num, _, _ := getGlyph.Call(dc, uintptr(unsafe.Pointer(&ch)), 1, uintptr(unsafe.Pointer(&index)), 1)
		ok := false
		if num == 1 && index != 0xffff {
			setBkMode.Call(dc, 1)
			setTextColor.Call(dc, 0xffffff)
			box := [4]int32{0, 0, int32(n), int32(n)}
			drawn, _, _ := drawText.Call(dc, uintptr(unsafe.Pointer(&ch)), 1, uintptr(unsafe.Pointer(&box)), 0x25)
			ok = drawn != 0
		}
		selectObject.Call(dc, old)
		deleteObject.Call(font)
		if ok {
			return true
		}
	}
	return false
}
