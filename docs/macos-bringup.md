# macOS backend: first milestone

**Goal:** run the existing showcase on the MacBook with a native menu-bar item, no initial window, and one resizable software-rendered window that can close and reopen in the same process.

Work in a logged-in macOS graphical session. Cross-builds cannot validate AppKit thread ownership, Retina scaling or menu events.

**Status:** `goicocoa` selects the experimental software-only backend on Darwin. The [root adapter](../window_goicocoa_darwin.go) connects Goi to [AppKit via purego](../internal/cocoa). Untagged builds use GoGPU; `sdl3` still takes precedence. Verify the backend name at runtime before counting any test as a pass.

## 1. Prove a native window

Call `Run` from the main goroutine. Cocoa pins the original thread, lays out in points and rasterizes at the window's backing scale. The software renderer copies damaged rows into a retained AppKit-owned `NSBitmapImageRep`. Live resize callbacks draw the new layout inside AppKit's tracking loop, with a guard against reentering a frame.

The default active cadence is 60 Hz. After eight consecutive unchanged frames the window backs off to 100 ms between callbacks. Input interrupts the idle wait. Set `FrameInterval` explicitly for a fixed minimum interval without automatic backoff, or set `IdleInterval` to choose a longer delay starting at the first unchanged frame. Hidden and minimized windows wait for native events or worker requests.

Target smoke test:

```sh
CGO_ENABLED=0 go run -tags goicocoa ./examples/canvas -renderer software -frames 4
GOI_TEST_COCOA=1 CGO_ENABLED=0 go test -count=1 -tags goicocoa -v ./internal/cocoa
```

Expect `goicocoa renderer: software` and a clean exit. Rerun without `-frames 4` to inspect resizing and pointer alignment. Check that the selected build excludes GoGPU, wgpu and SDL3 with `CGO_ENABLED=0 go list -deps -tags goicocoa ./examples/canvas`.

## 2. Keep the menu bar alive without a window

Read [`app.go`](../app.go), [`window.go`](../window.go) and the [lifecycle contract](desktop.md#application-lifetime-and-tray-menus) before choosing the event-loop design.

`App.Run` pumps one `NSApplication` across window lifetimes. Worker requests post an application-defined event. Tray callbacks run serially with UI frames. When a menu is present, clicking the status item opens that menu; without a menu it triggers `Activate`. Keep application data outside window state, as in [`examples/showcase/main.go`](../examples/showcase/main.go).

Target acceptance test:

```sh
CGO_ENABLED=0 go run -tags goicocoa ./examples/showcase -tray-only
```

1. Verify the menu-bar icon appears with no window. Choose **Open**, edit a gallery value and note the process ID.
2. Close the window using the native close button. Reopen via **Pages → Widgets**. Verify the value and process ID are unchanged. Toggle **Show backend in title** and confirm `goicocoa`.
3. Close the window again. Choose **Quit** with no window open. Confirm the icon disappears and the process exits. Repeat with `-tray` to check visible startup.

## 3. Record evidence and continue parity

Run `go test ./...`, `go test -tags sdl3 ./...` and `CGO_ENABLED=0 go test -tags goicocoa ./...`. Record macOS version, architecture, display scale and observed results in the [platform parity checklist](platform-parity.md). Run Wayland regressions on Linux for shared changes.

Use the [desktop showcase checks](desktop.md#showcase-checks) for native open/save panels, Finder drops, launching, notifications and tray registration. Continue with Retina transitions, Command shortcuts, text input and clipboard interoperability. Test packaging separately: `AppOptions.ID` is the logical identity; a packaged `.app` should use the matching `CFBundleIdentifier` in `Info.plist`. `go run` does not verify bundle identity. Defer Linux default changes, simultaneous windows and GPU work until separate milestones.
