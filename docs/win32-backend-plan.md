# Archived plan: build Goi's native Windows backend

> Historical proposal. Win32 is now the Windows default. See the [current guide](win32.md) and [verification results](platform-parity.md#win32-progress). The instructions and build tags below describe the original rollout.

You are working in the Goi repository on a Windows VM. Implement a native
Win32 backend for Goi, an immediate-mode GUI toolkit written in Go.

**Start by inspecting the repository and the VM. Give me a brief assessment
of the architecture and your approach, then implement Phase 1 immediately.**
Continue through the milestones, testing each as you go. Ask me about
significant architectural decisions or public API changes. Do not commit,
push, remove existing backends or change platform defaults without my approval.

## Context and references

Goi originally used GoGPU/wgpu by default, with SDL3 as an alternative.
The macOS default is now Goi's Cocoa/AppKit backend, with software and Metal
renderers. Linux builds include Goi's Wayland and X11 clients and select one
at runtime, with software and offscreen OpenGL ES rendering. Windows still
defaults to GoGPU. The goal is a Windows backend we can eventually make the
default after it reaches comparable quality.

Start with [AGENTS.md](../AGENTS.md), the [README](../README.md),
[backend selection](backends.md) and the [platform parity checklist](platform-parity.md).
Then review:

- [Cocoa bring-up](macos-bringup.md) for native desktop integration and lifecycle.
- [Wayland](wayland.md), [Wayland tests](wayland-testing.md), [X11](x11.md)
  and [Linux performance](linux-performance.md) for presentation, damage,
  pacing, benchmarks and resource lifetime.
- [Window controls](windows.md), [desktop services](desktop.md) and
  [tray applications](tray.md) for public behavior.

Trace a frame from `window.go`, `window_controls.go`, `renderer_native.go`
and `app.go` through `internal/platform/`. Compare `internal/backend/cocoa/`,
`wayland/`, `x11/` and `linuxui/` under `internal/backend/`. Review
`internal/render/`, `internal/titlebar/`, `desktop/` and `sound/` before
adding platform-specific code.

## Constraints

- Use Go and native Windows APIs, preferably `golang.org/x/sys/windows`.
  Support `CGO_ENABLED=0`. The Win32 binary must not depend on SDL, GoGPU,
  wgpu, GLFW or another windowing framework.
- Select the new backend with `-tags goiwin32` on Windows. Report `goiwin32`
  through `goi.Backend` and `ui.Window().State().Backend`. Keep untagged
  Windows builds on GoGPU. Preserve tag precedence: `sdl3` before `gogpu`
  before platform tags. Leave Linux and macOS defaults intact.
- Check all GoGPU-only constraints, including the presenter, title bar,
  tests and platform adapter. Extend `scripts/check-backends.sh` to cover
  Windows selection, conflicting tags and dependency isolation.
- Reuse the public API, widget and layout code, rendering commands, software
  rasterizer, input queues and title bar logic. Keep Win32 details isolated.
  Follow repository conventions and avoid unrelated refactoring.
- Target Windows 10 and 11, amd64 and arm64. Inspect the VM's OS version,
  Go toolchain, display driver, DPI, available tools and graphical session.
  Assume no dedicated GPU. Run graphical tests in an interactive session.

## Phase 1 — Open a window and draw

1. Add the build constraints, platform adapter and Win32 backend. Implement
   class registration, window creation and destruction, OS thread ownership,
   window procedure, message pump and clean shutdown. Support sequential
   `Run` calls in one process.
2. Handle resize, title, icon, initial DPI awareness and accurate client
   dimensions. Connect the existing Goi software rasterizer to a Win32
   DIB/GDI presentation path. Repaint exposed areas from retained pixels.
3. Verify backend and renderer reporting. From the repository root in
   PowerShell, run:

   ```powershell
   $env:CGO_ENABLED = '0'
   go run -tags goiwin32 ./examples/canvas -renderer software -frames 4
   ```

   Expect `goiwin32 renderer: software`, a correctly drawn window and a
   clean exit. Run again without `-frames 4` to inspect drawing and resize.
   Bring up `./examples/showcase`, `./examples/window`, `./examples/todo`
   and the remaining examples. Record any gaps for the next milestones.

## Phase 2 — Input

- Implement pointer movement, buttons, capture, capture loss, native cursors,
  vertical and horizontal scrolling, keyboard events, modifiers and repeat.
- Handle focus changes, international layouts, Unicode text including UTF-16
  surrogate pairs, IME composition and clipboard copy, cut and paste.
- Preserve queued actions until widgets consume them. Test clicks and keys
  arriving between draws, focus loss during a drag, and text input without
  dropped or duplicated characters.

## Phase 3 — Window management and decorations

- Implement minimum and maximum sizes, fixed-size windows, minimize,
  maximize, restore, fullscreen transitions and accurate `WindowState`.
- Support native decorations and Goi custom title bars. Preserve native
  hit testing, dragging, resizing, snapping, maximize behavior and Windows 11
  integration, using DWM where available.
- Support Per-Monitor DPI Awareness V2, DPI changes, movement between
  displays and system light/dark theme integration. Verify layout, pointer
  coordinates and rendered pixels agree at multiple scales.

## Phase 4 — Desktop integration

Use the existing Goi desktop and application APIs. Implement native open
and save dialogs with COM and `IFileDialog`, file drag-and-drop, opening
URLs and files, notifications, application identity and icons. Add tray
icons and menus via `Shell_NotifyIcon`, tray-only startup, window reopening,
worker wakeups and application shutdown. Test reopening after teardown and
quitting with no visible window.

## Phase 5 — Performance and resource lifetime

Consider resource ownership from Phase 1. Once the main features work:

- Track damage, redraw only changed regions and reuse bounded framebuffer
  storage during resize. Keep interactive resize and input responsive.
- Use event-driven waits. Match Cocoa and Linux idle behavior: by default,
  back off to 100 ms after eight unchanged frames. Respect explicit
  `FrameInterval` and `IdleInterval`. Wake on input and worker requests.
  Suspend rendering when minimized or hidden while continuing dispatch.
- Measure idle CPU, callback rate, resize allocations, presentation costs
  and memory over time. Sample GDI and USER objects, process handles,
  native memory, Go heap and goroutines after warmup and repeated closes.
  Check resource cleanup on startup failures as well as normal shutdown.
- Add repeatable benchmarks and lifetime tests comparable to the Linux and
  macOS checks. Record actual measurements and the VM configuration.

## Phase 6 — Optional Direct3D 11 renderer

After software rendering is stable, implement native D3D11 and DXGI with
direct swapchain presentation. Reuse Goi geometry and drawing commands,
avoid CPU framebuffer readback, and handle resizing and device teardown.
Keep software rendering independent of Direct3D and the default renderer.

Use hardware acceleration when available and Microsoft's WARP software
rasterizer for development and testing without a suitable GPU. Verify
shader compilation, textures, clipping, presentation and rendering
correctness on WARP. Report hardware performance and physical multi-monitor
behavior separately when appropriate hardware is available.

## Verification and documentation

Run these checks regularly from the repository root in PowerShell:

```powershell
go test ./...
go test -tags goiwin32 ./...
go test -tags gogpu ./...
go test -tags sdl3 ./...
go vet -tags goiwin32 ./...
```

Verify cgo-disabled builds explicitly with `$env:CGO_ENABLED = '0'`.
Inspect `go list -deps -tags goiwin32 ./examples/showcase` for unwanted
dependencies. Run `sh scripts/check-backends.sh` where a POSIX shell is
available. Cross-build Windows arm64 and the existing Linux and macOS
defaults, restoring the host `GOOS` and `GOARCH` before live tests.

Add focused Windows tests. Run real examples, automate input and window
operations where possible, and inspect screenshots or pixels. Exercise
repeated creation and destruction, long sessions, resize, focus, clipboard,
file drops, tray behavior and shutdown. A successful build alone is not
a runtime pass.

Maintain a Windows section in `docs/platform-parity.md` and a dedicated
Win32 implementation and testing guide. Document architecture, build
commands, runtime requirements, supported features, reproducible tests,
measurements, known limitations and remaining gaps. Keep `docs/windows.md`
as the cross-platform window controls guide.

At each milestone, summarize what works, what you verified on the VM and
what still needs manual or physical hardware testing. Leave the decision
to switch the Windows default to me.
