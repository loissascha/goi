package main

import (
	"flag"
	"fmt"
	"log"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/ebitengine/purego"
	"github.com/loissascha/goi"
)

func main() {
	driver := flag.String("renderer", "", "SDL renderer (e.g. vulkan)")
	frames := flag.Int("frames", 0, "close after this many frames; zero runs interactively")
	flag.Parse()
	count := 0
	height := float32(180)
	err := goi.Run(goi.Options{Title: "GPU canvas", Renderer: *driver}, func(u *goi.UI) {
		u.Label("Drag the triangle tip. Adjust the canvas height below.")
		u.InteractiveCanvas("preview", height, func(r *sdl.Renderer, b goi.Rect, p goi.Pointer) error {
			if count == 0 {
				name, err := r.Name()
				if err != nil {
					return err
				}
				fmt.Println("SDL renderer:", name)
				if name == "vulkan" {
					ctx, ok := goi.Vulkan(r)
					if !ok {
						return fmt.Errorf("missing native Vulkan context")
					}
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
				}
			}
			tip := sdl.FPoint{X: b.X + b.W/2, Y: b.Y + 10}
			if p.Held {
				tip = sdl.FPoint{X: b.X + p.X, Y: b.Y + p.Y}
			}
			return r.RenderGeometry(nil, []sdl.Vertex{
				{Position: tip, Color: sdl.FColor{R: 1, G: 0.65, B: 0.5, A: 1}},
				{Position: sdl.FPoint{X: b.X + 10, Y: b.Y + b.H - 10}, Color: sdl.FColor{G: 0.8, B: 0.7, A: 1}},
				{Position: sdl.FPoint{X: b.X + b.W - 10, Y: b.Y + b.H - 10}, Color: sdl.FColor{R: 0.4, B: 1, A: 1}},
			}, nil)
		})
		u.Slider("height", &height, 80, 400)
		count++
		if *frames > 0 && count >= *frames {
			u.Close()
		}
	})
	if err != nil {
		log.Fatal(err)
	}
}
