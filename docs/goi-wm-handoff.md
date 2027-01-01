# Goi WM shell integration

Keep the shell a separate executable. The compositor owns placement,
focus policy, workspace state and IPC. The shell owns the model and
callbacks. Import `github.com/loissascha/goi`, its `layer`, `theme`
and optional `icons` packages. [API](layer-shell.md) · [Tests](layer-shell-testing.md).

1. **Start.** Use `a := layer.NewApp()` and call `a.Run()` once on
   main. Connect to the compositor via its `WAYLAND_DISPLAY` and
   `XDG_RUNTIME_DIR`. `layer.Probe()` reports negotiated version and a
   diagnostic snapshot. Handle `errors.Is(err, layer.ErrUnsupported)`
   explicitly. Decide whether to retain Waybar in the supervisor. Never
   launch two sets of reserving panels for one output.
2. **Enumerate.** Set `a.OnOutputs` before Run. Maintain a map keyed by
   live output ID. Update the metadata on every snapshot, request redraw
   for changed outputs and delete entries on close. See
   [multimonitor](../examples/layer-multimonitor/main.go).
3. **Panels.** For each output call `a.Open` with `OutputID: output.ID`,
   `Layer: layer.Top`, `Anchor: layer.AnchorTop | layer.AnchorLeft |
   layer.AnchorRight`, `Height: 40`, `ExclusiveZone: 40` and default
   keyboard mode. Use the [clock and buttons](../examples/layer-panel/main.go).
   Keep workspace actions and IPC outside Goi.
4. **Docks.** Use the same `a.Open` with a separate callback and
   `AnchorBottom`, fixed width/height and `Transparent: true`. Reuse the
   [dock](../examples/internal/layerdemo/dock.go) rounding and input region.
   Set `NativeTooltips: true` and `TooltipPlacement: layer.Placement{Side: layer.Above}`
   on the dock and call `col.Tooltip(id, appName)` after each icon.
   Resolve application icons on a worker and share immutable results.
5. **Launcher.** Adapt [launcher](../examples/internal/layerdemo/launcher.go) to
   `a.Open`. Use `Overlay`, fixed dimensions and `KeyboardExclusive`;
   request `u.Focus("search")` once per open. Reset first-frame state
   when showing again. Handle navigation in `OnKey` and consume Enter or
   Escape. Close the launcher alone, leaving other surfaces active.
6. **Settings.** Set the originating panel to `KeyboardOnDemand` for
   keyboard interaction. Read `WidgetBounds` after the button, then call
   `panel.Popup(anchor, true, …)` in response to that gesture. Clear
   the child handle in its `OnClose`. See [popover](../examples/layer-popover/main.go).
   Current Goi WM supports layer focus and attached popups. Compare with
   Sway or KWin independently. Use a separate layer for independent lifetime.
7. **Worker updates.** Read network, audio or WM events off the frame
   thread. Publish a snapshot, for example
   `a.Post(func(){ model.Volume = next; panel.RequestRedraw() })`.
   Coalesce streams before posting. Keep shared writes in callbacks.
8. **Appearance and monitor changes.** Load `theme.Global()` at startup.
   Use one `theme.WatchGlobal` for the process. In `a.Post`, apply a
   successful snapshot via `SetTheme` to all current surfaces and store
   it for future opens. Handle nil as system default. Use `OnOutputs`
   for topology and scale; an output name is not a hardware identity.
9. **Stop.** Cancel worker contexts and stop watchers. Call `a.Quit()`,
   wait for `Run` to return, then join workers. Close temporary views
   with `s.Close()` or `u.Close()`. Release external handles in `OnClose`.
   Native resources are owned and released by Goi.
10. **Consume from another module.** During local development use an
    untracked Go workspace, replacing the paths below. Keep the two
    repositories' module files independent.

```sh
work=$(mktemp -d)
(cd "$work" && go work init /absolute/path/goi /absolute/path/goi-wm)
cd /absolute/path/goi-wm
GOWORK="$work/go.work" go test ./cmd/goi-shell
GOWORK="$work/go.work" go build -o "$work/goi-shell" ./cmd/goi-shell
```

For a versioned downstream change use `go get github.com/loissascha/goi@COMMIT`
with the intended pushed revision and review `go.mod`/`go.sum`. No release
tag is required. This milestone leaves the Goi WM repository untouched.
