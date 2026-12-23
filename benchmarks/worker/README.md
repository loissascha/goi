# Worker pool benchmarks

These exercise the public [worker package](../../docs/workers.md) and normal `goi-web` builder. From the repository root with [Playwright and Chromium](../README.md#browser) installed:

```sh
go test -race ./worker ./benchmarks/worker
go run ./benchmarks/worker
node benchmarks/worker/run.cjs --check
node benchmarks/worker/run.cjs
```

`--check` intentionally crashes a child runtime and prints its panic. It checks recovery, errors, cancellation, reuse, idle expiry, blocked startup, local fallback and an offline PWA reload. Timing mode instruments `Go.run` in the temporary runtime to record linear memory. It selects `Required` for remote timings to exclude silent fallback.

## Results

Ryzen 7 9800X3D, Linux amd64, Go 1.27.5. Chromium 147.0.7727.15 headless, WebGL 2, 900×700, no cross-origin isolation. Windows ran under Wine and Android on an x86-64 emulator on this same host. These are comparison runs, not physical-device performance estimates.

The scanner counts Go tokens including comments. Search counts a fixed substring; the structured request includes the needle, while raw search uses a constant needle. JSON aggregation decodes bytes and sums 10,000 rows. Sort generates deterministic integers inside the task and returns the median. Echo returns its input (a shared slice locally). Input fixtures are created before timing. The browser checks results against constants; native runs check consistency and Go tests check expected values.

### Browser round trips in ms: median / p95 / max

21 warm samples after three warm-ups, including dispatch and delivery. Each echo sample averages 20 sequential calls. Local runs use the same pool with `Local`.

| Work | Local | One worker |
|---|---:|---:|
| Echo 1 B | .020/.030/.030 | .105/.135/.135 |
| Echo 64 KiB | .015/.025/.030 | .130/.185/.190 |
| Echo 1 MiB | .010/.015/.025 | .520/.735/.770 |
| Search 1 MiB, struct | 1/1.4/1.4 | 4.4/4.9/5.8 |
| Search 1 MiB, bytes | 1/1.1/1.1 | 1.5/1.9/2.2 |
| Scan 42 KiB | .7/1.1/4 | .9/1/1.1 |
| Scan 672 KiB | 9.7/10.4/11.5 | 10.5/11/11.1 |
| Scan 2,016 KiB | 28.3/30/30.6 | 31.4/32.1/32.2 |
| JSON 10k | 4.7/5.9/6 | 5.2/5.7/5.8 |
| Sort 10k | .6/1/1.1 | .9/1.2/1.4 |
| Sort 200k | 15.2/15.8/15.9 | 15.2/16.1/16.4 |

### Browser frame intervals

24 sequential jobs per active phase, waiting two animation callbacks before each job. Measured starts of Goi draw callbacks updating 13 labels, not display presentation. More callbacks can run while waiting on remote work.

| Work | Median/p95/max (ms) | Intervals over 25 ms |
|---|---:|---:|
| Idle | 16.7/16.8/16.8 | 0/49 |
| Sort 200k local | 16.7/16.9/16.9 | 0/49 |
| Sort 200k remote | 16.7/16.8/16.9 | 0/49 |
| Scan 2,016 KiB local | 16.7/30.1/30.5 | 24/49 |
| Scan 2,016 KiB remote | 16.7/16.8/16.8 | 0/74 |

The heavy scan took 3.1 ms longer remotely but kept the UI responsive. Small calls and structured copies can cost more than the calculation. Prefer raw buffers for large inputs and measure with real documents and results.

### Startup and memory

First 1-byte round trip in seven new workers with the module already compiled: 6.8, 5.6, 5.8, 6.1, 5.2, 5, 5 ms (median 5.6). One `app.wasm` request (9,344,729 bytes; gzip artifact 2,843,212 bytes), 14 `wasm_exec.js` requests including repeated restarts. This was a local server; remote startup depends on caching and network latency.

WASM linear memory capacity in MiB (`mem.buffer.byteLength`), excluding JS and browser overhead. The UI also ran all local workloads. Configuration changes create fresh workers between phases.

| Phase | UI | Worker 1 | Worker 2 |
|---|---:|---:|---:|
| Before | 18 | — | — |
| First job | 18 | 7 | — |
| After latency tests | 37 | 17 | — |
| After parallel sorts | 41 | 13.3125 | 13.3125 |

### Native round trips in µs: median / p95

21 samples of per-call averages. The runner doubles repetitions until calibration takes at least 10 ms or reaches 65,536 calls. Wine has coarse timers; use it for compatibility checks.

| Work | Linux | Android emulator | Windows via Wine |
|---|---:|---:|---:|
| Echo 1 B | .346/.359 | .399/.457 | .597/.799 |
| Echo 64 KiB | .346/.358 | .392/.446 | .598/.648 |
| Echo 1 MiB | .348/.358 | .393/.416 | .611/.618 |
| Search struct | 379.201/385.008 | 367.178/377.303 | 628.925/633.494 |
| Search bytes | 419.354/424.233 | 410.077/442.272 | 318.034/631.556 |
| Scan 42 KiB | 171.634/178.944 | 179.656/205.770 | 157.363/247.345 |
| Scan 672 KiB | 2707.903/2816.803 | 2664.159/2758.864 | 2524.512/3286.912 |
| Scan 2,016 KiB | 8144.925/8670.872 | 7911.329/8235.040 | 8130.300/10152.200 |
| JSON 10k | 1202.187/1234.575 | 1267.989/1380.583 | 1256.281/1447.294 |
| Sort 10k | 373.100/382.144 | 395.167/417.795 | 316.750/631.241 |
| Sort 200k | 10183.156/10512.744 | 10300.724/10728.326 | 10110.200/11799.400 |

### Eight concurrent 200k sorts

Median elapsed ms over five batches after one warm-up. Native direct uses eight ordinary goroutines. Browser local uses the single-threaded Go runtime.

| Platform | One slot | Two slots | Default (limit) | Direct or local |
|---|---:|---:|---:|---:|
| Chromium | 122.4 | 61.9 | 122.4 (1) | 120.1 |
| Linux | 82.528 | 41.323 | 10.835 (15) | 11.619 |
| Windows via Wine | 82.144 | 40.251 | 10.080 (15) | 13.048 |
| Android emulator | 83.147 | 42.593 | 31.661 (3) | 22.218 |
| Android during startup load | 139.473 | 178.635 | 168.277 (3) | 164.162 |

Two browser workers delivered 1.94× local throughput for these independent jobs. Native Go already runs goroutines in parallel. The native pool bounds pressure and orders waiting jobs; there is no general speedup over unrestricted goroutines. The desktop limit exceeded the batch size. Android's three slots took longer than unrestricted execution on four virtual CPUs. The first run coincided with heavy background activity (4% idle out of 400% in `top`); repeat measurements above used the settled emulator. No native UI latency or physical-device battery measurements were taken.
