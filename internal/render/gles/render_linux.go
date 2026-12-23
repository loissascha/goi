//go:build !sdl3 && (!android || cgo)

package gles

import (
	"fmt"
	"image"
	"math"
	"runtime"
	"unsafe"

	"github.com/loissascha/goi/internal/render"
)

const (
	arrayBuffer  = 0x8892
	texture2D    = 0x0de1
	rgba         = 0x1908
	unsignedByte = 0x1401
)

type glAPI struct {
	getString                              func(uint32) string
	getError                               func() uint32
	createShader                           func(uint32) uint32
	shaderSource                           func(uint32, int32, **byte, *int32)
	compileShader                          func(uint32)
	getShaderiv                            func(uint32, uint32, *int32)
	getShaderInfoLog                       func(uint32, int32, *int32, *byte)
	createProgram                          func() uint32
	attachShader                           func(uint32, uint32)
	linkProgram                            func(uint32)
	getProgramiv                           func(uint32, uint32, *int32)
	getProgramInfoLog                      func(uint32, int32, *int32, *byte)
	useProgram                             func(uint32)
	getUniformLocation                     func(uint32, string) int32
	uniform2f                              func(int32, float32, float32)
	uniform4i                              func(int32, int32, int32, int32, int32)
	genBuffers, genTextures                func(int32, *uint32)
	deleteTextures                         func(int32, *uint32)
	bindBuffer, bindTexture                func(uint32, uint32)
	bufferData                             func(uint32, uintptr, unsafe.Pointer, uint32)
	vertexAttribPointer                    func(uint32, int32, uint32, uint8, int32, uintptr)
	enableVertexAttribArray, enable, clear func(uint32)
	blendFuncSeparate                      func(uint32, uint32, uint32, uint32)
	texParameteri                          func(uint32, uint32, int32)
	texImage2D                             func(uint32, int32, int32, int32, int32, int32, uint32, uint32, *byte)
	texSubImage2D                          func(uint32, int32, int32, int32, int32, int32, uint32, uint32, *byte)
	viewport, scissor                      func(int32, int32, int32, int32)
	clearColor                             func(float32, float32, float32, float32)
	drawArrays                             func(uint32, int32, int32)
	pixelStorei                            func(uint32, int32)
	readPixels                             func(int32, int32, int32, int32, uint32, uint32, *byte)
}

func (g *glAPI) load(lib uintptr) error {
	symbols := map[string]any{
		"glGetString": &g.getString, "glGetError": &g.getError,
		"glCreateShader": &g.createShader, "glShaderSource": &g.shaderSource,
		"glCompileShader": &g.compileShader, "glGetShaderiv": &g.getShaderiv, "glGetShaderInfoLog": &g.getShaderInfoLog,
		"glCreateProgram": &g.createProgram, "glAttachShader": &g.attachShader,
		"glLinkProgram": &g.linkProgram, "glGetProgramiv": &g.getProgramiv, "glGetProgramInfoLog": &g.getProgramInfoLog,
		"glUseProgram": &g.useProgram, "glGetUniformLocation": &g.getUniformLocation, "glUniform2f": &g.uniform2f,
		"glUniform4i":  &g.uniform4i,
		"glGenBuffers": &g.genBuffers, "glGenTextures": &g.genTextures, "glDeleteTextures": &g.deleteTextures,
		"glBindBuffer": &g.bindBuffer, "glBindTexture": &g.bindTexture, "glBufferData": &g.bufferData,
		"glVertexAttribPointer": &g.vertexAttribPointer, "glEnableVertexAttribArray": &g.enableVertexAttribArray,
		"glEnable": &g.enable, "glClear": &g.clear, "glBlendFuncSeparate": &g.blendFuncSeparate,
		"glTexParameteri": &g.texParameteri, "glTexImage2D": &g.texImage2D,
		"glTexSubImage2D": &g.texSubImage2D,
		"glViewport":      &g.viewport, "glScissor": &g.scissor, "glClearColor": &g.clearColor,
		"glDrawArrays": &g.drawArrays, "glPixelStorei": &g.pixelStorei, "glReadPixels": &g.readPixels,
	}
	if runtime.GOOS == "android" && runtime.GOARCH == "arm" {
		// armeabi-v7a uses the softfp calling convention. purego's ARM
		// float parameters use VFP registers, so pass these bits in core
		// registers instead. All other entry points take integer/pointer args.
		var uniform func(int32, uint32, uint32)
		var clearColor func(uint32, uint32, uint32, uint32)
		symbols["glUniform2f"], symbols["glClearColor"] = &uniform, &clearColor
		g.uniform2f = func(loc int32, x, y float32) {
			uniform(loc, math.Float32bits(x), math.Float32bits(y))
		}
		g.clearColor = func(r, g, b, a float32) {
			clearColor(math.Float32bits(r), math.Float32bits(g), math.Float32bits(b), math.Float32bits(a))
		}
	}
	return bind(lib, symbols)
}

// GL's bottom row is row zero in the readback. Map UI y=0 there so
// clipping, glyph UVs and the resulting image all use the same coordinates.
const vertexShader = `#version 300 es
layout(location=0) in vec2 position;
layout(location=1) in vec4 color;
layout(location=2) in vec2 uv;
uniform vec2 size;
out vec4 tint;
out vec2 texcoord;
void main() {
    gl_Position = vec4(position * 2.0 / size - 1.0, 0.0, 1.0);
    tint = color;
    texcoord = uv;
}`

const fragmentShader = render.ESFragmentShader

func (d *Device) pipeline() error {
	g := &d.gl
	program := g.createProgram()
	var ok, n int32
	var log [1024]byte
	for kind, source := range map[uint32]string{0x8b31: vertexShader, 0x8b30: fragmentShader} {
		shader := g.createShader(kind)
		p := unsafe.StringData(source)
		length := int32(len(source))
		g.shaderSource(shader, 1, &p, &length)
		g.compileShader(shader)
		g.getShaderiv(shader, 0x8b81, &ok)
		if ok == 0 {
			g.getShaderInfoLog(shader, int32(len(log)), &n, &log[0])
			return fmt.Errorf("compile GLES shader: %s", log[:n])
		}
		g.attachShader(program, shader)
	}
	g.linkProgram(program)
	g.getProgramiv(program, 0x8b82, &ok)
	if ok == 0 {
		g.getProgramInfoLog(program, int32(len(log)), &n, &log[0])
		return fmt.Errorf("link GLES program: %s", log[:n])
	}
	g.useProgram(program)
	d.sizeLocation = g.getUniformLocation(program, "size")
	d.filterLocation = g.getUniformLocation(program, "bounds")
	d.videoLocation = g.getUniformLocation(program, "videoBox")
	var buffer, texture uint32
	g.genBuffers(1, &buffer)
	g.bindBuffer(arrayBuffer, buffer)
	// Goi vertices: position, straight RGBA and atlas UV (eight floats).
	for i, a := range [][2]int{{2, 0}, {4, 8}, {2, 24}} {
		g.vertexAttribPointer(uint32(i), int32(a[0]), 0x1406, 0, 32, uintptr(a[1]))
		g.enableVertexAttribArray(uint32(i))
	}
	g.genTextures(1, &texture)
	d.texture = texture
	g.bindTexture(texture2D, texture)
	g.texParameteri(texture2D, 0x2801, 0x2600) // nearest minification
	g.texParameteri(texture2D, 0x2800, 0x2600) // nearest magnification
	g.enable(0x0c11)                           // scissor
	g.enable(0x0be2)                           // blending
	// Source-over, including transparent video regions.
	g.blendFuncSeparate(0x0302, 0x0303, 1, 0x0303)
	return d.check()
}

func (d *Device) check() error {
	if code := d.gl.getError(); code != 0 {
		return fmt.Errorf("GLES error %#x", code)
	}
	return nil
}

func (d *Device) clip(r image.Rectangle) {
	d.gl.scissor(int32(r.Min.X), int32(r.Min.Y), int32(r.Dx()), int32(r.Dy()))
}

// Begin copies the packed vertex array and, when changed, the glyph atlas.
func (d *Device) Begin(bounds, dirty image.Rectangle, red, green, blue float32, vertices []byte, atlas *image.RGBA) error {
	if err := d.resize(bounds.Dx(), bounds.Dy()); err != nil {
		return err
	}
	g := &d.gl
	g.viewport(0, 0, int32(bounds.Dx()), int32(bounds.Dy()))
	g.uniform2f(d.sizeLocation, float32(bounds.Dx()), float32(bounds.Dy()))
	d.clip(dirty)
	g.clearColor(red, green, blue, 1)
	g.clear(0x4000)
	if atlas != nil {
		g.texImage2D(texture2D, 0, rgba, int32(atlas.Rect.Dx()), int32(atlas.Rect.Dy()), 0, rgba, unsignedByte, &atlas.Pix[0])
	}
	g.bufferData(arrayBuffer, uintptr(len(vertices)), unsafe.Pointer(unsafe.SliceData(vertices)), 0x88e0)
	return d.check()
}

func (d *Device) Draw(clip image.Rectangle, first, count int) {
	d.clip(clip)
	d.gl.drawArrays(4, int32(first), int32(count))
}

func (d *Device) Read(dst *image.RGBA, dirty image.Rectangle) error {
	if dirty.Empty() || !dirty.In(dst.Rect) {
		return fmt.Errorf("invalid GLES readback %v", dirty)
	}
	return d.ReadPixels(dirty, dst.Pix[dst.PixOffset(dirty.Min.X, dirty.Min.Y):], dst.Stride, false)
}

// ReadPixels writes directly into a released presentation mapping. GL's
// row length is in pixels, and the destination begins at the dirty origin.
func (d *Device) ReadPixels(r image.Rectangle, dst []byte, stride int, bgra bool) error {
	if r.Empty() || !r.In(image.Rect(0, 0, d.width, d.height)) || stride%4 != 0 || stride < 4*r.Dx() ||
		len(dst) < 4*r.Dx() || r.Dy()-1 > (len(dst)-4*r.Dx())/stride {
		return fmt.Errorf("invalid GLES transfer %v, stride %d, bytes %d", r, stride, len(dst))
	}
	format := uint32(rgba)
	if bgra && d.readBGRA {
		format = 0x80e1
	} // GL_BGRA_EXT
	d.gl.pixelStorei(0x0d02, int32(stride/4))
	d.gl.readPixels(int32(r.Min.X), int32(r.Min.Y), int32(r.Dx()), int32(r.Dy()), format, unsignedByte, &dst[0])
	if err := d.check(); err != nil {
		return err
	}
	if bgra && !d.readBGRA {
		for y := range r.Dy() {
			row := dst[y*stride:][:r.Dx()*4]
			render.CopyBGRA(row, row)
		}
	}
	return nil
}
