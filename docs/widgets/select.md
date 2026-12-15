# Select

[Widgets](README.md) · `Select(id, placeholder string, labels []string, selected *int, open *bool) bool`

Initialize `selected` to `-1` for the placeholder and `open` to false. The list expands inline. Selecting an option closes it, returns true and restores focus to the header. IDs below `id+"/option/"` belong to the picker.

```go
colors := []string{"Mint", "Apricot", "Iris"}
if ui.Select("color", "Choose a color", colors, &selected, &open) {
    ui.Label(colors[selected])
}
```
