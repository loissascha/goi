# Goi

Start roadmap work from [Development tracks and TODOs](docs/development-tracks.md): text and accessibility, advanced widgets, CLI and distribution. Update verified items with tests and remaining device checks.

For editor, rendering, desktop or input work, review [Pici follow-ups](docs/editor-followups.md) first. At the next roadmap review, flag the highest-priority unchecked item. Update that list with backend, reproducer, validation and any application workaround actually removed.

For sound or numeric editing work, review [Soundi follow-ups](docs/audio-followups.md) and flag outstanding hardware checks. Keep `goi/sound` optional and test the queue without a device. Native sound tests are opt-in and muted.

For the Goi-owned macOS backend, start with [docs/macos-bringup.md](docs/macos-bringup.md) and the [platform parity checklist](docs/platform-parity.md).

## Performance checks

- For every implementation, review performance costs, especially frame work, I/O, allocations, cache growth and large inputs. When measurable, run relevant benchmarks before and after the change under matching conditions. Add a representative benchmark if coverage is missing.
- Compare against previous records where comparable, investigate regressions and repeat after optimizations. Record commands, environment, timings, allocations, workload limits and conclusions in [performance notes](docs/performance.md) or a linked benchmark report. Distinguish cold loads from warm frames and simulated results from device measurements. Explain any missing baseline or blocked measurement.

## Backend checks

- Run `go test ./...` and `go test -tags sdl3 ./...` for shared changes. Defaults: combined Wayland/X11 on Linux, Cocoa on macOS and [Win32](docs/win32.md) on Windows. `Options.Renderer` selects a graphics API within the compiled backend.
- Run `sh scripts/check-backends.sh` for selection and dependency checks. On Linux also test `-tags goiwayland`, `-tags goix11` and `-tags goiwayland,goix11` with `CGO_ENABLED=0`.
- Match the constraints in `internal/platform` for backend imports. `!sdl3` alone includes all Goi-owned backends.
- Desktop smoke test: `go run ./examples/canvas -renderer software -frames 4` prints the backend and renderer, then exits. For SDL, add `-tags sdl3` before the package path and install the SDL 3.4 runtime.

## Frame invariants

- Native input updates can outnumber draws. Clear queued actions only after widgets consume them in `windowState.draw` (`window.go`). Check with `go test . -run '^TestNativeInputSurvivesSkippedDraws$'`.
- `Columns` and `Split` copy the theme but share widget IDs and input across the frame. Siblings can be populated in any order until the parent resumes layout. `finishColumns` recursively closes them and advances to the tallest child.
- Canvas drawing uses window coordinates; `Pointer.X/Y` are canvas-relative. Add the canvas origin when drawing at the pointer.
