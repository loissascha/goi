# Window and Close

[Widgets](README.md) · `Window() goi.Window` · `Close()`

Read window state and issue requests inside the frame. Changes are asynchronous. `Close` closes the current window; a [tray application](../desktop.md#application-lifetime-and-tray-menus) can keep running.

```go
w := ui.Window()
if ui.Button("full", "Toggle fullscreen") {
    w.SetFullscreen(!w.State().Fullscreen)
}
if ui.Button("close", "Close") { ui.Close() }
```

See [window controls](../guide.md#window-controls) for minimize, maximize, restore, title and sizing.
