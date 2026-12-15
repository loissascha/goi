# ListView

[Widgets](README.md) · `ListView(id string, labels []string, selected *int, height float32) bool`

Use `-1` for no selection. Click a row or use Up/Down, Home or End. The view scrolls to reveal keyboard selection and returns true when the index changes. Invalid indices reset to `-1`.

```go
names := []string{"North", "South", "West"}
ui.ListView("places", names, &place, 120)
if place >= 0 { ui.Label(names[place]) }
```
