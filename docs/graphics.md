# Custom graphics

[Application guide](guide.md) · [Widgets and layout](widgets/README.md)

Use [Image, Background and Panel](widgets/images.md) for ordinary pictures and fills. Use [Canvas](widgets/canvas.md) for custom drawing or [InteractiveCanvas](widgets/interactive-canvas.md) for pointer input.

[The canvas demo](../examples/canvas/main.go) builds with all four backends. Use `*goi.Renderer` for canvas and `OnClose` callbacks, and `goi.Point`, `goi.Vertex`, `goi.FloatColor` and `goi.Rect` for portable geometry. `RenderGeometry(nil, vertices, indices)` draws colored triangles; nil indices select consecutive triples. `SetDrawColor` and `RenderFillRect` work in all builds. Coordinates are window-relative; `Pointer.X/Y` are canvas-relative.

`goi.Vulkan(renderer)` returns borrowed Vulkan handles and `ok`. On other graphics APIs, including the experimental software backend, `ok` is false. Guard GoGPU-specific code with `//go:build !sdl3 && !goiwayland && !(darwin && goicocoa)` and SDL-specific code with `//go:build sdl3` (follow each with a blank line).

- **Native:** `renderer.Device()` exposes the borrowed wgpu device. Goi batches canvas geometry and widgets into a shared render pass. Direct GPU work must manage its own resources and synchronization. Use `ui.ImageTexture(img)` for textured triangles across backends. Avoid importing `ebitengine/purego` in this build: its no-CGO runtime conflicts with GoGPU's `goffi` on Linux.
- **SDL3:** `goi.Renderer` aliases `sdl.Renderer`, so existing SDL callbacks work with the tag. SDL exposes additional texture operations and [renderer properties](https://wiki.libsdl.org/SDL3/SDL_GetRendererProperties). The tagged demo calls Vulkan through `vkGetInstanceProcAddr`.

The backend owns presentation and the device. Native passes need their own viewport/scissor. When mixing APIs on SDL, flush queued SDL draws with `renderer.Flush()` and restore changed render state. Flushing does **not** mean GPU completion. Register `Options.OnClose` to release application GPU resources before the device is destroyed.

For work on the experimental backend, start with the [Wayland implementation map](wayland.md#implementation-map).
