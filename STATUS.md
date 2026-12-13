# Handoff

- Plan recorded in `PLAN.md` before implementation. Selected SDL 3.4's dynamically loaded renderer via go-sdl3/purego. This keeps Go builds free of CGO while using the OS window system, GPU driver and an external SDL shared library.
- Implemented the main loop, explicit Vulkan-first driver selection, logical coordinate conversion, stable-ID input dispatch, theme and row layout, wheel scrolling, common widgets, OpenType glyph textures and custom renderer callbacks.
- Added a TODO app and an interactive GPU geometry sample. Build, interaction and runtime verification follow below.

## Verification

| Check | Result |
|---|---|
| `CGO_ENABLED=0 go test ./...` and `CGO_ENABLED=0 go vet ./...` | Passed. Unit tests cover press/release capture, tab wrapping and nested row layout. |
| `CGO_ENABLED=0 GOOS=<os> GOARCH=<arch> go build ./...` | Library and demos built for `linux`, `darwin` and `windows`, each on `amd64` and `arm64`. |
| Linux amd64, SDL 3.4.22, X11 under Xvfb | Canvas presented four frames with Vulkan (Mesa lavapipe) and four with the explicitly selected software renderer. Default selection picked Vulkan; the sample used the native device to query RGBA8 format support. |
| Linux native input | An XTest-driven window probe clicked a field, sent `a`, `b`, Left, `x`, Enter, toggled a checkbox and clicked Finish. The program reported `text="axb" submitted=true checked=true`. |

Windows and macOS have **build verification only**. Linux Wayland, a physical GPU, multi-monitor DPI transitions and app bundling have not been tested here. Lavapipe exercises the Vulkan API with a software implementation.

## Where to continue

- `window.go`: runtime loading, renderer selection, event loop, display scaling and page scrolling. Next platform check: run both examples on Windows and macOS; record the actual renderer, text input, resize and mixed-DPI results.
- `input.go`, `ui.go`: IDs, focus/capture, widgets and layout. Current scope is one window, root scrolling and nested equal-width columns. Add independent scroll regions, virtual lists, menus, modal focus and docking for editor-scale layouts.
- `text.go`: cached glyph textures and font metrics. The single-line field supports keyboard cursor movement but has no selection, undo, multiline editing or IME pre-edit display. Text rendering uses a single face without complex-script shaping or font fallback. Accessibility platform bridges are not implemented.
- `vulkan.go`, `examples/canvas`: native handle access plus SDL geometry and a real native format query. Next graphics milestone: exercise an application-owned offscreen Vulkan pass composited into an SDL texture, including resize and synchronization tests. There is no ready-made Photoshop-style compositor.
- Rendering currently redraws at up to 60 fps. Profile idle power, large lists and texture churn before treating this as a production editor toolkit. A compatible native SDL runtime must ship with the application or already be installed.
