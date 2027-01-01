# Desktop surfaces milestone

Scope: native Wayland roles, ordinary Goi widgets, no shell policy. Keep
`goi.Run`, `App`, `WindowGroup` and the normal Linux fallback unchanged.
Use one display and seat, route events by surface, and serialize callbacks.
Keep each renderer on its own worker for EGL thread affinity. The display
owner waits during presentation; workers never concurrently touch the wire.

- [ ] Registry, version negotiation, output snapshots and hotplug
- [ ] Layer roles, independent frame gates, scheduling and teardown
- [ ] Optional public API, unsupported builds and runtime changes
- [ ] Transparent rendering, regions, keyboard and native popups
- [ ] Global theme observation and widget review
- [ ] Examples, isolation tests, performance and integration handoff
- [ ] Human verification on nested desktops and mixed-DPI hardware
