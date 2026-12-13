# Goi

Goi is an immediate-mode Go GUI library for desktop windows. Write a frame function, keep your data in ordinary Go variables, and put an `if` around a button to handle its click. **The default build needs no SDL installation.** Rebuild with `-tags sdl3` to use the original SDL backend instead.

## Run the demos

**Start with the widget gallery** to see every control in one window. From the repository root, run:

```sh
go run ./examples/showcase
```

Change the palette, switch between bars and dots, and move the slider to see the waveform respond. Drag the marker on the grid, or resize the window and watch the layout guide: `Fixed(160)` stays put while `Flex(1)` and `Flex(2)` divide the remaining width 1:2. The three main columns stack on narrow windows. **Reset all** restores the starting view.

Read [main.go](examples/showcase/main.go) for nested columns, responsive layout, controls and local theme changes. [canvas.go](examples/showcase/canvas.go) shows how to draw custom content and handle pointer input.

### Native (default)

Goi's renderer uses GoGPU for OS windows and wgpu for device access. No SDL code or binary is linked, embedded or extracted. Your machine still needs a desktop session and normal OS libraries/drivers. Linux uses X11 or Wayland (including system libraries such as libX11, libwayland-client and libxkbcommon as appropriate). Windows uses Win32 and macOS uses Cocoa. Graphics selection is automatic; options include Vulkan on Linux/Windows, Metal on macOS, Direct3D 12 on Windows, GLES and software where supported.

From the clone on Linux/macOS:

```sh
go run ./examples/todo
go run ./examples/canvas
```

In PowerShell:

```powershell
go build -o todo.exe ./examples/todo
.\todo.exe
```

The TODO example lets you add tasks with Enter, toggle them, scroll the list and clear completed tasks. Tasks live in memory. The canvas example prints the build backend and actual graphics API, draws a draggable gradient triangle, and lets you change its height. Request a graphics API with `Options.Renderer` or the demo flag:

```sh
go run ./examples/canvas -renderer vulkan -frames 4
go run ./examples/canvas -renderer software -frames 4
```

### SDL3 (optional fallback)

If you encounter a native backend bug, rebuild the same app with `-tags sdl3`. Install the **SDL 3.4 runtime** matching the target architecture on machines running this variant:

| OS | SDL runtime setup |
|---|---|
| Linux | Install your distribution's `libSDL3.so.0` (3.4 or compatible newer). |
| macOS | `brew install sdl3`. If needed, set `Options.Library` to the full path to `libSDL3.dylib` or set `DYLD_LIBRARY_PATH="$(brew --prefix sdl3)/lib"`. |
| Windows | Extract the matching [SDL3 runtime](https://github.com/libsdl-org/SDL/releases) `SDL3.dll` beside your built `.exe`. |

```sh
go run -tags sdl3 ./examples/showcase
go run -tags sdl3 ./examples/todo
go run -tags sdl3 ./examples/canvas -renderer software
go build -tags sdl3 -o todo-sdl ./examples/todo
```

In PowerShell use `go build -tags sdl3 -o todo-sdl.exe ./examples/todo`. For your own application replace `./examples/todo` with your main package (often `.`). The SDL build tries Vulkan first, then platform alternatives. The tag is a compile-time choice; `Options.Renderer` only selects a graphics API **within** the built backend. `goi.Backend` reports `"native"` or `"sdl3"`. Both sets of dependencies appear in `go.mod` because Go maintains one module for all build tags.

### Optional: build without cgo

Both backends support builds without a C compiler. The commands above use Go's default settings (`go env CGO_ENABLED`). To guarantee a cgo-free build, for example in CI, run `CGO_ENABLED=0 go build ./examples/showcase` on Linux/macOS, or set `$env:CGO_ENABLED = "0"` in PowerShell before building. This setting is independent of the `sdl3` tag.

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

Call `Run` from `main`. The frame callback runs on the rendering thread; don't block it with I/O. For background work, send results through a channel and apply them in the frame callback. The `*UI` is valid for one frame.

### Controls and layout

| Method | Use |
|---|---|
| `Label`, `Separator`, `Progress` | Display text, divide sections, show a fraction from 0 to 1. |
| `Button` | Returns true on activation. |
| `Checkbox`, `Slider` | Pass a pointer to the application value. |
| `Radio` | Pass the selected condition; assign your value on activation. |
| `Select`, `Disclosure` | Inline option picker and collapsible section. You own the expanded flag. |
| `TextField` | Single-line UTF-8 input; supports arrows, Home/End, Delete/Backspace and paste. Returns true on Enter. |
| `Columns(n)` | Create `n` equal-width regions. Each is a `*goi.UI` with its own vertical stack. |
| `Split` | Mix `goi.Fixed(width)` and `goi.Flex(weight)` for custom column widths. |
| `Row` | Original callback-based layout, still supported. |
| `Canvas`, `InteractiveCanvas` | Reserve a height for your own rendering; the interactive version supplies pointer coordinates and capture. |

The first string on each interactive control is its **ID**. Give each control a unique, stable ID independent of its display label. For reorderable lists use a record key, not the current index. Duplicate or empty IDs cause `Run` to return an error. Tab and Shift-Tab move focus in declaration order. Mouse-wheel scrolling is automatic when the page outgrows the window.

### Columns and responsive layouts

Widgets stack vertically by default. `Columns` gives you side-by-side stacks with the same API as the parent. Pass each one to a helper or draw directly into it:

```go
cols := ui.Columns(3)
g.inputs(cols[0])
g.settings(cols[1])
g.preview(cols[2])

ui.Separator() // Below the tallest column, including nested groups.
```

For unequal widths, use `Split`. In this example the button gets 110 logical units and the field takes the rest. Below the breakpoint both controls use the parent, so they stack without duplicating any widget code:

```go
field, button := ui, ui
if ui.Width >= 420 {
    form := ui.Split(goi.Flex(1), goi.Fixed(110))
    field, button = form[0], form[1]
}
submitted := field.TextField("draft", "What needs doing?", &draft)
if button.Button("add", "Add task") || submitted {
    // Add the task.
}
```

`Split` reserves `Theme.Gap` between columns, then fixed widths. `Flex(2)` takes twice the remaining space of `Flex(1)`. With only fixed columns, unused space stays on the right. If fixed widths exceed the available space, they shrink proportionally and flexible columns get zero width. Switch to a stacked layout before controls become too narrow.

- **Nesting:** `ui.Width` is the window width at the root and the allocated width inside a column. Each column inherits a copy of the parent theme. All dimensions use logical units.
- **Lifetime:** The next widget or layout group on the parent finishes its columns. Use the handles before that point and only in the current frame. No `EndRow` is needed.
- **Input:** IDs are shared across regions. Keep IDs stable when rearranging widgets to preserve focus. Tab order follows declaration order.

See the [gallery](examples/showcase/main.go) for equal columns, nested header buttons and a live `Split` width comparison. The [TODO form](examples/todo/main.go) pairs a flexible text field with a fixed-width button.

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

`examples/canvas/main.go` builds unchanged with either tag. Use `*goi.Renderer` for canvas and `OnClose` callbacks, and `goi.Point`, `goi.Vertex`, `goi.FloatColor` and `goi.Rect` for portable geometry. `RenderGeometry(nil, vertices, indices)` draws colored triangles; nil indices select consecutive triples. `SetDrawColor` and `RenderFillRect` work in both builds. Coordinates are window-relative; `Pointer.X/Y` are canvas-relative.

`goi.Vulkan(renderer)` returns borrowed Vulkan handles and `ok` in either build. On other graphics APIs `ok` is false. Keep backend-specific operations in separate files starting with `//go:build !sdl3` and `//go:build sdl3` (follow each with a blank line), like the canvas example.

- **Native:** `renderer.Device()` exposes the borrowed wgpu device. Goi batches canvas geometry and widgets into a shared render pass. Direct GPU work must manage its own resources and synchronization. Native `RenderGeometry` currently supports untextured triangles. Avoid importing `ebitengine/purego` in this build: its no-CGO runtime conflicts with GoGPU's `goffi` on Linux.
- **SDL3:** `goi.Renderer` aliases `sdl.Renderer`, so existing SDL callbacks work with the tag. SDL exposes additional texture operations and [renderer properties](https://wiki.libsdl.org/SDL3/SDL_GetRendererProperties). The tagged demo calls Vulkan through `vkGetInstanceProcAddr`.

The backend owns presentation and the device. Native passes need their own viewport/scissor. When mixing APIs on SDL, flush queued SDL draws with `renderer.Flush()` and restore changed render state. Flushing does **not** mean GPU completion. Register `Options.OnClose` to release application GPU resources before the device is destroyed.

See [STATUS.md](STATUS.md) for what has actually run, limitations and handoff notes, and [PLAN.md](PLAN.md) for the original plan.
