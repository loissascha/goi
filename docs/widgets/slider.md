# Slider

[Widgets](README.md) · `Slider(id string, value *float32, low, high float32) bool`

Use `high > low`. Drag along the track or press Left/Right for one percent of the range. Returns true when the value changes, including clamping.

```go
ui.Slider("level", &level, 0, 100)
ui.Progress(level / 100)
```
