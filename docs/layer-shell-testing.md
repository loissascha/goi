# Desktop surface verification

Use the scripts from the Goi root. They set private runtime, home and
configuration directories, launch a compositor on a private session bus
and stop their own processes. The interactive compositor receives the
parent socket as an absolute path. Its clients receive the nested socket.
Do not run an exclusive launcher or a panel directly on your daily desktop
to test it. No session install, global shortcut or Waybar change is needed.

## Automated

```sh
go test ./...
go test -tags sdl3 ./...
sh scripts/check-backends.sh
CGO_ENABLED=0 go test -tags goiwayland ./...
CGO_ENABLED=0 go test -tags goix11 ./...
CGO_ENABLED=0 go test -tags goiwayland,goix11 ./...
go test -race . ./layer ./internal/backend/wayland ./theme
GOI_GLES_LIVE=1 LIBGL_ALWAYS_SOFTWARE=1 go test ./internal/render/gles -run TestLayerAlpha
python3 scripts/check-layers.py kwin
python3 scripts/check-layers.py sway
python3 scripts/check-layers.py /path/to/goi-wm/bin/goi-wm
python3 scripts/try-layers.py --check
python3 scripts/try-layers.py --check --renderer gles
python3 scripts/try-layers.py --check --wm /path/to/goi-wm/bin/goi-wm
python3 scripts/try-layers.py --check --wm /path/to/goi-wm/bin/goi-wm --renderer gles
```

Requires Linux, Python 3, D-Bus and Mesa. Choose installed compositors.
Sway tests require `sway` and `swaymsg` on PATH. The last four commands
also require Xvfb, Python Xlib and Pillow. They start a fresh X server
using `-displayfd`, connect Sway's X11 backend only to it, and send XTest
events to that display. With `--wm`, Sway hosts an isolated Goi WM
instance on a separate socket; clients connect to that inner compositor.
Otherwise clients connect directly to Sway. The
live Go tests are opt-in through the scripts; leave their environment
variables unset when running the normal test suite.

2027-01-01 on openSUSE Tumbleweed, Linux amd64, Go 1.27.5:

- All three compositors negotiated layer-shell v4. Twelve independent
  layers opened and closed. Two output-specific panels passed targeted
  wake, hide/show, resize, theme and input region changes with software
  and GLES. Invalid renderer, missing output and unsupported window
  commands returned errors. `TestMissingLayerProtocol` uses a fake socket.
- KWin virtual, Sway headless and the updated Goi WM binary passed five
  attached popup cycles per renderer. With one output at 1×, Sway
  changed the second through 1.25×, 1.50×, 1.75× and 2×, then added
  a third and unplugged two. `TestFractionalWindows` checked a decorated
  toplevel, layer and right-aligned (right side, top edge) popup at 1.25×
  on both renderers. `TestFractionalScale` checks rounding and damage.
- Sway/Xvfb and Goi WM inside Sway passed pointer activation, theme file replacement, rounded
  transparent corners, search filtering and arrow/Enter selection,
  outside click/Escape/Done dismissal and `TestLiveRegions` on both
  renderers. Overlapping opaque controls receive clicks in order A/B/A/B
  as the upper region changes from partial to empty to unrestricted.
  The dock screenshot check samples outside the surface before and after
  the tooltip delay and again on leave. The showcase check opens and
  dismisses the calendar and settings, searches via the dock, verifies
  the selection on stdout and checks notification appearance and expiry.
  KWin's X11 mode exited during startup here, so use Sway for XTest.
- Windows amd64, Darwin amd64 and WebAssembly example builds passed;
  these are compile checks only. [Measurements](performance.md#wayland-desktop-surfaces).
- Ordinary `examples/canvas -renderer software -frames 4` binaries
  passed on headless Goi WM with both native Wayland and SDL3.

## Manual walkthrough

2027-01-01: the original five software examples passed interactive checks. Nested
Goi WM passed panel badge/reset/clock, dock selection and rendering, and
independent counters on WL-1 and WL-2 (both 1×). Nested KWin disconnected
at launcher startup on this host. Nested Sway passed immediate launcher
filtering and selection (`Selected: Editor`), popup positioning, slider,
toggle, Tab, state retention and Done/Escape/outside dismissal.

From a Wayland terminal:

```sh
python3 scripts/try-layers.py --wm /path/to/goi-wm/bin/goi-wm panel dock multimonitor
python3 scripts/try-layers.py --sway launcher popover
python3 scripts/try-layers.py --sway --renderer gles dock launcher popover
python3 scripts/try-layers.py --wm /path/to/goi-wm/bin/goi-wm showcase
```

The second and third commands require Sway on PATH. Omit `--sway` to
try nested KWin. Use each example's own close control to
advance. Ctrl+C in the terminal leaves the test. Interact only inside
the nested display. Use these checks in order:

1. **Panel:** Count twice, check the badge, Reset, wait for the next
   minute. Click Close. Check the reserved area disappears.
2. **Dock:** move across the icons, click Files and Search. Inspect
   rounded corners and smooth magnification. Hold still for 650 ms to
   see the name above the dock. Move away and check dismissal.
   Click the last icon to exit.
3. **Outputs:** compare the two names, logical sizes and scales. Increase
   only one counter. Close all. Repeat on mixed-DPI hardware when available.
4. **Launcher:** type `e` immediately, Down, Enter. Expect `Selected: Editor`
   on stdout. Repeat with Escape, held keys, alternate layout, paste and
   IME. Check focus returns to the previous client when policy allows.
5. **Popover:** click Quick settings. Drag the slider, toggle Mute, use
   Tab, click Done. Reopen twice; dismiss by Escape and outside click.
   Check positioning at the output boundary and absence of stuck capture.
6. **Showcase:** click the clock, navigate months, select a date and
   click Done. In Settings adjust the mock volume, Mute and Wi-Fi, then
   check the panel after closing. Launch Search from the dock or Apps
   from the panel. Selecting a result updates the panel and briefly shows
   a sliding notification. Inspect clipping and fades, then click Exit.
7. **Remaining device checks:** hardware GPU, physical hotplug, fractional
   desktop scaling, international IME, focus transfer and a long idle
   soak. Record compositor/version, renderer, output geometry and exact
   failing step. Reproduce independently before assigning a WM bug.
