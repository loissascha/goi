package goi

import "github.com/Zyko0/go-sdl3/sdl"

// VulkanContext contains borrowed Vulkan handles. The renderer owns the device,
// queues, surface and swapchain. Use GraphicsFamily for application command pools.
type VulkanContext struct {
	Instance, PhysicalDevice, Device uintptr
	GraphicsFamily                   uint32
	GetInstanceProcAddr              uintptr
}

// Vulkan returns the native context of an SDL Vulkan canvas renderer.
// Other backends return ok=false.
func Vulkan(r *sdl.Renderer) (ctx VulkanContext, ok bool) {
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
