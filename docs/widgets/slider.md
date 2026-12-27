# Slider

[Widgets](README.md) · `Slider(id string, value *float32, low, high float32, options ...goi.SliderOptions) bool`

Use `high > low`. Drag along the track or press Left/Right for one percent of the range by default. Returns true when the value changes, including clamping. `Step` snaps drags and sets the arrow increment. Home/End reach the endpoints. `ShowTicks` draws spaced ticks, `ShowValue` displays the number, and `Format` customizes its text. `Style` controls track paints and thumb dimensions.

```go
ui.Slider("level", &level, 0, 100)
ui.Progress(level / 100)
```

## D-pad navigation

Directions move focus past a slider without changing its value. Select starts an adjustment and highlights the active thumb. Use Left/Right on horizontal sliders or Up/Down on vertical sliders. Changes apply immediately. Select again keeps the current value; Back restores the starting value. Either returns to navigation with the slider focused. Keyboard arrows and pointer dragging still adjust directly.

On `RangeSlider`, choose a handle while adjusting: Up selects the upper value and Down the lower value on a horizontal track. On a vertical track use Right for the upper value and Left for the lower. Back restores both values.

`ui.State(id)` reports `EditStarted` on entry, `EditCommitted` on confirmation and `EditCanceled` on Back. Repeated direction presses form a single edit.

## Precision, scale and orientation

```go
zero := float32(0)
ui.Slider("pan", &pan, -1, 1, goi.SliderOptions{
    Bipolar: true, DefaultValue: &zero, SnapPoints: []float32{0}, Editable: true,
})
ui.Slider("hz", &hz, 20, 20000, goi.SliderOptions{
    Scale: goi.SliderLogarithmic, Editable: true,
})
ui.Slider("gain", &gain, -60, 6, goi.SliderOptions{
    Vertical: true, Height: 220, ShowValue: true, DefaultValue: &zero,
})
```

- `Vertical` places the maximum at the top. `Height` defaults to 160 logical units. Thumb width is measured along the track; thumb height spans the track.
- `Bipolar` fills between zero and the value. On a symmetric linear range, zero is centered.
- `SliderLinear` is the default. `SliderLogarithmic` requires `low > 0` and gives equal distances to equal ratios. `SliderQuadratic` squares the normalized position, giving more precision at the low end and supporting zero. Without `Step`, arrows move by 1% of track length. An explicit `Step` uses value units.
- Hold Shift while dragging for one-tenth speed. Shift also reduces the default keyboard increment. `SnapPoints` attract drags within six logical pixels. `ShowTicks` marks them. Shift bypasses point snapping for continuous sliders. Set `DefaultValue` to enable double-click reset.
- `Editable` replaces `ShowValue` with a [FloatField](float-field.md) beside the track or below it in vertical or narrow layouts. `Format` applies when unfocused. Exact input respects bounds and can fall between ticks. Reserve `id+"/value"` and `id+"/upper"`.

## RangeSlider

```go
ui.RangeSlider("loop", &start, &end, 0, 120, goi.SliderOptions{
    Step: 0.5, Editable: true, SnapPoints: []float32{30, 60, 90},
})
```

Supply distinct variables. The lower handle cannot pass the upper one. A press picks the nearer handle. Use Space to switch handles, arrows to adjust, and Home/End to move to the allowed extremes. Double-click reset applies to the active handle. The fill spans the two values. Escape during a drag restores both values.

Use the [edit lifecycle](float-field.md#edit-lifecycle) on the slider's own ID to group one drag or typed draft into one undo step. See the [inspector](../../examples/inspector/main.go) for both slider types.

## Application-defined mapping

For a custom curve, map seconds to `log1p` space and convert back only when the slider changes:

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
