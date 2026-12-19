# WebAssembly

Goi's experimental `goiweb` backend runs an ordinary `goi.Run` callback in a browser. It tries WebGL 2 by default. If the browser cannot create a WebGL 2 context, Goi automatically switches to software rendering on Canvas 2D. Neither path requires GoGPU, SDL, cgo or a JavaScript package manager.

## Run a demo

From the repository root:

```sh
go run ./cmd/goi-web -serve ./examples/showcase
```

Open [http://127.0.0.1:8080/](http://127.0.0.1:8080/). Try the text field, tabs and scrollable views. **Close** stops the Go application; reload to restart. Stop the local server with Ctrl+C. Substitute `./examples/todo` for a small responsive form or `./examples/canvas` for a draggable triangle.

## Build your app

In a module that depends on a version of Goi containing `cmd/goi-web`, run:

```sh
go run github.com/loissascha/goi/cmd/goi-web -serve .
```

Omit `-serve` to build only. Use `-o directory` before the package to change the output directory. Each build replaces these files under `dist/web` by default:

- `index.html` fills the viewport with the canvas and starts Go.
- `app.wasm` contains the application. Embed assets with `//go:embed`.
- `wasm_exec.js` comes from the same Go toolchain that built the module. Deploy the two runtime files together when upgrading Go.
- `app.wasm.gz` is a precompressed copy for servers that support gzip negotiation. The local server uses it automatically. Set both `Content-Encoding: gzip` and `Content-Type: application/wasm` when serving this variant at `app.wasm`.

Publish the directory on a static HTTP server. The loader preloads Wasm and uses streaming compilation. Serve `.wasm` as `application/wasm`. Use HTTPS in production for clipboard access, notifications and service workers. Opening `index.html` via `file://` won't work.

For a custom host, copy the [loader](../cmd/goi-web/index.html) outside the generated directory and compile with `GOOS=js GOARCH=wasm go build -o app.wasm .`. Start after the body exists. Give `canvas#goi` explicit CSS width and height, independent of its pixel attributes, with no border or padding. If absent, Goi creates a canvas at `Options.Width` × `Options.Height` CSS pixels. Goi owns its backing dimensions, focus and input while running.

## Install and run offline

```sh
go run ./cmd/goi-web -serve -pwa -name "Goi Gallery" ./examples/showcase
```

`-pwa` generates `app.webmanifest`, two PNG icons and `sw.js`. Supply a square PNG with `-icon path/to/icon.png` to replace the default install icons. `Options.Icon` separately sets the tab favicon at runtime. Use a dedicated origin or subdirectory per application, including the trailing slash. The worker caches the packaged files under a version derived from their contents. It prefers the network and uses that complete cached set offline. External assets, user files and edits aren't saved. Close all existing tabs to activate an updated worker.

Visit once online and wait for the service worker to activate. Install through the browser menu, or use **Share → Add to Home Screen** on iOS. Disconnect and reopen the same URL. Install prompts and notification support depend on the browser and OS.

## Files and browser services

The **Desktop** tab in `showcase` demonstrates the portable APIs. Start a worker promptly from a button action: browsers limit how long a user gesture can authorize a picker, popup, download, fullscreen or notification prompt. Pass results back over a channel and use `ui.Waker()` for on-demand windows. Cancel the worker context on close.

```go
// Call from a worker. Read no more than 8 MiB.
func load(ctx context.Context) ([]byte, error) {
    docs, err := desktop.OpenDocuments(ctx, desktop.FileDialog{})
    if err != nil {
        return nil, err
    }
    if len(docs) == 0 {
        return nil, desktop.ErrCanceled
    }
    return docs[0].ReadAll(ctx, 8<<20)
}
```

- `Document.ReadAll` checks the byte limit before reading. The handle can outlive a frame. `Directory: true` selects the files under a folder where supported; empty directories aren't represented. Treat `Name`, `RelativePath` and `DisplayName()` as untrusted display strings. Filters are picker hints.
- `Options.OnDropDocuments` receives dropped files on the frame goroutine. Read them on a worker. The path-based `OnDrop`, `desktop.OpenFiles`, `SaveFile` and `OpenFile` remain desktop-only.
- `desktop.SaveDocument(ctx, desktop.FileDialog{}, "example.txt", data)` requests a download. Success means the request was issued. On desktop it prompts for a destination and writes the file.
- `desktop.OpenURL` requests an HTTP(S) tab. Popup blocking can be silent. `desktop.Notify` checks permission and requests it if undecided. It uses the active service worker when available. Denial returns an error.
- `desktop.ReadText`, `WriteText`, `ReadImage` and `WriteImage` use the browser clipboard when supported. Try **Copy PNG** and **Paste PNG** in `exchange`. File-reference clipboard exchange and outbound file dragging require desktop support.

## Rendering, input and accessibility

To compare renderers with one build, run `go run ./cmd/goi-web -serve ./examples/studio`. Open [the default page](http://127.0.0.1:8080/) and [the software version](http://127.0.0.1:8080/?goi-renderer=software). Check `document.querySelector("#goi").dataset.activeRenderer` in the browser console or `Renderer.Name()` in Go.

`Options.Renderer` takes priority. Leave it empty to use the generated page's `?goi-renderer=software` or `?goi-renderer=webgl2` override, followed by the build setting (`-renderer software` or `-renderer webgl2`). Forcing software skips WebGL entirely. The browser suite tests automatic fallback separately by making WebGL 2 context creation return `null`.

- One active canvas. CSS controls layout size; browser pixel density and `Options.Scale` control resolution and logical coordinates. A resize triggers layout again. Maximum backing size: 16,384 pixels per side and 32 Mi pixels total.
- WebGL texture size limits vary by device. After context loss Goi waits for the browser to restore the context and rebuilds GPU resources.
- `requestAnimationFrame` drives frames, subject to `FrameInterval` and background throttling. `IdleInterval` is unused. With `OnDemand`, use `RequestRedrawAfter` for animation and `Waker` for background work. Keep callbacks short.
- With no explicit theme, a coarse primary pointer selects `goi.TouchTheme` with larger targets. Tap, drag sliders or canvases, swipe to scroll, long-press and release for a context click, or pinch to zoom. A canvas that captures wheel input gets pinch zoom as wheel deltas. Elsewhere pinch adjusts UI scale. Reduced-motion mode disables inertia.
- The generated page accounts for safe-area insets and visual viewport changes. A temporary textarea handles keyboard input, composition and paste. Cut only removes the selection after a synchronous clipboard copy succeeds. Browser-reserved shortcuts may take precedence.
- `ScreenReader: true` exposes Goi's semantic controls to the browser via ARIA. Try `accessibility` and `showcase`. `ui.Describe` supplies names and help for custom controls. This adapter mirrors available roles, states, labels and values, redacts passwords and routes activation through the shared action queue. Menus and complex custom controls have limited semantics. Real assistive technology still needs verification.
- Window title changes update the page. Call `ui.Window().SetFullscreen(true)` from a user action; the browser may decline. Minimize, maximize, restore, multiple windows and tray controls are unavailable.
- Closing from Goi releases listeners and the text input. Closing the browser tab can terminate Go without calling `OnClose`; save changes before unload.

## Checks

With Node installed, run the Go tests under WebAssembly:

```sh
GOOS=js GOARCH=wasm go test -exec="node $(go env GOROOT)/lib/wasm/wasm_exec_node.js" ./...
```

For automated browser checks, make Playwright available to Node and install its Chromium browser. From the repository root run `node scripts/check-web.cjs` or `node scripts/check-web.cjs --extended`. Set `CHROMIUM` to use an existing compatible executable. The suite uses a temporary directory, loopback HTTP server, isolated browser profile, test files and clipboard writes. It reports when notification delivery uses a stub. The extended pass also launches additional examples and exercises basic keyboard and wheel input.

### Manual checks by example

Run `go run ./cmd/goi-web -serve ./examples/NAME` and substitute the example below. Stop with Ctrl+C before switching.

| Examples | What to check |
|---|---|
| `showcase`, `exchange` | All five pages, file and directory chooser cancellation, download name and contents, drops from a real file manager, popup blocking, notification permissions, clipboard text and transparent PNGs. |
| `todo`, `startertext`, `editor`, `largeedit`, `fonts` | Narrow layout, autocorrection, IME composition and cancellation, selection, word deletion, undo, mixed scripts, long lines and 10,000 paragraphs. |
| `forms`, `preferences`, `workspace` | Grid sorting and editing, dates, validation, menus, command palette, focus restoration and tab navigation. |
| `canvas`, `studio`, `images`, `linked`, `colors`, `layers`, `vector` | Compare default WebGL 2 and `-renderer software` on physical GPUs. Check clipping, alpha, smooth filtering, linked edits, pinch zoom and resize. |
| `docking`, `inspector`, `envelope`, `window`, `windows` | Splitters, drag handles, docking inside the canvas, focus, title and fullscreen. Desktop layout files and detached windows require native builds; `windows` shows the single-window fallback. |
| `accessibility` | Tab and Shift+Tab, toggles, slider values, modal isolation and focus announcements with actual screen readers. |
| `performance` | Leave the tab visible and untouched. Check idle callbacks, worker wakes and timed redraws in the browser console. |

Use physical iOS and Android devices to check the keyboard, orientation, notches, inertial scrolling, installation and offline relaunch. Check Safari and Firefox separately for clipboard, picker and notification permissions.
