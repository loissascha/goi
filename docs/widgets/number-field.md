# NumberField

[Widgets](README.md) · `NumberField(id string, value *int, low, high int, options ...goi.NumberFieldOptions) bool`

For example, `goi.NumberFieldOptions{Step: 5, Suffix: "%", HideButtons: true}` keeps keyboard stepping. `Prefix` and `Suffix` are display-only; `Style` takes a `TextFieldStyle`.

Goi automatically hides both buttons to leave room for three digits (four for wider ranges), the prefix, suffix and editing padding. This threshold stays fixed as you type. Up/Down still work.

Edit a signed integer with inclusive bounds (`low <= high`). Use the −/+ buttons or Up/Down to step by one. Returns true on a value change, including clamping.

```go
ui.Label("Gain (%)")
ui.NumberField("gain", &gain, 0, 100)
ui.Progress(float32(gain) / 100)
```

During editing an empty string or a minus sign leaves the last value intact. Out-of-range drafts update the value to the nearest bound. Enter or leaving commits a valid draft. Escape or finishing an incomplete draft restores the starting value. Reserve `id+"/less"` and `id+"/more"` for its buttons. For fractional values use [FloatField](float-field.md) or [Slider](slider.md).
