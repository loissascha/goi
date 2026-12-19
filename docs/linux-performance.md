# Linux performance and resource checks

For a cross-backend comparison of periodic and on-demand rendering, see the [performance probe](performance.md).

Wayland follows compositor callbacks; X11 targets 60 Hz. By default, eight
consecutive unchanged frames switch either backend to a 100 ms interval.
Input, window changes and application wakeups interrupt the idle wait.
An explicit positive `FrameInterval` disables automatic backoff. A positive
`IdleInterval` applies from the first unchanged frame, never faster than
the active rate. Use a fixed interval for animations that pause on a still
image but need to resume on a precise schedule.

Set [`Options.OnDemand`](editor.md#on-demand-rendering) to suspend periodic drawing after two unchanged frames. Use deadline or worker wakeups for changes without input. The measurements below describe the default periodic mode.

## Measurements

Linux/amd64, Ryzen 7 9800X3D, integrated AMD graphics (`radeonsi`), Go 1.27.5.
These are local samples, not frame-rate guarantees. The idle test measures
process user + system CPU for a static six-button window over three seconds
after warmup. It excludes the compositor and X server.

| Workload | Before | After |
|---|---:|---:|
| Wayland callbacks/s | 240 | 10 |
| Wayland CPU milliseconds/s | 11.38 | 1.63 |
| XWayland callbacks/s | 58.3 | 10 |
| XWayland CPU milliseconds/s | 3.43 | 0.72 |
| Software resize, Go bytes/frame | 8,434,406 | 20 |
| GLES resize with CPU readback, Go bytes/frame | 8,436,913 | 3,583 |
| X11 software RGBA → BGRA, 3840×2160 | 7.08 ms | 5.63 ms |
| GLES readback to BGRA, 1920×1080 | 1.05 ms | 0.11 ms |

`BenchmarkLinuxResize` varies width from 1920 to 1983 at height 1080 after
one warmup sweep, verifies the right edge, and excludes window-system costs.
GLES uses the CPU-image path here to compare the same workload. The live
backend instead reads into the presentation buffer. `BenchmarkGLESUploadSource`
compares reading an already rendered pbuffer via an intermediate RGBA image
with reading straight into BGRA storage. It excludes rendering and display
waits. Drivers without `GL_EXT_read_format_bgra` swap channels in place.
This is still GPU readback, not direct compositor submission.

## Resource lifetime

Software images and shared mappings reserve up to 12.5% extra space on
growth, capped at 2 MiB of headroom. They shrink when the requested size
falls below half the capacity. Wayland creates a new buffer view only after
release; X11 waits for MIT-SHM completion while continuing to dispatch events.
GLES reuses nearby surface sizes and keeps the last image on the pbuffer.
Removing the intermediate RGBA image saves one full-size Go allocation
(31.6 MiB at 3840×2160).

`TestLinuxLifetime` opens 16 sequential windows with 90 callbacks each,
alternating software and GLES when enabled. Every fourth close it records
descriptors, goroutines, live Go heap after GC, current resident memory and
peak resident memory. Heap measurements exclude native driver allocations.
`TestResizeStream` checks 192 Xvfb uploads during repeated resizing and a
large shrink. Wayland socket-pair tests cover busy-buffer ordering and reuse.

| Alternating renderers, windows 4 → 16 | Wayland | XWayland |
|---|---:|---:|
| Open descriptors | 6 → 6 | 6 → 6 |
| Goroutines | 2 → 2 | 2 → 2 |
| Live Go heap | 0.49 → 0.50 MiB | 0.50 → 0.53 MiB |
| Process RSS | 78.9 → 107.6 MiB | 79.2 → 115.9 MiB |

Resident memory rose despite stable Go resource counts. In a separate
64-window Xvfb diagnostic, anonymous resident memory with GLES leveled off
near 123 MiB for the last 16 windows; software finished near 8 MiB. Limiting
glibc to one allocation arena in the test process substantially reduced the
GLES footprint. This suggests native allocator retention contributes, but
doesn't establish the cause of all growth. Goi does not change process-wide
allocator settings.

```sh
CGO_ENABLED=0 GOI_GLES_LIVE=1 go test -tags goix11 -p 1 -run '^$' \
  -bench 'Benchmark(LinuxResize|Pack|GLESUploadSource)$' -benchmem \
  ./internal/platform ./internal/backend/x11 ./internal/render/gles
CGO_ENABLED=0 GOI_GLES_LIVE=1 GOI_LIFETIME=1 GOI_X11_LIVE=1 \
  go test -tags goix11 -count=1 -v -timeout 90s -run 'TestLinux(IdleCost|Lifetime)$' ./internal/platform
CGO_ENABLED=0 GOI_GLES_LIVE=1 GOI_LIFETIME=1 GOI_WAYLAND_LIVE=1 \
  go test -tags goiwayland -count=1 -v -timeout 90s -run 'TestLinux(IdleCost|Lifetime)$' ./internal/platform
```

Keep the live windows visible and the pointer outside them. Omit
`GOI_GLES_LIVE` for software-only lifetime measurements.
