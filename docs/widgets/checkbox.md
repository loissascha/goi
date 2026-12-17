# Checkbox

[Widgets](README.md) · `Checkbox(id, label string, value *bool, style ...goi.ChoiceStyle) bool`

Set `CheckIcon`, `IndicatorSize`, `IndicatorRadius`, `BorderWidth`, `SelectedColor`, `Gap` and `Padding` to customize the indicator. Use `Background: goi.Solid(goi.Color{})` for a transparent row.

Click, Enter or Space flips the pointed-to value and returns true for that activation. Read the stored boolean for the current state.

```go
ui.Checkbox("grid", "Show grid", &grid)
if grid {
    ui.Label("Grid enabled")
}
```
