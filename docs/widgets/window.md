# Window and Close

[Widgets](README.md) · `Window() goi.Window` · `Close()`

Read window state and issue requests inside the frame. Changes are asynchronous. `Close` closes the current window; a [tray application](../tray.md) can keep running.

```go
w := ui.Window()
if ui.Button("full", "Toggle fullscreen") {
    w.SetFullscreen(!w.State().Fullscreen)
}
if ui.Button("close", "Close") { ui.Close() }
```

See [window controls](../windows.md) for minimize, maximize, restore, title and sizing. For idle windows, see [Options.OnDemand and worker wakeups](../editor.md#on-demand-rendering).

### Protect unsaved changes

`Options.OnCloseRequest` runs on the window thread before closing. Return `false` to keep drawing. Use a flag to open one prompt and handle it in the frame:

```go
opts.OnCloseRequest = func() bool {
    confirm = dirty
    return !dirty
}
// Inside the frame:
ui.Modal("close", &confirm, goi.ModalOptions{KeepOnEscape: true}, func(m *goi.UI) {
    if m.Button("save", "Save") && saveSucceeded() { m.ConfirmClose() }
    if m.Button("discard", "Discard") { m.ConfirmClose() }
    if m.Button("cancel", "Cancel") { confirm = false; m.CancelClose() }
})
```

For asynchronous saves, call `ConfirmClose` only after a successful result. It bypasses the callback and completes a deferred application quit, including for tray apps. `CancelClose` forgets that quit. A veto cancels a queued replacement window; request it again if needed. Keep `Options.OnClose` for renderer cleanup.

`ui.Close()`, `App.CloseWindow()` and `App.Quit()` request permission while a window is active. Native window requests can be vetoed on Goi's desktop backends and SDL3. GoGPU's native close notification arrives during teardown, too late to veto. Forced termination can bypass application callbacks.
