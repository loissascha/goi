# Button

[Widgets](README.md) · `Button(id, label string) bool`

Returns true on a click released inside the control, Enter or Space. Keep the ID constant when changing the label.

```go
if ui.Button("exit", "Close window") {
    ui.Close()
}
ui.Tooltip("exit", "Close this window")
```
