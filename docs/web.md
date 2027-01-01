# WebAssembly

Goi's experimental `goiweb` backend runs an ordinary `goi.Run` callback in a browser. It tries WebGL 2 by default. If the browser cannot create a WebGL 2 context, Goi automatically switches to software rendering on Canvas 2D. Neither path requires SDL, cgo or a JavaScript package manager.

## Run a demo

From the repository root:

```sh
go run ./cmd/goi-web -serve ./examples/showcase
```

Open [http://127.0.0.1:8080/](http://127.0.0.1:8080/). Try the text field, tabs and scrollable views. **Close** stops the Go application; reload to restart. Stop the local server with Ctrl+C. Substitute `./examples/todo` for a small responsive form or `./examples/canvas` for a draggable triangle.

## Build your app

For shareable URLs and browser Back/Forward, see [routing](routing.md#browser-hosting). Use `-routes /` or the deployment directory for clean paths. Hash routing works with the ordinary static build.

Use Go 1.27.4 or newer. Starting from an empty directory? Run `go mod init example.com/hello` and save the [Hello, world example](../README.md#hello-world) as `main.go`. Install the latest release in your application module. For [video and capture](releases/v1.9.0.md), use v1.9.0 or newer, or [use a local checkout](starters.md#copy-into-your-own-module).

```sh
go get github.com/loissascha/goi@latest
```

Run the preview from the directory containing your `main` package. The tool builds for `GOOS=js GOARCH=wasm` and copies the matching Go runtime. Leave your shell's `GOOS` and `GOARCH` at their host defaults when running the tool.

```sh
go run github.com/loissascha/goi/cmd/goi-web -serve .
```

Open [the preview](http://127.0.0.1:8080/). Stop it with Ctrl+C and rerun after editing. Omit `-serve` to build only. Use `-o directory` before the package to change the output directory. Each build replaces these files under `dist/web` by default:

- `index.html` fills the viewport with the canvas and starts Go.
- `app.wasm` contains the application. Embed assets with `//go:embed`.
- `wasm_exec.js` comes from the same Go toolchain that built the module. For [CPU worker](workers.md) applications the builder appends a small worker entry point. Deploy the generated files together and keep this script at the same origin.
- `app.wasm.gz` is a precompressed copy for servers that support gzip negotiation. The local server uses it automatically. Set both `Content-Encoding: gzip` and `Content-Type: application/wasm` when serving this variant at `app.wasm`.

## Port an existing app

Keep the `goi.Run` callback, widgets and application state. Check these boundaries before shipping:

- All imported packages must compile for `js/wasm` without cgo. Isolate native dependencies in files with `//go:build !js` and provide browser implementations in `_js.go` files.
- Embed bundled resources with `//go:embed`. Use [document pickers and downloads](#files-and-browser-services) for user files. A browser cannot browse arbitrary local paths or use a desktop settings directory.
- Plan for one canvas. Detached windows and tray icons require a desktop backend. Offline packaging caches application assets only. Goi v1.7.0 adds [persistent and session storage](storage.md) and optional [Web Audio](sound.md#web-audio).
- Keep HTTP credentials and private keys on a server. Visitors can download the whole Wasm module and its embedded assets. Browser requests to other origins follow CORS rules.

## Publish to a static host

1. Build from your app module with `go run github.com/loissascha/goi/cmd/goi-web .`. From the Goi repository, use `go run ./cmd/goi-web ./examples/starterchecklist` to practice. Start with a clean output directory for each release, especially when switching off `-pwa`.
2. Set your host's publish directory to `dist/web` or upload its contents together. For example, if you publish at `https://example.org/notes/`, `index.html`, `app.wasm` and `wasm_exec.js` must sit side by side under `/notes/`. Use the trailing slash. No Go process is required on the host.
3. Use HTTPS for clipboard access, notifications and service workers. Serve `app.wasm` as `application/wasm` for streaming compilation. If your host cannot negotiate precompressed files, serve the plain `app.wasm` and omit `app.wasm.gz`. Opening `index.html` via `file://` won't work.
4. Open the published URL in a fresh browser session. In the Network panel, confirm `wasm_exec.js` and `app.wasm` return 200 and the expected file types. A response containing HTML usually means a missing file or a rewrite to `index.html`. Check the Wasm headers with `curl -I -H 'Accept-Encoding: gzip' https://example.org/notes/app.wasm`.
5. On updates, deploy the whole build together. The filenames stay fixed, so configure caches to revalidate these files (for example, `Cache-Control: no-cache`). Reload and confirm the new version starts. For [offline builds](#install-and-run-offline), also test a second launch with the network disabled.

## Custom host

For a custom host, copy the [loader](../internal/webcli/index.html) outside the generated directory. In a POSIX shell, build the module and copy its matching runtime alongside the loader:

```sh
GOOS=js GOARCH=wasm go build -o app.wasm .
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" .
```

Start after the body exists. Give `canvas#goi` explicit CSS width and height, independent of its pixel attributes, with no border or padding. If absent, Goi creates a canvas at `Options.Width` × `Options.Height` CSS pixels. Goi owns its backing dimensions, focus and input while running.

## Install and run offline

```sh
go run ./cmd/goi-web -serve -pwa -name "Goi Gallery" ./examples/showcase
```

`-pwa` generates `app.webmanifest`, two PNG icons and `sw.js`. Supply a square PNG with `-icon path/to/icon.png` to replace the default install icons. `Options.Icon` separately sets the tab favicon at runtime. Use a dedicated origin or subdirectory per application, including the trailing slash. The worker caches the packaged files under a version derived from their contents. It prefers the network and uses that complete cached set offline. External assets, user files and edits aren't saved. Close all existing tabs to activate an updated worker.

Visit once online and wait for the service worker to activate. Install through the browser menu, or use **Share → Add to Home Screen** on iOS. Disconnect and reopen the same URL. Install prompts and notification support depend on the browser and OS.

## Files and browser services

Run `go run ./cmd/goi-web -serve ./examples/files` for a read-only browser. Select files or a folder, filter the results and sort the Details grid. `Document.Stat()` supplies size and modification time without reading file contents. A new selection replaces the view and temporary bookmarks. Only the selected files are available; empty directories and paths outside the selection cannot be browsed.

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

## Background CPU tasks

The optional [`goi/worker` package](workers.md) runs registered Go functions in dedicated Web Workers. Use the usual `goi-web` command, including for PWAs. Plain `go build` or a custom HTML shell without the generated worker setup uses local goroutines by default. See [measurements and trade-offs](../benchmarks/worker/README.md).

## Image decoding

Browser Go goroutines share the browser UI thread. A cache avoids repeat work, but several new JPEGs can delay the next frame. In a background goroutine, use [`goi.ReadImageNRGBA`](widgets/images.md#loading-thumbnails-in-a-worker) in place of `image.Decode` plus conversion to straight-alpha pixels. Existing calls to `image.Decode` and `goi.DecodeImage` keep their behavior.

Goi checks the header in Go and sends JPEG and PNG bytes to one reusable Web Worker per WASM instance. The worker uses `createImageBitmap` and `OffscreenCanvas`, then transfers the pixel buffer back for a copy into Go memory. This works with WebGL 2 and Canvas 2D. The worker is embedded in WASM. Sites that disallow `blob:` workers through Content Security Policy, browsers missing the required APIs, and other registered image formats use Go decoding. A failed browser decode also retries in Go. No headers or extra files are required for the fallback.

Use the [decode benchmarks](../benchmarks/README.md#browser) to check frame intervals while images arrive.

## Rendering, input and accessibility

To compare renderers with one build, run `go run ./cmd/goi-web -serve ./examples/studio`. Open [the default page](http://127.0.0.1:8080/) and [the software version](http://127.0.0.1:8080/?goi-renderer=software). Check `document.querySelector("#goi").dataset.activeRenderer` in the browser console or `Renderer.Name()` in Go.

`Options.Renderer` takes priority. Leave it empty to use the generated page's `?goi-renderer=software` or `?goi-renderer=webgl2` override, followed by the build setting (`-renderer software` or `-renderer webgl2`). Forcing software skips WebGL entirely. The browser suite tests automatic fallback separately by making WebGL 2 context creation return `null`.

- One active canvas. CSS controls layout size; browser pixel density and `Options.Scale` control resolution and logical coordinates. A resize triggers layout again. Maximum backing size: 16,384 pixels per side and 32 Mi pixels total.
- WebGL texture size limits vary by device. After context loss Goi waits for the browser to restore the context and rebuilds GPU resources.
- When a grid scrolls, WebGL reuses texture positions for visible images and uploads changed regions. Reuse decoded image pointers across frames. To check which renderer the browser selected, inspect `document.querySelector("#goi").dataset.activeRenderer` in the console.
- Browsers can report both wheel notches and trackpad gestures in pixels. Goi smooths likely discrete steps over 120 ms and preserves the browser's distance. Small, fractional and diagonal pixel deltas move directly. The browser's reduced-motion preference disables wheel smoothing.
- `requestAnimationFrame` drives frames, subject to `FrameInterval` and background throttling. `IdleInterval` is unused. With `OnDemand`, use `RequestRedrawAfter` for animation and `Waker` for background work. Keep callbacks short.
- With no explicit theme, a coarse primary pointer selects `goi.TouchTheme` with larger targets. Tap, drag sliders or canvases, swipe to scroll, long-press and release for a context click, or pinch to zoom. A canvas that captures wheel input gets pinch zoom as wheel deltas. Elsewhere pinch adjusts UI scale. Reduced-motion mode disables inertia.
- The generated page accounts for safe-area insets and visual viewport changes. A temporary textarea handles keyboard input, composition and paste. Cut only removes the selection after a synchronous clipboard copy succeeds. Browser-reserved shortcuts may take precedence.
- `ScreenReader: true` exposes Goi's semantic controls to the browser via ARIA. Try `accessibility` and `showcase`. `ui.Describe` supplies names and help for custom controls. This adapter mirrors available roles, states, labels and values, redacts passwords and routes activation through the shared action queue. Menus and complex custom controls have limited semantics. Real assistive technology still needs verification.
- Window title changes update the page. Call `ui.Window().SetFullscreen(true)` from a user action; the browser may decline. Minimize, maximize, restore, multiple windows and tray controls are unavailable.
- Closing from Goi releases listeners and the text input. Closing the browser tab can terminate Go without calling `OnClose`; save changes before unload.

## Checks

`node scripts/check-web.cjs --audio-tracks` runs the video checks with Chromium's experimental `AudioVideoTracks` flag and verifies selection while paused and playing. The ordinary `--video` run uses the browser defaults. Neither muted run verifies audible output.

For [browser video](video.md#web), run `node scripts/check-web.cjs --video` with Playwright and a Chromium build supporting H.264/AAC. It checks muted playback, pause, skip, slider, resizing, HTTP source changes and [subtitle switching](video.md#subtitles) with WebGL 2 and Canvas 2D.

With Node installed, run the Go tests under WebAssembly:

```sh
GOOS=js GOARCH=wasm go test -exec="node $(go env GOROOT)/lib/wasm/wasm_exec_node.js" ./...
```

For automated browser checks, make Playwright available to Node and install its Chromium browser. From the repository root run `node scripts/check-web.cjs` or `node scripts/check-web.cjs --extended`. Set `CHROMIUM` to use an existing compatible executable. The suite uses a temporary directory, loopback HTTP server, isolated browser profile, test files and clipboard writes. It reports when notification delivery uses a stub. The extended pass also launches additional examples and exercises basic keyboard and wheel input.

For [routing](routing.md#browser-hosting), run `node scripts/check-router.cjs` to check clean paths, hash URLs, navigation and offline reloads. For [CPU workers](workers.md), run `node benchmarks/worker/run.cjs --check`. This suite deliberately crashes a worker to check recovery; look for `Browser worker checks passed` at the end.

### Manual checks by example

Run `go run ./cmd/goi-web -serve ./examples/NAME` and substitute the example below. Stop with Ctrl+C before switching.

| Examples | What to check |
|---|---|
| `showcase`, `exchange` | All five pages, file and directory chooser cancellation, download name and contents, drops from a real file manager, popup blocking, notification permissions, clipboard text and transparent PNGs. |
| `todo`, `inspector`, `files` | Restore tasks and pane ratios after reload, check draft isolation in another tab, browse nested folders and check metadata. |
| `sound`, `stream` | Start playback with a click. Check audible clip tails, looping, stereo playback, mute, pitch changes and background tab behavior. |
| `todo`, `startertext`, `editor`, `largeedit`, `fonts` | Narrow layout, autocorrection, IME composition and cancellation, selection, word deletion, undo, mixed scripts, long lines and 10,000 paragraphs. |
| `forms`, `preferences`, `workspace` | Grid sorting and editing, dates, validation, menus, command palette, focus restoration and tab navigation. |
| `canvas`, `studio`, `images`, `linked`, `colors`, `layers`, `vector` | Compare default WebGL 2 and `-renderer software` on physical GPUs. Check clipping, alpha, smooth filtering, linked edits, pinch zoom and resize. |
| `docking`, `inspector`, `envelope`, `window`, `windows` | Splitters, drag handles, docking inside the canvas, focus, title and fullscreen. Desktop layout files and detached windows require native builds; `windows` shows the single-window fallback. |
| `accessibility` | Tab and Shift+Tab, toggles, slider values, modal isolation and focus announcements with actual screen readers. |
| `performance` | Leave the tab visible and untouched. Check idle callbacks, worker wakes and timed redraws in the browser console. |
| `router` | Add `-routes /app/ -pwa` before the package. Open `/app/movies/42?tab=cast`, reload, visit Profile, then use browser Back and Forward. |
| `workers` | Choose **Scan source**, check the token count and repeat. Try **Cancel** while a scan is running. |

Use physical iOS and Android devices to check the keyboard, orientation, notches, inertial scrolling, installation and offline relaunch. Check Safari and Firefox separately for clipboard, picker and notification permissions.
