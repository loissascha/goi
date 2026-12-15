# Toggle

[Widgets](README.md) · `Toggle(id, label string, value *bool) bool`

Show an on/off switch. Click the row or use Space or Enter. Like [Checkbox](checkbox.md), it updates the stored boolean and returns true on activation.

```go
ui.Toggle("monitor", "Monitor signal", &monitor)
if monitor { ui.Label("Listening") }
```
