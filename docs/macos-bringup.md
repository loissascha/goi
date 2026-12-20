# macOS backend: running and testing Cocoa

Use [WindowGroup](multiple-windows.md) for simultaneous native windows or `App` for sequential windows and optional menu-bar-only startup. Each window has its own renderer, display link, redraw schedule and input queue. A shared AppKit pump waits for the earliest frame deadline or an event, routing input by native window and Edit commands by key window.

Run the multi-window checks on a logged-in desktop, one test process at a time so they don't compete for focus:

```sh
GOI_TEST_COCOA=1 GOI_TEST_METAL=1 MTL_DEBUG_LAYER=1 go test -race -p 1 -count=1 -run 'TestWindowGroupCocoa|TestDockWindowsCocoa|TestCocoaPeers' . ./internal/backend/cocoa
```

[Build and sign a macOS application](macos-packaging.md) · [Recorded parity checks](platform-parity.md) · [Remaining Wayland gaps](wayland.md#remaining-gaps-compared-with-cocoa)

Work in a logged-in macOS graphical session. Cross-builds cannot validate AppKit thread ownership, Retina scaling or menu events.

Cocoa is the default on macOS. The [platform adapter](../internal/platform/cocoa_darwin.go) connects Goi to [AppKit via purego](../internal/backend/cocoa). The explicit `goicocoa` tag remains compatible. Use `-tags gogpu` for the previous default.

## 1. Prove a native window

Call `Run` from the main goroutine. Cocoa pins the original thread, lays out in points and rasterizes at the window's backing scale. The software renderer copies damaged rows into a retained AppKit-owned `NSBitmapImageRep`. Live resize callbacks draw the new layout inside AppKit's tracking loop, with a guard against reentering a frame.

On macOS 14+ a view-specific `CADisplayLink` follows the screen during active rendering. Older systems use a 60 Hz timer. After eight consecutive unchanged frames the window pauses the display link and backs off to 100 ms between callbacks. Input interrupts the idle wait. Set `FrameInterval` explicitly for a fixed minimum interval without automatic backoff, or set `IdleInterval` to choose a longer delay starting at the first unchanged frame. Hidden and minimized windows wait for native events or worker requests.

Target smoke test:

```sh
CGO_ENABLED=0 go run ./examples/canvas -renderer software -frames 4
GOI_TEST_COCOA=1 CGO_ENABLED=0 go test -count=1 -v ./internal/backend/cocoa
```

Expect `goicocoa renderer: software` and a clean exit. Rerun without `-frames 4` to inspect resizing and pointer alignment. Check that the selected build excludes GoGPU, wgpu and SDL3 with `CGO_ENABLED=0 go list -deps ./examples/canvas`.

### Direct Metal presentation

```sh
CGO_ENABLED=0 go run ./examples/canvas -renderer metal -frames 4
MTL_DEBUG_LAYER=1 GOI_TEST_METAL=1 CGO_ENABLED=0 go test -count=1 -v ./internal/backend/cocoa
```

`Options.Renderer: "metal"` compiles [embedded shaders](../internal/backend/cocoa/goi.metal) with the system Metal framework. The [renderer](../internal/backend/cocoa/metal_darwin.go) copies Goi's packed vertices into three rotating buffers. Commands retain their atlas until completion. Each changed frame redraws every clipped batch into a new `CAMetalLayer` drawable. Identical frames skip drawable acquisition. Only the pixel test reads GPU data back to the CPU.

For glyph additions and dynamic image edits, Metal uploads only the dirty rectangle when all earlier submissions have completed. A busy atlas, resize of the texture or full reset uses a new texture so CPU writes cannot race GPU reads. `TestMetal` checks partial updates by reading back both changed and untouched texels and verifies replacement with an incomplete command buffer.

An explicit Metal request reports device and shader initialization errors. Omit the renderer or select `"software"` for CPU rendering. The software path does not create a Metal device. Neither path requires Xcode's offline shader compiler.

### Rendering benchmarks

```sh
GOI_TEST_COCOA=1 GOI_TEST_METAL=1 CGO_ENABLED=0 go test -p 1 -run '^$' -bench 'Benchmark(CocoaPixelUpload|MetalPass|MetalAtlasUpload|CocoaFrame|SoftwareFrame)$' -benchmem . ./internal/backend/cocoa
```

`BenchmarkMetalAtlasUpload` on Apple M4, 2026-12-20: replacing a 1024×1536 atlas took 834 µs; updating 480×320 took 35.6 µs and 1×1 took 1.91 µs. This isolates CPU upload with no GPU readers. See [the Studio probe](editor-followups.md#cocoa-regression-pass) for a running window.

Apple M4, arm64, 2026-12-14, microseconds per operation:

| Workload | 1080p | 2160p | Dec 20 retest, 1080p | Dec 20 retest, 2160p |
|---|---:|---:|---:|---:|
| Full software frame | 1106 | 4025 | 1492 | 5865 |
| Incremental software frame, progress change | 82 | 97 | 96.6 | 106 |
| Incremental software frame, unchanged | 73 | 74 | 74.4 | 74.4 |
| Copy entire bitmap into AppKit storage | 131 | 737 | 154 | 950 |
| Copy 256×64 pixels into AppKit storage | 1.44 | 1.51 | 1.71 | 1.72 |
| Offscreen Metal clear and two small clipped draws, including completion wait | 446 | 494 | 411 | 549 |

These are separate workloads. The copy excludes AppKit compositing; the Metal pass excludes display pacing and uses a smaller scene than the software frame. They do not measure end-to-end frame rates. The [December 20 run](platform-parity.md#2026-12-20-regression-pass) used three 1× displays and overlapped a Swift clipboard probe. The two runs are not a controlled comparison of revisions.

## 2. Keep the menu bar alive without a window

Read [`app.go`](../app.go), [`window.go`](../window.go) and the [lifecycle contract](tray.md) before choosing the event-loop design.

`App.Run` pumps one `NSApplication` across window lifetimes. Worker requests post an application-defined event. Tray callbacks run serially with UI frames. When a menu is present, clicking the status item opens that menu; without a menu it triggers `Activate`. Keep application data outside window state, as in [`examples/showcase/main.go`](../examples/showcase/main.go).

Target acceptance test:

```sh
CGO_ENABLED=0 go run ./examples/showcase -tray-only
```

1. Verify the menu-bar icon appears with no window. Choose **Open**, edit a gallery value and note the process ID.
2. Close the window using the native close button. Reopen via **Pages → Widgets**. Verify the value and process ID are unchanged. Toggle **Show backend in title** and confirm `goicocoa`.
3. Close the window again. Choose **Quit** with no window open. Confirm the icon disappears and the process exits. Repeat with `-tray` to check visible startup.

## 3. Keyboard and menus

In a text field, try **Edit → Select All**, Cut, Copy and Paste. Option-Left/Right moves by word; Command-Left/Right moves to the start or end. Add Shift to extend a selection. Option-Delete removes a word and Command-Delete removes text back to the start. With a selection, either deletes just that selection. Word movement groups letters, numbers, combining marks and underscores. Use **Window** for Minimize (Command-M), Zoom and Close (Command-W).

Paste runs on a worker because a pasteboard owner can provide its text lazily. Goi accepts up to 1 MiB of UTF-8 text and discards results that arrive after five seconds, after the window loses focus or when a different field is focused. Only one native read can be in flight. A timeout does not cancel the underlying AppKit call; new requests are ignored while it is outstanding. `TestAppKit` uses a private pasteboard so it leaves the system clipboard untouched.

## 4. Stress window lifetimes and scaling

```sh
GOI_COCOA_WINDOWS=40 CGO_ENABLED=0 go test -count=1 -timeout 4m -run '^TestCocoaLifetime$' -v ./internal/backend/cocoa
```

This opens visible windows in sequence, alternating software and Metal, and renders 60 frames per window. It switches backing buffers from 1× to 2× and back at a fixed point size, checks cleanup, and reports descriptors, goroutines, live Go heap and peak resident memory. Increase the window count and timeout together for a longer run.

For a physical display check, connect screens with different backing scales. Run `CGO_ENABLED=0 go run ./examples/canvas -renderer metal` and move the window fully onto each screen and back. Check text sharpness, triangle clipping, pointer alignment and slider capture during an outside drag. Repeat with `-renderer software` and with `./examples/window` for custom decorations. The synthetic scale test cannot verify AppKit's screen-change notifications or display-link migration.

## 5. Record evidence and continue parity

Run `go test ./...`, `go test -tags gogpu ./...`, `go test -tags sdl3 ./...` and `CGO_ENABLED=0 go test ./...`. Record macOS version, architecture, display scale and observed results in the [platform parity checklist](platform-parity.md). Run Wayland regressions on Linux for shared changes.

Use the [desktop showcase checks](desktop.md#showcase-checks) for native open/save panels, Finder drops, launching, notifications and tray registration. Follow the [packaging tutorial](macos-packaging.md) for bundled notification permission and identity checks. `go run` does not verify bundle identity.
