# Wayland desktop surfaces

[Examples and tests](layer-shell-testing.md) · [Goi WM handoff](goi-wm-handoff.md) · [Performance](performance.md#wayland-desktop-surfaces)

Use `github.com/loissascha/goi/layer` for a desktop panel, notification,
dock or launcher. For a normal application keep using `goi.Run`.
This example reserves a 44-unit strip on a compositor-selected output:

```go
package main

import (
    "log"
    "github.com/loissascha/goi"
    "github.com/loissascha/goi/layer"
)

func main() {
    t := goi.Dark()
    t.Padding, t.Height = 6, 32
    err := layer.Run(layer.Options{
        Namespace: "example-panel", Layer: layer.Top,
        Anchor: layer.AnchorTop | layer.AnchorLeft | layer.AnchorRight,
        Height: 44, ExclusiveZone: 44, Theme: &t,
    }, func(u *goi.UI) {
        if u.Button("close", "Close panel") { u.Close() }
    })
    if err != nil { log.Fatal(err) }
}
```

### Capabilities and errors

Linux desktop builds with the default tags, `goiwayland` or
`goiwayland,goix11` can use layer surfaces with `CGO_ENABLED=0`.
No toolkit or libwayland-client link is required. Native Wayland needs
`wl_compositor`, `wl_shm` and `zwlr_layer_shell_v1`; attached popups
also require `xdg_wm_base`. See the [protocol and license](../internal/backend/wayland/wlr-layer-shell-unstable-v1.xml).
The client negotiates through v4. Compositor support varies even on Linux.

`version, outputs, err := layer.Probe()` opens and closes a connection.
Probe once for optional UI; always handle errors from the real connection.
Use `errors.Is`. `ErrUnsupported` covers an unavailable native display,
other OSes, X11-only builds, SDL3 and `ErrProtocolUnavailable` (no
layer-shell). A connection error also retains its underlying cause.
`ErrUnsupportedFeature` covers version requirements and unsupported
window operations. `ErrOutputUnavailable`, `ErrInvalidOptions` and
`ErrStopped` distinguish missing targets, invalid geometry and stopped
apps. Display read failures wrap `ErrDisconnected`; protocol, rendering
and other I/O errors retain their details. No X11 or regular-window retry.

### Options reference

| Field | Semantics |
|---|---|
| `Layer` | `Background` (zero), `Bottom`, `Top`, `Overlay`, in stacking order. Changing it needs v2. |
| `Namespace` | UTF-8 role name, at most 1024 bytes, no NUL. Use a stable name for compositor rules. |
| `Anchor` | Combine `AnchorTop`, `AnchorBottom`, `AnchorLeft`, `AnchorRight` with `\|`. Zero centers a fixed-size surface. |
| `Width`, `Height` | Logical units, 0–32768. Zero asks the compositor for a dimension and requires both opposing anchors. Give a centered launcher explicit dimensions. Scaled allocations also have safety limits. |
| `Margins` | `layer.Margins{Top:…, Right:…, Bottom:…, Left:…}` on anchored edges. |
| `ExclusiveZone` | Positive reserves space at one edge (optionally with both perpendicular anchors); zero avoids reserved space, −1 ignores it. The compositor decides the final layout. |
| `OutputID`, `Output` | Live registry ID or connector name, mutually exclusive. Neither delegates placement. |
| `Keyboard` | `KeyboardNone` (default), `KeyboardExclusive`, `KeyboardOnDemand` (v4). Only the compositor grants focus. Exclusive mode is not a secure screen lock. |
| `InputRegion` | Up to 512 logical `image.Rectangle`s in the local 0–32768 range. Nil is full; `[]image.Rectangle{}` is empty. `RoundedRegion(rect, radius)` builds scanline bands. |
| `Transparent` | Clear the surface to transparent before drawing. Both renderers present premultiplied alpha. Input is independent of alpha. Draw shadows inside the buffer and exclude them from input. No compositor blur dependency. |
| `Renderer`, `Theme`, `Font` | Software by default, `gles` or `auto`. Nil theme selects built-in system defaults. Pass the result of `theme.Global()` for shared files. Treat font bytes and supplied themes as immutable. |
| `OnKey` | Optional `func(layer.Key) bool` for `Up`, `Down`, `Enter`, `Escape`. True consumes the command before widgets. Ordinary editing uses Goi's XKB and text input paths. |
| `OnClose` | Called on final teardown of an open surface, including compositor closure or parent destruction. Hide releases resources without this notification. |
| `Placement` | Preferred side, alignment and logical offset when creating a popup. |
| `NativeTooltips`, `TooltipPlacement` | Opt into click-through native hover labels and choose their position when opening the parent. |

### Lifetime, rendering and threading

`layer.Run` ends with its surface. For several surfaces configure
`a := layer.NewApp()` and run `a.Run()` once on the main goroutine.
`a.Open(options, draw)` returns a `*layer.Surface` after validation.
It queues creation before or during Run. By default an asynchronous open
or update failure ends Run; set `a.OnError` to handle such failures.
Display or frame failures end the loop and tear down its views.

One display owner dispatches the registry, seat, clipboard, IME, timers
and wake descriptor. Per-surface workers keep EGL thread affinity.
Callbacks are serialized, but may run on different goroutines. Keep them
short. Never wait for another callback or retain a `*goi.UI`. Use
`a.Post(func(){…})` for worker results; it reports false after shutdown.
Batch high-rate producers before posting. Queued actions execute in order.
Only schedule redraws for changed views. `s.RequestRedraw()` coalesces;
`ui.RequestRedrawAt` and `ui.RequestRedrawAfter` handle deadlines.
Reissue needed deadlines while animating and stop requesting at completion.

The backend assigns the layer role directly, commits without a buffer,
acks configure before presentation and tracks two releasable shm views
per surface. It only submits frames when configured, a buffer is available
and the last frame callback has completed. After unchanged follow-up
frames the loop blocks. Idle views stay asleep during peer updates.
Each surface has independent targets, text cache, focus and damage history.

`s.Update(options)` replaces the layer properties, including the input
region, while retaining the current theme and rendering options. Keep an
options copy. Output/namespace changes recreate the native role. Use
`s.SetInputRegion` for layer or popup regions and `s.SetTheme` for live
theme changes. `s.Hide`/`s.Show` destroy and rebuild native and widget
resources; store durable values in the application. Renderer, transparency,
callbacks and font stay fixed. `s.Close` is final. `ui.Close()` closes
the current surface. `a.Quit()` stops the shell even with zero surfaces.

### Outputs and popups

`a.OnOutputs` receives complete sorted snapshots at startup and when
metadata changes. Compare `Output.ID` within the running connection.
Connector `Name` may be missing or reused. `Description`, `Make`, `Model`,
`WidthMM`, `HeightMM`, current `PixelWidth`, `PixelHeight`, `RefreshMilliHz`,
integer `Scale` and `Transform` (wl_output enum) depend on the server.
`X`, `Y`, `Width`, `Height` are logical xdg-output geometry. Missing
metadata can be zero. The client binds wl_output v2–4 and optional
xdg-output v1–3. Output removal closes explicitly targeted views. Use
`ui.Scale()` for the actual drawing scale. On compositors offering
`wp_fractional_scale_manager_v1` and `wp_viewporter`, a surface can
report 1.25× even when the output advertises an integer scale of 2.
Goi maps the rounded buffer back to the logical size. Keep input,
margins, anchor rectangles and exclusive zones in logical units.
Multiple input seats remain outside this implementation.

`parent.Popup(anchor, grab, options, draw)` creates a separate xdg_popup
with explicit dimensions, inherited keyboard policy and a surface-local
logical anchor rectangle. Call from a user gesture for grabs. Goi uses
the seat serial, layer `get_popup` or a nested xdg parent, slide/flip
constraints and reactive positioning on xdg-shell v3+. A parent supports
one direct popup at a time; close descendants first or close the parent.
Escape closes the popup unless consumed. A grabbed popup can receive
`popup_done` on outside interaction. Focus return depends on compositor
policy. A pointer-only parent cannot guarantee keyboard dismissal. Use
an independent layer for long-lived or separately focused content.
No arbitrary global positioning. See the [popover example](../examples/layer-popover/main.go).

### Dock tooltips and popup placement

```go
// Before opening the dock:
o.NativeTooltips = true
o.TooltipPlacement = layer.Placement{Side: layer.Above, Offset: image.Pt(0, -12)}

// Inside the frame, immediately after declaring the icon button:
col.Describe(id, goi.Accessible{Name: name})
col.Tooltip(id, name, goi.TooltipOptions{Delay: 2 * time.Second})
```

`UI.Tooltip` waits for a stationary pointer (450 ms by default) and
schedules the necessary wakeup. The [dock](../examples/internal/layerdemo/dock.go)
uses 650 ms. With `NativeTooltips`, a single-line label can extend beyond
the dock. It has no grab and an empty input region. Moving away, pressing
the control or replacing the tooltip with an explicit popup dismisses it.
Wrapping, multiline text, sizes over 1024×512, unsupported popup creation
and a missing configure after 500 ms use the inline path. An actual display
disconnect or protocol error still ends the connection. Ordinary windows
keep inline tooltips. A custom host can install `SetTooltipPresenter` each
frame, return false for inline drawing and dismiss on empty text.

For `Surface.Popup` use `Options.Placement`, for example
`layer.Placement{Side: layer.Right, Align: layer.Start, Offset: image.Pt(6, 0)}`.
Choose `Above`/`Below` to align the left (`Start`), center (`Center`)
or right (`End`) edges; `Left`/`Right` align top, center or bottom.
Positive offsets move right and down. The compositor may slide on either
axis or flip across the anchor to fit the output.

### Motion and elevation

Keep a `goi.Animation` per animated property next to application state.
The zero value starts at zero; `Reset(value)` sets an initial value.
Pass the desired target every frame. Changing direction continues from
the current value, and redraw requests stop at the destination.

```go
progress := u.Animate(&reveal, target, 160*time.Millisecond, goi.EaseInOut)
u.Space(8 * (1 - progress))
u.Panel(goi.PanelStyle{Radius: 12, Padding: 10, Shadow: u.Theme.Elevation(2)}, draw)
```

`EaseOut` is the default; `Linear` gives a constant rate. Zero duration
and `AccessibilityOptions.ReducedMotion` jump to the target. `UI.Hovered`
checks a declared widget. `Theme.Elevation(0)` disables shadows; levels
1–5 increase blur distance and offset. `UI.DrawShadow` accepts a custom
`goi.Shadow` with color, offset, blur and spread. It uses a soft geometry
gradient. Draw the fill afterwards. Leave space for the shadow within
the clip and keep that space outside the input region when appropriate.
See the [integrated shell](../examples/layer-showcase/main.go) for popup
transitions, a calendar, mock settings and an animated notification.

## Milestone

Scope: native Wayland roles, ordinary Goi widgets, no shell policy. Keep
`goi.Run`, `App`, `WindowGroup` and the normal Linux fallback unchanged.
Use one display and seat, route events by surface, and serialize callbacks.
Keep each renderer on its own worker for EGL thread affinity. The display
owner waits during presentation; workers never concurrently touch the wire.

- [x] Registry, version negotiation, output snapshots and hotplug (`TestOutputSnapshot`, `TestLayerInputAndRemoval`, Sway headless 2→3→1 outputs and 1×→2×)
- [x] Layer roles, independent frame gates, scheduling and teardown (`TestLiveLayers`, two outputs on Goi WM and KWin)
- [x] Optional public API, unsupported builds and runtime changes (`TestNoFallback`, `TestLayerConfigureAndUpdate`)
- [x] Transparent rendering (`TestLayerAlpha`, `TestVideoUnderlayDamage`), runtime regions, keyboard routing (`TestGrabbedPopupRouting`) and KWin/Sway native popups
- [x] Linux global theme observation (`TestWatchGlobal`); see [style](style.md)
- [x] `WidgetBounds`, `Badge` (`TestBadgeBounds`), existing widget and application icon review
- [x] [Examples and isolation tests](layer-shell-testing.md), [performance](performance.md#wayland-desktop-surfaces) and [handoff](goi-wm-handoff.md)
- [x] Human verification of the original five examples on nested Goi WM and Sway
- [x] Native hover labels, popup placement, animated shell showcase, elevation and fractional scaling (`TestTooltipPresenter`, `TestPopupPlacement`, `TestAnimationRetarget`, `TestPanelElevation`, `TestFractionalWindows`)
- [ ] Human review of the animated showcase and native hover labels
- [ ] Physical mixed-DPI hardware, GPU and long-session verification

## Widget choices

Use `IconButton` with an empty label, `ButtonStyle.IconSize`, `Describe`
and `Tooltip`. `PrimaryButton` and `GhostButton` distinguish the selected
item. `Badge(id, "3")` and `Badge(id, "")` add counts and dots without
another input target. Call `WidgetBounds` immediately after a button for
its visible anchor. Use `Columns`, `Panel`, `Toggle`, `Slider`, `Focus`,
`TextField` and [collections](widgets/collections.md) for compact layouts,
search, scrolling grids and drag-to-reorder.

Reuse [icons](widgets/icons.md): `icons.System().Application(id, size)` or
`Set.Resolve(icons.Request{App:id, Size:24, Scale:scale})`. Resolve outside
draw, reuse the set across outputs, and reload on theme changes. The
existing freedesktop resolver handles search paths, inheritance, PNG/SVG,
fallbacks and positive/negative caching. Keep requested sizes bounded.
