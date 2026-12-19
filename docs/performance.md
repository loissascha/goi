# Measuring idle and active work

[Application guide](guide.md) · [Redraw scheduling](editor.md#on-demand-rendering) · [Probe source](../examples/performance/main.go) · [Linux resource checks](linux-performance.md)

## Run a comparison

```sh
go run ./examples/performance -renderer software -on-demand=false
go run ./examples/performance -renderer software -on-demand=true
go run -tags sdl3 ./examples/performance -renderer software
go run -tags gogpu ./examples/performance -renderer software
```

Keep the window visible and leave it untouched. The probe prints a report and exits. Its default is on-demand; applications still default to periodic drawing. Use the same backend, renderer, scale and machine for each pair. For longer runs use `-idle 10s -samples 100`. SDL3 needs the [SDL runtime](backends.md). GoGPU reports `backend=native` with the renderer on the same line.

1. **Idle:** after four warm-up frames and 500 ms to settle, a worker counts callbacks and measures process user + system CPU for three seconds. A full core costs 1,000 ms/s. This excludes separate compositor and display server processes. CPU is available on Linux, macOS and Windows.
2. **Worker wake:** the worker publishes a timestamp, then calls `Waker.RequestRedraw`. Each observation measures time until the UI consumes that timestamp. The next publication follows acknowledgment by 105 ms.
3. **Animation:** the probe calls `RequestRedrawAt` on a fixed 105 ms schedule. It reports callback lateness against the original deadlines and counts additional ticks missed during a delay. It never replays a burst of missed frames.

Latency stops at the frame callback, before presentation. The default 15 observations give a quick smoke test; at this sample size the nearest-rank p95 equals the maximum. Go allocation totals are changes in `runtime.MemStats.TotalAlloc` across each phase, including the probe and runtime. They do not measure retained heap, GPU memory or RSS.

## Local results

Linux/amd64, Ryzen 7 9800X3D, Go 1.27.5, private Xvfb display, 440×220 window. Representative individual runs with software rendering, three seconds idle and 15 observations per timing phase. Scheduling and desktop conditions affect every measurement.

| Backend | Periodic → on-demand callbacks/s | Periodic → on-demand CPU ms/s | On-demand median worker wake | On-demand p95 animation lateness |
|---|---:|---:|---:|---:|
| Goi X11 | 10 → 0 | 0.44 → 0.02 | 4 µs | 1.05 ms |
| SDL3 | 57.32 → 0 | 55.29 → 0.03 | 36 µs | 0.97 ms |
| GoGPU | 57.32 → 0 | 17.06 → 1.78 | 19 µs | 1.06 ms |

No scheduled ticks were skipped in these runs. X11 GLES also reached zero idle callbacks with on-demand drawing. Active GoGPU software presentation still allocated about 36 MB across the 15 worker wakes, including follow-up frames. Measure active workloads separately from idle behavior.

SDL3 waits for an event and wakes through its event queue. GoGPU uses redraw invalidation. In GoGPU v0.56 the X11 event wait checks worker signals between socket polls of up to 100 ms. That produced a 47 ms median worker wake in an initial trial. On X11 Goi keeps GoGPU input updates running at about 60 Hz with an interruptible wait, while idle drawing stops. This costs some CPU and avoids waiting for the socket timeout. Other GoGPU platforms use the upstream event wait. Verify real Wayland, Cocoa, Windows and hardware rendering separately.

## Frame construction

```sh
go test . -run '^$' -bench '^BenchmarkBuildFrame$' -benchmem -count=5
go test . -run '^$' -bench '^BenchmarkSoftwareFrame$' -benchmem
```

`BenchmarkBuildFrame` registers buttons in a 1200×1080 viewport, including offscreen controls in the larger case. It warms the fonts and buffers, then measures layout, input registration and display-list construction. `BenchmarkSoftwareFrame` adds CPU rasterization. Both exclude desktop presentation.

| Warm frame | Median build time before → after | Go bytes/frame before → after | Allocations/frame before → after |
|---|---:|---:|---:|
| 20 buttons | 17.5 → 14.7 µs | 18,616 → 880 | 75 → 2 |
| 200 buttons | 50.6 → 30.7 µs | 160,552 → 880 | 624 → 2 |

Medians of three local 350 ms runs. Profiling pointed to target slice growth, style merging and temporary UI copies. Each window now alternates two target buffers so input can use the previous frame until all controls, including deferred overlays, finish. Goi clears old references, releases oversized spare buffers after a layout shrinks and reuses the widget ID map for typical frames. The default style path avoids reflection and redundant theme copies.
