# ListView

For stable item IDs, multiple selection, thumbnails, custom rows or drag-and-drop, see [ListCollection and GridView](collections.md).

[Widgets](README.md) · `ListView(id string, labels []string, selected *int, height float32, style ...goi.ListStyle) bool`

Use `-1` for no selection. Click a row or use Up/Down, Home or End. The view scrolls to reveal keyboard selection and returns true when the index changes. Invalid indices reset to `-1`.

Pass `goi.AutoHeight` as the height of `ListView` or `ListItems` to fit all rows and let the [parent scroll the page](collections.md#scroll-several-collections-together).

```go
names := []string{"North", "South", "West"}
ui.ListView("places", names, &place, 120)
if place >= 0 { ui.Label(names[place]) }
```

`ListStyle` includes alternating, hover and selection paints, selection text and stripe, separators, alignment, padding and row height. For icons, subtitles and disabled rows, use `ListItems` with the same index model:

```go
ui.ListItems("files", []goi.ListItem{
    {Label: "Local", Subtitle: "24 files", Icon: folder},
    {Label: "Remote", Subtitle: "Offline", Disabled: true},
}, &file, 160, goi.ListStyle{RowHeight: 52})
```
