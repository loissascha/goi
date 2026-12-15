# Testing the Goi Wayland backend

[Backend status and implementation map](wayland.md) · [Running the demos](guide.md#experimental-wayland-goiwayland)

## Evidence so far

| Check | Result | What it establishes |
|---|---|---|
| `go test` for default, SDL3 and cgo-disabled `goiwayland` builds | Passed | Shared tests and the selected backend's tests compile and run. |
| `go vet -tags goiwayland ./...` | Passed | Static checks for the experimental build. |
| Live Wayland canvas with `CGO_ENABLED=0`, 60 frames | Printed `goiwayland renderer: software` and exited normally | The compositor accepted the window and icon requests and delivered frames. It advertised `xdg_toplevel_icon_manager_v1`. |
| Default and SDL3 software canvas, four frames each | Both exited normally | The original backends still ran after the shared renderer changes. |
| Phase 1: isolated Niri Wayland compositor under Xvfb, cgo-disabled canvas | Clean exit after resize requests, workspace changes, fullscreen toggles and a compositor close request; separate 60-frame run passed | The client ran against a second compositor. This exercise did not verify physical monitor changes, visual output or long-term resource usage. |
| `TestWaylandRepeatedRun` under isolated Niri, cgo disabled | Passed six consecutive windows in one process | Each window delivered four draws and one `OnClose`. Open descriptor counts did not exceed the first run's baseline. |
| Phase 2: TODO under isolated Niri, cgo disabled | Pasted `café` from `wl-copy`, typed `x`, selected all and copied `caféx` to `wl-paste`; cut and held-key repeat worked | Real keyboard events, XKB modifiers and Wayland selection transfers worked in this session. |
| Window demo under isolated Niri, forced client mode | Updated title reported by compositor, fullscreen and back via UI, original size restored, custom close button exited normally | Exercised client painting, content input translation and state changes. Server negotiation and fallback are also covered by socket-pair tests. |
| Showcase → Desktop under isolated Niri, GTK portal on a private session bus | Opened **Pick a file** via keyboard, appeared floating over the parent, dismissed with Escape, closed showcase | Live picker and `xdg-foreign` parenting. Other desktop services below use simulated peers. |
| [Desktop D-Bus tests](../desktop/desktop_linux_test.go) | Private `dbus-daemon` with test services, skipped if the daemon is absent | Open, multi-select, folder, cancel, Save As, launcher file descriptor and URL, notification, tray image, activation and removal. Does not verify panel placement or actual handler launches. |
| [Drop protocol tests](../internal/backend/wayland/input_linux_test.go) and [URI tests](../internal/fileuri/fileuri_test.go) | Local sockets and file pipes | Acceptance and rejection, transfer, cleanup, clipboard isolation and local URL decoding. Check actual file managers separately. |
| `-tray-only` showcase under isolated Niri with Waybar 0.16 and private D-Bus | Waybar registered the icon, no initial window. Menu Open, title checkbox, close, submenu reopen, compositor close, primary activation and Quit after switching workspaces passed. | Three windows in one process with the same app ID. Actions invoked over D-Bus, not by interacting with a particular panel's menu UI. |
| `TestWaylandAppReopen` under Niri | Passed with `CGO_ENABLED=0` | A queued replacement opens after teardown, inherits app defaults or uses overrides, and exits on final close. |

The locked KDE session paused frame delivery after startup. A fixed-frame smoke test can time out in that situation. Repeat it with the window visible. Visual icon placement, interactive input correctness, sustained performance and memory stability still need separate checks.

## Automated checks

Run from the repository root. No running compositor is required for these tests.

```sh
go test ./...
go test -tags sdl3 ./...
CGO_ENABLED=0 go test -tags goiwayland ./...
CGO_ENABLED=0 go vet -tags goiwayland ./...
```

[`internal/backend/wayland/wayland_linux_test.go`](../internal/backend/wayland/wayland_linux_test.go) uses a local socket pair. It checks that a peer can read the expected premultiplied pixel bytes through the transferred descriptor, and that resize state and pointer events survive until the correct configure acknowledgement. [Software rendering tests](../internal/render/software/rasterize_test.go) cover clipped translucent geometry; [renderer integration tests](../renderer_native_test.go) check invalid indices.

[`loop_linux_test.go`](../internal/backend/wayland/loop_linux_test.go) checks both callback/release orders, resize with busy buffers, object ID reuse, paused frame delivery with timer and pipe wakeups, socket fragmentation, descriptor transfer under backpressure and input device removal. [`TestWaylandInputSurvivesSkippedDraws`](../window_linux_test.go) checks a complete click at 2× zoom followed by lost capture, with no replay on the next draw.

To check dependency isolation, the following pipeline should print **no matches** (grep exit status 1):

```sh
CGO_ENABLED=0 go list -deps -tags goiwayland ./examples/canvas | grep -Ei 'github.com/(gogpu/|zyko0/go-sdl3)'
```

## Desktop checks

To exercise six consecutive `Run` calls in one Linux process, verify `OnClose` and compare `/proc/self/fd` counts after warmup, opt in explicitly:

```sh
GOI_WAYLAND_LIVE=1 CGO_ENABLED=0 go test -count=1 -timeout 30s -tags goiwayland -run '^TestWayland(RepeatedRun|AppReopen)$' ./internal/platform
```

Run from a terminal in the session being tested. Start with a visible, unobscured window; compositors may suspend frame callbacks when a window is hidden.

```sh
CGO_ENABLED=0 go run -tags goiwayland ./examples/canvas -frames 60
CGO_ENABLED=0 go run -tags goiwayland ./examples/canvas
CGO_ENABLED=0 go run -tags goiwayland ./examples/showcase
CGO_ENABLED=0 go run -tags goiwayland ./examples/todo
CGO_ENABLED=0 go run -tags goiwayland ./examples/window -auto
CGO_ENABLED=0 go run -tags goiwayland ./examples/window -standard
CGO_ENABLED=0 go run -tags goiwayland ./examples/window
```

Use the interactive commands one at a time. Repeat on desktops with different protocol support. The boxes below are a checklist for each run, not a record of past passes.

| Check | Action and expected result |
|---|---|
| ☐ Identity | Launch canvas from the terminal. Check the task switcher and running-app list separately for the triangle. Record what each shows and whether the icon protocol is advertised. |
| ☐ Window controls | Compare automatic, standard client and custom client modes. Check for exactly one bar outside fullscreen. Edit the title, double-click the drag region, resize from corners and exit through the close button. Confirm that dragging off a pressed button cancels it. |
| ☐ Input | Drag the canvas tip and slider. Release outside the control, then return. Hover should track the pointer and dragging should stop. A quick click should trigger one action. |
| ☐ Layout | Resize showcase repeatedly across the column-to-stack breakpoint. Scroll a short window. Check for stale pixels, clipping and misplaced hit targets. |
| ☐ Desktop | Follow the [showcase checks](desktop.md#showcase-checks) on each desktop. Record which portal implementation, notification service and tray host were present. |
| ☐ Keyboard | In TODO, hold a letter or Backspace, release it and check that repeat stops. Submit with Enter, navigate with Tab and Shift+Tab, change layout and check printable characters. |
| ☐ Selection and clipboard | Drag across a word, extend with Shift+Left, copy into another app, then cut and paste back. Try multi-line text, Unicode and switching fields while a paste is pending. |
| ☐ Pointer feedback | Move from the background over a button, text field and slider. Check the cursor shape where supported. Compare one wheel notch against a slow touchpad scroll; look for doubled movement. |
| ☐ Focus | Switch applications during a drag or text edit and return. Check for stuck capture, unwanted typing or duplicate actions. |
| ☐ Frame pacing | Minimize and restore, cover and uncover, then resize again. Drawing and interaction should resume. Closing should exit even while redraws are paused. |
| ☐ DPI | Move between outputs with different scales. Check text clarity, clipping and pointer alignment. Record the compositor scale separately from `Options.Scale`. |
| ☐ Resource use | Repeat resize and restore cycles. Inspect memory and open descriptors over time. Record continuing growth separately from the initial allocation of larger buffers. |

## Diagnosing a failed run

| Symptom | First check |
|---|---|
| Socket connection fails | Inspect `WAYLAND_DISPLAY` and `XDG_RUNTIME_DIR` in the launching shell. Relative display names resolve under the runtime directory. An X11 `DISPLAY` alone is insufficient. |
| Unexpected backend or renderer | Check `goi.Backend`, remove `sdl3` from the build tags and leave `Options.Renderer` empty or use `"software"`. |
| XKB load or keymap error | Check for the host's `libxkbcommon.so.0` and include the exact error and keyboard layout in the report. |
| No icon, decorations or cursor | If available, use `wayland-info` to check `xdg_toplevel_icon_manager_v1`, `zxdg_decoration_manager_v1` and `wp_cursor_shape_manager_v1`. These extensions are independent. |
| Window stops drawing | Restore visibility first. If still stuck, inspect configure acknowledgement, outstanding frame callback and both buffer release states in `internal/backend/wayland/wayland_linux.go`. |
| No `WAYLAND_DEBUG` output | The experimental client writes the wire protocol itself. The usual `libwayland-client` debug logger does not see those messages. Trace `wire.request`, `wire.receive` and `client.dispatch` when debugging locally. |

For a reproducible report, include the revision, build command, Go version and architecture, compositor and version, display scales, relevant advertised protocols, demo, steps, expected behavior, observed behavior and terminal output. State whether the same steps work with the default backend.
