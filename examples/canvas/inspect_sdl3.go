//go:build sdl3

package main

import (
	"fmt"
	"github.com/ebitengine/purego"
	"github.com/loissascha/goi"
)

func inspect(ctx goi.VulkanContext) error {
	var lookup func(uintptr, string) uintptr
	purego.RegisterFunc(&lookup, ctx.GetInstanceProcAddr)
	proc := lookup(ctx.Instance, "vkGetPhysicalDeviceFormatProperties")
	if proc == 0 {
		return fmt.Errorf("missing Vulkan format query")
	}
	var query func(uintptr, uint32, *[3]uint32)
	purego.RegisterFunc(&query, proc)
	var features [3]uint32
	query(ctx.PhysicalDevice, 37, &features) // VK_FORMAT_R8G8B8A8_UNORM
	fmt.Printf("RGBA8 optimal-tiling features: %#x\n", features[1])
	return nil
}
