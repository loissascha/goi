# Desktop surfaces milestone

Scope: native Wayland roles, ordinary Goi widgets, no shell policy. Keep
`goi.Run`, `App`, `WindowGroup` and the normal Linux fallback unchanged.
Use one display and seat, route events by surface, and serialize callbacks.
Keep each renderer on its own worker for EGL thread affinity. The display
owner waits during presentation; workers never concurrently touch the wire.

- [x] Registry, version negotiation, output snapshots and simulated hotplug (`TestOutputSnapshot`, `TestLayerInputAndRemoval`)
- [x] Layer roles, independent frame gates, scheduling and teardown (`TestLiveLayers`, two outputs on Goi WM and KWin)
- [x] Optional public API, unsupported builds and runtime changes (`TestNoFallback`, `TestLayerConfigureAndUpdate`)
- [x] Transparent rendering (`TestLayerAlpha`, `TestVideoUnderlayDamage`), regions, simulated keyboard routing and KWin native popups
- [x] Linux global theme observation (`TestWatchGlobal`); see [style](style.md)
- [ ] Widget and application icon review
- [ ] Examples, isolation tests, performance and integration handoff
- [ ] Human verification on nested desktops and mixed-DPI hardware
