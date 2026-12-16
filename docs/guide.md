# Goi application guide

[Getting started](../README.md) · [Widget reference](widgets/README.md) · [Window controls](#window-controls) · [Styling](#style)

Goi is an immediate-mode Go GUI library for desktop windows. Write a frame function, keep your data in ordinary Go variables, and put an `if` around a button to handle its click. **The default build needs no SDL installation.** Optional backends include the original `sdl3`, [macOS Cocoa](#experimental-macos-goicocoa) and [Linux Wayland](#experimental-wayland-goiwayland).

## Run the demos

**Start with the widget gallery** to see every control in one window. From the repository root, run:

```sh
go run ./examples/showcase
```

Change the palette, switch between bars and dots, and move the slider to see the waveform respond. Drag the marker on the grid, or resize the window and watch the layout guide: `Fixed(160)` stays put while `Flex(1)` and `Flex(2)` divide the remaining width 1:2. The three main columns stack on narrow windows. **Reset all** restores the starting view.

Read [main.go](../examples/showcase/main.go) for nested columns, responsive layout, controls and local theme changes. [canvas.go](../examples/showcase/canvas.go) shows how to draw custom content and handle pointer input.

On the **Data** tab, select a station in the list or table and edit its multiline notes. Hover over the views for tooltips. Scroll each view independently, or resize the window to see the page scroll beneath the tabs. See [data.go](../examples/showcase/data.go).

On **Workspace**, open **View → Expand all**, select a station in the tree and drag the divider. The receiver group contains a toggle and a numeric gain field. Right-click the output button to open the same presets as the **Receiver** menu. On narrow windows the panes stack. See [workspace.go](../examples/showcase/workspace.go).

On **Pickers**, adjust the RGBA channels and select a broadcast date. **Simulate save** shows a spinner for two seconds followed by a temporary toast. See [pickers.go](../examples/showcase/pickers.go).

Open **Desktop** in the showcase to try file and folder pickers, Save As, file and URL launching, notifications, messages, confirmations and an optional tray icon. With `-tags goiwayland` on Linux or `-tags goicocoa` on macOS, drop files or folders into the window. See the [desktop API and example](desktop.md) and [platform parity checklist](platform-parity.md).

### Sound playback

Run `CGO_ENABLED=0 go run ./examples/sound` to play an [embedded chime](../examples/sound/main.go), change its volume, repeat it or stop it. The optional `github.com/loissascha/goi/sound` package works independently of the window and renderer. Importing Goi alone doesn't link the audio driver.

For a one-shot file, call `sound.Play("notification.wav")` and check its error. For an alarm, load the clip once and keep it for the lifetime of the app:

```go
// Import _ "embed" and "github.com/loissascha/goi/sound".
//go:embed alarm.wav
var alarmWAV []byte

func run() error {
    alarm, err := sound.LoadBytes(alarmWAV)
    if err != nil {
        return err
    }
    defer alarm.Close()
    alarm.SetVolume(0.5) // 0 = mute, 1 = full volume
    alarm.SetLoop(true)
    return goi.Run(goi.Options{Title: "Alarm"}, func(ui *goi.UI) {
        if ui.Button("ring", "Ring") {
            if err := alarm.Play(); err != nil {
                log.Print(err)
            }
        }
        if ui.Button("stop", "Dismiss") {
            alarm.Stop()
        }
    })
}
```

`sound.Load(path)` also returns a reusable clip. `Play` opens the default device, then playback continues asynchronously. Playing the same clip again restarts it; use separate clips to overlap sounds. Check `Playing()` for activity and `Err()` for a later playback failure. `Stop()` keeps the clip ready for reuse. `Close()` stops it and releases its data.

For a [tray app](#close-to-tray-or-start-without-a-window), keep the clip outside the window callback and call `Play` from a timer goroutine. Playback needs a running process but no open window or frame updates. A Go timer won't wake a sleeping computer.

Use short, uncompressed **8- or 16-bit PCM WAV** files with one or two channels. macOS uses AVFoundation, Windows uses WinMM, and Linux connects to PulseAudio or PipeWire's PulseAudio-compatible server. No external player or C compiler is required. To check the local audio device with muted playback, run `GOI_TEST_SOUND=1 CGO_ENABLED=0 go test -count=1 ./sound`.

### Close to tray or start without a window

On Linux with a StatusNotifier tray host, try either startup mode:

```sh
CGO_ENABLED=0 go run -tags goiwayland ./examples/showcase -tray
CGO_ENABLED=0 go run -tags goiwayland ./examples/showcase -tray-only
```

On macOS, try the [experimental AppKit backend](macos-bringup.md) with software rendering:

```sh
CGO_ENABLED=0 go run -tags goicocoa ./examples/showcase -tray
CGO_ENABLED=0 go run -tags goicocoa ./examples/showcase -tray-only
```

On macOS the app appears in the Dock and Cmd+Tab while its window is open, including when minimized or hidden. Closing the window returns it to menu-bar-only mode. Cmd+Q quits the application.

`-tray` opens the gallery immediately. `-tray-only` starts with just the mint tray icon. Choose **Open** or **Pages → Desktop** from the tray, close the window and reopen it. **Quit** exits the process. See [application lifetime and tray menus](desktop.md#application-lifetime-and-tray-menus) for `goi.NewApp`, shared icon and app ID defaults, and the difference between closing and quitting.

### Native (default)

Goi's renderer uses GoGPU for OS windows and wgpu for device access. No SDL code or binary is linked, embedded or extracted. Your machine still needs a desktop session and normal OS libraries/drivers. Linux uses X11 or Wayland (including system libraries such as libX11, libwayland-client and libxkbcommon as appropriate). Windows uses Win32 and macOS uses Cocoa. Graphics selection is automatic; options include Vulkan on Linux/Windows, Metal on macOS, Direct3D 12 on Windows, GLES and software where supported.

From the clone on Linux/macOS:

```sh
go run ./examples/todo
go run ./examples/images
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

### Experimental macOS (`goicocoa`)

Build against AppKit without cgo, SDL or GoGPU. Software rendering is the default. Set `Options.Renderer: "metal"` to draw directly into a Metal layer. All four demos accept `-renderer`.

```sh
CGO_ENABLED=0 go run -tags goicocoa ./examples/showcase -renderer metal -tray
CGO_ENABLED=0 go run -tags goicocoa ./examples/window -renderer metal
CGO_ENABLED=0 go run -tags goicocoa ./examples/canvas -renderer software -frames 4
```

Call `goi.Run` or `App.Run` from the main goroutine. Windows follow the display’s backing scale and, on macOS 14+, its refresh cadence. By default unchanged windows slow down to 10 callbacks per second after a short grace period. Set a positive `FrameInterval` for a fixed minimum interval and `IdleInterval` for an explicit idle policy. See [Cocoa implementation and tests](macos-bringup.md).

Build a locally signed Finder application:

```sh
go run ./cmd/goi-bundle -name "Goi Showcase" -id io.github.loissascha.GoiShowcase ./examples/showcase
open "dist/Goi Showcase.app"
```

See the [macOS packaging tutorial](macos-packaging.md) for your own project, PNG or ICNS icons, universal builds, signing and notarization.

### Experimental Wayland (`goiwayland`)

See [remaining Wayland gaps compared with Cocoa](wayland.md#remaining-gaps-compared-with-cocoa) for direct GPU presentation, idle pacing, editing and packaging.

See the [backend status and priorities](wayland.md) and [Wayland testing guide](wayland-testing.md) for implementation details, known gaps and checks on different desktops.

On a Linux Wayland desktop, run the same app with Goi's own window code:

```sh
CGO_ENABLED=0 go run -tags goiwayland ./examples/showcase
CGO_ENABLED=0 go run -tags goiwayland ./examples/canvas -frames 60
CGO_ENABLED=0 go build -tags goiwayland -o todo ./examples/todo
./todo
```

For your own application, replace `./examples/todo` with your main package. The tag is a **build-time** choice; the resulting executable needs no flags or bundled SDL runtime. `goi.Backend` reports `"goiwayland"` and the canvas demo prints `goiwayland renderer: software`. Omit `-frames 60` to interact with the canvas.

[`internal/backend/wayland`](../internal/backend/wayland) talks directly to the Wayland socket (`WAYLAND_DISPLAY`, normally under `XDG_RUNTIME_DIR`). It uses Linux shared memory for pixels and loads the desktop's `libxkbcommon.so.0` for keyboard layouts. This build uses neither SDL nor GoGPU. It requires a running Wayland compositor with `xdg-shell` and `wl_shm`; there is no X11 fallback.

**Supported:** one resizable window, compositor-paced software drawing, widgets, canvas triangles, pointer clicks and drags, wheel and touchpad scrolling, context-sensitive cursors, keyboard repeat, text selection and clipboard shortcuts, Tab navigation, `Options.Scale`, compositor-preferred integer scaling on `wl_surface` v6, and `OnClose`. Leave `Options.Renderer` empty or set it to `"software"`.

For [experimental GPU drawing](wayland.md#offscreen-opengl-es), set `Options.Renderer` to `"gles"` or run `CGO_ENABLED=0 go run -tags goiwayland ./examples/canvas -renderer gles`. This uses surfaceless EGL and OpenGL ES 3, then reads changed pixels back for shared-memory presentation.

**Limitations:** no public GPU device, IME, touchscreen input or fractional-scale protocol. Clipboard transfers require `wl_data_device_manager` and accept up to 1 MiB of UTF-8 text. Cursor shapes require `wp_cursor_shape_manager_v1`. Goi prefers server decorations and [draws its own title bar](#wayland-and-cocoa-title-bars) when necessary. Use the default backend for other platforms.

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

In PowerShell use `go build -tags sdl3 -o todo-sdl.exe ./examples/todo`. For your own application replace `./examples/todo` with your main package (often `.`). The SDL build tries Vulkan first, then platform alternatives. `Options.Renderer` only selects a graphics API **within** the built backend. `goi.Backend` reports `"native"` by default, or `"sdl3"`, `"goicocoa"` or `"goiwayland"` with the corresponding tag. Use one backend tag at a time; `sdl3` takes precedence. All backends share one `go.mod`.

### Optional: build without cgo

All four backends support builds without a C compiler. To guarantee a cgo-free build, for example in CI, run `CGO_ENABLED=0 go build ./examples/showcase` on Linux/macOS, or set `$env:CGO_ENABLED = "0"` in PowerShell before building. This setting is independent of backend selection.

## Where the backend code lives

Applications import `github.com/loissascha/goi` for every backend. Build tags select one adapter in [`internal/platform`](../internal/platform). The adapter connects the UI's frame callback, input queues and window state to the selected platform.

- [`internal/backend`](../internal/backend) contains Cocoa, Wayland, GoGPU and SDL3 window and event handling. The UI supplies input callbacks once per window. Widgets consume queued actions when the UI draws.
- [`internal/render`](../internal/render) holds the native display list, damage tracking and the software, wgpu, GLES and Metal rendering paths. Cocoa owns the Metal drawable and AppKit integration. SDL3 uses SDL's renderer directly.
- [`internal/titlebar`](../internal/titlebar) lays out client decorations and handles their gestures. The root package paints them using the public style callbacks.

## Window controls

`Options.MinWidth`, `MinHeight`, `MaxWidth` and `MaxHeight` set windowed size limits in logical pixels. Zero leaves a dimension unconstrained. Goi clamps the initial size to the limits. Set `FixedSize: true` to request a non-resizable window. `Maximized: true` starts maximized and cannot be combined with `FixedSize` or `Fullscreen`. Desktop window managers can override size hints.

```go
w := ui.Window()
state := w.State()
if ui.Button("full", "Toggle fullscreen") {
    w.SetFullscreen(!state.Fullscreen)
}
if ui.Button("save", "Save") {
    w.SetTitle("Notes — saved")
}
```

`ui.Window()` is valid during the frame callback, including in columns. `State()` reports `Title`, `Resizable`, `Focused`, `Maximized` and `Fullscreen`. Desktop state changes are asynchronous. Call `Minimize()`, `Maximize()` or `Restore()` on user actions. `Restore()` requests normal windowed mode. Wayland has no minimized-state query or unminimize request; reopen a minimized window from the desktop.

### Wayland and Cocoa title bars

`goi.DecorationsAuto` (the zero value) uses the native title bar on `goicocoa`. On `goiwayland` it asks the compositor for server decorations, falling back to Goi if unavailable or declined. `goi.DecorationsClient` lets Goi draw the title bar outside fullscreen on either backend. The default GoGPU and SDL3 builds keep their platform decorations.

Try the [window demo](../examples/window/main.go) with a custom gradient bar and left-hand controls, the standard Goi style, or automatic decorations. On Linux replace `goicocoa` with `goiwayland`.

```sh
CGO_ENABLED=0 go run -tags goicocoa ./examples/window
CGO_ENABLED=0 go run -tags goicocoa ./examples/window -standard
CGO_ENABLED=0 go run -tags goicocoa ./examples/window -auto
```

```go
bar := goi.DefaultTitleBar(goi.Dark())
bar.Height = 46
bar.CenterTitle = true
bar.ButtonRadius = 12
bar.Background = goi.Color{R: 28, G: 37, B: 62, A: 255}
bar.Left = []goi.WindowButton{goi.CloseButton}
bar.Right = []goi.WindowButton{goi.MinimizeButton, goi.MaximizeButton}
opts := goi.Options{
    Title: "Notebook", Decorations: goi.DecorationsClient, TitleBar: &bar,
}
```

Use `ui.Window().State().ClientDecorated` to see which mode is active. The title bar sits above the content: `ui.Height`, canvas coordinates and pointer positions stay content-relative. On macOS, drag the bar to move the window or double-click to zoom and restore. AppKit controls edge resizing, so `ResizeMargin` only applies to Wayland. See [custom drawing and behavior](wayland.md#client-decorations) for paint callbacks and layout details.

## Runtime icons

Pass a square `image.Image` (1–1024 pixels per side), such as a decoded PNG, to `Options.Icon`. Leave it `nil` for the desktop default. The [canvas example](../examples/canvas/main.go) supplies a 64×64 triangle.

```go
opts := goi.Options{
    Title: "Sketch",
    Icon:  icon,
    AppID: "io.example.Sketch", // optional, goiwayland only
}
```

| Backend | Where the running app can show the icon |
|---|---|
| Default (GoGPU) | X11, including XWayland. Goi scales images of 256 pixels or larger to 128×128 to fit GoGPU's X11 request. The current GoGPU version ignores runtime icons on native Wayland, Windows and macOS. |
| SDL3 | X11, Windows, macOS (application Dock icon) and Wayland with `xdg-toplevel-icon-v1`. |
| Goi Wayland | Wayland with `xdg-toplevel-icon-v1`. `AppID` defaults to the executable name. |
| Goi Cocoa | macOS application Dock icon while the window is open. `AppOptions.Icon` supplies the default for both the window and the tray; override either with `Options.Icon` or `TrayOptions.Icon`. |

If the desktop lacks runtime icon support, the app still opens. The desktop decides where icons appear. For an installed launcher, supply its icon separately through a Linux `.desktop` entry, Windows executable resource or macOS app bundle. On `goiwayland`, match the launcher filename to `AppID` (e.g. `io.example.Sketch.desktop`) and set `Icon=` in that file.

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

See the [widget reference](widgets/README.md) for individual examples.

The first string on each interactive control is its **ID**. Give each control a unique, stable ID independent of its display label. For reorderable lists use a record key, not the current index. Duplicate or empty IDs cause `Run` to return an error. Tab and Shift-Tab move focus in declaration order. Mouse-wheel scrolling is automatic when the page outgrows the window.

In a text field, click to place the caret or drag to select. Hold Shift with Left, Right, Home or End to extend the selection. Use Ctrl+A/C/X/V to select all, copy, cut and paste (Command on macOS). Typing or pasting replaces the selection. `TextField` strips pasted newlines; `TextArea` preserves them.

Keep the page and its values outside the frame callback. Here the tabs stay above a scrollable stack, with a separate scroll position for each page:

```go
var page int
var offsets [2]float32
var notes string

func frame(ui *goi.UI) {
    ui.Tabs("pages", []string{"Notes", "About"}, &page)
    ui.ScrollArea("content", 240, &offsets[page], func(body *goi.UI) {
        switch page {
        case 0:
            body.TextArea("notes", "Write here…", &notes, 160)
            body.Tooltip("notes", "Enter starts a new line")
        case 1:
            body.Label("About this app")
        }
    })
}
```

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

See the [gallery](../examples/showcase/main.go) for equal columns, nested header buttons and a live `Split` width comparison. The [TODO form](../examples/todo/main.go) pairs a flexible text field with a fixed-width button.

### Style

Leave `Options.Theme` nil to use the system appearance when the window opens.
Goi checks the Windows app theme, macOS appearance, or Linux XDG Settings portal.
It defaults to dark when no preference is available. Open windows keep their theme.

For custom colors, call `goi.PrefersDark()` at startup and pass `Options{Theme: &theme}`.
An explicit theme skips the automatic lookup:

```go
theme := goi.Light()
if goi.PrefersDark() {
    theme = goi.Dark()
    theme.Accent = goi.Color{R: 236, G: 165, B: 80, A: 255}
} else {
    theme.Accent = goi.Color{R: 145, G: 76, B: 10, A: 255}
}
theme.Padding, theme.Gap = 24, 10
theme.Height, theme.FontSize = 44, 18
theme.Radius = 10
```

Use `Options.Scale` for an extra zoom factor. `Options.Font` accepts font bytes (for example via `go:embed`); the default Go Regular font is included. Set `ui.Theme` colors temporarily within a frame to style a section.

### Images, backgrounds and panels

Use `ui.Image(photo, 180)` for a row, `ui.Background(goi.ImageBackground(photo))` for wallpaper, or `ui.Panel` to group widgets on a colored, gradient or image surface. Backgrounds paint in declaration order, so put the window background first.

The [image demo](../examples/images/main.go) works without assets. Pass a file to try your own: `go run ./examples/images photo.jpg`. See [images, backgrounds and panels](widgets/images.md) for decoding, fitting, rounded corners and custom drawing.

### Custom graphics

`examples/canvas/main.go` builds with all four backends. Use `*goi.Renderer` for canvas and `OnClose` callbacks, and `goi.Point`, `goi.Vertex`, `goi.FloatColor` and `goi.Rect` for portable geometry. `RenderGeometry(nil, vertices, indices)` draws colored triangles; nil indices select consecutive triples. `SetDrawColor` and `RenderFillRect` work in all builds. Coordinates are window-relative; `Pointer.X/Y` are canvas-relative.

`goi.Vulkan(renderer)` returns borrowed Vulkan handles and `ok`. On other graphics APIs, including the experimental software backend, `ok` is false. Guard GoGPU-specific code with `//go:build !sdl3 && !goiwayland` and SDL-specific code with `//go:build sdl3` (follow each with a blank line).

- **Native:** `renderer.Device()` exposes the borrowed wgpu device. Goi batches canvas geometry and widgets into a shared render pass. Direct GPU work must manage its own resources and synchronization. Use `ui.ImageTexture(img)` for textured triangles across backends. Avoid importing `ebitengine/purego` in this build: its no-CGO runtime conflicts with GoGPU's `goffi` on Linux.
- **SDL3:** `goi.Renderer` aliases `sdl.Renderer`, so existing SDL callbacks work with the tag. SDL exposes additional texture operations and [renderer properties](https://wiki.libsdl.org/SDL3/SDL_GetRendererProperties). The tagged demo calls Vulkan through `vkGetInstanceProcAddr`.

The backend owns presentation and the device. Native passes need their own viewport/scissor. When mixing APIs on SDL, flush queued SDL draws with `renderer.Flush()` and restore changed render state. Flushing does **not** mean GPU completion. Register `Options.OnClose` to release application GPU resources before the device is destroyed.

For work on the experimental backend, start with the [Wayland implementation map](wayland.md#implementation-map).
