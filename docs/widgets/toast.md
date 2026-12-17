# Toast

[Widgets](README.md) · `Toast(message string, duration time.Duration, options ...goi.ToastOptions)`

`ToastOptions` supports `Icon`, `Background`, `Text`, `Radius`, `Padding` and six positions, from `goi.ToastTopLeft` to `goi.ToastBottomRight`. The default is `goi.ToastBottomCenter`.

Show a temporary, single-line message at the bottom of the window. Call **once when the event occurs**. Calling it every frame restarts the timer. The message draws above page content, takes no layout space and does not capture input.

```go
if ui.Button("reset", "Reset zoom") {
    zoom = 1
    ui.Toast("Zoom reset", 2*time.Second)
}
```

A new toast replaces the current one. Nonpositive durations default to three seconds. Call `ui.Toast("", 0)` to dismiss immediately. Use [Dialog](dialog.md) when a response is required.
