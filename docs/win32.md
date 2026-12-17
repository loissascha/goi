# Win32 backend

This experimental Windows backend is opt-in. The default remains GoGPU.
Use Go 1.27.4 or newer and an interactive Windows 10 (1703+) or Windows 11
desktop. The tested host is amd64. Windows arm64 has only been cross-built.
No C toolchain, graphics SDK or separate runtime DLL is required.

```powershell
$env:CGO_ENABLED = '0'
go run -tags goiwin32 ./examples/canvas -renderer software -frames 4
go run -tags goiwin32 ./examples/showcase
go run -tags goiwin32 ./examples/window
```

The canvas prints `goiwin32 renderer: software`. Both `goi.Backend` and
`WindowState.Backend` report `goiwin32`. `sdl3` takes precedence over
`gogpu`, which takes precedence over `goiwin32`. Omit `Renderer` or use
`software`. `Vulkan` returns false.

## How it works

`internal/platform/win32_windows.go` connects the existing frame, title bar
and software renderer to `internal/backend/win32`. Each `Run` locks its OS
thread, sets Per-Monitor V2 DPI awareness, creates a Unicode window and
restores the previous thread context on exit. One class and callback are
registered for the process. A window close unwinds the pump without leaving
a quit message for the next window.

The pump uses `MsgWaitForMultipleObjectsEx`. The active target is 60 Hz.
Eight unchanged frames back off to 100 ms. Positive `FrameInterval` sets
the minimum interval and disables automatic backoff; positive `IdleInterval`
requests an idle delay after the first unchanged frame. Input and worker
wakes cancel idle backoff. Hidden and minimized windows still dispatch messages.
Frame deadlines use `QueryPerformanceCounter`. On Windows 10 version 2004
and newer, waits at frame intervals below 50 ms request a 1 ms process timer
period. Longer idle intervals, suspension and shutdown release that request.
Earlier Windows releases keep their shared system timer period.

`software.Redraw` updates the retained RGBA image. Only damaged rows and
columns are converted to top-down BGRA for `StretchDIBits`. The staging
buffer uses `CreateDIBSection` so it occupies one Windows allocation.
On the Windows 10 VM, GDI returned zero scanlines when a Go buffer spanned
adjacent virtual allocations. `TestDIBAllocation` checks the allocation
boundaries up to 4K. `TestRetainedPixels` checks the first frame, partial
updates and exposure after changes in size and stride. Each buffer uses
`render.PixelCapacity` for resize reuse, with a 256 MiB limit per pixel buffer.
`WM_PAINT` reuses the DIB. During Windows' modal move/resize loop, the old
frame stretches until normal dispatch resumes and layout runs at the new size.

The system frame is the default. `DecorationsClient` reserves additional
height for Goi controls. Native hit tests handle moving and resizing. Window
sizes use 96-DPI units; `Options.Scale` also scales UI geometry and input.
`desktop.PrefersDark` supplies the startup theme. Windows handles keyboard
layout and default IME composition; Goi receives committed UTF-16 characters.
Pointer and editing messages wait for the next frame before delivery.

Open and Save use COM file dialogs on a locked thread. Use a worker and
`desktop.WithParent` with the current `DesktopParent`. Cancel the context
before joining the worker. `OnDrop` opts into shell file drops. URL and file
launches use the Windows shell.
Cancellation targets the picker's own `IOleWindow` handle. The dialog test
keeps another dialog open on the same thread to check isolation.

The window's `AppID` sets its `AppUserModelID` property until teardown.
The native caption requests the system app theme through DWM before the
window becomes visible. Each tray
uses a dedicated locked thread, hidden window and `Shell_NotifyIcon`.
Primary activation and menu callbacks are forwarded to the existing Goi
channels. Left-click to activate; right-click for the menu. Standalone
`desktop.NewTray` callers must consume the channels and call `Close`.
Notifications request a shell balloon using a temporary icon for 15 seconds;
Windows controls visibility. A successful request cannot guarantee display.

```powershell
go run -tags goiwin32 ./examples/showcase -tray-only
go run -tags goiwin32 ./examples/showcase -tray
```

In both modes try **Open**, **Pages**, **Show backend in title**, **Close
window**, then **Quit** with no visible window. Check the tray overflow area.

## Verification

Run from the repository root in PowerShell. Use an unlocked desktop, leave
the mouse still for idle measurements and allow test windows to take focus.

```powershell
$env:CGO_ENABLED = '0'
go test ./...
go test -tags goiwin32 ./...
go test -tags gogpu ./...
go test -tags sdl3 ./...
go vet -tags goiwin32 ./...
go list -deps -tags goiwin32 ./examples/showcase
& 'C:\Program Files\Git\bin\sh.exe' scripts/check-backends.sh
$env:GOI_TEST_WIN32 = '1'
go test -p 1 -count=1 -tags goiwin32 ./...
go test -tags goiwin32 -bench Present -benchtime=500ms -v ./internal/backend/win32
Remove-Item Env:GOI_TEST_WIN32
```

`GOI_TEST_CLIPBOARD=1` together with `GOI_TEST_WIN32=1` enables
`TestClipboard`, which **overwrites the system clipboard**.

### VM observations

Windows 10 Pro 19045 amd64, Intel i7-6700, 8 logical processors, Microsoft
Basic Display Adapter, 1280×800 at 96 DPI, Go 1.27.5. Canvas, showcase,
window, todo, sound and images opened at the requested size and accepted a
programmatic resize and native close. Resized screenshots included the canvas
gradient, showcase widgets, custom title bar and image preview.

Startup regression check: in dark mode, start a fresh showcase process
without moving or resizing the window. Verify the native caption and buttons
before the first interaction, click **Data** and check the active underline.
After the DIB and caption fixes, all 50 fresh launches passed the caption
and tab pixel checks. Ten further launches also switched back to **Widgets**
after resizing.

| Check | Observation |
|---|---|
| `TestWindowLifetime` | 40 create/present/destroy cycles on one locked thread. Samples after 10, 20, 30 and 40: 9 GDI objects, 2–3 USER objects, 209 handles, 2 goroutines, 253–254 KiB live Go heap, 53,916–55,044 KiB private bytes. |
| `TestIdleRate` | 30 unchanged intervals in 3.20 s (9.37 Hz), 15.625 ms process CPU. This measures the pump with a retained frame, excluding widget work. |
| `TestActiveRate` | With a single changed pixel per frame, 60 intervals measured 34.64 Hz before the timer adjustment and 56.14, 56.53 and 56.43 Hz in three subsequent runs. This measures callback cadence, not display refresh or full-frame throughput. |
| `BenchmarkPresent` | 640×360 full frame 0.818 ms, 32×32 damage 0.161 ms; 320 B and 8 allocations per presentation. Excludes UI layout and rasterization. |

An earlier unpinned lifetime run grew from 199 to 213 handles between
windows 5 and 40. Thread-local initialization can affect these counts.
Repeat with thread changes and a longer session before declaring lifetime
parity. The locked-thread result alone does not establish the cause.

### Remaining checks

- Try the window demo with no flags, `-standard` and `-auto`. Check edge
  drags, double-click, snapping, fixed and constrained sizes, Windows 11
  Snap Layouts, and movement between displays at different DPI.
- Check native cursor transitions, touchpads, alternate keyboard layouts,
  clipboard exchange and IME candidate positioning. There is no inline
  preedit or horizontal scroll path. Theme changes require reopening.
- In showcase, verify actual file selections and dismissal, Explorer drops,
  default handler launches and audio playback. Automated dialog tests cover
  context cancellation. The file-drop test uses a synthetic `HDROP`.
- Verify physical tray interaction, Explorer restart, taskbar grouping and
  notification visibility. Optional Direct3D 11 rendering remains open.
  No hardware GPU testing yet.
