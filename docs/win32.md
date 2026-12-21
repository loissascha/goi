# Win32 backend

Win32 is the default Windows backend. No build tag is required.
Use Go 1.27.4 or newer and an interactive Windows 10 (1703+) or Windows 11
desktop. The tested host is amd64. Windows arm64 and 386 have only been cross-built.
No C toolchain, graphics SDK or separate runtime DLL is required.

```powershell
$env:CGO_ENABLED = '0'
go run ./examples/canvas -renderer software -frames 4
go run ./examples/showcase
go run ./examples/window
```

The canvas prints `goiwin32 renderer: software`. Both `goi.Backend` and
`WindowState.Backend` report `goiwin32`. `sdl3` takes precedence over
`gogpu`, which takes precedence over `goiwin32`. Omit `Renderer` or use
`software` for GDI. `Vulkan` returns false.

## Direct3D 11

Set `Options.Renderer` to `"d3d11"` or run `go run ./examples/canvas -renderer d3d11 -frames 4`. Goi requests a hardware device first and falls back to WARP if creation fails. It compiles embedded shaders with the system `d3dcompiler_47.dll` and presents a transparent DXGI swap chain through DirectComposition. Initialization and presentation errors propagate to `Run`. Software remains the default.

With `GOI_TEST_WIN32=1`, `go test -count=1 -v ./internal/render/d3d11` checks the default device and forced WARP. Test-only readback checks clipping, alpha, video transparency, overlay color, nearest and bilinear image sampling, atlas changes and resizing. Both passed on the Windows 10 VM. Physical GPU performance remains unverified.

## Video

On amd64 the optional [video package](video.md#windows) creates a Media Foundation `IMFMediaEngineEx` playback HWND inside a disabled clipping child. Media Foundation chooses the decoder and manages its own presentation clock. DirectComposition places the damaged BGRA portion of the software UI over the children using D3D11 (hardware device with WARP fallback). Only the UI is uploaded. The window continues to receive input. The COM floating-point calls currently use the Windows x64 ABI.

```powershell
$env:GOI_TEST_WIN32 = '1'
go test -count=1 -v ./video ./camera ./internal/render/d3d11
Remove-Item Env:GOI_TEST_WIN32
```

After `3dbd661`, Windows 10 Pro 19045 amd64 QEMU, Go 1.27.5, cgo off. `TestMediaEngine` exercises the local dual-AAC MP4 and an HTTP server that requires an encoded query and observes a range request. It checks pause, track selection, rate, seek, end and replay. `TestWin32VideoLayer` exercises a staged reader, 1.25× UI scale, clipped layout, view removal, paused reattachment and file cleanup. See [manual results](media-release.md#linux-and-windows-ports). Physical acceleration and monitor changes remain unverified.

After `5dbb623`, a separate Windows media session controller exercised Play, Pause, seek to 14.5 s, minimized playback to 20.68 s and Stop. The optional WinRT session belongs to the top-level HWND. Callbacks queue requests for the window thread. Replacements get fresh handlers and reuse a healthy Media Engine and composition target. The window releases the shared Media Foundation runtime on teardown.

With `GOI_TEST_WIN32=1`, add `GOI_TEST_HTTPS=1` to contact MDN's public MP4 fixture. Set `GOI_STRESS_WIN32=1` for `TestWin32VideoReplacement` to truncate a loopback response, reopen that URL and cycle through 60 plays. Add `GOI_TEST_D3D11=1` to run the replacement test on Direct3D. On software, cycles 30–60 held at 10 GDI objects and two delegates, with process handles rising from 1,203 to 1,263 and falling to 968 on teardown. Check longer playlists for continued growth. See [frame extraction](video.md#frame-extraction) for independent thumbnail decoding.

## Migrating from GoGPU

The old `goiwin32` tag still works. For portable UI and canvas code, remove
the tag and leave the renderer empty. Check any branches comparing the
backend name to `native`. For `Renderer.Device()`, Vulkan handles or a
GoGPU-specific renderer, use `-tags gogpu` for tests, runs and builds.
Update [graphics build constraints](graphics.md) as well. GoGPU and SDL3
builds on Windows return `desktop.ErrUnsupported` for tray and picker APIs.

## How it works

`internal/platform/win32_windows.go` connects the existing frame, title bar
and software renderer to `internal/backend/win32`. Each `Run` locks its OS
thread, sets Per-Monitor V2 DPI awareness, creates a Unicode window and
restores the previous thread context on exit. One class and callback are
registered for the process. A window close unwinds the pump without leaving
a quit message for the next window. `App.Run` keeps the same OS thread
across window reopenings to reuse Windows input and UI thread state.

The pump uses `MsgWaitForMultipleObjectsEx`. The active target is 60 Hz.
Eight unchanged frames back off to 100 ms. Positive `FrameInterval` sets
the minimum interval and disables automatic backoff; positive `IdleInterval`
requests an idle delay after the first unchanged frame. Input and worker
wakes cancel idle backoff. Hidden and minimized windows still dispatch messages.
Frame deadlines use `QueryPerformanceCounter`. On Windows 10 version 2004
and newer, waits at frame intervals below 50 ms request a 1 ms process timer
period. Longer idle intervals, suspension and shutdown release that request.
Earlier Windows releases keep their shared system timer period.

[`Options.OnDemand`](editor.md#on-demand-rendering) releases the timer request and waits for messages after two unchanged frames. See [desktop clipboard formats](desktop.md#clipboard) for file references, PNG, DIB and Unicode text. [Outgoing drags](desktop.md#drag-files-out) use shell items and `SHDoDragDrop`. On exit from fullscreen, Goi checks whether the saved normal rectangle still intersects a monitor and moves an offscreen rectangle to the current work area.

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
go run ./examples/showcase -tray-only
go run ./examples/showcase -tray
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
go vet ./...
go list -deps ./examples/showcase
& 'C:\Program Files\Git\bin\sh.exe' scripts/check-backends.sh
$env:GOI_TEST_WIN32 = '1'
go test -p 1 -count=1 ./...
go test -run '^$' -bench Present -benchtime=500ms ./internal/backend/win32
$env:GOI_STRESS_WIN32 = '1'
go test -count=1 -timeout 3m -run WindowStress -v ./internal/backend/win32
Remove-Item Env:GOI_STRESS_WIN32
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
| `TestWindowLifetime` | 40 create/present/destroy cycles on one locked thread. Samples after 10, 20, 30 and 40: 9 GDI objects, 2–3 USER objects, 211 handles, 2 goroutines, 253 KiB live Go heap, 53,464–53,760 KiB private bytes. |
| `TestIdleRate` | 30 unchanged intervals in 3.20 s (9.37 Hz), 15.625 ms process CPU. This measures the pump with a retained frame, excluding widget work. |
| `TestActiveRate` | With a single changed pixel per frame, 60 intervals measured 34.64 Hz before the timer adjustment and 56.14, 56.53 and 56.43 Hz in three subsequent runs. This measures callback cadence, not display refresh or full-frame throughput. |
| `BenchmarkPresent` | Full source conversion and presentation: 640×360 0.49 ms, 1080p 3.43 ms, 4K 13.01 ms. With 32×32 damage: 0.11, 0.17 and 0.35 ms respectively. 320 B and 8 allocations per presentation. |

The benchmark uses a 640×360 window. Larger source images exercise conversion
and a clipped GDI copy. It excludes layout, rasterization and full-screen
1080p or 4K output.

`TestWindowStress` ran 200 lifetimes and 1,200 size changes across five UI
threads. GDI objects stayed at nine. Process handles rose from 217 at window
20 to 227 at window 100 and stayed there through window 200. A second run
used six UI threads and rose from 219 to 231 handles. These process totals
include thread-local state; the exact attribution remains unverified. Go worker
threads also own process handles. `TestWindowLifetime` checks GDI and USER
counts throughout and requires 30 windows with a stable Go thread count
to compare process handles.

### Remaining checks

- Try the window demo with no flags, `-standard` and `-auto`. Check edge
  drags, double-click, snapping, fixed and constrained sizes, Windows 11
  Snap Layouts, and movement between displays at different DPI.
- Check native cursor transitions, touchpads, alternate keyboard layouts,
  clipboard exchange and IME candidate positioning. There is no inline
  preedit. Test horizontal wheel input in a canvas that captures scrolling.
  Theme changes require reopening.
- In showcase, verify Explorer drops, default handler launches and audio
  playback. Automated tests cover Open, the multi-select API with one file,
  Save, dismissal and context cancellation. The drop test uses a synthetic `HDROP`.
- Verify physical tray interaction, Explorer restart, taskbar grouping and
  notification visibility.
  No hardware GPU testing yet.
