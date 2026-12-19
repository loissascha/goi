# NumberField

## Numeric dragging

```go
ui.NumberField("voices", &voices, 1, 64, goi.NumberFieldOptions{DragSpeed: 0.25})
ui.FloatField("delay", &delay, 0, 10, goi.FloatFieldOptions{DragSpeed: 0.01})
```

Positive `DragSpeed` adds a grip on the left when the field has at least 96 logical units. Drag right to increase, left to decrease. The speed is in value units per logical pixel; integer fields accumulate fractional changes and round the total. Hold Shift for one-tenth speed. The text area retains normal selection, typing and stepping. `Step` controls keyboard and button increments independently.

Reserve `id+"/drag"`. Read `ui.State(id)` for the [edit lifecycle](float-field.md#edit-lifecycle). Release commits once and Escape or capture cancellation restores the pre-drag value.

## Typing and stepping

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
