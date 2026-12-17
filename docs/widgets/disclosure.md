# Disclosure

[Widgets](README.md) · `Disclosure(id, label string, open *bool, options ...goi.DisclosureOptions) bool`

Set `ExpandedIcon` and `CollapsedIcon` to replace the text markers. `Style` accepts a `ButtonStyle`.

Returns the current expanded state on every frame. Declare the section inside the condition. State stored outside the frame survives collapse.

```go
if ui.Disclosure("advanced", "Advanced", &expanded) {
    ui.Checkbox("grid", "Show grid", &grid)
}
```
