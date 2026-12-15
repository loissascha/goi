# Disclosure

[Widgets](README.md) · `Disclosure(id, label string, open *bool) bool`

Returns the current expanded state on every frame. Declare the section inside the condition. State stored outside the frame survives collapse.

```go
if ui.Disclosure("advanced", "Advanced", &expanded) {
    ui.Checkbox("grid", "Show grid", &grid)
}
```
