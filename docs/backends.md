# Backends and renderers

[Application guide](guide.md) · [Widgets and layout](widgets/README.md)

Choose a window backend at **build time**. The Linux tags can be combined; `sdl3` takes precedence. `goi.Backend` reports the compiled backend. `Options.Renderer` selects a graphics API within it. Leave it empty for automatic selection.

Inside a frame, `ui.Window().State().Backend` reports the backend actually
serving that window. In a combined Linux build this is `goiwayland` or
`goix11`, while `goi.Backend` remains `goilinux`.

| Build flag | `goi.Backend` | When to use it |
|---|---|---|
| None | `native` | Default for Windows, Linux and macOS. |
| `-tags goicocoa` | `goicocoa` | Experimental macOS backend with AppKit services and menu-bar apps. |
| `-tags goiwayland` | `goiwayland` | Experimental Linux backend for a Wayland session. |
| `-tags goix11` | `goix11` | [Experimental X11 backend](x11.md) for Linux, including XWayland. |
| `-tags goiwayland,goix11` | `goilinux` | Prefer Wayland with [X11 fallback](x11.md). |
| `-tags sdl3` | `sdl3` | Alternative window and rendering implementation requiring SDL 3.4. |

Run these commands in your application module. Replace `.` with your main package if it lives elsewhere.

```sh
go build .
go build -tags goicocoa .    # macOS
go build -tags goiwayland .  # Linux
go build -tags sdl3 .
```

## Native (default)

Goi's renderer uses GoGPU for OS windows and wgpu for device access. No SDL code or binary is linked, embedded or extracted. Your machine still needs a desktop session and normal OS libraries/drivers. Linux uses X11 or Wayland (including system libraries such as libX11, libwayland-client and libxkbcommon as appropriate). Windows uses Win32 and macOS uses Cocoa. Graphics selection is automatic; options include Vulkan on Linux/Windows, Metal on macOS, Direct3D 12 on Windows, GLES and software where supported.

## Experimental macOS (`goicocoa`)

Build against AppKit without cgo, SDL or GoGPU. Software rendering is the default. Set `Options.Renderer: "metal"` to draw directly into a Metal layer.

Call `goi.Run` or `App.Run` from the main goroutine. Windows follow the display’s backing scale and, on macOS 14+, its refresh cadence. By default unchanged windows slow down to 10 callbacks per second after a short grace period. Set a positive `FrameInterval` for a fixed minimum interval and `IdleInterval` for an explicit idle policy. See [Cocoa implementation and tests](macos-bringup.md).

See the [macOS packaging tutorial](macos-packaging.md) for your own project, PNG or ICNS icons, universal builds, signing and notarization.

## Experimental Wayland (`goiwayland`)

See [remaining Wayland gaps compared with Cocoa](wayland.md#remaining-gaps-compared-with-cocoa) for direct GPU presentation, editing and packaging, and [Linux performance](linux-performance.md) for idle pacing and resource checks.

See the [backend status and priorities](wayland.md) and [Wayland testing guide](wayland-testing.md) for implementation details, known gaps and checks on different desktops.

[`internal/backend/wayland`](../internal/backend/wayland) talks directly to the Wayland socket (`WAYLAND_DISPLAY`, normally under `XDG_RUNTIME_DIR`). It uses Linux shared memory for pixels and loads the desktop's `libxkbcommon.so.0` for keyboard layouts. This build uses neither SDL nor GoGPU. It requires a running Wayland compositor with `xdg-shell` and `wl_shm`; there is no X11 fallback.

**Supported:** one resizable window, compositor-paced software drawing, widgets, canvas triangles, pointer clicks and drags, wheel and touchpad scrolling, context-sensitive cursors, keyboard repeat, text selection and clipboard shortcuts, Tab navigation, `Options.Scale`, compositor-preferred integer scaling on `wl_surface` v6, and `OnClose`. Leave `Options.Renderer` empty or set it to `"software"`.

For [experimental GPU drawing](wayland.md#offscreen-opengl-es), set `Options.Renderer` to `"gles"` or run `CGO_ENABLED=0 go run -tags goiwayland ./examples/canvas -renderer gles`. This uses surfaceless EGL and OpenGL ES 3, then reads changed pixels back for shared-memory presentation.

**Limitations:** no public GPU device, IME, touchscreen input or fractional-scale protocol. Clipboard transfers require `wl_data_device_manager` and accept up to 1 MiB of UTF-8 text. Cursor shapes require `wp_cursor_shape_manager_v1`. Goi prefers server decorations and [draws its own title bar](windows.md#wayland-and-cocoa-title-bars) when necessary. Use the default backend for other platforms.

## SDL3 (optional fallback)

If you encounter a native backend bug, rebuild the same app with `-tags sdl3`. Install the **SDL 3.4 runtime** matching the target architecture on machines running this variant:

| OS | SDL runtime setup |
|---|---|
| Linux | Install your distribution's `libSDL3.so.0` (3.4 or compatible newer). |
| macOS | `brew install sdl3`. If needed, set `Options.Library` to the full path to `libSDL3.dylib` or set `DYLD_LIBRARY_PATH="$(brew --prefix sdl3)/lib"`. |
| Windows | Extract the matching [SDL3 runtime](https://github.com/libsdl-org/SDL/releases) `SDL3.dll` beside your built `.exe`. |

The SDL build tries Vulkan first, then platform alternatives.

## Optional: build without cgo

All four backends support builds without a C compiler. To guarantee a cgo-free build, for example in CI, run `CGO_ENABLED=0 go build .` on Linux/macOS, or set `$env:CGO_ENABLED = "0"` in PowerShell before building. This setting is independent of backend selection.

## Where the backend code lives

Applications import `github.com/loissascha/goi` for every backend. Build tags select one adapter in [`internal/platform`](../internal/platform). The adapter connects the UI's frame callback, input queues and window state to the selected platform.

- [`internal/backend`](../internal/backend) contains Cocoa, Wayland, GoGPU and SDL3 window and event handling. The UI supplies input callbacks once per window. Widgets consume queued actions when the UI draws.
- [`internal/render`](../internal/render) holds the native display list, damage tracking and the software, wgpu, GLES and Metal rendering paths. Cocoa owns the Metal drawable and AppKit integration. SDL3 uses SDL's renderer directly.
- [`internal/titlebar`](../internal/titlebar) lays out client decorations and handles their gestures. The root package paints them using the public style callbacks.
