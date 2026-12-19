# Checkbox

## Mixed values

`MixedCheckbox(id, label, value, mixed, style...)` shows a dash when a selection contains both true and false. Activation resolves mixed to true, even when the representative value is already true. Otherwise it acts like `Checkbox`. Recompute `mixed` from the selection each frame.

```go
if len(layers) > 0 {
    visible, mixed := layers[0].Visible, false
    for _, layer := range layers[1:] {
        mixed = mixed || layer.Visible != visible
    }
    if ui.MixedCheckbox("visible", "Visible", &visible, mixed) {
        for i := range layers { layers[i].Visible = visible }
    }
}
```

See [grouped properties](workspace.md#grouped-properties) and the [notebook inspector](../../examples/workspace/main.go).

## Boolean values

[Widgets](README.md) · `Checkbox(id, label string, value *bool, style ...goi.ChoiceStyle) bool`

Set `CheckIcon`, `IndicatorSize`, `IndicatorRadius`, `BorderWidth`, `SelectedColor`, `Gap` and `Padding` to customize the indicator. Use `Background: goi.Solid(goi.Color{})` for a transparent row.

Click, Enter or Space flips the pointed-to value and returns true for that activation. Read the stored boolean for the current state.

```go
ui.Checkbox("grid", "Show grid", &grid)
if grid {
    ui.Label("Grid enabled")
}
```
