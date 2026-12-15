# Tooltip

[Widgets](README.md) · `Tooltip(id, text string)`

Call after the target, using its ID. Single-line help appears after about 450 ms of stationary hover, above the page, without adding layout space or a focus stop.

```go
ui.Label("Volume")
ui.Slider("volume", &volume, 0, 100)
ui.Tooltip("volume", "Use Left and Right for small adjustments")
```
