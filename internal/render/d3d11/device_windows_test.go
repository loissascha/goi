//go:build !gogpu && !sdl3

package d3d11

import (
	"image"
	"image/color"
	"os"
	"testing"
	"unsafe"

	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/backend/win32"
	"github.com/loissascha/goi/internal/render"
)

// Read back before Present only in the opt-in test. Normal composition
// never maps a render target or needs a CPU framebuffer.
func readback(t *testing.T, d *Device) *image.RGBA {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var back, staging *object
	must(check("back buffer", d.swap.call(9, 0, uintptr(unsafe.Pointer(&textureIID)), uintptr(unsafe.Pointer(&back)))))
	defer back.release()
	desc := [11]uint32{uint32(d.size.X), uint32(d.size.Y), 1, 1, 87, 1, 0, 3, 0, 0x20000, 0}
	must(check("staging", d.dev.call(5, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&staging)))))
	defer staging.release()
	d.ctx.call(47, uintptr(unsafe.Pointer(staging)), uintptr(unsafe.Pointer(back)))
	var mapped struct {
		data         *byte
		pitch, depth uint32
	}
	must(check("readback", d.ctx.call(14, uintptr(unsafe.Pointer(staging)), 0, 1, 0, uintptr(unsafe.Pointer(&mapped)))))
	defer d.ctx.call(15, uintptr(unsafe.Pointer(staging)), 0)
	pixels := unsafe.Slice(mapped.data, int(mapped.pitch)*d.size.Y)
	img := image.NewRGBA(image.Rectangle{Max: d.size})
	for y := range d.size.Y {
		for x := range d.size.X {
			i := y*int(mapped.pitch) + x*4
			img.SetRGBA(x, y, color.RGBA{pixels[i+2], pixels[i+1], pixels[i], pixels[i+3]})
		}
	}
	return img
}

func TestD3D11(t *testing.T) {
	if os.Getenv("GOI_TEST_WIN32") != "1" {
		t.Skip("requires an interactive desktop")
	}
	t.Run("default", func(t *testing.T) { exercise(t, []uintptr{1, 5}) })
	t.Run("warp", func(t *testing.T) { exercise(t, []uintptr{5}) })
}
func exercise(t *testing.T, drivers []uintptr) {
	w := &win32.Window{Config: backend.Config{Width: 400, Height: 260, Scale: 1, Open: func(backend.Driver, func(string) bool) {}}}
	if err := w.Create(); err != nil {
		t.Fatal(err)
	}
	defer w.Destroy()
	d, err := openDevice(w.Handle(), drivers)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	t.Log("WARP fallback:", d.warp)
	var enc render.Encoder
	enc.ResetAtlas()
	var history render.History
	var last image.Rectangle
	for i := range 5 {
		enc.Begin(320+i*10, 230+i*5, 1.25)
		enc.SetDrawColor(0, 0, 255, 255)
		enc.Clear()
		enc.Clip = image.Rect(0, 0, 64, 100)
		enc.SetDrawColor(255, 0, 0, 128)
		enc.RenderFillRect(&render.Rect{W: 80, H: 80})
		enc.Clip = enc.Frame.Bounds
		enc.ClearVideo(image.Rect(20, 20, 60, 55))
		enc.SetDrawColor(0, 255, 0, 128)
		enc.RenderFillRect(&render.Rect{X: 32, Y: 32, W: 8, H: 8})
		src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
		red := uint8(255 - i*10)
		src.SetNRGBA(0, 0, color.NRGBA{red, 0, 0, 255})
		src.SetNRGBA(1, 0, color.NRGBA{0, 255, 0, 0})
		b, err := enc.PlaceImage(src, last, image.Rect(0, 0, 1, 1))
		if err != nil {
			t.Fatal(err)
		}
		last = b
		uv := render.Rect{Y: 1, W: 2.0 / render.AtlasSize, H: 1.0 / render.AtlasSize}
		enc.DrawLinearImage(b, uv, render.Rect{X: 80, Y: 0, W: 80, H: 20})
		enc.DrawImage(uv, render.FloatColor{R: 1, G: 1, B: 1, A: 1}, render.Rect{X: 80, Y: 20, W: 80, H: 20})
		if err := d.draw(&enc.Frame); err != nil {
			t.Fatal(err)
		}
		im := readback(t, d)
		test := func(x, y int, want color.RGBA) {
			t.Helper()
			got := im.RGBAAt(x, y)
			if got != want {
				t.Errorf("%d,%d: got %v want %v", x, y, got, want)
			}
		}
		test(10, 10, color.RGBA{128, 0, 127, 255})
		test(64, 10, color.RGBA{0, 0, 255, 255})
		test(25, 25, color.RGBA{})
		test(42, 42, color.RGBA{0, 128, 0, 128})
		test(110, 35, color.RGBA{red, 0, 0, 255})
		test(190, 35, color.RGBA{0, 0, 255, 255})
		mid := im.RGBAAt(150, 10)
		if mid.G != 0 || mid.B < 128 || mid.B > 132 || mid.R < red/2-5 || mid.R > red/2+2 {
			t.Error("linear", mid)
		}
		if changed, err := d.Present(&enc.Frame, &history); err != nil || !changed {
			t.Fatal(changed, err)
		}
	}
}
