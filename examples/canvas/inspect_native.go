//go:build !sdl3

package main

import (
	"fmt"
	"github.com/loissascha/goi"
)

func inspect(ctx goi.VulkanContext) error {
	fmt.Println("Vulkan graphics queue family:", ctx.GraphicsFamily)
	return nil
}
