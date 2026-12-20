//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"testing"
	"unsafe"

	"github.com/loissascha/goi/internal/render"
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
	if err := checkMetalFiltering(m); err != nil {
		return err
	}
	// Exercise slot reuse, a changed drawable size and atlas replacement.
	for i := range 7 {
		drain := pool()
		if i == 3 {
			msg(w.obj, "setContentSize:", point{400, 200})
			frame.Atlas = metalFixture().Atlas
		} else if i > 3 {
			frame.Atlas = metalFixture().Atlas
			frame.Atlas.SetRGBA(1, 0, color.RGBA{G: 255, A: uint8(i * 40)})
			frame.AtlasUpdate = image.Rect(1, 0, 2, 1)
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

// Only offscreen tests read back GPU pixels. Production drawables remain
// framebuffer-only and are presented directly by Core Animation.
func metalPixels(m *Metal, f MetalFrame) ([]byte, error) {
	w, h := f.Size.X, f.Size.Y
	desc := msg(class("MTLTextureDescriptor"), "texture2DDescriptorWithPixelFormat:width:height:mipmapped:", bgra8, w, h, false)
	msg(desc, "setUsage:", 4) // render target
	tex := msg(m.device, "newTextureWithDescriptor:", desc)
	if tex == 0 {
		return nil, fmt.Errorf("cannot allocate test target")
	}
	defer msg(tex, "release")
	cmd, err := m.encode(f, tex)
	if err != nil {
		return nil, err
	}
	if msg(tex, "storageMode") == 1 { // managed on discrete GPUs
		blit := msg(cmd, "blitCommandEncoder")
		msg(blit, "synchronizeResource:", tex)
		msg(blit, "endEncoding")
	}
	msg(cmd, "commit")
	msg(cmd, "waitUntilCompleted")
	if e := msg(cmd, "error"); e != 0 {
		return nil, fmt.Errorf("Metal readback: %s", text(msg(e, "localizedDescription")))
	}
	pix := make([]byte, w*h*4)
	msg(tex, "getBytes:bytesPerRow:fromRegion:mipmapLevel:", &pix[0], w*4, metalRegion{W: uintptr(w), H: uintptr(h), D: 1}, 0)
	return pix, nil
}

func checkMetalPixels(m *Metal, f MetalFrame) error {
	pix, err := metalPixels(m, f)
	if err != nil {
		return err
	}
	w, h := f.Size.X, f.Size.Y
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

// Draw a magnified opaque red / transparent green pair over blue.
// Neither the transparent RGB nor the white atlas gutter should bleed in.
func checkMetalFiltering(m *Metal) error {
	r := render.Frame{Atlas: image.NewRGBA(image.Rect(0, 0, 4, 4))}
	for y := range 4 {
		for x := range 4 {
			r.Atlas.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	r.Atlas.SetRGBA(1, 1, color.RGBA{R: 255, A: 255})
	r.Atlas.SetRGBA(2, 1, color.RGBA{G: 255})
	for _, p := range []image.Point{{0, 0}, {1, 0}, {1, 1}, {0, 0}, {1, 1}, {0, 1}} {
		r.Vertices = append(r.Vertices, render.Vertex{
			Position: render.Point{X: float32(p.X * 4), Y: float32(p.Y * 2)},
			Color:    render.FloatColor{R: 1, G: 1, B: 1, A: 1},
			TexCoord: render.Point{X: float32(1+2*p.X) / render.AtlasSize, Y: float32(1+p.Y) / render.AtlasSize},
		})
	}
	f := MetalFrame{Size: image.Pt(4, 2), Background: [3]float32{0, 0, 1}, Atlas: r.Atlas,
		Vertices: r.VertexBytes(), Batches: []MetalBatch{
			{Clip: image.Rect(0, 0, 4, 1), Count: 6, Linear: image.Rect(1, 1, 3, 2)},
			{Clip: image.Rect(0, 1, 4, 2), Count: 6},
		}}
	pix, err := metalPixels(m, f)
	if err != nil {
		return err
	}
	for i, red := range []int{255, 191, 64, 0, 255, 255, 0, 0} {
		got := [4]byte(pix[4*i:])
		if dr, db := int(got[2])-red, int(got[0])-(255-red); dr < -1 || dr > 1 || db < -1 || db > 1 || got[1] != 0 || got[3] != 255 {
			return fmt.Errorf("filter pixel (%d,%d) BGRA %v want [%d 0 %d 255]", i%4, i/4, got, 255-red, red)
		}
	}
	// Only the right texel is dirty. Poison the left one on the CPU to
	// catch an accidental full upload, then sample both through the GPU.
	previous := m.atlas
	f.Atlas.SetRGBA(1, 1, color.RGBA{})
	f.Atlas.SetRGBA(2, 1, color.RGBA{G: 255, A: 255})
	f.AtlasUpdate = image.Rect(2, 0, 3, 2) // second row exercises the source stride
	pix, err = metalPixels(m, f)
	if err != nil {
		return err
	}
	left, right := [4]byte(pix[:4]), [4]byte(pix[12:16])
	if m.atlas != previous || left != [4]byte{0, 0, 255, 255} || right != [4]byte{0, 255, 0, 255} {
		return fmt.Errorf("partial atlas update: reused=%v left=%v right=%v", m.atlas == previous, left, right)
	}
	// A not-yet-committed buffer is deterministically incomplete, unlike
	// a submitted frame which might finish before we inspect its status.
	slot := &m.slots[1]
	slot.command = msg(m.queue, "commandBuffer")
	err = m.uploadAtlas(f.Atlas, f.AtlasUpdate)
	slot.command = 0
	if err != nil {
		return err
	}
	if m.atlas == previous {
		return fmt.Errorf("overwrote a busy atlas")
	}
	return nil
}
