# macOS backend: first milestone

**Goal:** run the existing showcase on the MacBook with a native menu-bar item, no initial window, and one resizable software-rendered window that can close and reopen in the same process.

Start from `main` containing `a3f9770960408ad538235d9687fc1f7b748036c9` (`tray icons support linux`). This revision includes `goi.NewApp`, tray menus and the `-tray-only` showcase. Check the Mac checkout with `git merge-base --is-ancestor a3f9770 HEAD` (exit 0 means present). Work in a logged-in macOS graphical session. Linux cross-builds cannot validate AppKit thread ownership, Retina scaling or menu events.

**Status:** `goicocoa` is a proposed build tag. At the baseline, Go silently ignores it and builds the default GoGPU backend. Verify the backend name at runtime before counting any test as a pass.

## 1. Prove a native window

- Keep GoGPU as the untagged default and SDL3 optional. Add a Darwin-only `goicocoa && !sdl3` adapter. Update the GoGPU-only constraints in [`window_native.go`](../window_native.go), [`gpu_native.go`](../gpu_native.go) and [`window_native_test.go`](../window_native_test.go). Keep shared `!sdl3` renderer code available. Follow [AGENTS.md](../AGENTS.md) for backend isolation and frame invariants.
- Keep Cocoa code in an internal package, with a thin root adapter like [`window_goiwayland_linux.go`](../window_goiwayland_linux.go). Validate a cgo-free bridge to system AppKit, Core Graphics and the Objective-C runtime on the Mac. `purego` is a candidate; isolate its imports from GoGPU builds. No GoGPU fork, new end-user runtime or Metal implementation is needed.
- Pin the original main thread before AppKit initialization. Prove native callbacks, object lifetimes and autorelease pool cleanup. Create an `NSWindow` and present pixels from [`software_native.go`](../software_native.go). Use logical points for layout and backing pixels for rasterization. Verify resize, redraw, close and teardown.

Target smoke test:

```sh
CGO_ENABLED=0 go run -tags goicocoa ./examples/canvas -renderer software -frames 4
```

Expect `goicocoa renderer: software` and a clean exit. Rerun without `-frames 4` to inspect resizing and pointer alignment. Check that the selected build excludes GoGPU, wgpu and SDL3 with `CGO_ENABLED=0 go list -deps -tags goicocoa ./examples/canvas`.

## 2. Keep the menu bar alive without a window

Read [`app.go`](../app.go), [`window.go`](../window.go) and the [lifecycle contract](desktop.md#application-lifetime-and-tray-menus) before choosing the event-loop design.

- `App.Run` currently registers a tray, waits on a Go channel when windowless, and calls `runWindow` for each window. That works with a separate D-Bus service. **Blocking the AppKit thread on that channel would prevent a menu click from ever opening the first window.** Keep one `NSApplication` event loop alive across all window lifetimes. Wake it for worker requests, dispatch actions serially with UI frames, and release window resources without terminating the app.
- Implement `NSStatusItem` and `NSMenu` on the main thread. [`desktop/unsupported.go`](../desktop/unsupported.go) currently supplies `NewTray` for every non-Linux build. Split out that stub when adding Cocoa support; keep unrelated services and untagged builds compiling. Linux-specific D-Bus details need not carry over.
- Preserve `goi.Run` for single-window callers, `QuitOnLastWindowClose`, per-window `OnClose`, and explicit `App.Quit`. Keep application data outside window state, as in [`examples/showcase/main.go`](../examples/showcase/main.go).

Target acceptance test:

```sh
CGO_ENABLED=0 go run -tags goicocoa ./examples/showcase -tray-only
```

1. Verify the menu-bar icon appears with no window. Choose **Open**, edit a gallery value and note the process ID.
2. Close the window using the native close button. Reopen via **Pages → Widgets**. Verify the value and process ID are unchanged. Toggle **Show backend in title** and confirm `goicocoa`.
3. Close the window again. Choose **Quit** with no window open. Confirm the icon disappears and the process exits. Repeat with `-tray` to check visible startup.

## 3. Record evidence and continue parity

Run `go test ./...`, `go test -tags sdl3 ./...` and `CGO_ENABLED=0 go test -tags goicocoa ./...`. Record macOS version, architecture, display scale and observed results in the [platform parity checklist](platform-parity.md). Run Wayland regressions on Linux for shared changes.

Next prioritize Retina transitions, Command shortcuts, text input, clipboard, native open/save panels and file drops. Test packaging separately: `AppOptions.ID` is the logical identity; a packaged `.app` should use the matching `CFBundleIdentifier` in `Info.plist`. `go run` does not verify bundle identity. Defer Linux default changes, simultaneous windows and GPU work until separate milestones.
