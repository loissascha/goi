# Backends and renderers

[Application guide](guide.md) · [Widgets and layout](widgets/README.md)

`go build .` selects the platform default. The `sdl3` tag takes precedence over platform tags. `goi.Backend` reports the compiled backend. Leave `Options.Renderer` empty for its default.

Set `goi.Options{Renderer: "auto"}` to prefer acceleration across platforms without changing build flags. Native desktop windows try OpenGL ES 3 on Linux, Direct3D 11 on Windows (hardware, then WARP), or Metal on macOS. If device initialization fails, the same window uses software rendering. Explicit desktop renderer names still report initialization errors. Errors after startup are returned to the application.

On the web, `"auto"` follows the existing WebGL 2 default with Canvas 2D fallback if the context is unavailable. SDL3 uses its normal driver order with software last. Android tries [OpenGL ES 3](android.md#rendering) and iOS tries [Metal](ios.md#rendering-and-scrolling), both with software fallback. Run `go run ./examples/canvas -renderer auto -frames 4` to see the active backend and renderer.

Inside a frame, `ui.Window().State().Backend` reports the backend actually
serving that window. In a combined Linux build this is `goiwayland` or
`goix11`, while `goi.Backend` remains `goilinux`.

| Build flag | `goi.Backend` | When to use it |
|---|---|---|
| None on `js/wasm` | `goiweb` | [WebAssembly](web.md) with WebGL 2 by default and Canvas 2D software fallback. |
| None on Android | `goiandroid` | [Experimental Android APK](android.md) via the NDK and cgo, software by default or OpenGL ES 3. |
| None on iOS | `goiios` | [iOS](ios.md) with software by default or Metal. |
| None on Windows, or `-tags goiwin32` | `goiwin32` | [Win32](win32.md) with software/GDI by default or Direct3D 11. |
| None on macOS, or `-tags goicocoa` | `goicocoa` | Cocoa with software rendering or opt-in Metal. |
| `-tags goiwayland` | `goiwayland` | Wayland only, including optional [desktop surfaces](layer-shell.md). |
| `-tags goix11` | `goix11` | [X11 only](x11.md), including XWayland. |
| None on Linux, or `-tags goiwayland,goix11` | `goilinux` | Prefer Wayland with [X11 fallback](x11.md) for ordinary windows. Explicit `layer` requests require native Wayland. |
| `-tags sdl3` | `sdl3` | Alternative window and rendering implementation requiring SDL 3.4. |

Run these commands in your application module. Replace `.` with your main package if it lives elsewhere.

```sh
go build .
go build -tags goiwayland .  # Linux
go build -tags sdl3 .
```

## Windows (Win32)

Use Windows 10 version 1703 or later or Windows 11. Leave `Options.Renderer` empty or use `"auto"`, `"software"` or `"d3d11"`. The legacy `goiwin32` tag is optional. See the [Win32 guide](win32.md) for migration and testing.

## Migrating from GoGPU

The GoGPU backend has been removed. Drop `-tags gogpu` from builds and tests. Go accepts unused tags, so leaving it in place can select the platform default while still enabling GoGPU-specific files in your application. Update those build constraints and any checks for the old `native` backend name. Clear `Options.Renderer` or select a renderer supported by your platform.

`Renderer.Device()` has no replacement for direct wgpu access. Use [portable canvas drawing](graphics.md) where possible. For Vulkan handles, build with `-tags sdl3` and check `goi.Vulkan` at runtime. On systems without a Goi window backend, the default build reports `unsupported` and opening a window returns an error.

## macOS (Cocoa)

Build against AppKit without cgo, SDL. Software rendering is the default. Set `Options.Renderer: "metal"` to draw directly into a Metal layer.

Call `goi.Run`, `App.Run` or [WindowGroup.Run](multiple-windows.md) from the main goroutine. Windows follow the display’s backing scale and, on macOS 14+, its refresh cadence. By default unchanged windows slow down to 10 callbacks per second after a short grace period. Set a positive `FrameInterval` for a fixed minimum interval and `IdleInterval` for an explicit idle policy. See [Cocoa implementation and tests](macos-bringup.md).

See the [macOS packaging tutorial](macos-packaging.md) for your own project, PNG or ICNS icons, universal builds, signing and notarization.

## Linux (Wayland and X11)

See [remaining Wayland gaps compared with Cocoa](wayland.md#remaining-gaps-compared-with-cocoa) for direct GPU presentation, editing and packaging, and [Linux performance](linux-performance.md) for idle pacing and resource checks.

See the [backend status and priorities](wayland.md) and [Wayland testing guide](wayland-testing.md) for implementation details, known gaps and checks on different desktops.

Goi uses X11 when `DISPLAY` is set and `WAYLAND_DISPLAY` is empty or the Wayland socket is unavailable. Errors after connecting do not trigger a retry. The [Wayland client](../internal/backend/wayland) requires `xdg-shell`, `wl_shm` and `libxkbcommon.so.0`. See [X11 requirements](x11.md#what-to-expect) for Xorg and XWayland.

Both Linux backends default to software rendering. Set `Options.Renderer` to `"gles"` for [offscreen OpenGL ES 3](wayland.md#offscreen-opengl-es) with surfaceless EGL and readback to the presentation buffer.

Both renderers support optional [Linux video playback](video.md#linux) through GStreamer. Frame extraction uses the FFmpeg command-line tools. Ordinary windows require neither runtime.

**Wayland limitations:** no public GPU device or touchscreen input. [Fractional scaling](wayland.md#support-by-feature) requires `wp_fractional_scale_manager_v1` and `wp_viewporter`. Clipboard transfers require `wl_data_device_manager`. Fields accept up to 1 MiB of UTF-8 text; the [desktop clipboard](desktop.md#clipboard) also handles PNG and local file references. Cursor shapes require `wp_cursor_shape_manager_v1`. Goi prefers server decorations and [draws its own title bar](windows.md#title-bars) when necessary.

## SDL3 (optional fallback)

If you encounter a native backend bug, rebuild the same app with `-tags sdl3`. Install the **SDL 3.4 runtime** matching the target architecture on machines running this variant:

| OS | SDL runtime setup |
|---|---|
| Linux | Install your distribution's `libSDL3.so.0` (3.4 or compatible newer). |
| macOS | `brew install sdl3`. If needed, set `Options.Library` to the full path to `libSDL3.dylib` or set `DYLD_LIBRARY_PATH="$(brew --prefix sdl3)/lib"`. |
| Windows | Extract the matching [SDL3 runtime](https://github.com/libsdl-org/SDL/releases) `SDL3.dll` beside your built `.exe`. |

The SDL build tries Vulkan first, then platform alternatives.

## Optional: build without cgo

All backends support builds without a C compiler. To guarantee a cgo-free build, for example in CI, run `CGO_ENABLED=0 go build .` on Linux/macOS, or set `$env:CGO_ENABLED = "0"` in PowerShell before building. This setting is independent of backend selection.

## Where the backend code lives

Applications import `github.com/loissascha/goi` for every backend. Build tags select one adapter in [`internal/platform`](../internal/platform). The adapter connects the UI's frame callback, input queues and window state to the selected platform.

- [`internal/backend`](../internal/backend) contains Win32, Cocoa, Wayland, X11, Android, iOS, web and SDL3 window and event handling. The UI supplies input callbacks once per window. Widgets consume queued actions when the UI draws.
- [`internal/render`](../internal/render) holds the native display list, damage tracking and the software, D3D11, GLES and Metal rendering paths. Cocoa owns the Metal drawable and AppKit integration. SDL3 uses SDL's renderer directly.
- [`internal/titlebar`](../internal/titlebar) lays out client decorations and handles their gestures. The root package paints them using the public style callbacks.
