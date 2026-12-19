//go:build !sdl3 && (gogpu || (!linux && !darwin && !windows && !js) || android || ios)

package wgpu

import (
	"fmt"
	"unsafe"

	"github.com/gogpu/gogpu"
	gt "github.com/gogpu/gputypes"
	gpu "github.com/gogpu/wgpu"
	"github.com/gogpu/wgpu/hal"
	"github.com/loissascha/goi/internal/render"
	"github.com/loissascha/goi/internal/render/software"
)

type Presenter struct {
	ctx     *gogpu.Context
	device  *gpu.Device
	gpu     gpuPipeline
	surface *gogpu.Texture
	history render.History
}

// Device returns the borrowed wgpu device. Do not release it.
func (r *Presenter) Device() *gpu.Device   { return r.device }
func (r *Presenter) Name() (string, error) { return r.ctx.Backend(), nil }
func (r *Presenter) Close() {
	r.gpu.close()
	if r.surface != nil {
		r.surface.Destroy()
	}
}

func (r *Presenter) Bind(ctx *gogpu.Context, device *gpu.Device) {
	r.ctx, r.device = ctx, device
}

func (r *Presenter) Present(f *render.Frame) error {
	if r.device.HAL().Kind != hal.KindSoftware {
		return r.renderGPU(f)
	}
	if r.surface != nil && f.Pixels.Bounds() != f.Bounds {
		r.surface.Destroy()
		r.surface = nil
	}
	// Keep the last software image and texture across follow-up frames.
	// Even when the pixels match, a new swapchain image needs presentation.
	damage := software.Redraw(f, &r.history)
	var err error
	if r.surface == nil {
		r.surface, err = r.ctx.Renderer().NewTextureFromRGBA(f.Bounds.Dx(), f.Bounds.Dy(), f.Pixels.Pix)
	} else if !damage.Empty() {
		err = r.surface.UpdateData(f.Pixels.Pix)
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
    let color = in.color * textureSample(atlas, glyphSampler, in.uv);
    return vec4<f32>(color.rgb * color.a, color.a);
}`

type gpuPipeline struct {
	pipeline      *gpu.RenderPipeline
	layout        *gpu.BindGroupLayout
	width, height int
	group         *gpu.BindGroup
	texture       *gogpu.Texture
	buffer        *gpu.Buffer
	capacity      int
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
	if g.layout != nil {
		g.layout.Release()
	}
	if g.texture != nil {
		g.texture.Destroy()
	}
}

func (r *Presenter) initGPU(f *render.Frame) error {
	d, g := r.device, &r.gpu
	shader, err := d.CreateShaderModule(&gpu.ShaderModuleDescriptor{WGSL: uiShader})
	if err != nil {
		return err
	}
	defer shader.Release()
	layout, err := d.CreateBindGroupLayout(&gpu.BindGroupLayoutDescriptor{Entries: []gt.BindGroupLayoutEntry{
		{Binding: 0, Visibility: gt.ShaderStageFragment, Sampler: &gt.SamplerBindingLayout{Type: gt.SamplerBindingTypeFiltering}},
		{Binding: 1, Visibility: gt.ShaderStageFragment, Texture: &gt.TextureBindingLayout{SampleType: gt.TextureSampleTypeFloat, ViewDimension: gt.TextureViewDimension2D}},
	}})
	if err != nil {
		return err
	}
	g.layout = layout
	pl, err := d.CreatePipelineLayout(&gpu.PipelineLayoutDescriptor{BindGroupLayouts: []*gpu.BindGroupLayout{layout}})
	if err != nil {
		return err
	}
	defer pl.Release()
	blend := gt.BlendComponent{Operation: gt.BlendOperationAdd, SrcFactor: gt.BlendFactorOne, DstFactor: gt.BlendFactorOneMinusSrcAlpha}
	g.pipeline, err = d.CreateRenderPipeline(&gpu.RenderPipelineDescriptor{
		Layout: pl,
		Vertex: gpu.VertexState{Module: shader, EntryPoint: "vs_main", Buffers: []gt.VertexBufferLayout{{
			ArrayStride: uint64(unsafe.Sizeof(render.Vertex{})), StepMode: gt.VertexStepModeVertex,
			Attributes: []gt.VertexAttribute{
				{Format: gt.VertexFormatFloat32x2, ShaderLocation: 0},
				{Format: gt.VertexFormatFloat32x4, ShaderLocation: 1, Offset: 8},
				{Format: gt.VertexFormatFloat32x2, ShaderLocation: 2, Offset: 24},
			},
		}}},
		Primitive: gt.PrimitiveState{Topology: gt.PrimitiveTopologyTriangleList, CullMode: gt.CullModeNone},
		Fragment: &gpu.FragmentState{Module: shader, EntryPoint: "fs_main", Targets: []gt.ColorTargetState{{
			Format: r.ctx.Format(), WriteMask: gt.ColorWriteMaskAll, Blend: &gt.BlendState{Color: blend, Alpha: blend},
		}}},
	})
	if err != nil {
		return err
	}
	return nil
}

func (r *Presenter) resizeAtlas(f *render.Frame) error {
	g := &r.gpu
	w, h := f.Atlas.Rect.Dx(), f.Atlas.Rect.Dy()
	opts := gogpu.DefaultTextureOptions()
	// Match the software, GLES and Metal paths. Linear sampling would
	// interpolate adjacent atlas entries at the edge of a scaled image.
	opts.MinFilter, opts.MagFilter = gt.FilterModeNearest, gt.FilterModeNearest
	texture, err := r.ctx.Renderer().NewTextureFromRGBAWithOptions(w, h, f.Atlas.Pix, opts)
	if err != nil {
		return err
	}
	group, err := r.device.CreateBindGroup(&gpu.BindGroupDescriptor{Layout: g.layout, Entries: []gpu.BindGroupEntry{
		{Binding: 0, Sampler: texture.Sampler()}, {Binding: 1, TextureView: texture.View()},
	}})
	if err != nil {
		texture.Destroy()
		return err
	}
	if g.texture != nil {
		r.ctx.Renderer().WaitForGPU()
		g.group.Release()
		g.texture.Destroy()
	}
	g.texture, g.group, g.width, g.height = texture, group, w, h
	f.AtlasDirty = false
	return nil
}

func (r *Presenter) renderGPU(f *render.Frame) error {
	g := &r.gpu
	if g.pipeline == nil {
		if err := r.initGPU(f); err != nil {
			return fmt.Errorf("goi: GPU setup: %w", err)
		}
	}
	if g.width != f.Atlas.Rect.Dx() || g.height != f.Atlas.Rect.Dy() {
		if err := r.resizeAtlas(f); err != nil {
			return err
		}
	} else if f.AtlasDirty {
		if err := g.texture.UpdateData(f.Atlas.Pix); err != nil {
			return err
		}
		f.AtlasDirty = false
	}
	for i := range f.Vertices {
		p := &f.Vertices[i].Position
		p.X = 2*p.X/float32(f.Bounds.Dx()) - 1
		p.Y = 1 - 2*p.Y/float32(f.Bounds.Dy())
	}
	data := f.VertexBytes()
	bytes := len(data)
	if bytes > g.capacity {
		if g.buffer != nil {
			r.ctx.Renderer().WaitForGPU()
			g.buffer.Release()
		}
		g.capacity = max(65536, bytes*2)
		var err error
		g.buffer, err = r.device.CreateBuffer(&gpu.BufferDescriptor{Size: uint64(g.capacity), Usage: gt.BufferUsageVertex | gt.BufferUsageCopyDst})
		if err != nil {
			return err
		}
	}
	if bytes > 0 {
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
	c := f.Background
	pass, err := enc.BeginRenderPass(&gpu.RenderPassDescriptor{ColorAttachments: []gpu.RenderPassColorAttachment{{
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
		for _, b := range f.Batches {
			pass.SetScissorRect(gt.ScissorRect{X: uint32(b.Clip.Min.X), Y: uint32(b.Clip.Min.Y), Width: uint32(b.Clip.Dx()), Height: uint32(b.Clip.Dy())})
			pass.Draw(gt.DrawArgs{VertexCount: uint32(b.Count), InstanceCount: 1, FirstVertex: uint32(b.First)})
		}
	}
	return pass.End()
}
