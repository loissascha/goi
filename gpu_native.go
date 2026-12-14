//go:build !sdl3 && !goiwayland && !(darwin && goicocoa)

package goi

import (
	"fmt"
	"unsafe"

	"github.com/gogpu/gogpu"
	gt "github.com/gogpu/gputypes"
	"github.com/gogpu/wgpu"
	"github.com/gogpu/wgpu/hal"
)

type renderBackend struct {
	ctx     *gogpu.Context
	device  *wgpu.Device
	gpu     gpuPipeline
	surface *gogpu.Texture
}

// Device returns the borrowed wgpu device. Do not release it.
func (r *Renderer) Device() *wgpu.Device  { return r.device }
func (r *Renderer) Name() (string, error) { return r.ctx.Backend(), nil }
func (r *Renderer) close() {
	r.gpu.close()
	if r.surface != nil {
		r.surface.Destroy()
	}
}

func (r *Renderer) present() error {
	if r.device.HAL().Kind != hal.KindSoftware {
		return r.renderGPU()
	}
	if r.surface != nil && r.pixels.Bounds() != r.bounds {
		r.surface.Destroy()
		r.surface = nil
	}
	r.rasterize()
	var err error
	if r.surface == nil {
		r.surface, err = r.ctx.Renderer().NewTextureFromRGBA(r.bounds.Dx(), r.bounds.Dy(), r.pixels.Pix)
	} else {
		err = r.surface.UpdateData(r.pixels.Pix)
	}
	if err != nil {
		return err
	}
	return r.ctx.PresentTexture(r.surface)
}

const uiShader = `
struct Output {
    @builtin(position) position: vec4<f32>,
    @location(0) color: vec4<f32>,
    @location(1) uv: vec2<f32>,
}
@vertex fn vs_main(@location(0) p: vec2<f32>, @location(1) color: vec4<f32>,
                   @location(2) uv: vec2<f32>) -> Output {
    var out: Output;
    out.position = vec4<f32>(p, 0.0, 1.0);
    out.color = color;
    out.uv = uv;
    return out;
}
@group(0) @binding(0) var glyphSampler: sampler;
@group(0) @binding(1) var atlas: texture_2d<f32>;
@fragment fn fs_main(in: Output) -> @location(0) vec4<f32> {
    let alpha = in.color.a * textureSample(atlas, glyphSampler, in.uv).a;
    return vec4<f32>(in.color.rgb * alpha, alpha);
}`

type gpuPipeline struct {
	pipeline *wgpu.RenderPipeline
	group    *wgpu.BindGroup
	texture  *gogpu.Texture
	buffer   *wgpu.Buffer
	capacity int
}

func (g *gpuPipeline) close() {
	if g.buffer != nil {
		g.buffer.Release()
	}
	if g.pipeline != nil {
		g.pipeline.Release()
	}
	if g.group != nil {
		g.group.Release()
	}
	if g.texture != nil {
		g.texture.Destroy()
	}
}

func (r *Renderer) initGPU() error {
	d, g := r.device, &r.gpu
	shader, err := d.CreateShaderModule(&wgpu.ShaderModuleDescriptor{WGSL: uiShader})
	if err != nil {
		return err
	}
	defer shader.Release()
	layout, err := d.CreateBindGroupLayout(&wgpu.BindGroupLayoutDescriptor{Entries: []gt.BindGroupLayoutEntry{
		{Binding: 0, Visibility: gt.ShaderStageFragment, Sampler: &gt.SamplerBindingLayout{Type: gt.SamplerBindingTypeFiltering}},
		{Binding: 1, Visibility: gt.ShaderStageFragment, Texture: &gt.TextureBindingLayout{SampleType: gt.TextureSampleTypeFloat, ViewDimension: gt.TextureViewDimension2D}},
	}})
	if err != nil {
		return err
	}
	defer layout.Release()
	pl, err := d.CreatePipelineLayout(&wgpu.PipelineLayoutDescriptor{BindGroupLayouts: []*wgpu.BindGroupLayout{layout}})
	if err != nil {
		return err
	}
	defer pl.Release()
	blend := gt.BlendComponent{Operation: gt.BlendOperationAdd, SrcFactor: gt.BlendFactorOne, DstFactor: gt.BlendFactorOneMinusSrcAlpha}
	g.pipeline, err = d.CreateRenderPipeline(&wgpu.RenderPipelineDescriptor{
		Layout: pl,
		Vertex: wgpu.VertexState{Module: shader, EntryPoint: "vs_main", Buffers: []gt.VertexBufferLayout{{
			ArrayStride: uint64(unsafe.Sizeof(Vertex{})), StepMode: gt.VertexStepModeVertex,
			Attributes: []gt.VertexAttribute{
				{Format: gt.VertexFormatFloat32x2, ShaderLocation: 0},
				{Format: gt.VertexFormatFloat32x4, ShaderLocation: 1, Offset: 8},
				{Format: gt.VertexFormatFloat32x2, ShaderLocation: 2, Offset: 24},
			},
		}}},
		Primitive: gt.PrimitiveState{Topology: gt.PrimitiveTopologyTriangleList, CullMode: gt.CullModeNone},
		Fragment: &wgpu.FragmentState{Module: shader, EntryPoint: "fs_main", Targets: []gt.ColorTargetState{{
			Format: r.ctx.Format(), WriteMask: gt.ColorWriteMaskAll, Blend: &gt.BlendState{Color: blend, Alpha: blend},
		}}},
	})
	if err != nil {
		return err
	}
	g.texture, err = r.ctx.Renderer().NewTextureFromRGBA(atlasSize, atlasSize, r.atlas.img.Pix)
	if err != nil {
		return err
	}
	r.atlas.dirty = false
	g.group, err = d.CreateBindGroup(&wgpu.BindGroupDescriptor{Layout: layout, Entries: []wgpu.BindGroupEntry{
		{Binding: 0, Sampler: g.texture.Sampler()}, {Binding: 1, TextureView: g.texture.View()},
	}})
	return err
}

func (r *Renderer) renderGPU() error {
	g := &r.gpu
	if g.pipeline == nil {
		if err := r.initGPU(); err != nil {
			return fmt.Errorf("goi: GPU setup: %w", err)
		}
	}
	if r.atlas.dirty {
		if err := g.texture.UpdateData(r.atlas.img.Pix); err != nil {
			return err
		}
		r.atlas.dirty = false
	}
	for i := range r.vertices {
		p := &r.vertices[i].Position
		p.X = 2*p.X/float32(r.bounds.Dx()) - 1
		p.Y = 1 - 2*p.Y/float32(r.bounds.Dy())
	}
	bytes := len(r.vertices) * int(unsafe.Sizeof(Vertex{}))
	if bytes > g.capacity {
		if g.buffer != nil {
			r.ctx.Renderer().WaitForGPU()
			g.buffer.Release()
		}
		g.capacity = max(65536, bytes*2)
		var err error
		g.buffer, err = r.device.CreateBuffer(&wgpu.BufferDescriptor{Size: uint64(g.capacity), Usage: gt.BufferUsageVertex | gt.BufferUsageCopyDst})
		if err != nil {
			return err
		}
	}
	if bytes > 0 {
		data := unsafe.Slice((*byte)(unsafe.Pointer(&r.vertices[0])), bytes)
		if err := r.device.Queue().WriteBuffer(g.buffer, 0, data); err != nil {
			return err
		}
	}
	view := r.ctx.SurfaceView()
	if view == nil {
		return nil
	}
	enc := r.ctx.CommandEncoder()
	if enc == nil {
		return fmt.Errorf("goi: GPU command encoder unavailable")
	}
	c := r.background
	pass, err := enc.BeginRenderPass(&wgpu.RenderPassDescriptor{ColorAttachments: []wgpu.RenderPassColorAttachment{{
		View: view, LoadOp: gt.LoadOpClear, StoreOp: gt.StoreOpStore,
		ClearValue: gt.Color{R: float64(c.R), G: float64(c.G), B: float64(c.B), A: float64(c.A)},
	}}})
	if err != nil {
		return err
	}
	if bytes > 0 {
		pass.SetPipeline(g.pipeline)
		pass.SetBindGroup(0, g.group, nil)
		pass.SetVertexBuffer(0, g.buffer, 0)
		for _, b := range r.batches {
			pass.SetScissorRect(gt.ScissorRect{X: uint32(b.clip.Min.X), Y: uint32(b.clip.Min.Y), Width: uint32(b.clip.Dx()), Height: uint32(b.clip.Dy())})
			pass.Draw(gt.DrawArgs{VertexCount: uint32(b.count), InstanceCount: 1, FirstVertex: uint32(b.first)})
		}
	}
	return pass.End()
}
