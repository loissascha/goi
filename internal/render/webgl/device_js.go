//go:build !sdl3

// Package webgl draws Goi's display list directly into a WebGL 2 canvas.
package webgl

import (
	"fmt"
	"image"
	"syscall/js"
	"unsafe"

	"github.com/loissascha/goi/internal/render"
)

const vertex = `#version 300 es
layout(location=0) in vec2 position;
layout(location=1) in vec4 color;
layout(location=2) in vec2 uv;
uniform vec2 size;
out vec4 tint;
out vec2 texcoord;
void main() {
    gl_Position = vec4((position * 2.0 / size - 1.0) * vec2(1,-1), 0.0, 1.0);
    tint = color;
    texcoord = uv;
}`

type Device struct {
	gl, program, buffer, texture, size, bounds, staging js.Value
	history                                             render.History
	maxTexture                                          int
	atlas                                               image.Point
	packed                                              []byte
	replay                                              js.Value
	commands                                            []int32
}

func (d *Device) Init(gl js.Value) error {
	*d = Device{gl: gl, program: gl.Call("createProgram")}
	d.replay = gl.Get("canvas").Get("goiDrawBatches")
	for kind, src := range map[int]string{0x8b31: vertex, 0x8b30: render.ESFragmentShader} {
		s := gl.Call("createShader", kind)
		defer gl.Call("deleteShader", s)
		gl.Call("shaderSource", s, src)
		gl.Call("compileShader", s)
		if !gl.Call("getShaderParameter", s, 0x8b81).Bool() {
			return fmt.Errorf("webgl2 shader: %s", gl.Call("getShaderInfoLog", s))
		}
		gl.Call("attachShader", d.program, s)
	}
	gl.Call("linkProgram", d.program)
	if !gl.Call("getProgramParameter", d.program, 0x8b82).Bool() {
		return fmt.Errorf("webgl2 link: %s", gl.Call("getProgramInfoLog", d.program))
	}
	gl.Call("useProgram", d.program)
	d.size = gl.Call("getUniformLocation", d.program, "size")
	d.bounds = gl.Call("getUniformLocation", d.program, "bounds")
	d.buffer = gl.Call("createBuffer")
	gl.Call("bindBuffer", 0x8892, d.buffer)
	for i, a := range [][2]int{{2, 0}, {4, 8}, {2, 24}} {
		gl.Call("vertexAttribPointer", i, a[0], 0x1406, false, 32, a[1])
		gl.Call("enableVertexAttribArray", i)
	}
	d.texture = gl.Call("createTexture")
	gl.Call("bindTexture", 0x0de1, d.texture)
	for _, param := range []int{0x2801, 0x2800} {
		gl.Call("texParameteri", 0x0de1, param, 0x2600)
	}
	d.maxTexture = gl.Call("getParameter", 0x0d33).Int()
	gl.Call("enable", 0x0c11) // scissor
	gl.Call("enable", 0x0be2) // blending
	gl.Call("blendFuncSeparate", 0x302, 0x303, 1, 0x303)
	return nil
}

func (d *Device) MaxTexture() int { return d.maxTexture }

func (d *Device) Close() {
	d.gl.Call("useProgram", js.Null())
	if d.texture.Truthy() {
		d.gl.Call("deleteTexture", d.texture)
	}
	if d.buffer.Truthy() {
		d.gl.Call("deleteBuffer", d.buffer)
	}
	d.gl.Call("deleteProgram", d.program)
}

func (d *Device) upload(b []byte) js.Value {
	if !d.staging.Truthy() || d.staging.Length() < len(b) {
		d.staging = js.Global().Get("Uint8Array").New(len(b))
	}
	js.CopyBytesToJS(d.staging, b)
	return d.staging.Call("subarray", 0, len(b))
}

func (d *Device) uploadRegion(a *image.RGBA, r image.Rectangle) {
	if r.Empty() {
		return
	}
	if r.Dx() == a.Rect.Dx() {
		d.uploadPixels(r, a.Pix[r.Min.Y*a.Stride:r.Max.Y*a.Stride])
		return
	}
	// Pack narrow regions inside WASM to avoid a bridge call per row.
	// Bound the extra scratch space even for a nearly full atlas.
	stride := r.Dx() * 4
	rows := min(r.Dy(), (4<<20)/stride)
	if cap(d.packed) < rows*stride {
		d.packed = make([]byte, rows*stride)
	}
	for band := r; band.Min.Y < r.Max.Y; band.Min.Y = band.Max.Y {
		band.Max.Y = min(band.Min.Y+rows, r.Max.Y)
		pixels := d.packed[:band.Dy()*stride]
		for i := range band.Dy() {
			start := a.PixOffset(band.Min.X, band.Min.Y+i)
			copy(pixels[i*stride:], a.Pix[start:start+stride])
		}
		d.uploadPixels(band, pixels)
	}
}

func (d *Device) uploadPixels(r image.Rectangle, pixels []byte) {
	d.gl.Call("texSubImage2D", 0x0de1, 0, r.Min.X, r.Min.Y, r.Dx(), r.Dy(), 0x1908, 0x1401, d.upload(pixels))
}

func (d *Device) Draw(f *render.Frame) error {
	g := d.gl
	damage := d.history.SurfaceDamage(f)
	if damage.Empty() {
		return nil
	}
	width, height := f.Bounds.Dx(), f.Bounds.Dy()
	g.Call("viewport", 0, 0, width, height)
	g.Call("uniform2f", d.size, width, height)
	if f.AtlasDirty || d.atlas != f.Atlas.Rect.Size() {
		a := f.Atlas
		if max(a.Rect.Dx(), a.Rect.Dy()) > d.maxTexture {
			return fmt.Errorf("webgl2: atlas exceeds texture limit %d", d.maxTexture)
		}
		if r := f.AtlasUpdate; !r.Empty() && d.atlas == a.Rect.Size() {
			if len(f.AtlasRegions) == 0 {
				d.uploadRegion(a, r)
			} else {
				for _, area := range f.AtlasRegions {
					d.uploadRegion(a, area)
				}
			}
		} else {
			g.Call("texImage2D", 0x0de1, 0, 0x1908, a.Rect.Dx(), a.Rect.Dy(), 0, 0x1908, 0x1401, d.upload(a.Pix))
			d.atlas = a.Rect.Size()
		}
		f.AtlasDirty = false
	}
	g.Call("bufferData", 0x8892, d.upload(f.VertexBytes()), 0x88e0)
	clip := func(r image.Rectangle) { g.Call("scissor", r.Min.X, height-r.Max.Y, r.Dx(), r.Dy()) }
	clip(damage)
	c := f.Background
	g.Call("clearColor", c.R, c.G, c.B, 1)
	g.Call("clear", 0x4000)
	if d.replay.Type() == js.TypeFunction && len(f.Batches) >= 8 {
		d.drawBatches(f.Batches, damage, height)
		d.history.Save(f)
		return nil
	}
	// Small frames and custom HTML hosts can draw directly.
	var filter image.Rectangle
	for _, b := range f.Batches {
		r := b.Clip.Intersect(damage)
		if r.Empty() {
			continue
		}
		if b.Clear {
			clip(r)
			g.Call("clearColor", 0, 0, 0, 0)
			g.Call("clear", 0x4000)
			continue
		}
		if filter != b.Linear {
			filter = b.Linear
			g.Call("uniform4i", d.bounds, filter.Min.X, filter.Min.Y, filter.Max.X, filter.Max.Y)
		}
		clip(r)
		g.Call("drawArrays", 4, b.First, b.Count)
	}
	if !filter.Empty() {
		g.Call("uniform4i", d.bounds, 0, 0, 0, 0)
	}
	d.history.Save(f)
	return nil
}

// drawBatches sends the clipped display list in paint order in one call.
// The generated page reads the native little-endian WASM words synchronously.
func (d *Device) drawBatches(batches []render.Batch, damage image.Rectangle, height int) {
	cmd := d.commands[:0]
	for _, b := range batches {
		r := b.Clip.Intersect(damage)
		if r.Empty() {
			continue
		}
		count := b.Count
		if b.Clear {
			count = -1
		}
		cmd = append(cmd, int32(r.Min.X), int32(height-r.Max.Y), int32(r.Dx()), int32(r.Dy()),
			int32(b.Linear.Min.X), int32(b.Linear.Min.Y), int32(b.Linear.Max.X), int32(b.Linear.Max.Y),
			int32(b.First), int32(count))
	}
	d.commands = cmd
	if len(cmd) != 0 {
		data := unsafe.Slice((*byte)(unsafe.Pointer(&cmd[0])), 4*len(cmd))
		d.replay.Invoke(d.gl, d.bounds, d.upload(data))
	}
}
