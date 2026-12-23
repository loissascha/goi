# Goi benchmarks

Run from the repository root. Start with the browser run for a visible hitch, then isolate the expensive stage with Go benchmarks.

For CPU offloading, see [worker startup, transfer costs, UI timing and native concurrency](worker/README.md).

## Browser

Install Playwright and its Chromium in a separate directory, or use the same setup as `scripts/check-web.cjs`:

```sh
tools=$(mktemp -d)
npm install --prefix "$tools" playwright@1.59.1
"$tools/node_modules/.bin/playwright" install chromium
export NODE_PATH="$tools/node_modules"
node benchmarks/web.cjs
GPU=1 node benchmarks/web.cjs posters wheel reverse > webgl.jsonl
GPU=1 node benchmarks/web.cjs decode-go decode-fallback decode-worker
RENDERER=software FRAMES=180 node benchmarks/web.cjs text tiles
```

The runner builds Goi once, serves the generated files on loopback and opens a fresh Chromium page per scenario. The default uses WebGL 2 with SwiftShader. `GPU=1` requests hardware GL; verify the reported `gpu` on your machine. `CHROMIUM` overrides the executable path. `RENDERER=software` uses Goi's CPU renderer and Canvas 2D. An unexpected renderer, GL error or motionless scroll run fails the command.

| Scenario | Work per animation callback |
|---|---|
| `idle` | Rebuild a stationary text grid to measure unchanged-frame overhead. |
| `text` | Scroll a dense grid of labels by 10 pixels. |
| `tiles` | Scroll small image tiles sharing 40 cached sources by 10 pixels. |
| `posters` | Scroll a grid of 400-pixel posters by 10 pixels, exposing new rows. |
| `wheel` | Send a 100-pixel wheel event to the poster grid each frame, exercising smoothing. |
| `reverse` | Scroll 47 pixels and change direction every 16 frames. |
| `decode-go` | Scroll while three Go goroutines decode JPEGs with `image.Decode` and convert with `draw.Draw` into NRGBA. |
| `decode-fallback` | Run the same workload with `goi.ReadImageNRGBA` and Web Workers disabled. |
| `decode-worker` | Use `goi.ReadImageNRGBA` and verify all 36 pixel buffers arrive from a Web Worker. |

The six scrolling and idle scenarios run by default. Request the three `decode-` scenarios explicitly with at least 70 frames. They model six batches of six completed downloads, ten frames apart, using 342×513 JPEGs encoded before startup. `burstMaxMs` measures the longest time from the start of a batch's triggering callback to the end of the callback that consumed its last result. It includes waiting for a frame. Compare `gapsOver25ms` and `intervalMaxMs` to see whether image loading interrupts scrolling at 60 Hz.

Each grid has 10,000 items. The viewport is 1800×1200 at 1×. After 12 warm-up callbacks, the runner records 120 samples by default. Keep the same `FRAMES` (minimum 10), browser, GPU and viewport when comparing runs. Save stdout as JSON Lines; build messages go to stderr.

- `work*Ms` measures synchronous event dispatch, Go/WASM frame processing and submission, including the measurement hooks. It includes any decoding that runs during the callback. Worker execution, GPU completion, display latency and network time are outside this measurement.
- `interval*Ms` measures browser animation timestamps. Compare p95 with the median to spot missed refreshes. `over16ms` counts callbacks taking longer than 1000/60 ms. A fast callback can still miss a refresh.
- `textureBytes`, `draws` and `canvasPaints` are totals over the measured callbacks. `positions` counts distinct first-cell IDs and offsets. The wheel run ends with the last input; easing can continue afterwards.

Repeat runs. A single maximum is noisy; check whether spikes coincide with more texture bytes or gaps between callbacks.

## CPU and WebAssembly

```sh
go test ./benchmarks -run '^$' -bench . -benchmem -count=5 > native.txt
GOOS=js GOARCH=wasm go test -exec="bash $(go env GOROOT)/lib/wasm/go_js_wasm_exec" \
  ./benchmarks -run '^$' -bench . -benchmem -count=5 > wasm.txt
go test . -run '^$' -bench 'BuildFrame|CollectionScroll|GlyphCache|AreaWorkload' -benchmem
```

The WASM command uses Node. Compare successive revisions of the same target with `benchstat before.txt after.txt`. Use `-cpuprofile` on a focused native run for attribution.

| Benchmark | What it isolates |
|---|---|
| `PosterDecode` | Decode one in-memory 342×513 JPEG. Encoding happens before timing. |
| `PosterAtlas` | Pack 18 posters: stationary, six incoming per step, alternating direction, or conversion from decoded YCbCr planes. `images/op` counts atlas writes. GPU transfer is excluded. |
| `SoftwareDamage` | Build and redraw 960 rectangles at 1280×720. Compare unchanged, moving cursor, opaque scrolling and translucent scrolling. `dirty-pixels/op` measures the area of the damage rectangle. |

See [performance measurements](../docs/performance.md) for desktop presentation, idle CPU, text editing and scheduling.

## Initial comparison

Linux, Chromium 147, Radeon RX 7900 XT, `GPU=1`, 120 measured callbacks per case. One run of v1.10.12 with this harness and one with the renderer changes. Both had a 16.7 ms median interval. The largest change was the first additional poster row, which previously caused a full texture upload.

| Scenario | p95 work (ms) | Peak work (ms) | Texture uploads (MB) |
|---|---:|---:|---:|
| `text` | 3.4 → 3.0 | 4.7 → 4.2 | 0 → 0 |
| `tiles` | 1.7 → 1.5 | 2.2 → 2.2 | 0 → 0 |
| `posters` | 0.8 → 0.9 | 14.2 → 3.1 | 47.5 → 8.4 |
| `wheel` | 1.3 → 1.0 | 14.4 → 2.2 | 136.1 → 97.1 |
| `reverse` | 0.9 → 0.9 | 13.9 → 2.7 | 72.8 → 33.8 |

For applications that stutter while fetching new images, compare an already populated grid with a cold cache. In Node/WASM, decoding one synthetic JPEG took about 3–4 ms. Multiple decodes in a single frame could consume the entire frame budget. The `decode-` scenarios isolate this from network latency and server response timing.
