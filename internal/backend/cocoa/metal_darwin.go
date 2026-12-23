//go:build !ios && !sdl3

package cocoa

import (
	"errors"
	"fmt"
	"image"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/metal/shader"
)

const (
	rgba8 = 70 // MTLPixelFormatRGBA8Unorm, glyph atlas
	bgra8 = 80 // MTLPixelFormatBGRA8Unorm, CAMetalLayer
)

var loadMetal = sync.OnceValues(func() (func() id, error) {
	h, err := purego.Dlopen("/System/Library/Frameworks/Metal.framework/Metal", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return nil, err
	}
	p, err := purego.Dlsym(h, "MTLCreateSystemDefaultDevice")
	if err != nil {
		return nil, err
	}
	var create func() id
	purego.RegisterFunc(&create, p)
	return create, nil
})

// Metal renders directly to a CAMetalLayer. Each in-flight command owns
// a distinct vertex buffer until completion. Metal command buffers retain
// their textures, so a new atlas can replace one still used by the GPU.
type Metal struct {
	clearPipeline                         id
	device, queue, pipeline, atlas, layer id
	name                                  string
	size, atlasSize                       image.Point
	scale                                 float64
	slots                                 [3]metalSlot
	next                                  int
}

type metalSlot struct {
	vertices, command id
	capacity          int
}

type MetalBatch = render.Batch

type MetalFrame struct {
	Size        image.Point
	Background  [3]float32
	Vertices    []byte
	Batches     []MetalBatch
	Atlas       *image.RGBA     // nil when unchanged
	AtlasUpdate image.Rectangle // empty on full replacement
}

func (w *Window) NewMetal() (*Metal, error) {
	defer pool()()
	m, err := newMetal()
	if err != nil {
		return nil, err
	}
	m.layer = msg(class("CAMetalLayer"), "new")
	if m.layer == 0 {
		m.Close()
		return nil, errors.New("goicocoa: CAMetalLayer unavailable")
	}
	msg(m.layer, "setDevice:", m.device)
	msg(m.layer, "setPixelFormat:", bgra8)
	msg(m.layer, "setOpaque:", false)
	msg(m.layer, "setFramebufferOnly:", true)
	msg(m.layer, "setDisplaySyncEnabled:", true)
	msg(w.view, "setWantsLayer:", true)
	msg(msg(w.view, "layer"), "addSublayer:", m.layer)
	return m, nil
}

func newMetal() (*Metal, error) {
	create, err := loadMetal()
	if err != nil {
		return nil, err
	}
	m := &Metal{device: create()}
	if m.device == 0 {
		return nil, errors.New("goicocoa: no Metal device")
	}
	m.name = text(msg(m.device, "name"))
	m.queue = msg(m.device, "newCommandQueue")
	if m.queue == 0 {
		m.Close()
		return nil, errors.New("goicocoa: cannot create Metal command queue")
	}
	if err := m.compile(); err != nil {
		m.Close()
		return nil, err
	}
	return m, nil
}

func (m *Metal) Name() string { return m.name }

func (m *Metal) compile() error {
	var failure id
	lib := msg(m.device, "newLibraryWithSource:options:error:", str(shader.Source), 0, &failure)
	if lib == 0 {
		return fmt.Errorf("goicocoa: compile Metal shaders: %s", text(msg(failure, "localizedDescription")))
	}
	defer msg(lib, "release")
	desc := msg(class("MTLRenderPipelineDescriptor"), "new")
	defer msg(desc, "release")
	vertex := msg(lib, "newFunctionWithName:", str("goiVertex"))
	fragment := msg(lib, "newFunctionWithName:", str("goiFragment"))
	defer msg(vertex, "release")
	defer msg(fragment, "release")
	if vertex == 0 || fragment == 0 {
		return errors.New("goicocoa: missing Metal shader entry point")
	}
	msg(desc, "setVertexFunction:", vertex)
	msg(desc, "setFragmentFunction:", fragment)
	attachment := msg(msg(desc, "colorAttachments"), "objectAtIndexedSubscript:", 0)
	msg(attachment, "setPixelFormat:", bgra8)
	msg(attachment, "setBlendingEnabled:", true)
	// Source-over into a premultiplied drawable, including over video.
	msg(attachment, "setSourceRGBBlendFactor:", 4)      // sourceAlpha
	msg(attachment, "setDestinationRGBBlendFactor:", 5) // oneMinusSourceAlpha
	msg(attachment, "setSourceAlphaBlendFactor:", 1)
	msg(attachment, "setDestinationAlphaBlendFactor:", 5)
	m.pipeline = msg(m.device, "newRenderPipelineStateWithDescriptor:error:", desc, &failure)
	if m.pipeline == 0 {
		return fmt.Errorf("goicocoa: create Metal pipeline: %s", text(msg(failure, "localizedDescription")))
	}
	msg(attachment, "setBlendingEnabled:", false)
	m.clearPipeline = msg(m.device, "newRenderPipelineStateWithDescriptor:error:", desc, &failure)
	if m.clearPipeline == 0 {
		return fmt.Errorf("goicocoa: create Metal clear pipeline: %s", text(msg(failure, "localizedDescription")))
	}
	return nil
}

func (s *metalSlot) wait() error {
	if s.command == 0 {
		return nil
	}
	cmd := s.command
	s.command = 0
	defer msg(cmd, "release")
	msg(cmd, "waitUntilCompleted")
	if e := msg(cmd, "error"); e != 0 {
		return fmt.Errorf("goicocoa: Metal submission: %s", text(msg(e, "localizedDescription")))
	}
	return nil
}

func (m *Metal) Close() error {
	defer pool()()
	var err error
	for i := range m.slots {
		s := &m.slots[i]
		if e := s.wait(); err == nil {
			err = e
		}
		msg(s.vertices, "release")
	}
	msg(m.layer, "removeFromSuperlayer")
	for _, o := range []id{m.layer, m.atlas, m.pipeline, m.clearPipeline, m.queue, m.device} {
		msg(o, "release")
	}
	return err
}

type metalRegion struct{ X, Y, Z, W, H, D uintptr }
type scissor struct{ X, Y, W, H uintptr }
type clearColor struct{ R, G, B, A float64 }

// replaceRegion writes from the CPU, outside the queue's ordering guarantees.
// Never stall a frame or overwrite pixels still sampled by an earlier draw.
func (m *Metal) atlasIdle() bool {
	const completed = 4 // MTLCommandBufferStatusCompleted
	for _, s := range m.slots {
		if s.command != 0 && msg(s.command, "status") != completed {
			return false
		}
	}
	return true
}

func (m *Metal) uploadAtlas(src *image.RGBA, dirty image.Rectangle) error {
	if !dirty.Empty() && dirty.In(src.Rect) && m.atlasSize == src.Rect.Size() && m.atlasIdle() {
		origin := dirty.Min.Sub(src.Rect.Min)
		region := metalRegion{X: uintptr(origin.X), Y: uintptr(origin.Y), W: uintptr(dirty.Dx()), H: uintptr(dirty.Dy()), D: 1}
		offset := src.PixOffset(dirty.Min.X, dirty.Min.Y)
		msg(m.atlas, "replaceRegion:mipmapLevel:withBytes:bytesPerRow:", region, 0, &src.Pix[offset], src.Stride)
		return nil
	}
	width, height := src.Rect.Dx(), src.Rect.Dy()
	desc := msg(class("MTLTextureDescriptor"), "texture2DDescriptorWithPixelFormat:width:height:mipmapped:", rgba8, width, height, false)
	msg(desc, "setUsage:", 1) // MTLTextureUsageShaderRead
	texture := msg(m.device, "newTextureWithDescriptor:", desc)
	if texture == 0 {
		return errors.New("goicocoa: cannot allocate Metal glyph atlas")
	}
	region := metalRegion{W: uintptr(width), H: uintptr(height), D: 1}
	msg(texture, "replaceRegion:mipmapLevel:withBytes:bytesPerRow:", region, 0, &src.Pix[0], src.Stride)
	msg(m.atlas, "release")
	m.atlas, m.atlasSize = texture, src.Rect.Size()
	return nil
}

func (m *Metal) encode(f MetalFrame, texture id) (id, error) {
	s := &m.slots[m.next]
	if err := s.wait(); err != nil {
		return 0, err
	}
	if f.Atlas != nil {
		if err := m.uploadAtlas(f.Atlas, f.AtlasUpdate); err != nil {
			return 0, err
		}
	}
	if m.atlas == 0 {
		return 0, errors.New("goicocoa: missing Metal glyph atlas")
	}
	n := len(f.Vertices)
	if n > s.capacity {
		capacity := max(n, s.capacity*2)
		buf := msg(m.device, "newBufferWithLength:options:", capacity, 0) // shared, CPU visible
		if buf == 0 {
			return 0, errors.New("goicocoa: cannot allocate Metal vertices")
		}
		msg(s.vertices, "release")
		s.vertices, s.capacity = buf, capacity
	}
	if n > 0 {
		dst := objc.Send[*byte](s.vertices, sel("contents"))
		if dst == nil {
			return 0, errors.New("goicocoa: Metal vertex buffer is not CPU accessible")
		}
		copy(unsafe.Slice(dst, n), f.Vertices)
	}
	pass := msg(class("MTLRenderPassDescriptor"), "renderPassDescriptor")
	color := msg(msg(pass, "colorAttachments"), "objectAtIndexedSubscript:", 0)
	msg(color, "setTexture:", texture)
	msg(color, "setLoadAction:", 2)  // clear
	msg(color, "setStoreAction:", 1) // store
	c := f.Background
	msg(color, "setClearColor:", clearColor{float64(c[0]), float64(c[1]), float64(c[2]), 1})
	cmd := msg(m.queue, "commandBuffer")
	enc := msg(cmd, "renderCommandEncoderWithDescriptor:", pass)
	if enc == 0 {
		return 0, errors.New("goicocoa: cannot encode Metal frame")
	}
	if n > 0 {
		size := [2]float32{float32(f.Size.X), float32(f.Size.Y)}
		msg(enc, "setRenderPipelineState:", m.pipeline)
		msg(enc, "setVertexBuffer:offset:atIndex:", s.vertices, 0, 0)
		msg(enc, "setVertexBytes:length:atIndex:", &size[0], 8, 1)
		msg(enc, "setFragmentTexture:atIndex:", m.atlas, 0)
		var previous image.Rectangle
		bound := false
		for _, b := range f.Batches {
			r := b.Clip.Intersect(image.Rectangle{Max: f.Size})
			if r.Empty() {
				continue
			}
			if !bound || previous != b.Linear {
				p := b.Linear
				limits := [4]uint32{uint32(p.Min.X), uint32(p.Min.Y), uint32(p.Max.X), uint32(p.Max.Y)}
				msg(enc, "setFragmentBytes:length:atIndex:", &limits[0], 16, 0)
				previous, bound = p, true
			}
			msg(enc, "setScissorRect:", scissor{uintptr(r.Min.X), uintptr(r.Min.Y), uintptr(r.Dx()), uintptr(r.Dy())})
			if b.Clear {
				msg(enc, "setRenderPipelineState:", m.clearPipeline)
			}
			msg(enc, "drawPrimitives:vertexStart:vertexCount:", 3, b.First, b.Count) // triangles
			if b.Clear {
				msg(enc, "setRenderPipelineState:", m.pipeline)
			}
		}
	}
	msg(enc, "endEncoding")
	return cmd, nil
}

// Present returns false if the layer temporarily has no drawable. Keep
// the previous display list in that case so the next frame retries.
func (m *Metal) Present(f MetalFrame, scale float64) (bool, error) {
	if m.size != f.Size || m.scale != scale {
		transaction := class("CATransaction")
		msg(transaction, "begin")
		msg(transaction, "setDisableActions:", true)
		msg(m.layer, "setContentsScale:", scale)
		msg(m.layer, "setFrame:", rect{W: float64(f.Size.X) / scale, H: float64(f.Size.Y) / scale})
		msg(m.layer, "setDrawableSize:", point{float64(f.Size.X), float64(f.Size.Y)})
		msg(transaction, "commit")
		m.size, m.scale = f.Size, scale
	}
	drawable := msg(m.layer, "nextDrawable")
	if drawable == 0 {
		return false, nil
	}
	cmd, err := m.encode(f, msg(drawable, "texture"))
	if err != nil {
		return false, err
	}
	msg(cmd, "presentDrawable:", drawable)
	msg(cmd, "commit")
	m.slots[m.next].command = msg(cmd, "retain")
	m.next = (m.next + 1) % len(m.slots)
	return true, nil
}
