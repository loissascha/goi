# Platform parity checklist

[Desktop layer surfaces](layer-shell.md) are an optional native Wayland
capability. See [runtime and cross-build evidence](layer-shell-testing.md).
Other backends expose `layer.ErrUnsupported`.

For video, audio tracks, subtitles, system controls and background behavior, use the [media release checklist](media-release.md). The highest open desktop editor priority is [native clipboard interoperability](editor-followups.md#next-priorities).

See the [macOS checks](macos-bringup.md), [packaging tutorial](macos-packaging.md) and [remaining Wayland gaps compared with Cocoa](wayland.md#remaining-gaps-compared-with-cocoa).

Use `goiwayland` as the behavioral baseline for future Goi-owned backends. Copy the **Port** column for each new target, such as Cocoa or Win32. Record **pass**, **partial**, **missing** or **not applicable** with an OS version and test reference. An empty box means unverified. A cross-build alone is not a runtime pass. SDL3 is a separate implementation.

Run the [showcase](../examples/showcase), [window](../examples/window), [canvas](../examples/canvas) and [TODO](../examples/todo) demos. See [Wayland support and limitations](wayland.md), [recorded tests](wayland-testing.md) and [desktop service checks](desktop.md#showcase-checks). Compare observable behavior; the new port need not reproduce Linux protocols.

## Cocoa progress

### 2026-12-21 video playback

After `377087f`, macOS 27.0.1, Apple silicon, `CGO_ENABLED=0`. The [video demo](video.md#macos) passed manual embedded MP4 playback, seek, resize and paused return after minimization on software, and Localstream movie playback, seeking, synchronized audio and native fullscreen on Metal. `GOI_TEST_COCOA=1 CGO_ENABLED=0 go test -count=1 -run '^TestCocoaVideo$' ./internal/backend/cocoa` passed on a logged-in desktop. This muted test checks local MP4 decoding, time progression after seeking, presentation above the bitmap and detachment.

### 2026-12-20 regression pass

`d7e8c1b` plus the Cocoa input fix and tests in this pass. macOS 27.0.1 (26A434), Apple M4 arm64, Go 1.27.5, three 2560×1440 displays at 1×. [Native test commands](macos-bringup.md). Example automation used temporary Go build overlays and synthetic AppKit events; the named tests are in the repository.

| Status | Evidence |
|---|---|
| Pass | `go test ./...`, cgo-free, race, `gogpu` and `sdl3` suites, `go vet ./...` and `sh scripts/check-backends.sh`. The cgo-free canvas dependency list contained Cocoa and Metal and excluded GoGPU, wgpu and SDL3. Optional backend suites do not establish native window behavior on those backends. |
| Pass | All 27 examples other than `performance` opened on software and Metal. The overlay selected the renderer, reduced content size by 91×59 points, posted Tab and Shift-Tab, then invoked native Close on frame four. `windows` and `docking` used the single-window fallback. Unmodified four-frame canvas reported both renderers. `TestBundle` passed; `open -n -W` launched an ad hoc signed canvas bundle on Metal and it exited after four frames. |
| Pass | `examples/performance` on demand: zero callbacks in 3.001 s idle and no skipped 105 ms intervals in 15 samples per renderer. Worker wake p50/p95: software 295/361 µs, Metal 323/538 µs. Animation lateness p95: 1.52/1.43 ms respectively. |
| Pass | `TestCocoaLifetime`: 40 windows, 2,400 frames alternating renderers with synthetic 1× → 2× → 1×. Samples from windows 4–40: 9 descriptors, 3 goroutines, 0.3 MiB live Go heap; peak RSS 112.2 → 119.9 MiB. On each renderer, moved canvas and custom-bar window across actual screens 0 → 1 → 2 → 0. Display ticks continued at 1× with unchanged 720×520 and 540×392 point views. |
| Pass | `TestAppKit` reproduced lost Shift on pointer entry/exit. The fix preserves native modifiers; `TestCocoaMenuAndPastePreserveModifiers` covers menu edits and asynchronous paste. Native tests also exercise an Option drag released beyond the view, retained drag event cleanup, veto then close, Save directory and extension filters, and private pasteboard size limits and replacement. |
| Pass | Race-enabled example walkthroughs: editor double/triple click, Cut/Paste and word/line deletion; workspace palette, dirty tab and window veto; showcase `-tray-only` (software) and `-tray` (Metal) reopened via Pages → Widgets, retained `é` at both closes, showed `goicocoa` in the title and quit windowless. TODO restored `λ🎵` after relaunch with no session draft on both renderers, using a temporary home and private Command-V paste for the emoji. |
| Partial | `TestMetal` with API validation now checks alpha-aware filtering, atlas edge clamping and switching back to nearest. In offscreen comparisons with software at synthetic 1×, 1.25× and 2×, canvas and fonts matched exactly; Studio `-smooth`, layers and custom window differed by at most one RGB level. [Nearest and vector exceptions](editor-followups.md#cocoa-regression-pass) remain. |
| Partial | Private pasteboard `TestClipboardLive` and a separate Swift/AppKit process exchanged text, PNG and file URLs after writer exit. Still check general clipboard managers, real Finder drags, overwrite prompts, notification permissions, physical input and mixed-DPI displays. [Muted Audio Queue results](audio-followups.md#next-validation) do not measure audible output. |

### Earlier Retina checks

2026-12-14 · macOS 27.0.1 (26A434), arm64, built-in Retina display, 2× backing scale. [Commands and manual checks](macos-bringup.md).

| Status | Evidence |
|---|---|
| Pass | Four-frame canvas printed `goicocoa renderer: software` and exited. The cgo-free dependency list excluded GoGPU, wgpu and SDL3. |
| Pass | `TestAppKit` checks accessory/regular activation changes and runtime icon size. A temporary showcase overlay verified regular policy while minimized and hidden, accessory after closing, regular after reopening, then application-menu Quit. |
| Partial | AppKit cursor rectangles for buttons, text fields and sliders are exercised by `TestAppKit`. Check physical hover alignment after zooming, scrolling and resizing. |
| Pass | `GOI_TEST_COCOA=1` `TestAppKit`: native submenu toggle, two windows in sequence, resize from 320×200 to 400×200 points, bitmap presentation, native close and worker wakeup. |
| Pass | Showcase `-tray-only` and `-tray` with a temporary test overlay driving `NSMenu`, `NSEvent` and `performClose:`: edited the draft to `é`, reopened via Pages → Widgets in the same process, checked the draft at both `OnClose` calls, toggled `goicocoa` in the title and quit while windowless. |
| Partial | Visual icon placement, physical input and drag alignment, live resizing, clipboard interoperability, mixed-scale displays and long-run resource use still need manual verification. |
| Partial | `TestAppKit`: attached Open and Save sheets, multiple-folder configuration, suggested name, native dismissal, context cancellation and conversion of a new save URL. A synthetic drag on a private pasteboard delivered local paths in order and skipped a remote URL. Confirm selections and Finder drags manually using the [showcase checks](desktop.md#showcase-checks). |
| Partial | A `go run` smoke check registered and removed a worker-created tray, rejected a non-web URL and a directory launch, and submitted a notification. Verify actual handler launches, banner visibility and bundled notification permissions separately. |
| Pass | `TestTitleBarClip`, `TestCocoaTitleBarCapture`, `TestCocoaTitleBarCursorClip` and `TestAppKit` cover 2× clipping, capture, cursor placement and hidden native buttons. The window demo with synthetic events kept 540×340 content in all three modes, zoomed/restored on double-click and closed via custom controls. A separate 1.25× UI scale check hid the bar in fullscreen and restored the original content size. |
| Partial | Check physical title dragging and edge resizing with `CGO_ENABLED=0 go run -tags goicocoa ./examples/window`. AppKit manages resize margins. |
| Pass | `GOI_TEST_METAL=1` `TestMetal` with Metal API validation on Apple M4: offscreen BGRA readback checked clipping, blend factors, sampling and orientation. Seven direct drawable submissions exercised resize, atlas replacement and buffer reuse. |
| Pass | `TestCocoaIdleWake` and `TestAppKit`: active display-link ticks, paused idle link, non-recursive resize entry and retained software image with partial updates verified through AppKit view readback. |
| Pass | Temporary lifecycle harness alternated software and Metal through 12 windows, native and custom bars, with a persistent status item. Twelve `OnClose` calls and two Go goroutines at each sampling point. This is a short lifecycle test, not a long-term memory measurement. |
| Pass | `TestCocoaEditing` covers Unicode word selection, deletion, line navigation and printable Option input. `TestAppKit` checks native modifier events and Edit → Copy validation and dispatch without altering the clipboard. |
| Pass | `TestAppKit` delivered native enter/exit events after resize and read Unicode from a private pasteboard, discarding an expired result. `TestCocoaLeaveBlurAndPaste` covers capture, hover, focus and paste targeting. |
| Pass | `TestCocoaLifetime`: 40 sequential windows, 2,400 frames alternating software and Metal, synthetic 1× → 2× → 1×. From window 4 through 40, samples stayed at 9 file descriptors, 3 goroutines, 0.3 MiB live Go heap and 116 MiB peak RSS. Physical screen transitions and longer sessions remain manual checks. |
| Pass | `TestBundle` built an ad hoc signed universal app with PNG → ICNS conversion, checked Foundation’s bundle identifier and the compiled backend, and detected a modified resource. Launch Services opened the packaged canvas on Metal. `NSWorkspace` launched the showcase with `-tray` and `-tray-only`; both honored system Quit with the expected Dock policy. Intel execution, Developer ID signing, notarization and notification permission UI remain unverified. |

## Win32 progress

Windows 10 Pro 22H2 (19045), amd64 VM, 96 DPI, Microsoft Basic Display Adapter.
See the [Win32 guide](win32.md) for reproduction commands and measurements.

2026-12-21, after `3dbd661`, Go 1.27.5 cgo-free: default, GoGPU and SDL3 suites, `go vet ./...`, `sh scripts/check-backends.sh` and four-frame software canvas passed. `GOI_TEST_WIN32=1` root and Win32 backend tests passed, including fullscreen restoration, retained pixels, worker wake, synthetic DPI and limits. [Video checks](win32.md#video) passed twice. [Clipboard exchange](editor-followups.md#desktop-exchange-validation) passed after the DIBV5 fix. The video example also cross-built for Darwin arm64, WebAssembly and Windows arm64/386 (unsupported playback fallback on the latter two Windows architectures). No native Linux, macOS, browser or Android runtime pass here. `go test -race ./sound ./video` requires cgo and a C compiler; GCC was unavailable.

| Status | Evidence |
|---|---|
| Pass | `CGO_ENABLED=0` canvas reported `goiwin32 renderer: software`. All six examples opened, resized and closed. Backend selection checks cover conflicting tags. |
| Pass | Manual VM smoke check: the developer ran all examples and confirmed tray and application icons worked. |
| Pass | `TestWin32Run` covers startup failure, Unicode title change, icon installation, sequential windows, native and frame-requested close, queued edits, clicks, repeat and surrogate pairs. `TestRetainedPixels` checks color and exposure repaint. |
| Partial | `TestWin32Controls` covers maximize, fullscreen and restoration with automatic and client bars at 1.25× UI scale. Verify physical resizing, snapping, Windows 11 and mixed DPI. |
| Partial | `TestCaptureLoss` checks cancellation and split surrogate pairs. Physical IME, clipboard interoperability, cursor and both wheel axes still need checks. |
| Pass | `TestWin32FullscreenStartup` restores a fixed-size client-decorated window. `TestDPIAndLimits` simulates 96–192 DPI, checking client size, title bar, tracking limits and pointer coordinates. |
| Pass | `TestEditingShortcuts` and `TestClipboardMemory` check queued commands and native Unicode text storage without replacing clipboard contents. |
| Partial | `TestWin32WorkerWake` exercises minimized close and reopening. `TestWindowsDialogs` and `TestWindowsPickerResults` check selection, Save, dismissal and cancellation. `TestFileDrop` checks synthetic paths. Verify Explorer drops and launches. |
| Partial | `TestWindowStress` exercises 200 windows and 1,200 size changes across UI threads. `BenchmarkPresent` covers source images through 4K. Full-resolution display tests remain open. |
| Partial | `TestWindowsTray` registers a shell icon, simulates primary activation, checks menu toggle dispatch and cancels. `TestWin32TrayOnly` reopens a window and quits with none visible. Verify physical menu interaction, taskbar grouping and notification visibility. |
| Pass (VM) | Optional `d3d11`: canvas, user-verified video demo, pixel and resize tests on default device and forced WARP. Physical GPU performance remains open. |

After `5dbb623`, a temporary LLVM-MinGW Clang toolchain enabled race tests for sound, video, desktop, camera and D3D11. Ordinary desktop builds remain cgo-free. The Win32 window stress test exercised 200 windows and 1,200 resizes across seven UI threads with nine GDI objects.

## Windows and lifetime

| Port | Wayland baseline | Acceptance check |
|---|---|---|
| ☐ | `CGO_ENABLED=0`, one window per `Run`, independent platform package | Build without a C compiler, SDL or GoGPU. Run several windows sequentially; no growing descriptor or handle count. |
| ☐ | App ID, title and optional square runtime icon | Check launch grouping, task switcher and title updates separately. A missing icon protocol must not prevent startup. |
| ☐ | Logical initial size, minimum/maximum dimensions, fixed-size mode | Resize against limits. Client decoration height is outside the content area. |
| ☐ | Start maximized or fullscreen; minimize, maximize, restore, toggle fullscreen and close at runtime | Use window demo and desktop controls. Verify state after the desktop responds, including restoration of normal size. |
| ☐ | Frame-scoped `ui.Window()` and `State()` | Read title, focus, resizability, maximized, fullscreen and client-decoration state from root and columns. Check optional dialog parent handle. |
| ☐ | Automatic server decoration preference, client fallback, forced client mode | Run window demo with `-auto`, `-standard` and no flags. Exactly one title bar outside fullscreen, none inside. |
| ☐ | Custom bar and button paint callbacks; left/right groups, visibility, alignment, colors and geometry | Verify hover, press, inactive colors, custom text/art, and cancel by releasing off-button. |
| ☐ | Title drag, double-click maximize/restore, edge and corner resize | Check resize cursors and hit areas; verify content input is offset correctly and fixed windows cannot be dragged larger. |
| ☐ | Nonblocking dispatch and `OnClose` after drawing starts | Cover, minimize, restore and close under input load. Do not lose or replay input during skipped draws. Release resources once. |
| ☐ | App lifetime independent of its window, shared ID/name/icon defaults and per-window overrides | Start without a window, open, close to tray and reopen in the same process. Check one `OnClose` per rendered window and both last-window policies. |
| ☐ | Explicit app quit and worker wakeups | Quit with no windows and while frame callbacks are suspended. App shutdown removes the tray and releases the active window. |

## Input and shared UI

| Port | Wayland baseline | Acceptance check |
|---|---|---|
| ☐ | Pointer motion, left press/release, capture, enter/leave and focus loss | Drag slider or canvas outside bounds, release and re-enter. Switch apps during a drag. No stuck capture. |
| ☐ | Vertical wheel steps, high-resolution wheel and smooth touchpad distances | Scroll a long form with each device. Avoid double scrolling and clamp at both ends. |
| ☐ | Pointer, text, horizontal slider and directional resize cursors | Move between regions; unsupported shapes degrade without failing. |
| ☐ | Keyboard layout, modifiers, key repeat and device capability changes | Change layouts, hold a printable key and Backspace, blur or disconnect input. Repeat stops when appropriate. |
| ☐ | Tab/Shift+Tab, Enter, Space and Escape | Traverse controls, activate a focused button, submit a field, clear focus. Focused controls scroll into view. |
| ☐ | Single-line UTF-8 editing by code point | Click to position, drag to select, extend with Shift+arrows/Home/End, type over a selection, delete in both directions. |
| ☐ | Select all, copy, cut and asynchronous paste | Exchange Unicode with another app using platform shortcuts. Check newline handling, pending paste target and stalled peers. |
| ☐ | Dark/light and local themes, custom fonts, rounded controls | Compare label, separator, button, checkbox, radio, slider, progress, text field, disclosure, select and dialog in showcase. |
| ☐ | Vertical layout, `Row`, equal `Columns`, fixed/flexible `Split`, nesting and scrolling | Resize through breakpoints. Sibling order must not affect layout. Resume below the tallest child; share input and IDs. |
| ☐ | `Canvas` and `InteractiveCanvas` | Check clipping and drag coordinates. Pointer coordinates are local; drawing adds the canvas origin. |
| ☐ | [Linked views](../examples/linked) | Paint in the second pane; verify the first updates immediately. Cross the divider, pan with middle drag, zoom at the cursor and reset with R. Test pressure, zero pressure, mouse fallback and cancellation on focus loss. |
| ☐ | Shortcuts and close requests | Check Save, undo/redo priority, modal blocking, layouts and held keys. Close a modified drawing, cancel, then discard. Verify teardown once. |

## Rendering and presentation

| Port | Wayland baseline | Acceptance check |
|---|---|---|
| ☐ | Display scale combined with `Options.Scale` | Compare text, hit testing, clips and decoration edges at 1× and 2× and after output changes. |
| ☐ | Software default; optional offscreen GLES 3 | Verify renderer name, startup errors, resize and shutdown. A missing optional driver must not affect software. |
| ☐ | Ordered clipped fills, solid and gradient triangles, alpha blending, glyph atlas | Run canvas and pixel tests. Check diagonal seams, glyph tint and clipping, especially after font size changes. |
| ☐ | Partial redraws, retained CPU pixels, independent presentation buffer release | Move or remove translucent content. Compare with full redraws and check alternating buffers for stale pixels. |
| ☐ | Compositor pacing, `FrameInterval` and `IdleInterval` | Verify unchanged frames skip pixel work, animations continue, input restores active rate, and suspended windows do not busy-loop. |
| ☐ | Reproducible CPU and allocation benchmarks | Record full redraw, small update, idle, readback and presentation costs separately at 1080p and 4K. |

## Desktop services

| Port | Wayland baseline | Acceptance check |
|---|---|---|
| ☐ | Native open, multiple selection, folder and Save As | Verify local paths, canceled requests, suggested name and parent association. Save As does not write. |
| ☐ | In-app message and confirmation | Test keyboard and pointer operation, both responses and background controls excluded while modal. |
| ☐ | Incoming local file and folder drops | Opt in, drop multiple paths, verify clipboard still works. Without a handler, reject the drag. |
| ☐ | [Outgoing file drags](desktop.md#drag-files-out) | Drag two files into another app, cancel once and try an unsupported destination. Verify the originals and clipboard remain intact. |
| ☐ | [Clipboard formats](desktop.md#clipboard) | Exchange Unicode text, transparent images and file references with other applications. Record OS, driver and target app. |
| ☐ | Open web links and existing files | Check platform browser and associated application. Invalid URL or file returns an error. |
| ☐ | Notifications | Check plain text and title, default timeout, suppression and missing-service behavior. |
| ☐ | Optional tray image with primary activation | Verify registration, click, removal, shutdown and missing-host behavior without coupling to the window icon. |
| ☐ | Tray actions, separators, disabled items, checkboxes and nested menus | Test `-tray-only` and `-tray`. Verify updated checkmarks, submenu actions and callbacks serialized with UI frames. |

**Outside the current baseline:** multiple simultaneous windows, unminimize requests, IME/compose and grapheme editing, touch, horizontal scroll containers, mouse buttons beyond left/middle/right, fractional output scale protocol, arbitrary clipboard MIME types, drag moves, dynamic tray menu replacement, direct GPU presentation and public GPU device access. Track these separately from parity work.
