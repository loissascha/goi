# Measuring idle and active work

## Hosted verification fixes

2027-01-02, Linux amd64, Ryzen 7 9800X3D, Go 1.27.5, 16 logical CPUs.
`GOOS=windows GOARCH=amd64 go test -c -o /tmp/opencode/goi-webview-ci.exe ./webview`
then `wine /tmp/opencode/goi-webview-ci.exe -test.bench=Edge -test.benchmem -test.benchtime=200ms -test.count=2`
in a temporary prefix. One warm history flag getter through a mock COM
callback cost 124–135 ns, zero allocations. The old Windows test executable
panicked during package initialization, preventing a baseline. This excludes
Edge startup, rendering and IPC. Verify real WebView2 on Windows.

`go test ./webview ./cmd/goi -run '^$' -bench . -benchmem -benchtime=100ms`
before/after: 900×500 and 1920×1080 Cairo copies 246/1145 → 249/1144 µs,
zero allocations; staging 1.28 → 1.31 ms (127 → 126 allocations, 1.39 MB)
and DEB 64.6 → 64.2 ms (500 → 489 allocations, 1.87 → 1.85 MB).
No clear change in these short Linux comparisons. They exclude network
access. AppImage authentication adds one optional header per download;
the 8 MiB read cap, checksum and 45 s timeout are unchanged.

## Client title bar preferences

2027-01-01, Ryzen 7 9800X3D, Linux amd64, Go 1.27.5, 16 logical CPUs.
`go test ./internal/titlebar ./internal/appearance -run '^$' -bench 'ButtonLayout|FollowingButtons|WindowButtons' -benchmem -benchtime=200ms -count=3`.
Warm 640×40 three-button layout took 9.06–9.35 ns before the change
(`ButtonLayout` alone), 9.25–9.48 ns with explicit controls and
10.37–10.82 ns following settings. All three used zero allocations.
`go test . -run '^$' -bench '^BenchmarkBuildFrame$' -benchmem -benchtime=200ms -count=2`
gave 14.88–15.22/31.24–32.95 µs before and 14.98–15.47/30.77–31.38 µs
after for 20/200 widgets (1216 B, two allocations). No consistent frame
slowdown. The widget benchmark excludes decorations.

The new selector lookup with warm filesystem caches took 1.98–2.02 µs
for missing settings (579 B, 11 allocations), 2.00–2.04 µs for `left`
(1682–1683 B, 12 allocations) and 2.10–2.52 µs for a split layout
(1714–1715 B, 13 allocations). No previous selector baseline. These
measurements exclude cold disk access and watcher setup.

After removing desktop detection, repeating the same command gave
0.71–0.73 µs for missing settings (227 B, five allocations), 2.01–2.02 µs
for `left` and 2.07–2.11 µs for split (unchanged allocations). Explicit
and watched layouts took 9.07–9.30 and 10.53–10.76 ns with zero allocations.
The first visible standard client bar reads only Goi's selector.
Each following Linux window uses one fsnotify watcher, with changes
debounced for 80 ms. Subsequent layouts check for a pending update
without file I/O.

## Wayland desktop surfaces

2027-01-01, Ryzen 7 9800X3D, Linux amd64, Go 1.27.5, 16 logical CPUs.
`go test ./internal/backend/wayland -run '^$' -bench CopyPixels -benchmem -benchtime=200ms -count=2`
before the surface changes and again with `./layer` and
`-bench 'CopyPixels|LayerIdle|CoalescedRedraw'`. Warm 1080p ARGB/ABGR:
889–907/106–107 µs before, 893–895/107–110 µs after. 2160p:
3554–3573/429–480 µs before, 3578–3583/420–430 µs after. No allocations,
no consistent change across formats. New simulated idle scheduling scans
for 1/3/6/12 surfaces took 41/122/244/488–489 ns, zero allocations.
Already queued redraw requests cost 4.2 ns, zero allocations. These
operations have no prior baseline. The display sleeps in ppoll between
events; the scan measures work per wake, not CPU use per second.
Two shm buffers per view at most, each capped at 2^26 pixels plus capacity
rounding. Each visible view has its own text cache, renderer and optional
EGL context. Hide releases them and makes Show a cold open.

### Fractional scale and desktop effects

2027-01-01, same host and Go version as above. Before and after:
`go test . ./internal/backend/wayland -run '^$' -bench 'Benchmark(BuildFrame|LayerIdle|CopyPixels)$' -benchmem -benchtime=200ms -count=2`.
Warm 20/200-button command construction was 15.09–15.15/31.53–32.24 µs
before and 15.01–15.10/30.96–31.09 µs after (1216 B, two allocations).
Simulated 1/3/6/12-view scheduling stayed near 41/122/244/489 ns with
zero allocations. The first 1080p ARGB run rose from 903–911 to
991–1002 µs. Repeating `BenchmarkCopyPixels` alone with `-count=3`
gave 898–913 µs. 2160p ARGB stayed around 3.58–3.61 ms. 2160p ABGR
ranged from 421–433 µs before to 432–499 µs on repeat. Copy routines
were unchanged, with zero allocations. No consistent slowdown across
formats; ABGR timings varied. At a fixed logical size 1.25× uses about
1.56× the pixels of 1×, versus 4× at 2×. This is a buffer area estimate.

Adding `PanelShadow|AnimationSample` to the benchmark pattern gave
6.49–6.53 ns per active animation sample, zero allocations. A warm
one-button panel took 1.65 µs (1936 B, 12 allocations) plain and
2.90–2.99 µs (2000 B, 13 allocations) with elevation. This measures
command construction, excluding rasterization. A soft shadow emits
61 vertices and 100 triangles and needs no texture cache. These are new
benchmarks. The [showcase checks](layer-shell-testing.md) sampled
41.2/41.3 MiB software RSS and 137.5/138.6 MiB Mesa GLES RSS under
Sway/nested Goi WM, before interaction. All four recorded zero extra CPU
ticks in 0.5 seconds at 10 ms resolution. A native tooltip opens its own
renderer after the delay and releases it on dismissal. These idle samples
exclude popup startup, animation and physical GPU costs.

`go test . -run '^TestBadgeBounds$' -bench 'Benchmark(BuildFrame|BadgedButton)$' -benchmem -benchtime=200ms -count=2`:
warm headless command construction before/after adding badge support
15.22–15.27/15.32–15.33 µs for 20 buttons, 31.92–33.08/31.73–31.84 µs
for 200. One badged button 1.59–1.60 µs (new); all 1216 B, 2 allocations
per frame. No material regression. Look up bounds immediately after the
target; lookup searches backward through the current frame's targets.

`python3 scripts/check-layers.py` with `kwin`, `sway` and a Goi WM
executable (see [test setup](layer-shell-testing.md)) opened twelve
148×44 software layers in one process under `-race`. App setup through
entry into the last initial draw took 8.6/5.4/5.5 ms respectively in
one parallel run, 78/48/44 ms during concurrent builds. These are new
surface lifetimes with warm OS caches, excluding client compilation,
compositor startup and scanout. The test waits for both output panels to
settle before checking independent redraw; a fixed 300 ms delay was
insufficient during concurrent builds and cold GLES initialization.

`python3 scripts/try-layers.py --check` and `--check --renderer gles`:
Sway 1.12 in Xvfb, Pixman compositor, CGO-free clients. Sampled Linux
process RSS after startup, before interaction, in MiB:

| Renderer | Panel | Dock | One output panel | Launcher | Popup parent |
|---|---:|---:|---:|---:|---:|
| Software | 21.6 | 38.5 | 19.1 | 20.2 | 19.2 |
| Mesa llvmpipe | 113.7 | 125.8 | 102.4 | 101.9 | 101.4 |

Each process recorded zero additional user+system ticks over a 0.5 s
idle sample (10 ms resolution). This short sample misses occasional
wakeups. RSS includes shared mappings and driver libraries. The dock
loads system icons. Software is the conservative default here; profile
hardware EGL separately. No equivalent pre-change desktop clients existed.

[Application guide](guide.md) · [Redraw scheduling](editor.md#on-demand-rendering) · [Probe source](../examples/performance/main.go) · [Linux resource checks](linux-performance.md)

## CLI and packaging

2027-01-01, Linux amd64, Ryzen 7 9800X3D, Go 1.27.5, 16 logical CPUs. `go test ./cmd/goi -run '^$' -bench 'Benchmark(Stage|Deb)$' -benchtime=500ms -count=2 -benchmem`. These are new operations without a released baseline. Repeated local filesystem staging (metadata and 256 px development PNG, excluding compilation) took 1.27–1.29 ms, 1.39 MB and 126–127 allocations/op. Packaging a ~10.7 MB test binary as DEB took 52.0–52.4 ms, 204–205 MB/s, 1.86 MB and 478–481 allocations/op. First implementation: 1.29–1.36 ms and 52.1–52.2 ms respectively. File data streams through the archive writer. The five formats share one compile; allow disk space for temporary payload copies, archives and the Flatpak repository. No persistent CLI artifact cache. The 4096 px icon limit bounds decoding; large source artwork costs more than the default benchmark.

`time goi package linux --format all --build 3 --fetch-runtime` on a generated counter with a warm Go build cache took 4.39 s including the network fetch (one run, 13.3 MB executable, 5.9–7.5 MiB per artifact). Cold SDK downloads and device startup excluded. `go test . -run '^$' -bench '^BenchmarkAreaWorkload$' -benchmem -benchtime=250ms -count=3`: pre-change wrapped edit / long-line End / long-line edit 131.66 / 7.16 / 11.53 µs, repeat medians 133.19 / 7.20 / 11.66 µs, 1,215,562 / 2,440 / 68,662 bytes and 27 / 10 / 14 allocations. Repeated after initial 135.83 / 7.21 / 12.34 µs medians during parallel checks. No change to those widget paths or sustained slowdown evident. [Release verification](release-checks.md).

## Advanced widgets

Linux amd64, Ryzen 7 9800X3D, Go 1.27.5, 16 logical CPUs, 2027-01-01. Run `go test . ./plot ./markdown -run '^$' -bench 'Benchmark(Million|CodeHighlight|GoScanner10k|RichViewport|Parse$|AreaWorkload$)' -benchmem -benchtime=250ms -count=2`. Repeated `Benchmark(RichViewport|AreaWorkload)$` three times after isolating rich styles. All measurements below are CPU tests; no display, GPU upload, server or device latency included. New widgets have no pre-Track 2 equivalents. [Examples and limits](advanced-widgets.md).

| Workload | Time/op | Bytes/op | Allocations/op |
|---|---:|---:|---:|
| Markdown, cold parse and build 10,000 short paragraphs | 11.5–11.8 ms | 30.29 MB | ~170,065 |
| Rich document, warm 440-unit viewport over 10,000 blocks | 190–192 µs | 1,503,822–1,503,829 | 51 |
| Highlight one changed tail in 10,000 Go lines | 125–126 µs | 199–203 amortized | 0 rounded |
| Highlight one changed 100,000-character identifier | 104–107 µs | 0 | 0 |
| `go/scanner`, full scan of 10,000 lines, no spans | 627–756 µs | ~397,840 | 10,022 |
| 1M points to 1,000 columns, spike pair and NaN gap | 2.05–2.11 ms | 0 | 0 |
| 1M ring, push and copy in order to reused slice | 535–541 µs | 0–10 | 0 rounded |
| 1M chart, invalidated layer, 1086×380, unchanged axes | 6.42–6.46 ms | 60–70 | 3 |
| Same chart, clean cache lookup only | 10.4 ns | 0 | 0 |

`Headless.Draw` includes rasterization and cloning a 720×520 RGBA screenshot (1,497,600 bytes of pixel data). Layout retains at most 513 cached blocks per view plus a height index. Measuring an unseen block can adjust all later offsets. Very large single paragraphs still wrap in full. Preallocating the block and span arrays reduced cold parse cost from 40.1 MB to 30.3 MB; keep parsing off the frame for large files. The Go lexer reuses two line buffers and token slices, reducing 10k updates from 194–212 µs and ~647 KB. It still compares lines and rebuilds spans. Scanner does a different job; the measurement gives a full-tokenization reference.

The plot test verifies every original column's extrema and gap ordering. Hoisting linear scale math, using sorted endpoints and caching the background cut reduction from 5.27–5.38 ms and redraw from 15.5–15.7 ms. Warm lookup excludes painting and input. Each view retains two four-byte pixel layers, a dynamic image and reduction scratch space. At 1,000 columns expect roughly 4,000 retained points plus gap boundaries; many discontinuities can approach the source length. A 1M ring and chronological copy occupy 32 MB together.

**Shared TextArea regression check.** Baseline `450ed24`, same `BenchmarkAreaWorkload` flags and machine. Two initial baseline runs: wrapped middle edit 127.7–128.7 µs, warm long-line end 7.27–7.36 µs, end edit 37.4–37.5 µs. An interleaved comparison (four runs each, compiled `go test -c` binaries, before/after/after/before twice) found 134→144 µs, 7.54→7.99 µs and 38.7→40.7 µs. Moving rich variants out of the ordinary glyph loop recovered the first two. Checking only the changed tail for newlines on a single unwrapped line removed the remaining paragraph scan. Final three runs: 129.9–130.4 µs (1,215,560 B, 27 allocations), 7.14–7.21 µs (2,440 B, 10), 11.6–11.7 µs (68,662–68,664 B, 14 vs 15 before). Wrapped timing overlaps the interleaved baseline range across runs. `TestSingleLineReflowNewline` checks splitting and rejoining.

## International text

2027-01-01, Linux amd64, Ryzen 7 9800X3D, Go 1.27.5, 16 logical CPUs. Baseline `0653147` plus roadmap and benchmark harness. `go test . -run '^$' -bench 'Benchmark(Typography|AreaWorkload)$' -benchmem -benchtime=250ms -count=2`. Ranges across two runs, ns/op. Typography measures warm width plus a midpoint hit with embedded DejaVu Sans at 18 px. AreaWorkload draws to a command buffer, 640×480: edit the middle of 10,000 wrapped paragraphs or the end of one unwrapped 100,000-character line.

| Workload | Before | After | Bytes/op before → after | Allocs/op both |
|---|---:|---:|---:|---:|
| WrappedEdit | 131723–133096 | 129306–129359 | 1215467–1215470 → 1215544–1215552 | 27 |
| LongLineEnd | 7096–7124 | 7181–7259 | 2440 → 2440 | 10 |
| LongLineEdit | 37907–38998 | 37261–37689 | 68590 → 68662–68670 | 15 |
| Open document | 1461–1472 | 1517–1540 | 0 → 0 | 0 |
| Mixed accent, Hebrew, digits, Arabic | 2146–2194 | 28.62–29.25 | 0 → 0 | 0 |

The first long-line implementation rescanned unchanged simple prefixes (~75 µs/edit). Reusing the verified prefix restored ~38 µs. A later WrappedEdit run varied from 126 to 223 µs; the repeat above was stable. Simple text still pays a small classification cost. The mixed result is a cache hit on a short repeated string; it does not measure new text or rasterization.

Same flags with `-bench 'Benchmark(ColdTypography|TypographyFrame)$'`: fresh parser, 18 px face and first mixed measurement 1.953–1.972 ms, 3514637–3514689 B, 29589–29590 allocations. Warm 140×70 headless software draw including the returned image: 6068–6072 ns, 42324 B, 8 allocations. These workloads were added after integration; no matching pre-change measurements. No disk scan, screen reader or real device presentation in those numbers.

Per renderer/face/size, cache up to 256 layouts and 128 KiB of string keys; skip keys over 64 KiB. Raster cache resets at 2048 entries or an estimated 16 MiB (one large glyph may exceed that). Text areas keep one paragraph's levels and up to 128 contextual lines of at most 4096 bytes each. Source byte limits exclude glyph arrays, shaping scratch space and native textures. Very long non-ASCII lines can incur repeated shaping and segmentation; these timings do not predict that workload. Font discovery is opt-in. Screen reader geometry and mobile JSON add work only when enabled.

## Linux WebView, 2026-12-29

openSUSE Tumbleweed amd64, Wayland session, AMD Ryzen 7 9800X3D, Go 1.27.5. `CGO_ENABLED=0 go build -o /tmp/opencode/wv ./examples/webview`, default combined Linux backend, `-renderer software`, 900×680 window, offline demo. Compared the original `3f905cb` driver with `GOI_CHROMIUM` pointing to cached Chrome for Testing 147.0.7727.15 and the [WebKitGTK 4.1 driver](webview.md#linux-runtime) with WebKit 2.54.4. No compiler time included.

| Measurement | Chromium | WebKitGTK |
| --- | ---: | ---: |
| New process through `-check` exit, three runs | 443–452 ms | 166–172 ms |
| Process tree PSS at 15 / 35 seconds | 307 / 390 MiB | 215 / 215 MiB |
| Process tree CPU time from 15 to 35 seconds | 0.09 s | 0.00 s observed |
| Moving rectangle, CPU as % of one core | 45.5% | 13.1% |

Launch times are wall clock with warm filesystem caches and fresh browser state. `-check` waits for page title changes from inline JS and Go evaluation, not first paint. For idle, launched without `-check` and summed psutil `memory_full_info().pss` and user + system CPU for the app and recursive children at each endpoint. One run per engine; process churn (Chrome 14 → 13 processes), shared mappings and 10 ms CPU accounting limit precision. A zero delta does not guarantee no wakeups.

Earlier 3–13 s samples included initial activity: Chromium used 0.05 CPU seconds, WebKit 0.22. GTK reported 183 full-viewport damage events in the first few seconds on the static demo. Skipping publication of identical frames reduced the WebKit sample to 0.16 s. The later interval above measures settled idle. The GTK thread blocks in GLib; Goi has no WebKit frame timer.

For motion, used the same updated binary with `GOI_WEBVIEW=chromium` and `GOI_WEBVIEW=webkit`, `-renderer software -app -html motion.html`. The page had a heading and a 128×128 solid square positioned absolutely at `top:200px`, with `left` set to `300+250*Math.sin(t/500)` pixels each `requestAnimationFrame(t)`. Summed psutil `cpu_percent()` for the app and descendants sampled from 3 to 13 seconds. One run each; frame counts, GPU consumption, latency and dropped frames were not measured. This compares resource use for the same page, not throughput at matched FPS.

`CGO_ENABLED=0 go test ./webview -run '^$' -bench Cairo -benchmem -benchtime=300ms -count=3 -cpu=1`: warm synthetic Cairo-to-NRGBA conversion took 252–270 µs at 900×500 and 1.15–1.29 ms at 1920×1080, 0 B and 0 allocations per conversion. This new stage has no direct JPEG-driver equivalent. Excludes GTK painting, mapping, duplicate comparison, resizing, atlas copies and GLES uploads. Two reusable pixel arrays cost eight bytes per pixel combined; large animated pages still incur full-frame bandwidth.

## Mobile pinch zoom, 2026-12-28

Linux amd64, Ryzen 7 9800X3D, Go 1.27.5: `go test ./internal/backend -run '^$' -bench PinchMove -benchmem -benchtime=300ms -count=3 -cpu=1`. Simulated warm two-finger moves alternating between 50 and 100 dp separation outside a capturing canvas. Before: 51.86–56.08 ns/move. After: 50.95–52.33 ns default, 51.66–53.08 ns opted in. All runs used 0 B and 0 allocations per move. No measurable regression. Excludes contact setup, rendering and device event delivery.

## Layout playground, 2026-12-27

Linux amd64, Ryzen 7 9800X3D, Go 1.27.5. `go test ./cmd/goi-playground -bench . -benchmem -count=3 -benchtime=300ms -cpu=1`, medians. New command with no previous release baseline. A repeated edit (parse, validate, build calls and highlight, excluding rendering) took 18.1 µs, 16,560 B and 448 allocations on Split & tabs; adding 1,500 label calls took 788 µs, 766,960 B and 21,476 allocations. The first prototype measured 15.6 µs and 767 µs with a smaller example that lacked the nested tab layout. Work scales with source size, capped at 32 KiB. Only changed drafts are reparsed; the five in-memory drafts each keep one valid program.

Warm 1280×800 headless software frames including the editor, default preview and screenshot took 1.08 ms, 4,118,478 B and 179 allocations (prototype 1.06 ms, 4,117,886 B and 174). The independent RGBA screenshot alone requires 4,096,000 bytes. The desktop command draws on demand without screenshot copies. These are simulated measurements, excluding cold startup, display latency and native presentation.

## Android releases, 2026-12-27

Linux amd64, Ryzen 7 9800X3D, Go 1.27.5, JDK 21, NDK 30, Build Tools 36.0.0, bundletool 1.18.3. Compared `e77fd3a` (SDK 35) with target 36 (compiled against SDK 37.0). `go test ./cmd/goi-android -run '^$' -bench InternetManifest -benchmem -count=3 -benchtime=300ms -cpu=1`: median 21.19 → 23.16 µs, 25,890 → 27,522 B and 384 → 417 allocations. Version fields and debug state add template work once per build. Preallocating the XML buffer and simplifying the debug field reduced the first implementation's 29,163 B and 441 allocations.

Three alternating warm builds with prebuilt tools, `/usr/bin/time -f '%e %M' goi-android -tv -internet -allow-cleartext -abi arm64-v8a -o /tmp/opencode/check.apk ./examples/canvas`: median 1.77 → 1.75 s, median peak RSS 281,732 → 284,648 KiB. No material build delay. Single warm builds with the flags from `sh scripts/check-android-release.sh` (Tasks, three ABIs, disposable key, excluding split generation) took 2.92 s / 279,416 KiB for APK and 4.31 s / 279,472 KiB for AAB. No prior release path. The bundle stages an uncompressed module on disk and removes it after signing. No cold toolchain downloads or device timings included.

## Android network policy, 2026-12-27

Linux amd64, Ryzen 7 9800X3D, Go 1.27.5. `go test ./cmd/goi-android -run '^$' -bench InternetManifest -benchmem -count=3 -benchtime=300ms -cpu=1`. Median for one in-memory `-internet` manifest render: 20.91 → 21.28 µs, 26,114 → 25,890 B, 389 → 384 allocations. Evaluating both flags in the template initially took 21.86 µs and 401 allocations; computing the condition in Go removed the extra template work. This runs once per build. Enabling `-allow-cleartext` writes one small XML resource like `-http-host`. No runtime changes; SDK packaging and device networking excluded.

## D-pad slider adjustment, 2026-12-27

Linux amd64, Ryzen 7 9800X3D, Go 1.27.5. `go test . -run '^$' -bench 'DPadSlider|HomeRowNavigation' -benchmem -count 3 -benchtime 500ms`. Median for Right and Left, one warm 400×300 draw each, slider between buttons: 8.67 → 8.51 µs, 6,224 → 5,712 B, 30 → 26 allocations. An initial extra thumb outline took 9.64 µs; enlarging and recoloring the thumb uses its existing draw. Entry allocates one shared snapshot per edit outside the timed loop; repeated adjustments no longer start and commit separate edits. Home navigation measured 48.44 → 48.93 µs, unchanged 41,088 B and 216 allocations. Simulated input, no rasterization or presentation. TV runs checked correctness only.

## Hidden scrollbars, 2026-12-27

Linux amd64, Ryzen 7 9800X3D, Go 1.27.5. `go test . -run '^$' -bench 'HomeRowNavigation|^BenchmarkCollectionScroll$' -benchmem -count 3 -benchtime 500ms`, medians before → after. Warm navigation between four ten-item rows: 49.24 → 49.03 µs per pair, 41,472 → 41,088 B, 216 allocations. The first implementation increased that to 43,200 B; grouping the small fields of `Paint` before its image interface removed padding and kept viewports within the previous allocation class. At 100,000 items DataGrid took 42.29 → 40.52 µs, 8,522 → 8,489 B, 57 allocations. GridAuto initially rose from 7.43 to 8.47 µs; repeating with `-bench 'ScrollAreaGutter|^BenchmarkCollectionScroll$/^GridAuto$'` gave 7.46 µs, 14,809 B, 78 allocations. No sustained slowdown observed.

The new ScrollAreaGutter benchmark compares visible and hidden bars in the updated build (no prior hidden option). Four labels and spacers in a 200-unit viewport, 400×300 window: 1.42 vs 1.09 µs per warm frame, both 1,864 B and six allocations. Simulated offsets; excludes cold loads, rasterization, presentation and hardware input. TV tests checked behavior only.

## Vertical D-pad navigation, 2026-12-26

Linux amd64, Ryzen 7 9800X3D, Go 1.27.5, median of three runs with `go test . -run '^$' -bench 'HomeRowNavigation|GridFocus' -benchmem -count 3 -benchtime 500ms` (baseline filters run separately). `HomeRowNavigation` simulates Down then Up between the middle two of four ten-item rows under tabs, three warm 400×300 layouts per direction. Before → after: 49.02 → 48.30 µs per pair, 41,472 B and 216 allocations. GridFocusEntry and GridFocusVisible stayed near 6.7 µs, 12,680 B and 64 allocations each. No measurable regression. Vertical navigation checks viewport ancestors for aligned candidates; deeply nested layouts were not benchmarked. Excludes image loading, presentation and device latency. TV runs checked correctness only.

2026-12-27, same environment and command with `-bench HomeRowNavigation`: adding scroll-before-exit for headings and footers measured 48.79 → 48.46 µs per warm pair, unchanged 41,472 B and 216 allocations. This checks ordinary row navigation; the extra press at the edge is covered by correctness tests only.

## Horizontal collection controls, 2026-12-26

Linux amd64, Ryzen 7 9800X3D, Go 1.27.5. `go test . -run '^$' -bench '^BenchmarkHorizontalCollection$' -benchmem -benchtime=500ms -count=3`. Medians per warm frame, same [poster workload](#horizontal-collections-2026-12-26) as below. Baseline `291808e`. State and Arrows use Deep with an application-owned `HorizontalScroll`; Arrows also reserves space for two themed buttons, so fewer tiles can fit. Timings include layout and command generation. They exclude cold SVG loading, poster decoding, rasterization, presentation and device input.

| Workload | Before → after µs | Before → after bytes / allocations |
|---|---:|---:|
| Short | 4.388 → 4.413 | 7008 / 30 → 7008 / 30 |
| Deep | 5.212 → 5.243 | 6994 / 30 → 6994 / 30 |
| Remote | 7.452 → 7.570 | 7616 / 47 → 7616 / 46 |
| Stacked | 8.799 → 8.857 | 15215 / 69 → 15215 / 69 |
| State | new → 5.285 | new → 6994 / 30 |
| Arrows | new → 6.166 | new → 7894 / 37 |

The first scrollbar flag placement raised Deep to 7286 B/frame. Using existing padding restored the baseline. State alone adds no measured allocations. The built-in side buttons cost about 0.9 µs and 900 B/frame over State on this desktop. The two default icons are parsed once on demand. No additional per-item storage. The Android TV measurements below predate these optional controls.

## Horizontal collections, 2026-12-26

Go 1.27.5. Medians of three warm runs, 960×540 logical units, 150×280 tiles, placeholder 2:3 images and labels. Short scrolls a 20-item row; Deep scrolls the last 10% of 100,000 items. Both advance 37 units per frame. Remote alternates simulated D-pad Left/Right at the end of 100,000 items. Stacked scrolls the first of four labeled rows sharing the same large slice in a 500-unit vertical viewport. Includes layout and command generation. Excludes fixture construction, cold loads, image I/O, decoding, rasterization, presentation and physical input latency.

| Workload | Linux initial → optimized µs | Linux bytes / allocs before → after | Android TV µs | TV bytes / allocs |
|---|---:|---:|---:|---:|
| Short | 5.253 → 4.328 | 9898 / 54 → 7008 / 30 | 143.086 | 5501 / 37 |
| Deep | 6.427 → 5.198 | 9883 / 54 → 6994 / 30 | 182.247 | 5489 / 37 |
| Remote | 555.641 → 7.464 | 10549 / 71 → 7616 / 47 | 333.570 | 5948 / 53 |
| Stacked | 10.381 → 8.758 | 20527 / 114 → 15215 / 69 | 290.207 | 11796 / 78 |

Linux amd64, Ryzen 7 9800X3D: `go test . -run '^$' -bench '^BenchmarkHorizontalCollection$' -benchmem -benchtime=500ms -count=3`. The baseline is the first working horizontal implementation. A combined benchmark run overlapped Android compilation during Stacked (10.3–22.3 µs); repeating separately gave 8.71–8.84 µs. Existing controls, `-bench '^BenchmarkCollectionScroll$'` before and `-bench '^Benchmark(HorizontalCollection|CollectionScroll)$'` after, same flags: GridFixed 7.812 → 6.577 µs and 15395 / 85 → 11237 / 49 bytes / allocations, GridAuto 7.394 → 7.444 µs with 14857 / 78 unchanged, Stacked grids 6.899 → 6.881 µs with 16029 / 86 unchanged.

Physical Android TV, API 28, ARMv7, four logical CPUs, about 901 MiB RAM. Optimized build only. Cross-compile with `GOOS=android GOARCH=arm GOARM=7 CGO_ENABLED=1 CC="$NDK/toolchains/llvm/prebuilt/linux-x86_64/bin/armv7a-linux-androideabi24-clang" go test -c -o row.test .` (NDK 30.0.15729638). In a temporary device directory run `GOMEMLIMIT=48MiB ./row.test -test.run=^TestHorizontalCollection -test.bench=^BenchmarkHorizontalCollection -test.benchmem -test.benchtime=300ms -test.count=3`. The Go memory limit is a soft target. Bytes per frame measure allocation traffic, not peak resident memory.

Horizontal layout jumps to the first visible tile and reserves hit geometry for that range. Fixed collections now scope the isolated child directly, as measured grids do. A validated cursor hint avoids two full ID scans per repeated D-pad move. No per-catalog index or thumbnail cache. Arbitrary ID reveals, reordering, type-ahead, disabled runs and multi-selection operations can still require linear work. Each declared row retains viewport and focus state even offscreen; hidden rows skip tile callbacks. Applications own the input slices and decoded images.

## Grid focus entry, 2026-12-26

Linux amd64, Ryzen 7 9800X3D, Go 1.27.5. `go test . -run '^$' -bench 'GridFocus|CollectionScroll/(Stacked|ParentVariable)$' -benchmem -benchtime=500ms -count=3`. Medians per warm layout and command generation frame. Baseline used `-overlay` to run the new benchmarks against the five original Go files at `a0bb836`. No cold loads, image I/O, rasterization, presentation or physical remote input.

| Workload | Before µs | After µs | Before → after bytes / allocations |
|---|---:|---:|---:|
| D-pad entry, 960×540, ten 320-unit tiles | 5.208 | 6.779 | 12648 / 63 → 12680 / 64 |
| Same entry with cursor and visible content held constant | 6.782 | 6.826 | 12680 / 64 → 12680 / 64 |
| ParentVariable, 100,000 items | 7.844 | 7.850 | 15141 / 79 → 15141 / 79 |
| Four stacked grids of ten items | 7.000 | 6.889 | 16029 / 86 → 16029 / 86 |

The original entry scrolled the tabs and label offscreen and left the cursor empty. Setting the cursor and restoring offset zero before each draw isolates the cost of showing the same content. Matched times differ by under 1% for entry. An initial viewport field placement added 440 B/frame to ParentVariable; moving the flag into existing padding restored the baseline. Cursor lookup and skipping disabled items can scan the full slice on entry; these timings use the first item. No new per-item cache.

## Parent-scrolled collections, 2026-12-25

Linux amd64, Ryzen 7 9800X3D, Go 1.27.5. `go test . -run '^$' -bench '^BenchmarkCollectionScroll$' -benchmem -benchtime=500ms -count=3`. Medians per warm frame after three setup draws, 800×680 window, 600-unit viewport, 37-unit scroll steps. Layout and draw command generation with placeholder posters and labels; excludes cold loads, image I/O, decoding, rasterization, presentation and device input.

| Workload | Before µs | First pass µs | Final µs | Final bytes / allocations |
|---|---:|---:|---:|---:|
| GridFixed | 7.974 | 7.787 | 7.675 | 15395 / 85 |
| GridAuto | 7.399 | 7.770 | 7.476 | 14857 / 78 |
| GridVariable | 7.666 | 7.981 | 7.787 | 14550 / 76 |
| ParentFixed | — | 7.934 | 7.883 | 15987 / 88 |
| ParentAuto | — | 7.936 | 7.668 | 15449 / 81 |
| ParentVariable | — | 8.122 | 7.919 | 15139 / 79 |
| Four labeled grids of ten items | — | 7.132 | 7.005 | 16029 / 86 |

The new parent cases use `AutoHeight` inside `ScrollArea` and have no pre-change equivalent. Single grids contain 100,000 items; parent cases start 75% down the page to expose scans through hidden rows. Fixed rows jump directly to the clipped range. Automatic rows reuse the sparse height index; variable heights can grow that index as rows are visited. The extra scroll area cost about 590 bytes and three allocations per frame. A separate pending item index increased GridAuto to 15276 B/frame in a trial; reusing the viewport's row index restored the baseline. The initial 4–5% slowdown for automatic rows narrowed to 1–2% on repeat. Existing list/tree medians were 12.09/120.14 µs before and 12.01/119.81 µs after, both still 12 allocations. Tree flattening and ID lookup for navigation remain linear; the scroll timings exclude jumps and selection changes.

## Form submission, 2026-12-25

Linux amd64, Ryzen 7 9800X3D, Go 1.27.5. `go test . -run '^$' -bench '^(BenchmarkBuildFrame|BenchmarkForm)$' -benchtime=300ms -count=3` (before: `BenchmarkBuildFrame` only). Warm layout medians, no rasterization, I/O or native keyboard timing:

- 20/200 ordinary buttons: 15.18/31.84 µs before, 15.47/33.30 µs after, 15.37/32.68 µs on repeat. Both stayed at 1216 B and two allocations per frame. Small timing increases narrowed on repeat; ordinary buttons do no form lookup.
- New 400×300 login benchmark, username focused, password masked, one button. Same-build manual Enter handling versus `Form`: 2.92 vs 3.01 µs, repeat 2.88 vs 3.00 µs. The scoped UI and form state add 328 B and two allocations (2264 B/9 to 2592 B/11). No persistent form cache. Native mobile keyboard hints scan the current targets linearly while editing; large mobile forms were not timed.

## Popup hover, 2026-12-25

Linux amd64, Ryzen 7 9800X3D, Go 1.27.5. `go test . -run '^$' -bench '^BenchmarkCollectionScroll$' -benchmem -benchtime=500ms -count=3`. Same 100,000-item warm layout workload as below, without an open popup, image decoding or presentation. Median µs/frame before → after → repeat; allocations/frame stayed flat:

| View | Before | After | Repeat | B / allocs (repeat) |
|---|---:|---:|---:|---:|
| List | 11.92 | 12.25 | 12.36 | 3960 / 12 |
| Tree | 120.81 | 125.46 | 126.77 | 3968 / 12 |
| DataGrid | 40.57 | 41.88 | 41.17 | 8522 / 57 |
| DataGrid drag | 41.51 | 42.38 | 42.07 | 8650 / 59 |
| Fixed tiles | 7.77 | 7.91 | 7.78 | 15395 / 85 |
| Auto tiles | 7.44 | 7.55 | 7.48 | 14857 / 78 |
| Variable tiles | 7.75 | 7.82 | 7.71 | 14549 / 76 |

Tile timings returned close to baseline. List and tree repeats were 3.7% and 4.9% slower, near the earlier repeat below; a small overhead remains possible. Only visible rows test hover, and only the row containing the pointer checks popup coverage. A change in coverage during popup measurement requests another frame.

## Collection input, 2026-12-25

Linux amd64, Ryzen 7 9800X3D, Go 1.27.5. `go test . -run '^$' -bench '^BenchmarkCollectionScroll$' -benchmem -benchtime=500ms -count=3`. Median warm frame µs, v1.12.2 → new → repeat, and new bytes/allocations per frame:

| View | Before | After | Repeat | B / allocs |
|---|---:|---:|---:|---:|
| List | 12.16 | 12.07 | 12.42 | 3960 / 12 |
| Tree | 120.81 | 123.81 | 125.53 | 3968 / 12 |
| DataGrid | 40.59 | 41.84 | 42.64 | 8522 / 57 |
| DataGrid drag | 40.82 | 41.61 | 42.36 | 8649 / 59 |
| Fixed tiles | 7.78 | 7.66 | 8.15 | 15395 / 85 |
| Auto tiles | 7.49 | 7.43 | 7.72 | 14857 / 78 |
| Variable tiles | 7.61 | 7.85 | 7.86 | 14549 / 76 |

100,000 items, 37-unit scroll steps after three warmups, headless layout without presentation or image decoding. Allocation counts stayed flat. To check timing drift, ran `go test -c` binaries (baseline via `-overlay`) in baseline/new/new/baseline order with the same 500 ms settings. Tree and variable tiles averaged slightly faster; DataGrid averaged 41.31 → 42.21 µs (+2.2%, two samples per build). Small grid cost remains possible. Middle clicks reuse visible hit boxes only on input.

## Document tab corners, 2026-12-24

Linux amd64, Ryzen 7 9800X3D, Go 1.27.5:
`go test . -run '^$' -bench '^BenchmarkDocumentTabs$' -benchtime=500ms -count=3`.
Two closable tabs, radius 12, 400×300 headless warm frame construction,
excluding rasterization and presentation. Median before → after: 1.908 →
2.169 µs, 1456 → 1440 B, 5 → 4 allocations per frame. The selected fill
now uses the existing 21-vertex rounded geometry instead of a rectangle.
The extra 0.261 µs applies to one selection per strip; no cache or I/O added.

## Display sleep during video, 2026-12-24

Linux amd64, Ryzen 7 9800X3D, Go 1.27.5. Initial unpinned median warm
`BenchmarkBuildFrame` results moved from 14.80/30.90 to 16.20/33.98 µs
for 20/200 buttons. To check for a regression, built `go test -c .` at
`eff0b39` and with the change, then interleaved three runs of each with
`taskset -c 4 ./goi.test -test.run='^$' -test.bench='^BenchmarkBuildFrame$' -test.benchmem -test.benchtime=300ms`.
Medians were 15.01/31.82 before and 15.14/31.82 µs after, all 1216 B and
two allocations per frame. The slowdown did not reproduce. These frames
exclude the native display loop and video decoding.

`go test ./video -run '^$' -bench '^BenchmarkVideoIdle$' -benchmem -benchtime=300ms -count=3`
measured 1.06 ns median, zero allocations for one unchanged Linux D-Bus
request state check. This path is new. It excludes IPC, decoder work and
device power consumption. X11 probes the extension and version once on
first play; D-Bus uses one worker with a single pending state per active
session. Steady playback sends no repeated inhibition requests.

## Embedded icon sets, 2026-12-24

Linux amd64, Ryzen 7 9800X3D, Go 1.27.5, 16 logical workers. Medians of
three runs of `go test ./icons -run '^$' -bench '^Benchmark(Resolver|Collection)$' -benchmem -benchtime=250ms -count=3`.
The baseline at `ac2f341` had only `BenchmarkResolver`. Cached Lookup
55.40 → 55.71 ns, Preview 44.98 → 44.46 ns, 48 paths 2.438 → 2.452 µs,
all zero allocations. Cold fixture 14.167 → 14.338 µs, 58,288 → 58,416 B,
115 allocations. The extra provider and chain state adds a small fixed cost.

New `fstest.MapFS` workload: indexing 1,000 SVG filenames took 325 µs,
406,986 B and 4,061 allocations without image decoding. Reusing the
collection's unique keys instead of building another map reduced enumeration
from 119.44 µs, 125,144 B and 21 allocations to 71.20 µs, 16,384 B and one
allocation (`-bench '^BenchmarkCollection$/Names1000'`). Cached Preview
was 44.95 ns directly and 45.21 ns via a two-member chain, both allocation-free.
These isolate lookup and indexing, excluding disk latency, drawing and
presentation. The playground scans installed names on a worker.

## System icons, 2026-12-23

### Release review

Repeated `go test ./icons -run '^$' -bench '^BenchmarkResolver$' -benchmem
-benchtime=250ms -count=3` on the same host before and after counting shared
artwork once in the request cache. Median Lookup 55.42 → 55.45 ns, Preview
45.31 → 44.53 ns, 48 cached paths 2.379 → 2.427 µs, all zero allocations.
Cold fixture 14.171 → 14.175 µs, 58,080 → 58,288 B, 113 → 115 allocations.
The extra map tracks references on insertion and eviction. With a 32 MiB
budget and 512 px requests the prior estimate evicted shared artwork after
16 paths. `TestSharedFileIconBudget` checks that all 48 PDF paths remain
cached and the last eviction releases the icon. Distinct assets still
consume separate budgets.

### KDE global theme detection

On the Linux host below, Plasma 6 selected WhiteSur-dark through
`XDG_CONFIG_DIRS` with no user override. Ran `GOI_BENCH_ICONS=WhiteSur-dark
go test ./icons -run '^$' -bench '^Benchmark(DesktopTheme|Installed)$'
-benchtime=250ms -benchmem -count=3` (separate benchmark filters before).
Median configuration lookup fell from 11.035 µs, 31,664 B, 92 allocations
(incorrect Breeze fallback) to 6.761 µs, 12,648 B, 26 allocations. Scanning
only the Icons group avoids building maps for unrelated settings. This runs
at set creation or reload. Explicit WhiteSur-dark cold sets were comparable:
16.66 → 16.71 ms, about 3.97 MB and 30,553 allocations in both runs.

### Active desktop selection and change notifications

Same host and flags, `GOI_BENCH_ICONS=1`, `-bench '^BenchmarkDesktopTheme$'`
(originally named `BenchmarkKDETheme`). Medians before and after the
multi-desktop extension:

| Session | Before | After | Go B/op | Go allocs/op |
|---|---:|---:|---:|---:|
| KDE Plasma 6 | 6.779 µs | 9.200 µs | 12,648 → 14,808 | 26 → 56 |
| `XDG_CURRENT_DESKTOP=GNOME` on Plasma | 2.565 µs | 1.792 ms | 2,544 → 63,288 | 16 → 231 |

The extra KDE work checks the installed index. The simulated GNOME run
previously read a GTK file. Now it launches `gsettings` and checks installed
fallbacks because the configured oxygen directory lacks an index. Timings
include process startup; allocations exclude the child. These checks run
at construction, reload and on the optional watcher worker, outside frame
lookup. The worker rechecks once at startup and debounces events for 120 ms
without periodic polling. The benchmark excludes event delivery and icon
decoding. A separate isolated GSettings keyfile test selected Papirus-Dark
over conflicting GTK Breeze settings.

### Initial implementation

Linux amd64, Ryzen 7 9800X3D, Go 1.27.5, 16 logical workers, default
backend. Medians of three runs. Commands:

```sh
go test . -run '^$' -bench '^BenchmarkCollectionScroll$/^Grid|^BenchmarkBuildFrame$' -benchmem -benchtime=500ms -count=3
GOI_BENCH_ICONS=breeze go test ./icons -run '^$' -bench 'BenchmarkInstalled|BenchmarkResolver' -benchtime=250ms -benchmem -count=3
```

The resolver is new; its initial implementation is the only direct baseline.
Cold means a new set with warm OS file caches. Allocation figures exclude
native library memory. The fixture has two indexed themes and a tiny PNG.

| Resolver workload | Initial | Final | Final B/op | Final allocs/op |
|---|---:|---:|---:|---:|
| Cached Lookup | 56.93 ns | 55.34 ns | 0 | 0 |
| Cached Preview | 44.77 ns | 45.17 ns | 0 | 0 |
| 48 cached path previews | 2.405 µs | 2.402 µs | 0 | 0 |
| Cold fixture folder | 14.34 µs | 14.46 µs | 58,080 | 113 |
| Cold Breeze, all portable names at 32 px | 6.57 ms | 7.76 ms | 4,240,513 | 42,013 |

Installed-theme resolution now also rasterizes fixed-color SVGs through
librsvg for CSS/filter support. This moves work ahead of drawing and costs
1.19 ms more per cold set here. After profiling, reusing sorted directories
and avoiding empty numeric parses helped reduce Go allocations from
4,961,196 bytes and 50,789 allocations. Keep this off the frame thread.
Request and asset caches each limit entries to 512 and budget 32 MiB by
estimated pixel cost; this is not a process memory cap. Vector complexity,
native buffers, displayed textures and caller-held icons are separate.
`TestVisibleIcons` checks callback counts with 50,000 entries. The 48-path
benchmark isolates lookup overhead; it excludes drawing, queue misses,
presentation and device I/O.

Warm frame construction with the optional callback unset, 100,000 grid
items or the stated button count. No rasterization or presentation.

| Workload | Older record | Before this change | Final | Final B/op | allocs/op before → final |
|---|---:|---:|---:|---:|---:|
| Grid fixed | 7.50 µs | 7.772 µs | 7.942 µs | 15,395 | 85 → 85 |
| Grid auto | 7.26 µs | 7.258 µs | 7.551 µs | 14,857 | 78 → 78 |
| Grid variable | 7.60 µs | 7.556 µs | 7.827 µs | 14,550 | 76 → 76 |
| 20 buttons | — | 14.767 µs | 15.219 µs | 1,216 | 2 → 2 |
| 200 buttons | — | 31.806 µs | 31.415 µs | 1,216 | 2 → 2 |

The first auto/variable run grew to 90/88 allocations. Escape analysis
(`go build -gcflags=-m=2 .`) showed captured cells escaping after a pointer
receiver call. Returning the icon by value restored the counts. A further
run passing options by pointer and skipping the helper for nil callbacks
gave the final values above. Grids still measured 2–4% slower than the
matched baseline; three samples are insufficient to isolate the cause.
The older grid byte counts already differed before this change.

## Run a comparison

For repeatable [browser and CPU benchmarks](../benchmarks/README.md), start with the `benchmarks` directory. The interactive probe below measures idle scheduling and wake latency.

```sh
go run ./examples/performance -renderer software -on-demand=false
go run ./examples/performance -renderer software -on-demand=true
go run -tags sdl3 ./examples/performance -renderer software
```

Keep the window visible and leave it untouched. The probe prints a report and exits. Its default is on-demand; applications still default to periodic drawing. Use the same backend, renderer, scale and machine for each pair. For longer runs use `-idle 10s -samples 100`. SDL3 needs the [SDL runtime](backends.md).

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

No scheduled ticks were skipped in these runs. X11 GLES also reached zero idle callbacks with on-demand drawing. Measure active workloads separately from idle behavior.

SDL3 waits for an event and wakes through its event queue. Verify real Wayland, Cocoa, Windows and hardware rendering separately.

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

## Large documents

Run `go run ./examples/largeedit`. Click near the end of a paragraph and type, scroll up, then choose **Jump to end**. Switch to **100,000 characters** for a single UTF-8 line. Try Home, End, selection and typing. The status line times the last `TextArea` call that changed text. This includes widget work during that call; input delivery and presentation fall outside it. Both documents stay in memory.

```sh
go test . -run '^$' -bench '^BenchmarkAreaWorkload$' -benchmem -benchtime=350ms -count=3
```

Local medians on the Linux machine above. Each iteration builds a warm 640×480 frame with a focused, numbered editor. The edit cases alternate inserting `x` and pressing Backspace. Timings exclude rasterization and presentation.

| Workload | Before | After |
|---|---:|---:|
| Edit halfway through 10,000 wrapped paragraphs (1.21 MB) | 36.4 ms | 134 µs |
| Draw with caret at end of 100,000 characters, `NoWrap` | 9.91 ms | 6.6 µs |
| Edit at the end of that line | 9.89 ms | 37 µs |

Goi finds the common prefix and suffix of consecutive strings and reuses complete paragraphs outside the changed range. A width, gutter or font change can require full layout. For long unwrapped lines, sparse measurements let drawing and hit testing start near the visible text. The first measurement still walks the line. An edit near its beginning invalidates later measurements.

The wrapped edit still allocates about 1.21 MB per frame for the replacement string. Comparing strings, shifting later byte positions and rebuilding line numbers can scale with document size. A single huge wrapped paragraph still requires rewrapping. The example's larger document exceeds the [1 MiB field history limit](editor.md#undo-and-redo).

## Collections and caches

```sh
go test . -run '^$' -bench 'BenchmarkCollectionScroll|BenchmarkTextureCache|BenchmarkGlyphCache' -benchmem -benchtime=350ms -count=3
```

The collection benchmark scrolls by 37 logical units per frame through 100,000 items. The tree groups them under 100 expanded folders. The four-column `DataGrid` has an ID index; the drag case selects three widely separated rows. Local warm frame construction:

| View | Time before → after | Allocations before → after |
|---|---:|---:|
| Flat list | 11.7 → 11.8 µs | 12 → 12 |
| Expanded tree | 1,060 → 124 µs | 40 → 12 |
| Data grid | 42.5 → 38.1 µs | 167 → 43 |
| Data grid with drag group | 952 → 39.1 µs | 170 → 45 |

The tree still walks expanded items. It retains a cleared index buffer (about 2.4 MB here) while the tree remains large. Grid labels can share temporary clipping state during immediate drawing. For sparse drag groups, supply a current [GridSource.Index](widgets/data-grid.md) to avoid a full scan.

The texture benchmark looks up 32 small images per iteration, including CPU atlas work. Stable image allocations fell from 32 to zero, fixed crops from 768 to 32 and alternating crop positions from 832 to 96. A cropped NRGBA image still needs a subimage. Alternating printable ASCII between 16 and 24 pixels fell from about 88 KB to 37 KB per iteration. Glyph uploads reuse up to 64 KiB of staging storage per face. Warm glyph hits remain allocation-free. These changes leave atlas capacity and eviction rules unchanged.

### GridView row heights

[Automatic rows](widgets/collections.md#automatic-grid-row-heights) measure visible cells once per frame. Uniform rows need no per-row storage. When heights differ, a sparse index tracks deviations from the first measurement. Looking up the first visible row and updating a changed height each take at most logarithmic time in the row count. The scrollbar uses estimates for unseen rows.

```sh
go test . -run '^$' -bench '^BenchmarkCollectionScroll$/^Grid' -benchmem -benchtime=500ms -count=3
```

Median warm frame construction on Linux, AMD Ryzen 7 9800X3D, with 100,000 items, 2:3 poster placeholders and labels. The variable case adds 28 logical units to every tenth item. The benchmark excludes image decoding, rasterization and presentation.

| GridView | Time/frame | Bytes/frame | Allocations/frame |
|---|---:|---:|---:|
| Fixed height | 7.50 µs | 12,754 | 85 |
| Automatic, uniform content | 7.26 µs | 13,376 | 78 |
| Automatic, variable content | 7.60 µs | 13,097 | 76 |
