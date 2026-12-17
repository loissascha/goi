# Tooltip

[Widgets](README.md) · `Tooltip(id, text string, options ...goi.TooltipOptions)`

Use `MaxWidth` to wrap text, `Delay` to set the hover duration (negative for immediate), and `Background`, `Text`, `Padding` and `Radius` to customize the bubble.

Call after the target, using its ID. Help appears after about 450 ms of stationary hover, above the page, without adding layout space or a focus stop.

```go
ui.Label("Volume")
ui.Slider("volume", &volume, 0, 100)
ui.Tooltip("volume", "Use Left and Right for small adjustments")
```
