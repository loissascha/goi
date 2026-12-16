# Goi Wayland backend

**Status: experimental, Linux only, software by default with opt-in OpenGL ES.** Use `-tags goiwayland` to opt in. The backend can run the existing demos, but desktop integration and input support are incomplete. The default build still uses GoGPU. `-tags sdl3` selects SDL3 and takes precedence if both tags are supplied.

From a terminal inside a Wayland session:

```sh
CGO_ENABLED=0 go run -tags goiwayland ./examples/canvas
```

Look for `goiwayland renderer: software`. Drag the triangle tip, move the slider and inspect the task switcher for the triangle icon. See the [guide](backends.md#experimental-wayland-goiwayland) for application setup and the [testing guide](wayland-testing.md) for verification results and repeatable checks.

## What ships with the application

The application builds without a C compiler. It connects directly to the compositor over a Unix socket and presents pixels through Linux shared memory. The executable contains no SDL, GoGPU or wgpu backend. It does **not** need `libwayland-client`.

The host still provides:

- A running Wayland compositor with `wl_compositor`, `wl_shm` and `xdg_wm_base`. Goi uses `WAYLAND_DISPLAY` (default `wayland-0`), resolving relative names under `XDG_RUNTIME_DIR`. It does not fall back to X11.
- Linux `memfd_create` and shared mappings for pixel buffers.
- `libxkbcommon.so.0` when the compositor sends a keyboard layout. Goi loads it through `purego`. If loading or compiling the keymap fails, `goi.Run` returns an error.
- Only for `"gles"`: `libEGL.so.1`, `libGLESv2.so.2` and a driver supporting `eglGetPlatformDisplay`, `EGL_MESA_platform_surfaceless` and ES 3 RGBA8 pbuffers.

## Support by feature

Use the [platform parity checklist](platform-parity.md) when bringing up another window system. The [desktop guide](desktop.md) covers native services, cancellation and the showcase.

| Area | Implemented | Limits and dependencies |
|---|---|---|
| Window | One `xdg_toplevel`, size limits, fixed size, runtime title, minimize, maximize, restore, fullscreen and close | Size and state requests are subject to compositor policy. There is no unminimize request or minimized-state query. |
| Decorations and cursor | Server preference with client fallback, or forced client. Cursor shapes include text, pointer and directional resize handles. | Shapes require `wp_cursor_shape_manager_v1`. No cursor-image fallback. |
| Identity | `Options.AppID` sets the Wayland app ID; defaults to the basename of `os.Args[0]` | Set a stable ID for launchers. Changing the binary name can change the default ID. |
| Icon | `Options.Icon` supplies one square `image.Image` at startup through `xdg-toplevel-icon-v1` | Size 1–1024 pixels per side. Invalid sizes return an error when the protocol is available. Without it, the image is skipped. No automatic launcher installation or live icon changes. |
| Rendering | Shared Goi widgets, glyphs, clipping, colored canvas triangles and `OnClose` after drawing starts | `Options.Renderer` accepts `""`, `"software"` or `"gles"`. No `Renderer.Device()`, textured custom geometry or direct GPU presentation. `goi.Vulkan` returns `false` for `ok`. |
| Scaling | `Options.Scale` and the preferred integer buffer scale from `wl_surface` v6 | Starts at 1×. No older-output scale tracking or fractional-scale protocol. |
| Pointer | Motion, left click, dragging, vertical touchpad distances, wheel steps including high-resolution `axis_value120`, leave handling and capability loss/reconnect | One seat at a time. No touch, horizontal scrolling, extra mouse buttons or automatic failover to a previously advertised second seat. |
| Keyboard | XKB layout and modifiers, held-key repeat, Tab/Shift+Tab, Escape, Enter, Space, Backspace, Delete, Left/Right, Home/End and Shift selection | No compose sequence handling or IME. Keyboard focus loss cancels repeat and clears widget focus and capture. |
| Clipboard | Ctrl+A/C/X/V, asynchronous UTF-8 text transfers through `wl_data_device_manager` | One incoming and one outgoing transfer at a time, 1 MiB per transfer, five-second deadline. No primary selection, rich text or clipboard persistence service. |
| File drops | `Options.OnDrop` opts into incoming local files and folders (`text/uri-list`), independently of clipboard reads | One asynchronous drop transfer, 1 MiB, five seconds. No drag source, remote URLs, per-widget targets or move operation. |
| Dialogs | `ui.Dialog` for in-app messages and confirmations. Linux `desktop.OpenFiles` and `SaveFile` use the native portal. | `zxdg_exporter_v2` supplies `WindowState.DesktopParent` for `desktop.WithParent`; otherwise dialogs can open independently. |
| Other desktop services | Open HTTP(S) links and local files, post notifications, register a tray image and receive clicks | Optional Linux [desktop package](../desktop), session D-Bus and individual services. |
| [App lifetime](tray.md) | Start windowless, close to tray, reopen, explicit quit, identity defaults, tray actions, separators, disabled and checkable items, submenus | One active window. No automatic unminimize. Tray menus require a compatible StatusNotifier host. |

### Remaining gaps compared with Cocoa

| Area | Current Wayland behavior | Cocoa comparison |
|---|---|---|
| Direct GPU presentation | GLES renders offscreen and reads pixels back for `wl_shm` presentation. Direct submission of GPU buffers to the compositor is missing. | Metal presents `CAMetalLayer` drawables without CPU readback. |
| Automatic idle pacing | Compositor callbacks pace active frames. Unchanged frames skip pixel work, but applications must set `IdleInterval` to reduce callback frequency. | The default Cocoa clock backs off to 100 ms after a short run of identical frames. |
| Text editing | Ctrl+A/C/X/V and character movement work. Ctrl+Arrow word movement and Ctrl+Backspace/Delete word deletion are missing. | Option moves or deletes by word and Command handles line boundaries. |
| Menus and installation | Tray menus work. Goi has no Linux application-menu integration or installer for a `.desktop` entry and launcher icon. | AppKit supplies application, Edit and Window menus. [`goi-bundle`](macos-packaging.md) creates a signed `.app`. |

Some differences are platform-specific: Linux desktops vary in global menu and tray support. A client cannot force the compositor to provide a particular task-switcher or Dock policy. Both backends still lack simultaneous windows, IME composition, grapheme-aware editing and outgoing drag-and-drop. See [platform parity](platform-parity.md).

### Client decorations

`Options.Decorations` defaults to `DecorationsAuto`. When `zxdg_decoration_manager_v1` is available, Goi requests server decorations and applies the returned mode together with the next `xdg_surface.configure`. Without the manager, or if the compositor chooses client mode, Goi draws the title bar. `DecorationsClient` skips negotiation. It is also possible to supply `Options.TitleBar` in automatic mode: the style is only used when Goi draws the bar.

Drag the bar to move, double-click its free space to maximize or restore, and drag edges or corners to resize. Move and resize use the original pointer press serial. Fixed-size windows hide maximize and disable resizing. Maximized windows disable edge resizing. Fullscreen hides the whole bar: provide a way to leave fullscreen within the app. A tiling compositor may ignore move, resize or minimize requests.

Start with `style := goi.DefaultTitleBar(theme)` and set `Options.TitleBar = &style`. See [the window example](../examples/window/main.go) for a complete hand-painted style.

| Customization | Fields and behavior |
|---|---|
| Geometry | `Height`, `Padding`, `ResizeMargin`, `ButtonWidth`, `ButtonHeight`, `ButtonGap`, `ButtonRadius` use UI units. `ResizeMargin` is an inward hit area on all four edges. Set it to zero to disable edge handles. |
| Controls | `Left` and `Right` list buttons from left to right. Each of `CloseButton`, `MinimizeButton`, `MaximizeButton` can appear once across the two lists. Omit a button to hide it. If you omit close, provide another exit action. |
| Built-in paint | `CenterTitle`, `Background`, `Foreground`, `InactiveBackground`, `InactiveForeground`, `Accent`, `Divider`, `Hover`, `Pressed` and `CloseHover`. The default style uses the window's initial widget theme. |
| Custom background and title | `DrawBar` replaces the background, divider, accent and title. `TitleBarContext.Bounds` covers the bar and `Content` is the available space between controls. `DrawText` uses the application's font. `State` includes focus and title. |
| Custom controls | `DrawButton` receives `ButtonContext` with button identity, bounds, hover and press state. Use `State.Maximized` to choose a restore or maximize symbol. The callback replaces the whole button, including feedback. |

Paint callbacks run after content layout, first the bar then each visible button. Use the borrowed renderer for geometry and fills; do not clear or present it. Drawing is clipped to the bar. Hit testing uses the configured button rectangles even when the artwork is smaller. Return errors to stop `Run`. To vary artwork at runtime, read your application's frame state from a callback.

`Options.Height` and windowed height limits refer to content. Goi adds the bar when sending limits, strips its height from the layout viewport and subtracts it from pointer coordinates. Configured sizes from the compositor already include client decorations. Application canvas geometry is translated once at presentation, so applications should not add an offset.

### How icons reach the desktop

`Options.Icon` is the running window's image. The [canvas demo](../examples/canvas/main.go) draws a 64×64 triangle and sets `AppID` to `io.github.loissascha.GoiCanvas`. A compositor can use that image without an installed launcher. Advertising the protocol does not guarantee that every shell surface displays the icon.

For an installed application, match `AppID: "io.example.Sketch"` to `io.example.Sketch.desktop` and set `Icon=` in that entry. This supplies the launcher image and gives desktops without runtime icon support a way to identify the window. `Exec=` alone does not establish that match. Only `goiwayland` uses `Options.AppID`. See [runtime icon support](icons.md) for `Options.Icon` across backends and [shipping on Linux](shipping.md#linux) for a complete launcher example.

## Implementation map

The platform code lives in an internal package within Goi's Go module. It has no widget or renderer dependency. The platform adapter translates window events into Goi actions and supplies rendered frames.

| Source | Responsibility |
|---|---|
| [`internal/platform/wayland_linux.go`](../internal/platform/wayland_linux.go) | Build selection, renderer validation, scale conversion, [widget input mapping](../internal/backend/wayland/events_linux.go), draw callback and cleanup |
| [`internal/backend/wayland/wayland_linux.go`](../internal/backend/wayland/wayland_linux.go) | Registry discovery, optional protocols, surface creation, configure/close handling, frame scheduling |
| [`internal/backend/wayland/toplevel_linux.go`](../internal/backend/wayland/toplevel_linux.go) | Toplevel requests, size limits, decoration negotiation and confirmed desktop state |
| [`titlebar.go`](../titlebar.go), [layout](../internal/titlebar/layout.go), [input](../internal/titlebar/wayland_linux.go), [painting](../titlebar_paint.go) | Style API, client-side hit testing, capture and clipped rendering |
| [`internal/backend/wayland/wire_linux.go`](../internal/backend/wayland/wire_linux.go) | Socket I/O, message framing, descriptor passing and object ID reuse |
| [`internal/backend/wayland/source_linux.go`](../internal/backend/wayland/source_linux.go) | Combine display readiness, optional file descriptors and timer deadlines in one wait |
| [`internal/backend/wayland/buffer_linux.go`](../internal/backend/wayland/buffer_linux.go) | Shared-memory allocation, resizing, pixel conversion and icon submission |
| [`internal/backend/wayland/input_linux.go`](../internal/backend/wayland/input_linux.go) | Seat, pointer and keyboard events, XKB bindings and keymap lifetime |
| [`internal/backend/wayland/repeat_linux.go`](../internal/backend/wayland/repeat_linux.go) | Compositor repeat rate and delay, XKB repeatability and cancellation |
| [`internal/backend/wayland/clipboard_linux.go`](../internal/backend/wayland/clipboard_linux.go) | Data device, selection offers, source lifetime and nonblocking clipboard pipes |
| [`edit.go`](../edit.go) | Shared UTF-8 selection, range replacement and pointer-to-caret mapping |
| [`window.go`](../window.go), [`input.go`](../input.go) | Shared frame lifecycle, focus, capture and action queues |
| [`internal/render/encoder.go`](../internal/render/encoder.go), [`internal/render/software/rasterize.go`](../internal/render/software/rasterize.go) | Geometry batches, glyph atlas and CPU rasterizer shared with the default backend |
| [`internal/render/software/spans.go`](../internal/render/software/spans.go), [`internal/render/history.go`](../internal/render/history.go) | Solid fills and glyphs; display-list comparison and partial redraw |

Keep the experimental package behind `goiwayland && !sdl3` and Linux file suffixes. The shared software renderer builds with `!sdl3`. Files that import GoGPU or wgpu need `!sdl3 && !goiwayland`. Keep the XKB `purego` bindings out of the default backend: its `goffi` runtime conflicts with `purego` on Linux without cgo.

### One frame, from configure to release

1. **Open.** Discover globals, create the surface and toplevel, set identity and commit **without a buffer**. Wait for `xdg_surface.configure` before drawing. Apply the pending toplevel size at that boundary; a zero dimension leaves the choice to the client.
2. **Collect events.** Keep input in arrival order while waiting for permission to draw. The adapter translates queued events before `windowState.draw`. Widgets must see each action once, even if several input events arrive between frames.
3. **Convert coordinates.** Wayland reports surface-local coordinates. Divide pointer positions and logical window dimensions by `Options.Scale` for Goi layout. Multiply surface dimensions by the compositor's integer scale for the pixel buffer. The rasterizer uses the product of both scales.
4. **Present.** Compare clipped triangles with the previous frame. Clear and replay the changed bounding rectangle into `image.RGBA`. Each free buffer catches up on changes since its last use. Copy RGBA bytes directly when `wl_shm` advertises ABGR8888, otherwise swap red and blue for ARGB8888. Report damage in logical coordinates rounded outward. An unchanged frame normally commits only a callback request, keeping animations alive without copying pixels.
5. **Wait for two independent signals.** The frame callback permits another draw. `wl_buffer.release` permits reuse of that particular buffer. Either may arrive first. Goi keeps up to two presentation buffers; resize only a free one. Object IDs are separately recycled after `wl_display.delete_id`.

### Frame pacing

The compositor sets the default pace. To cap the frequency of application callbacks, set `Options.FrameInterval` (for example `time.Second / 60`). To reduce work on static screens, set `Options.IdleInterval` (for example `100 * time.Millisecond`). Both default to zero on Wayland. [Cocoa](macos-bringup.md) also supports these options with different defaults.

The longer idle interval takes effect after a frame with no visual changes. Input and configure events restore the active rate. Background data changes and time-based animations may wait for the next idle callback, so leave the idle interval at zero when that delay matters. Neither option blocks event dispatch or overrides compositor readiness.

### Event loop and lifetime rules

Only the window loop changes protocol state. Reads and writes are nonblocking. Each turn handles up to 256 display messages, checks whether a frame can be drawn, then waits with `ppoll`. When the batch limit is reached, the poll has a zero timeout so locally buffered messages keep moving without starving other sources. Registry discovery and the initial configure each have a 10-second deadline. **There is no frame timeout**: a compositor can withhold callbacks indefinitely for hidden surfaces. Pings, close events and other I/O still run. The application's frame function itself must return promptly.

Key repeat, clipboard reads and writes, the incoming drop pipe and the optional application wake descriptor implement `eventSource`. `interest` returns a descriptor and an absolute deadline for the next turn. Use fd `-1` for timer-only work or a zero time for I/O only. `dispatchReady` runs on the loop goroutine; only perform nonblocking work and advance or clear fired deadlines. The source owns its descriptors. `App` uses an `eventfd` to wake `ppoll` for tray events and lifecycle requests without waiting for a frame. With no window, it waits on a Go channel instead.

- `wire.receive` lends its message bytes until the next receive. Decode immediately. A partial message stays buffered across wakeups. Incoming file descriptors are queued separately in stream order.
- An outgoing request takes its own duplicate of a descriptor until the first successful write. The sender can close the original immediately. Queue limits turn excessive backlog into a reported error instead of unbounded growth.
- Retire client IDs after sending a destructor or receiving a one-shot callback. Only a matching display acknowledgement returns an ID to the allocator. A late keymap for a retired keyboard must still consume and close its descriptor.
- Consecutive motion events collapse to the most recent position, never across button or focus transitions. The queue holds at most 16,384 events. `Frame.Events` is borrowed for one draw. On device loss, leave/blur events clear capture and focus at the next draw.
- On shutdown the owner closes XKB state, unmaps presentation buffers and closes the socket and pending descriptors. Releasing a local mapping on disconnect is different from reusing a busy buffer during presentation.

## Software benchmarks

Run without a desktop:

```sh
CGO_ENABLED=0 go test -p 1 -tags goiwayland -run '^$' \
  -bench 'Benchmark(SoftwareFrame|WaylandFrame|CopyPixels)$' -benchmem -benchtime=2s . ./internal/backend/wayland
```

Sample CPU times in milliseconds on a Ryzen 7 9800X3D, Linux/amd64. The scene has a label, progress bar and 20 text buttons at 1920×1080 logical pixels, with a warm glyph cache. Frame rows include layout and drawing but exclude presentation and compositor waits. Copy rows measure full-size in-memory transfers separately.

| Work | 1080p (1×) | 4K (2×) |
|---|---:|---:|
| Full redraw before optimization | 27.21 | 106.59 |
| Full redraw with solid spans and glyph masks | 1.08 | 3.61 |
| Wayland, progress bar changing | 0.102 | 0.114 |
| Wayland, unchanged | 0.088 | 0.091 |
| ARGB8888 copy before optimization | 1.70 | 5.90 |
| ARGB8888 copy with channel swap | 1.17 | 4.58 |
| ABGR8888 direct copy | 0.12 | 0.46 |

The original CPU profile attributed 99.6% of samples to triangle rasterization. Full redraws still allocate about 4.6 KB in 17 allocations per frame in this workload; the copy paths allocate nothing after setup. These figures do not predict desktop frame rates.

## Offscreen OpenGL ES

```sh
CGO_ENABLED=0 go run -tags goiwayland ./examples/canvas -renderer gles -frames 120
GOI_GLES_LIVE=1 CGO_ENABLED=0 go test -tags goiwayland -run '^TestGLESReadback$' \
  -bench '^BenchmarkGLES(Frame|Readback)$' -benchmem -count=1 -v . ./internal/render/gles
```

Only the canvas requires a compositor. Check the renderer name: `llvmpipe` means the driver is using software. An explicit GLES request returns an error if initialization fails.

[`internal/render/gles`](../internal/render/gles) pins the window goroutine to one OS thread and creates a private EGL context. Resizing replaces its offscreen surface while retaining the context, shaders and glyph texture. The [adapter](../internal/render/gles/frame_linux.go) sends the same clipped triangles as software, reads the changed rectangle into the CPU image with `glReadPixels`, and reuses the normal Wayland buffer and damage handling. Unchanged frames skip GL. No Wayland objects are passed to EGL.

The cgo-free canvas ran for 120 callbacks under isolated Niri on AMD integrated graphics (`radeonsi`), including a fullscreen resize from 616×768 to 1280×800 and clean shutdown. Timings below use the same scene as the software benchmarks, excluding shared-memory presentation:

| CPU wall time in ms | 1080p | 4K |
|---|---:|---:|
| Software full redraw | 1.08 | 3.59 |
| GLES full redraw including readback | 0.99 | 3.46 |
| Software progress update | 0.100 | 0.114 |
| GLES progress update including readback | 0.164 | 0.170 |
| Repeated read of an already-rendered EGL surface | 0.118 | 0.451 |

The last row excludes waiting for new GPU work. GLES also incurred 515 Go allocations per full frame versus 17 for software. The small full-frame gain and slower incremental updates favor keeping software as the default.

## What to investigate next

These are suggested priorities, not confirmed defects. The [manual checks](wayland-testing.md#desktop-checks) describe how to reproduce and record each case.

1. **Window usability across compositors.** Compare automatic and forced client mode on desktops with and without server decorations. Verify move, resize, close, cursor visibility and the task-switcher icon. Investigate cursor fallback on older desktops.
2. **Frame and resource lifetime.** Continue testing sustained resize, real minimize/restore, mixed-DPI transitions, physical device changes and repeated `Run` calls in one process. Compare descriptor and memory counts after warmup. Socket-pair tests cover ordering and error paths, not every compositor policy.
3. **Everyday text editing.** Test clipboard managers, different keyboard layouts and long selections. Editing currently moves by Unicode code point, not grapheme cluster. Track compose sequences and IME separately from basic XKB translation.
4. **Scaling and performance.** Check mixed-DPI displays and older compositors. A 3840×2160 frame uses about 32 MiB per full-size RGBA buffer; two shared buffers and the CPU image can occupy about 95 MiB before glyphs and geometry. Profile scrolling and widely separated changes, which can still damage most of the window.
5. **GPU presentation.** Measure GL call overhead and investigate exporting GPU buffers via Linux DMA-BUF, including format/modifier negotiation, synchronization and release before reuse. Keep `wl_shm` as a fallback. The client owns wire object IDs, not `wl_display*` or `wl_surface*` pointers; casting IDs to pointers is invalid.

X11, Win32 and Cocoa are outside the current experiment. Their existing support remains in the other backends.
