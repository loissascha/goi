//go:build sdl3

package platform

import (
	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/internal/backend/sdl3"
)

const Backend = "sdl3"

type Renderer = sdl.Renderer
type Texture = sdl.Texture
type Vertex = sdl.Vertex
type Point = sdl.FPoint
type FloatColor = sdl.FColor
type Rect = sdl.FRect
type ClipRect = sdl.Rect

func NewGlyphTexture(r *Renderer, w, h int, pixels []byte) (*Texture, error) {
	t, err := r.CreateTexture(sdl.PIXELFORMAT_RGBA32, sdl.TEXTUREACCESS_STATIC, w, h)
	if err != nil {
		return nil, err
	}
	if err = t.Update(nil, pixels, int32(4*w)); err == nil {
		err = t.SetBlendMode(sdl.BLENDMODE_BLEND)
	}
	if err != nil {
		t.Destroy()
		return nil, err
	}
	return t, nil
}

type VulkanContext struct {
	Instance, PhysicalDevice, Device uintptr
	GraphicsFamily                   uint32
	GetInstanceProcAddr              uintptr
}

func Vulkan(r *Renderer) (ctx VulkanContext, ok bool) {
	props := r.Properties()
	ctx.Device = uintptr(props.PointerProperty("SDL.renderer.vulkan.device"))
	if ctx.Device == 0 {
		return ctx, false
	}
	ctx.Instance = uintptr(props.PointerProperty("SDL.renderer.vulkan.instance"))
	ctx.PhysicalDevice = uintptr(props.PointerProperty("SDL.renderer.vulkan.physical_device"))
	family := props.NumberProperty("SDL.renderer.vulkan.graphics_queue_family_index", -1)
	proc, err := sdl.Vulkan_GetVkGetInstanceProcAddr()
	ctx.GraphicsFamily = uint32(family)
	ctx.GetInstanceProcAddr = uintptr(proc)
	return ctx, err == nil && family >= 0 && ctx.Instance != 0 && ctx.PhysicalDevice != 0
}

func Run(config backend.Config, library string, setWake func(func()), draw func(*Renderer, float32, float32, float32) (bool, bool, error), closeFrame func(*Renderer)) error {
	return sdl3.Run(config, library, setWake, draw, closeFrame)
}
