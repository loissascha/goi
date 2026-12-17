# Slider

[Widgets](README.md) · `Slider(id string, value *float32, low, high float32, options ...goi.SliderOptions) bool`

Use `high > low`. Drag along the track or press Left/Right for one percent of the range by default. Returns true when the value changes, including clamping. `Step` snaps drags and sets the arrow increment. Home/End reach the endpoints. `ShowTicks` draws spaced ticks, `ShowValue` displays the number, and `Format` customizes its text. `Style` controls track paints and thumb dimensions.

```go
ui.Slider("level", &level, 0, 100)
ui.Progress(level / 100)
```
