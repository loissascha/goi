# Desktop surfaces milestone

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
- [ ] Examples, isolation tests, performance and integration handoff
- [ ] Human verification on nested desktops and mixed-DPI hardware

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
