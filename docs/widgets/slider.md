# Slider

[Widgets](README.md) · `Slider(id string, value *float32, low, high float32, options ...goi.SliderOptions) bool`

Use `high > low`. Drag along the track or press Left/Right for one percent of the range by default. Returns true when the value changes, including clamping. `Step` snaps drags and sets the arrow increment. Home/End reach the endpoints. `ShowTicks` draws spaced ticks, `ShowValue` displays the number, and `Format` customizes its text. `Style` controls track paints and thumb dimensions.

```go
ui.Slider("level", &level, 0, 100)
ui.Progress(level / 100)
```

Use the [edit lifecycle](float-field.md#edit-lifecycle) to group one drag into one undo step. For tighter control near zero, map seconds to `log1p` space and convert back only when the slider changes:

```go
x := float32(math.Log1p(float64(seconds)))
if ui.Slider("delay", &x, 0, float32(math.Log1p(120)), goi.SliderOptions{
    Step: 0.01, ShowValue: true,
    Format: func(v float32) string { return fmt.Sprintf("%.2f s", math.Expm1(float64(v))) },
}) {
    seconds = min(120, float32(math.Expm1(float64(x))))
}
```

Home reaches zero. Arrow steps are in mapped units, so the change in seconds grows with the value. Pair with a `FloatField` in seconds for exact entry. See the [envelope example](../../examples/envelope/main.go), including right-click reset.
