//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"testing"
	"unsafe"
)

func TestMetal(t *testing.T) {
	if os.Getenv("GOI_TEST_METAL") != "1" {
		t.Skip("requires a logged-in desktop with a Metal device")
	}
	result := make(chan error)
	mainThread <- func() { result <- exerciseMetal(t) }
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

func exerciseMetal(t *testing.T) (err error) {
	w, err := Open(Options{Title: "Goi Metal", Width: 320, Height: 200})
	if err != nil {
		return err
	}
	defer w.Close()
	defer pool()()
	m, err := w.NewMetal()
	if err != nil {
		return err
	}
	defer func() {
		if e := m.Close(); err == nil {
			err = e
		}
	}()
	t.Log(m.Name())
	frame := metalFixture()
	if err := checkMetalPixels(m, frame); err != nil {
		return err
	}
	// Exercise slot reuse, a changed drawable size and atlas replacement.
	for i := range 7 {
		drain := pool()
		if i == 3 {
			msg(w.obj, "setContentSize:", point{400, 200})
			frame.Atlas = metalFixture().Atlas
		}
		_, err := w.frame(func(f Frame) (bool, error) {
			frame.Size = image.Pt(int(f.Width*f.Scale), int(f.Height*f.Scale))
			shown, err := m.Present(frame, f.Scale)
			if err == nil && !shown {
				err = fmt.Errorf("no Metal drawable on frame %d", i)
			}
			return false, err
		}, false)
		drain()
		if err != nil {
			return err
		}
		frame.Atlas = nil
	}
	return nil
}

// Two triangles form a half-alpha red quad over opaque blue. A second
// quad samples a two-texel glyph with a transparent and an opaque half.
func metalFixture() MetalFrame {
	atlas := image.NewRGBA(image.Rect(0, 0, 2, 1))
	atlas.SetRGBA(0, 0, color.RGBA{255, 255, 255, 255})
	var data []float32
	for _, p := range []image.Point{{0, 0}, {1, 0}, {1, 1}, {0, 0}, {1, 1}, {0, 1}} {
		data = append(data, float32(p.X*8), float32(p.Y*8), 1, 0, 0, .5, .25, .5)
	}
	for _, p := range []image.Point{{0, 0}, {1, 0}, {1, 1}, {0, 0}, {1, 1}, {0, 1}} {
		data = append(data, float32(p.X*2+3), float32(p.Y+2), 0, 1, 0, 1, float32(p.X), .5)
	}
	return MetalFrame{Size: image.Pt(10, 8), Background: [3]float32{0, 0, 1}, Atlas: atlas,
		Vertices: unsafe.Slice((*byte)(unsafe.Pointer(&data[0])), len(data)*4),
		Batches:  []MetalBatch{{Clip: image.Rect(2, 1, 7, 5), Count: 6}, {Clip: image.Rect(0, 0, 10, 8), First: 6, Count: 6}}}
}

// Only this offscreen test reads back GPU pixels. Production drawables
// remain framebuffer-only and are presented directly by Core Animation.
func checkMetalPixels(m *Metal, f MetalFrame) error {
	w, h := f.Size.X, f.Size.Y
	desc := msg(class("MTLTextureDescriptor"), "texture2DDescriptorWithPixelFormat:width:height:mipmapped:", bgra8, w, h, false)
	msg(desc, "setUsage:", 4) // render target
	tex := msg(m.device, "newTextureWithDescriptor:", desc)
	if tex == 0 {
		return fmt.Errorf("cannot allocate test target")
	}
	defer msg(tex, "release")
	cmd, err := m.encode(f, tex)
	if err != nil {
		return err
	}
	if msg(tex, "storageMode") == 1 { // managed on discrete GPUs
		blit := msg(cmd, "blitCommandEncoder")
		msg(blit, "synchronizeResource:", tex)
		msg(blit, "endEncoding")
	}
	msg(cmd, "commit")
	msg(cmd, "waitUntilCompleted")
	if e := msg(cmd, "error"); e != 0 {
		return fmt.Errorf("Metal readback: %s", text(msg(e, "localizedDescription")))
	}
	pix := make([]byte, w*h*4)
	msg(tex, "getBytes:bytesPerRow:fromRegion:mipmapLevel:", &pix[0], w*4, metalRegion{W: uintptr(w), H: uintptr(h), D: 1}, 0)
	for y := range h {
		for x := range w {
			got := [4]byte(pix[4*(y*w+x):])
			want := [4]byte{255, 0, 0, 255}
			if image.Pt(x, y).In(f.Batches[0].Clip) {
				want = [4]byte{128, 0, 128, 255}
			}
			if x == 3 && y == 2 {
				want = [4]byte{0, 255, 0, 255}
			}
			for i, c := range want {
				d := int(got[i]) - int(c)
				if d < -1 || d > 1 {
					return fmt.Errorf("pixel (%d,%d) BGRA %v want %v", x, y, got, want)
				}
			}
		}
	}
	return nil
}
