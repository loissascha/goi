package goi

// VulkanContext contains borrowed Vulkan handles. The renderer owns the device,
// queues, surface and swapchain. Use GraphicsFamily for application command pools.
type VulkanContext struct {
	Instance, PhysicalDevice, Device uintptr
	GraphicsFamily                   uint32
	GetInstanceProcAddr              uintptr
}
