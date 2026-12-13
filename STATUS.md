# Handoff — native default and optional SDL3

The original working SDL3-only snapshot is commit `0860b16`. Build/run normally for native or add `-tags sdl3` to select the fallback. See [README.md](README.md) for both setups. To inspect the snapshot without disturbing current work use `git worktree add --detach ../goi-sdl-snapshot 0860b16`.

## Current implementation

- `layout.go` adds `Columns(n)` and `Split(Fixed(...), Flex(...))` alongside callback-based `Row`. `examples/showcase` uses nested regions and `examples/todo` demonstrates a fixed-width button next to a flexible field. Both stack at narrow widths.
- `window.go`, `input.go`, `ui.go`, `text.go` share frame state, input actions, layout, widgets and text metrics. The native implementation uses GoGPU's platform/window integration and wgpu's graphics bindings; it does not reimplement OS protocols.
- `window_native.go` translates native events, runs the frame callback, and exposes borrowed native Vulkan handles. `renderer_native.go` builds ordered geometry batches and a glyph atlas. `gpu_native.go` records a WGSL render pass with scissoring and alpha blending. `software_native.go` rasterizes the same batches for the software adapter.
- `window_sdl3.go` contains the original backend and type aliases. Both demos compile either way. SDL-specific canvas operations require the tag. See `examples/canvas/inspect_*.go` for the split; importing purego alongside goffi caused duplicate `_cgo_init` definitions in no-CGO Linux builds.

## Backend verification

- Region tests cover nested and interleaved layout, fixed/flexible sizing, expired handles, shared focus and ID order, style isolation, legacy `Row` nesting and scroll extent. Before/after Linux X11 screenshots of the showcase matched pixel for pixel on each backend.
- Native input fix: GoGPU can run multiple updates before a draw, especially while Wayland waits for compositor acknowledgement. Pending actions now survive until the widget callback consumes them. `TestNativeInputSurvivesSkippedDraws` reproduced missing text and a missed click before the change, then passed with no replay on the next frame. Both build variants passed tests and vet, and the native X11 input probe passed. Live Wayland confirmation remains pending; nested KWin exited during setup.
- Passed `go test ./...`, `go vet ./...` and both commands with `-tags sdl3`, all with `CGO_ENABLED=0`. Native tests cover clipping, alpha blending at triangle seams and invalid indices.
- Both configurations built for Linux, Windows and macOS, each on amd64 and arm64. `go list -deps ./examples/...` showed no SDL packages in native, and no GoGPU packages with `-tags sdl3`.
- Linux amd64 X11/Xvfb: both backends presented Vulkan (Mesa lavapipe) and software frames. Visually checked native canvas output on both paths. Native automatic selection also presented GL frames when Vulkan drivers were hidden. Both builds passed an XTest probe: type `ab`, move left, type `x`, submit, toggle a checkbox and click Finish.
- Next: test on physical GPUs, Wayland, Windows and macOS. Check mixed-DPI resize, clipboard and IME behavior. The native atlas is fixed at 1024² and returns an error on exhaustion. Plan paging/eviction for large character sets. Native canvas currently supports untextured triangles; add application textures and ordered custom GPU passes. Both backends redraw continuously.

## Original SDL3 milestone (`0860b16`)

- Plan recorded in `PLAN.md` before implementation. Selected SDL 3.4's dynamically loaded renderer via go-sdl3/purego. This keeps Go builds free of CGO while using the OS window system, GPU driver and an external SDL shared library.
- Implemented the main loop, explicit Vulkan-first driver selection, logical coordinate conversion, stable-ID input dispatch, theme and row layout, wheel scrolling, common widgets, OpenType glyph textures and custom renderer callbacks.
- Added a TODO app and an interactive GPU geometry sample. Build, interaction and runtime verification follow below.

### Original verification

| Check | Result |
|---|---|
| `CGO_ENABLED=0 go test ./...` and `CGO_ENABLED=0 go vet ./...` | Passed. Unit tests cover press/release capture, tab wrapping and nested row layout. |
| `CGO_ENABLED=0 GOOS=<os> GOARCH=<arch> go build ./...` | Library and demos built for `linux`, `darwin` and `windows`, each on `amd64` and `arm64`. |
| Linux amd64, SDL 3.4.22, X11 under Xvfb | Canvas presented four frames with Vulkan (Mesa lavapipe) and four with the explicitly selected software renderer. Default selection picked Vulkan; the sample used the native device to query RGBA8 format support. |
| Linux native input | An XTest-driven window probe clicked a field, sent `a`, `b`, Left, `x`, Enter, toggled a checkbox and clicked Finish. The program reported `text="axb" submitted=true checked=true`. |

Windows and macOS have **build verification only**. Linux Wayland, a physical GPU, multi-monitor DPI transitions and app bundling have not been tested here. Lavapipe exercises the Vulkan API with a software implementation.

### Remaining shared work

- `input.go`, `ui.go`, `layout.go`: IDs, focus/capture, widgets and layout. Current scope is one window, root scrolling and nested equal, fixed or flexible columns. Add independent scroll regions, virtual lists, menus, modal focus and docking for editor-scale layouts.
- `text.go`: cached glyph textures and font metrics. The single-line field supports keyboard cursor movement but has no selection, undo, multiline editing or IME pre-edit display. Text rendering uses a single face without complex-script shaping or font fallback. Accessibility platform bridges are not implemented.
- Profile idle power, large lists and texture churn before treating this as a production editor toolkit. Only the `sdl3` build requires an SDL runtime.
