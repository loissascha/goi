# Radio

[Widgets](README.md) · `Radio(id, label string, selected bool, style ...goi.ChoiceStyle) bool`

Shares [Checkbox](checkbox.md) styling with a circular indicator by default.

Pass the current selection as a condition. Radio reports activation, including on an already selected option. Assign one shared value to make choices exclusive.

```go
if ui.Radio("bars", "Bars", mode == 0) { mode = 0 }
if ui.Radio("dots", "Dots", mode == 1) { mode = 1 }
```
