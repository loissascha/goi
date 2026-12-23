//go:build !sdl3

package webgl

import (
	"bytes"
	"encoding/binary"
	"image"
	"slices"
	"syscall/js"
	"testing"

	"github.com/loissascha/goi/internal/render"
)

func TestDrawBatches(t *testing.T) {
	var got []int32
	replay := js.FuncOf(func(_ js.Value, args []js.Value) any {
		data := make([]byte, args[2].Length())
		js.CopyBytesToGo(data, args[2])
		for len(data) > 0 {
			got = append(got, int32(binary.LittleEndian.Uint32(data)))
			data = data[4:]
		}
		return nil
	})
	defer replay.Release()
	d := Device{replay: replay.Value}
	d.drawBatches([]render.Batch{
		{Clip: image.Rect(0, 0, 10, 10), First: 0, Count: 6},
		{Clip: image.Rect(15, 20, 90, 90), Linear: image.Rect(1, 2, 3, 4), First: 6, Count: 12},
		{Clip: image.Rect(30, 30, 40, 40), First: 18, Count: 6, Clear: true},
	}, image.Rect(10, 10, 60, 70), 100)
	want := []int32{15, 30, 45, 50, 1, 2, 3, 4, 6, 12, 30, 60, 10, 10, 0, 0, 0, 0, 18, -1}
	if !slices.Equal(got, want) {
		t.Fatalf("batch commands %v, want %v", got, want)
	}
}

func TestUploadRegion(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 1024, 1100))
	for i := range a.Pix {
		a.Pix[i] = byte(i + i/a.Stride)
	}
	var next image.Point
	var width int
	var mismatch bool
	upload := js.FuncOf(func(_ js.Value, args []js.Value) any {
		x, y, w, h := args[2].Int(), args[3].Int(), args[4].Int(), args[5].Int()
		if image.Pt(x, y) != next || w != width || args[8].Length() != w*h*4 {
			mismatch = true
			return nil
		}
		data := make([]byte, w*h*4)
		js.CopyBytesToGo(data, args[8])
		for i := range h {
			start := a.PixOffset(x, y+i)
			if !bytes.Equal(data[i*w*4:(i+1)*w*4], a.Pix[start:start+w*4]) {
				mismatch = true
			}
		}
		next.Y += h
		return nil
	})
	defer upload.Release()
	d := Device{gl: js.ValueOf(map[string]any{"texSubImage2D": upload})}
	for _, r := range []image.Rectangle{
		image.Rect(3, 5, 1023, 1099), // multiple bands
		image.Rect(10, 7, 12, 9),     // reuse larger buffers
		image.Rect(0, 8, 1024, 15),   // whole rows
	} {
		next, width = r.Min, r.Dx()
		d.uploadRegion(a, r)
		if mismatch || next.Y != r.Max.Y || cap(d.packed) > 4<<20 {
			t.Fatalf("incorrect texture upload for %v, stopped at %v", r, next)
		}
	}
}
