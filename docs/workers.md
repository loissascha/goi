# Background CPU tasks

Use `github.com/loissascha/goi/worker` for expensive independent work such as scanning source or processing a batch of records. All registered tasks share one pool per application. Registration starts no goroutines or browser workers. Ordinary goroutines outside this package are unaffected.

Try the [complete example](../examples/workers/main.go) from the repository root:

```sh
go run ./examples/workers
go run ./cmd/goi-web -serve ./examples/workers
```

## Register once, run many times

Declare tasks at package scope so the same registrations exist in every runtime. Give each a unique, stable, nonempty name (for example, include the package name). Duplicate names and nil functions panic at registration.

```go
var count = worker.Register("editor.count", func(src []byte) int {
    return bytes.Count(src, []byte("TODO"))
})
```

`Run` waits. Start it from a goroutine in response to an event. Never block a frame or JavaScript callback waiting for a worker. For example, with a buffered `results` channel and one outstanding request:

```go
// Inside the frame, on a button press:
wake := u.Waker()
snapshot := bytes.Clone(document)
go func() {
    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()
    n, err := count.Run(ctx, snapshot)
    text := fmt.Sprintf("%d TODOs", n)
    if err != nil {
        text = err.Error()
    }
    results <- text
    wake.RequestRedraw()
}()
```

Drain `results` with a nonblocking select in the frame and update UI state there. Keep the `Waker`, never the `UI`. For live editing, cancel obsolete requests and check document versions before publishing results. A simple count is often faster locally; [measure your workload](../benchmarks/worker/README.md).

## Defaults and limits

| Target | Concurrent tasks by default | Execution |
|---|---:|---|
| Browser | 2 | Dedicated Web Workers, created on demand |
| Android and iOS | `GOMAXPROCS - 1` clamped to 2–4 | Goroutines |
| Other native targets | `max(1, GOMAXPROCS - 1)` | Goroutines |

The pool reads `runtime.GOMAXPROCS(0)` at package initialization and on configuration. The limit controls concurrent tasks; it does not reserve CPU cores. Up to 128 more jobs can wait. Browser workers are reused across task types and terminated after one idle minute. Native goroutines exit after each job. Inspect `worker.Status()` for effective options and `Running`, `Queued` and `Idle` counts.

Configuration is optional. In `main`, before submitting work:

```go
if err := worker.Configure(worker.Options{
    MaxWorkers:  2,
    QueueSize:   32,
    IdleTimeout: 30 * time.Second,
    WebMode:     worker.Required,
}); err != nil {
    log.Fatal(err)
}
```

`Configure` replaces all settings, releases idle browser workers and clears fallback state. Zero fields restore defaults; negative limits are invalid. It returns `worker.ErrBusy` while jobs are active or waiting. `IdleTimeout` and `WebMode` only affect browsers.

- `task.RunPriority(ctx, input, worker.High)` moves ahead of waiting `Normal` and `Low` tasks. Larger priorities run first; equal priorities start in submission order when a slot opens. Running jobs continue. A steady stream of high-priority work can starve lower priorities.
- A full queue returns `worker.ErrQueueFull` immediately, even for high priority. Coalesce or drop stale work. The queue bounds job count, not total bytes or caller goroutines.
- Never wait for another pooled job inside a task. Saturated native pools can deadlock; dedicated browser workers reject nested calls.

## Cancellation, errors and ownership

Use `worker.RegisterFunc("name", func(ctx context.Context, input I) (O, error) { ... })` for errors or cooperative cancellation. Check `ctx.Err()` periodically during native computation. Cancellation removes queued work and lets the caller stop waiting. An already running native task can keep reading input and occupies a slot until it exits. Treat input as immutable even after cancellation. A dispatched browser job is canceled by terminating its worker; deferred cleanup there is not guaranteed. Remote functions receive a background context. Pass needed values in the input.

Use `errors.Is` for pool errors. A panic in the task goroutine returns `worker.ErrPanic`; panics in child goroutines are outside this protection. A detected worker failure after dispatch returns `worker.ErrFailed`. The next job can start a fresh worker. The pool never automatically replays dispatched work. Supply deadlines for hung tasks or silent worker loss. Application errors cross the browser boundary as text; use explicit result fields for portable error codes.

## Browser requirements

Build normally with the matching [goi-web](web.md). For applications importing the package, the builder uses a temporary Go overlay to enter `worker.Serve` before `main` and appends the worker bootstrap to `wasm_exec.js`. Deploy the generated files together, serve JavaScript with the correct MIME type and allow same-origin workers (`worker-src 'self'`). No additional worker project, cross-origin isolation or shared memory is required.

Each worker receives the compiled application module and creates its own Go runtime and heap. **Package variables and `init` functions run again.** Move UI setup, DOM access, external connections and other side effects into `main`, or guard them with `if !worker.InWorker()`. This also applies to dependencies. Never guard registrations or register only in `main`; missing registrations return `worker.ErrUnknownTask`.

Use pure functions. Native jobs share memory; remote jobs receive copies. Top-level `[]byte` and `string` use transferable buffers with copies at the Go/JS boundaries. Other types use `encoding/json` in both directions. Use exported fields and concrete JSON-compatible types. Avoid channels, functions, cycles, pointer identity, mutable globals and interface values that change type on decoding. Large structured requests can stall the UI during serialization. Worker-local caches can disappear on idle expiry or cancellation, and successive jobs may run on different workers.

`worker.Auto` falls back to local goroutines if worker startup is unavailable, including with a plain WASM build. Startup times out after 10 seconds or an earlier context deadline. After startup failure Auto avoids new starts for 30 seconds. Local browser goroutines share the UI thread, so CPU work can still interrupt frames. Choose `worker.Required` to return `worker.ErrUnavailable` on startup failure, or `worker.Local` to disable remote execution. Encoding errors and task failures do not trigger fallback.
