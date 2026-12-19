# Select

For autocomplete, free text or several checked items, see [ComboBox and MultiSelect](combo-box.md).

[Widgets](README.md) · `Select(id, placeholder string, labels []string, selected *int, open *bool, options ...goi.SelectOptions) bool`

Initialize `selected` to `-1` for the placeholder and `open` to false. The list expands inline. Selecting an option closes it, returns true and restores focus to the header. IDs below `id+"/option/"` belong to the picker.

```go
colors := []string{"Mint", "Apricot", "Iris"}
if ui.Select("color", "Choose a color", colors, &selected, &open, goi.SelectOptions{
    Mode: goi.SelectPopup, Searchable: true, MaxVisibleItems: 6,
}) && selected >= 0 {
    ui.Label(colors[selected])
}
```

`SelectPopup` overlays the page instead of expanding it. Type to filter when `Searchable` is enabled (this implies popup mode). Use Up/Down, Enter and Escape. `Disabled` takes an index predicate. `Clearable` adds a clear action returning the index to `-1`. `Style` combines `Button`, inline `Choice` and popup `Menu` styles.
