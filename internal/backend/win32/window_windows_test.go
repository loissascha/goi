//go:build goiwin32 && !gogpu && !sdl3

package win32

import (
	"image"
	"image/color"
	"os"
	"slices"
	"testing"
	"unicode/utf16"
	"unsafe"

	"github.com/loissascha/goi/internal/backend"
	"golang.org/x/sys/windows"
)

func TestCaptureLoss(t *testing.T) {
	var w Window
	var down bool
	text := ""
	w.Input = backend.Input{
		Button:      func(x, y float32, d bool) { down = d },
		CancelDrag:  func() { down = false },
		Blur:        func() { down = false },
		SetPosition: func(float32, float32) {},
		Text:        func(s string) { text += s },
	}
	for _, id := range []uintptr{wmLost, wmBlur} {
		w.captured = true
		w.pending = append(w.pending, event{id: wmDown})
		w.deliver(1, 100)
		if !down {
			t.Fatal("missing press")
		}
		w.inputMessage(id, 0, 0)
		w.deliver(1, 100)
		if down || w.captured {
			t.Fatal("stuck capture")
		}
	}
	w.inputMessage(wmChar, 0xd83d, 1)
	w.deliver(1, 100)
	w.inputMessage(wmChar, 0xde00, 1)
	w.deliver(1, 100)
	if text != "😀" {
		t.Fatal(text)
	}
}

func TestFileDrop(t *testing.T) {
	// DROPFILES with fWide and a double-NUL terminated list of paths.
	want := []string{`C:\test\β.txt`, `D:\test\😀`}
	data := append(make([]uint16, 10), utf16.Encode([]rune(want[0]+"\x00"+want[1]+"\x00\x00"))...)
	data[0], data[8] = 20, 1
	n := uintptr(len(data) * 2)
	h, _, _ := globalAlloc.Call(2, n)
	if h == 0 {
		t.Fatal("GlobalAlloc")
	}
	p, _, _ := globalLock.Call(h)
	err := windows.WriteProcessMemory(windows.CurrentProcess(), p, (*byte)(unsafe.Pointer(&data[0])), n, nil)
	globalUnlock.Call(h)
	if err != nil {
		globalFree.Call(h)
		t.Fatal(err)
	}
	var w Window
	w.drop(h)
	if len(w.drops) != 1 || !slices.Equal(w.drops[0], want) {
		t.Fatalf("drop: %q", w.drops)
	}
}

func TestClipboard(t *testing.T) {
	if os.Getenv("GOI_TEST_CLIPBOARD") != "1" {
		t.Skip("overwrites the system clipboard")
	}
	w := testWindow(t)
	defer w.Destroy()
	const text = "Goi β\n😀"
	if !w.copyText(text) {
		t.Fatal("copy failed")
	}
	if got, err := readText(); err != nil || got != text {
		t.Fatalf("paste %q: %v", got, err)
	}
}

func TestRetainedPixels(t *testing.T) {
	if os.Getenv("GOI_TEST_WIN32") != "1" {
		t.Skip("requires an interactive desktop")
	}
	w := Window{Config: backend.Config{Title: "Goi pixels", Width: 320, Height: 180, Scale: 1, Open: func(backend.Driver, func(string) bool) {}}}
	if err := w.Create(); err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	// GetPixel can see an occluding foreground application on the basic
	// display driver. Keep this test window above it until the readback.
	setPos.Call(w.hwnd, ^uintptr(0), 40, 40, 0, 0, 0x11)
	im := image.NewRGBA(image.Rect(0, 0, 320, 180))
	im.SetRGBA(5, 6, color.RGBA{0x12, 0x34, 0x56, 0xff})
	if err := w.present(im, im.Rect); err != nil {
		t.Fatal(err)
	}
	dc, _, _ := user.NewProc("GetDC").Call(w.hwnd)
	defer user.NewProc("ReleaseDC").Call(w.hwnd, dc)
	gdi := windows.NewLazySystemDLL("gdi32.dll")
	pixel := gdi.NewProc("GetPixel")
	for i := range 2 {
		if v, _, _ := pixel.Call(dc, 5, 6); v != 0x563412 {
			t.Fatalf("paint %d: %#x", i, v)
		}
		gdi.NewProc("SetPixel").Call(dc, 5, 6, 0)
		invalidate.Call(w.hwnd, 0, 0)
		updateWindow.Call(w.hwnd)
	}
}
