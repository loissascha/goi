# GroupBox

[Widgets](README.md) · `GroupBox(title string, layout func(*goi.UI))`

Group related controls under an accent heading with a padded border. Height follows the contents, including nested columns. Use `body` only inside the callback. It inherits the theme and shares IDs with the rest of the window.

```go
ui.GroupBox("Playback", func(body *goi.UI) {
    body.Toggle("monitor", "Monitor signal", &monitor)
    body.Label("Gain (%)")
    body.NumberField("gain", &gain, 0, 100)
})
```

For collapsible sections, use [Disclosure](disclosure.md).
