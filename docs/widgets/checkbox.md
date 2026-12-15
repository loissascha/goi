# Checkbox

[Widgets](README.md) · `Checkbox(id, label string, value *bool) bool`

Click, Enter or Space flips the pointed-to value and returns true for that activation. Read the stored boolean for the current state.

```go
ui.Checkbox("grid", "Show grid", &grid)
if grid {
    ui.Label("Grid enabled")
}
```
