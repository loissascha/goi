# Goi

For the Goi-owned macOS backend, start with [docs/macos-bringup.md](docs/macos-bringup.md) and the [platform parity checklist](docs/platform-parity.md).

## Backend checks

- Run both `go test ./...` and `go test -tags sdl3 ./...` for shared changes. The first builds GoGPU/wgpu and runs native-only tests; the second compiles shared code against SDL type aliases. `Options.Renderer` selects a graphics API within the compiled backend.
- Keep backend-specific imports behind explicit `//go:build !sdl3` or `//go:build sdl3` constraints, as in `examples/canvas/inspect_*.go`. Keep `ebitengine/purego` out of native builds: it conflicts with `goffi` on Linux without cgo.
- Desktop smoke test: `go run ./examples/canvas -renderer software -frames 4` prints the backend and renderer, then exits. For SDL, add `-tags sdl3` before the package path and install the SDL 3.4 runtime.

## Frame invariants

- Native input updates can outnumber draws. Clear queued actions only after widgets consume them in `windowState.draw` (`window.go`). Check with `go test . -run '^TestNativeInputSurvivesSkippedDraws$'`.
- `Columns` and `Split` copy the theme but share widget IDs and input across the frame. Siblings can be populated in any order until the parent resumes layout. `finishColumns` recursively closes them and advances to the tallest child.
- Canvas drawing uses window coordinates; `Pointer.X/Y` are canvas-relative. Add the canvas origin when drawing at the pointer.
