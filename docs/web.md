# WebAssembly

Goi's experimental `goiweb` backend runs an ordinary `goi.Run` callback in a browser. It uses the shared software renderer and presents changed pixels to a 2D canvas. The default `GOOS=js GOARCH=wasm` build needs no GoGPU, WebGPU, SDL, cgo or JavaScript package manager.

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

Omit `-serve` to build only. Use `-o directory` before the package to change the output directory. Each build replaces three files under `dist/web` by default:

- `index.html` fills the viewport with the canvas and starts Go.
- `app.wasm` contains the application. Embed assets with `//go:embed`.
- `wasm_exec.js` comes from the same Go toolchain that built the module. Deploy the two runtime files together when upgrading Go.

Publish all three on a static HTTP server. Serve `.wasm` as `application/wasm` for streaming compilation, and enable compression for faster downloads. Use HTTPS in production; the browser restricts clipboard writes to secure contexts. Opening `index.html` via `file://` won't work.

For a custom host, copy the [loader](../cmd/goi-web/index.html) outside the generated directory and compile with `GOOS=js GOARCH=wasm go build -o app.wasm .`. Start after the body exists. Give `canvas#goi` explicit CSS width and height, independent of its pixel attributes, with no border or padding. If absent, Goi creates a canvas at `Options.Width` × `Options.Height` CSS pixels. Goi owns its backing dimensions, focus and input while running.

## Behavior and limits

- One active canvas. CSS controls layout size; browser pixel density and `Options.Scale` control resolution and logical coordinates. A resize triggers layout again. Maximum backing size: 16,384 pixels per side and 32 Mi pixels total.
- Leave `Renderer` empty or use `"software"`. `requestAnimationFrame` drives frames, subject to `FrameInterval` and browser background throttling. `IdleInterval` is unused. With `OnDemand`, use `RequestRedrawAfter` for animation and `Waker` for background work. Keep callbacks short so the browser can process events.
- Mouse, wheel, primary pointer taps and drags, keyboard navigation and text entry are supported. A temporary textarea receives text, composition events and plain-text paste. Ctrl/Cmd+C requests a clipboard write; the browser may refuse it. Cut is disabled because an asynchronous write cannot confirm success before deleting text. Browser-reserved shortcuts can take precedence.
- No multi-touch gestures, kinetic scrolling, native accessibility tree, browser file picker or desktop services. Window title updates change the page title. Minimize, maximize, restore and fullscreen requests have no effect. Desktop-only examples may build while their services remain unavailable.
- Closing from Goi releases listeners and the text input. Closing the browser tab can terminate Go without calling `OnClose`; save changes before unload.

## Checks

With Node installed, run the Go tests under WebAssembly:

```sh
GOOS=js GOARCH=wasm go test -exec="node $(go env GOROOT)/lib/wasm/wasm_exec_node.js" ./...
```

For a browser check, type `Test this café` in TODO, select all, copy, delete, paste and press Enter. Tap a checkbox and resize below 420 logical pixels: the button should move below the field and the task should remain. Run `./examples/performance` through the same server and leave the tab visible to check idle callbacks, worker wakes and timed redraws in the console.
