# Table

[Widgets](README.md) · `Table(id string, headers []string, rows [][]string, selected *int, height float32) bool`

Supply at least one header. Columns have equal widths; missing cells are blank and extras are ignored. Height includes the fixed header. Selection, scrolling and change reporting match [ListView](list-view.md).

```go
rows := [][]string{{"Pier", "95%"}, {"Summit", "87%"}}
ui.Table("levels", []string{"Station", "Level"}, rows, &station, 160)
```

Two views can share an index when their records have the same order. See [Data](../../examples/showcase/data.go).
