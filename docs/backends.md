# Backends and renderers

[Application guide](guide.md) · [Widgets and layout](widgets/README.md)

`go build .` selects the platform default. Use build tags to override it: `sdl3` takes precedence over `gogpu`, which takes precedence over platform tags. `goi.Backend` reports the compiled backend. Leave `Options.Renderer` empty for its default.

Inside a frame, `ui.Window().State().Backend` reports the backend actually
serving that window. In a combined Linux build this is `goiwayland` or
`goix11`, while `goi.Backend` remains `goilinux`.

| Build flag | `goi.Backend` | When to use it |
|---|---|---|
| None on `js/wasm` | `goiweb` | [WebAssembly](web.md) with WebGL 2 by default and Canvas 2D software fallback. |
| None on Android | `goiandroid` | [Experimental Android APK](android.md) via the NDK and cgo, software rendering only. |
| `-tags gogpu` | `native` | GoGPU/wgpu with automatic graphics selection. |
| None on Windows, or `-tags goiwin32` | `goiwin32` | [Win32](win32.md) with software/GDI by default or Direct3D 11. |
| None on macOS, or `-tags goicocoa` | `goicocoa` | Cocoa with software rendering or opt-in Metal. |
| `-tags goiwayland` | `goiwayland` | Wayland only. |
| `-tags goix11` | `goix11` | [X11 only](x11.md), including XWayland. |
| None on Linux, or `-tags goiwayland,goix11` | `goilinux` | Prefer Wayland with [X11 fallback](x11.md). |
| `-tags sdl3` | `sdl3` | Alternative window and rendering implementation requiring SDL 3.4. |

Run these commands in your application module. Replace `.` with your main package if it lives elsewhere.

```sh
go build .
go build -tags gogpu .       # previous desktop default
go build -tags goiwayland .  # Linux
go build -tags sdl3 .
```

## Windows (Win32)

Use Windows 10 version 1703 or later or Windows 11. Leave `Options.Renderer` empty or use `"software"` or `"d3d11"`. The legacy `goiwin32` tag is optional. See the [Win32 guide](win32.md) for migration and testing.

## GoGPU

Applications using `Renderer.Device()`, Vulkan handles or GoGPU-specific renderer names should build with `-tags gogpu` on Linux, macOS and Windows. The defaults do not expose `Device()` and `goi.Vulkan` returns `ok == false`. See [custom graphics](graphics.md) for build constraints.

This backend uses GoGPU for OS windows and wgpu for device access. No SDL code or binary is linked, embedded or extracted. Your machine still needs a desktop session and normal OS libraries/drivers. Linux uses X11 or Wayland (including system libraries such as libX11, libwayland-client and libxkbcommon as appropriate). Windows uses Win32 and macOS uses Cocoa. Graphics selection is automatic; options include Vulkan on Linux/Windows, Metal on macOS, Direct3D 12 on Windows, GLES and software where supported.

## macOS (Cocoa)

Build against AppKit without cgo, SDL or GoGPU. Software rendering is the default. Set `Options.Renderer: "metal"` to draw directly into a Metal layer.

Call `goi.Run`, `App.Run` or [WindowGroup.Run](multiple-windows.md) from the main goroutine. Windows follow the display’s backing scale and, on macOS 14+, its refresh cadence. By default unchanged windows slow down to 10 callbacks per second after a short grace period. Set a positive `FrameInterval` for a fixed minimum interval and `IdleInterval` for an explicit idle policy. See [Cocoa implementation and tests](macos-bringup.md).

See the [macOS packaging tutorial](macos-packaging.md) for your own project, PNG or ICNS icons, universal builds, signing and notarization.

## Linux (Wayland and X11)

See [remaining Wayland gaps compared with Cocoa](wayland.md#remaining-gaps-compared-with-cocoa) for direct GPU presentation, editing and packaging, and [Linux performance](linux-performance.md) for idle pacing and resource checks.

See the [backend status and priorities](wayland.md) and [Wayland testing guide](wayland-testing.md) for implementation details, known gaps and checks on different desktops.

Goi uses X11 when `DISPLAY` is set and `WAYLAND_DISPLAY` is empty or the Wayland socket is unavailable. Errors after connecting do not trigger a retry. The [Wayland client](../internal/backend/wayland) requires `xdg-shell`, `wl_shm` and `libxkbcommon.so.0`. See [X11 requirements](x11.md#what-to-expect) for Xorg and XWayland.

Both Linux backends default to software rendering. Set `Options.Renderer` to `"gles"` for [offscreen OpenGL ES 3](wayland.md#offscreen-opengl-es) with surfaceless EGL and readback to the presentation buffer.

Both renderers support optional [Linux video playback](video.md#linux) through GStreamer. Frame extraction uses the FFmpeg command-line tools. Ordinary windows require neither runtime.

**Wayland limitations:** no public GPU device, IME, touchscreen input or fractional-scale protocol. Clipboard transfers require `wl_data_device_manager`. Fields accept up to 1 MiB of UTF-8 text; the [desktop clipboard](desktop.md#clipboard) also handles PNG and local file references. Cursor shapes require `wp_cursor_shape_manager_v1`. Goi prefers server decorations and [draws its own title bar](windows.md#title-bars) when necessary.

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

- [`internal/backend`](../internal/backend) contains Win32, Cocoa, Wayland, X11, Android, web, GoGPU and SDL3 window and event handling. The UI supplies input callbacks once per window. Widgets consume queued actions when the UI draws.
- [`internal/render`](../internal/render) holds the native display list, damage tracking and the software, wgpu, GLES and Metal rendering paths. Cocoa owns the Metal drawable and AppKit integration. SDL3 uses SDL's renderer directly.
- [`internal/titlebar`](../internal/titlebar) lays out client decorations and handles their gestures. The root package paints them using the public style callbacks.
