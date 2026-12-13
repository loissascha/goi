# Goi

Goi is an immediate-mode Go GUI library for native desktop windows. Write a frame function, keep your data in ordinary Go variables, and put an `if` around a button to handle its click. The default renderer tries Vulkan first. The same widgets run on the fallback renderers.

## Run the demos

Use the Go toolchain specified in `go.mod` and install the **SDL 3.4 runtime** matching your program's architecture. No C compiler, SDL headers, Vulkan SDK, SDL_ttf or webview is needed.

| OS | Runtime setup |
|---|---|
| Linux | Install your distribution's SDL3 runtime (`libSDL3.so.0`, version 3.4 or compatible newer). Run in a desktop session. A Vulkan loader and working Vulkan driver enable the preferred backend. |
| macOS | Install SDL3, e.g. `brew install sdl3`. If the library is outside the loader search path, set `Options.Library` to the full path to `libSDL3.dylib`, or run the demo with `DYLD_LIBRARY_PATH="$(brew --prefix sdl3)/lib"`. Metal is the first fallback. |
| Windows | Download the matching [SDL3 runtime](https://github.com/libsdl-org/SDL/releases), extract `SDL3.dll` next to the built `.exe`, then launch it. Direct3D is the first fallback. |

From the clone on Linux/macOS:

```sh
CGO_ENABLED=0 go run ./examples/todo
CGO_ENABLED=0 go run ./examples/canvas
```

In PowerShell:

```powershell
$env:CGO_ENABLED = "0"
go build -o todo.exe ./examples/todo
# Place SDL3.dll beside todo.exe.
.\todo.exe
```

The TODO example lets you add tasks with Enter, toggle them, scroll the list and clear completed tasks. Tasks live in memory. The canvas example prints the actual renderer, draws a draggable gradient triangle, and lets you change its height. To test a **specific** backend without silent fallback:

```sh
go run ./examples/canvas -renderer vulkan -frames 4
go run ./examples/canvas -renderer software -frames 4
```

## A complete app

```go
package main

import (
    "fmt"
    "log"

    "github.com/loissascha/goi"
)

func main() {
    count := 0
    err := goi.Run(goi.Options{Title: "Counter"}, func(ui *goi.UI) {
        ui.Label(fmt.Sprintf("Count: %d", count))
        if ui.Button("increment", "Add one") {
            count++
        }
    })
    if err != nil {
        log.Fatal(err)
    }
}
```

Call `Run` from `main`. The callback runs on the window thread; don't block it with I/O. For background work, send results through a channel and apply them in the frame callback. The `*UI` is valid for one frame.

### Controls and layout

| Method | Use |
|---|---|
| `Label`, `Separator`, `Progress` | Display text, divide sections, show a fraction from 0 to 1. |
| `Button` | Returns true on activation. |
| `Checkbox`, `Slider` | Pass a pointer to the application value. |
| `Radio` | Pass the selected condition; assign your value on activation. |
| `Select`, `Disclosure` | Inline option picker and collapsible section. You own the expanded flag. |
| `TextField` | Single-line UTF-8 input; supports arrows, Home/End, Delete/Backspace and paste. Returns true on Enter. |
| `Row` | Each function builds a column. Columns share the available width; the next widget starts below the tallest one. |
| `Canvas`, `InteractiveCanvas` | Reserve a height for your own rendering; the interactive version supplies pointer coordinates and capture. |

The first string on each interactive control is its **ID**. Give each control a unique, stable ID independent of its display label. For reorderable lists use a record key, not the current index. Duplicate or empty IDs cause `Run` to return an error. Tab and Shift-Tab move focus in declaration order. Mouse-wheel scrolling is automatic when the page outgrows the window.

Widgets stack vertically by default. Use `ui.Width` to choose between stacked controls and a `Row` at a breakpoint (see `examples/todo/main.go`). Dimensions, pointer positions and canvas bounds are logical units; Goi uses the display scale for coordinates and rasterizes fonts at the corresponding pixel size.

### Style

Start from `goi.Dark()` or `goi.Light()`, change just the fields you need, and pass `Options{Theme: &theme}`:

```go
theme := goi.Dark()
theme.Accent = goi.Color{R: 236, G: 165, B: 80, A: 255}
theme.Padding, theme.Gap = 24, 10
theme.Height, theme.FontSize = 44, 18
theme.Radius = 10
```

Use `Options.Scale` for an extra zoom factor. `Options.Font` accepts font bytes (for example via `go:embed`); the default Go Regular font is included. Set `ui.Theme` colors temporarily within a frame to style a section.

### Custom graphics

`examples/canvas/main.go` shows two levels of access: drawing a triangle through SDL's renderer, and a direct Vulkan call through `vkGetInstanceProcAddr`. For simple art or image previews, call `RenderGeometry` or `RenderTexture` inside a canvas. SDL coordinates are window-relative, while `Pointer.X/Y` are relative to the canvas. The canvas clip applies to SDL draws.

For native Vulkan work, call `goi.Vulkan(renderer)` in the callback. Its `ok` result indicates whether the active renderer exposes a Vulkan device. The instance, physical device, logical device and graphics queue family are borrowed. Use these to create application-owned resources. SDL also exposes backend-specific texture properties (`SDL.texture.vulkan.texture` for the underlying `VkImage`). See [SDL renderer properties](https://wiki.libsdl.org/SDL3/SDL_GetRendererProperties) and [texture properties](https://wiki.libsdl.org/SDL3/SDL_GetTextureProperties).

When mixing APIs, flush queued SDL draws with `renderer.Flush()` at the handoff, manage native synchronization and image layouts, and restore changed render state. Flushing does **not** mean GPU completion. Native passes need their own viewport/scissor; SDL owns presentation. Register `Options.OnClose` to release application GPU resources before the device is destroyed. Keep resources across frames rather than allocating textures or pipelines every draw.

See [STATUS.md](STATUS.md) for what has actually run, limitations and handoff notes, and [PLAN.md](PLAN.md) for the original plan.
