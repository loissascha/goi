# DataGrid

[Widgets](README.md) · [File details](../../examples/files/details.go) · [Editable schedule](../../examples/forms/main.go)

Keep the columns and [selection](collections.md) across frames. Provide rows in display order. Each row and column needs a unique, stable, nonempty ID. A row's `Label` supports keyboard search. `Text` supplies display, editing and clipboard values, including for custom cells.

```go
var selected goi.Selection
var columns = []goi.GridColumn{
    {ID: "name", Title: "Name", Width: 220, Sortable: true, Editable: true},
    {ID: "owner", Title: "Owner", Width: 160},
}
var rows = []goi.CollectionItem{
    {ID: "a", Label: "Review", Subtitle: "Avery"},
    {ID: "b", Label: "Estimate", Subtitle: "Jordan"},
}
var by string
var desc bool

func frame(ui *goi.UI) {
    source := goi.GridSource{
        Count: len(rows),
        Row: func(i int) goi.CollectionItem { return rows[i] },
        Text: func(i int, col string) string {
            if col == "owner" { return rows[i].Subtitle }
            return rows[i].Label
        },
    }
    r := ui.DataGrid("tasks", columns, source, &selected, 260,
        goi.GridOptions{Multi: true, Frozen: 1, SortBy: by, Descending: desc})
    if e := r.Edit; e != nil && e.Text != "" {
        for i := range rows {
            if rows[i].ID == e.RowID { rows[i].Label = e.Text }
        }
    }
    if r.SortBy != "" { by, desc = r.SortBy, r.Descending }
    if by == "name" && (r.SortBy != "" || r.Edit != nil) {
        slices.SortStableFunc(rows, func(a, b goi.CollectionItem) int {
            if desc { a, b = b, a }
            return strings.Compare(a.Label, b.Label)
        })
    }
}
```

- Click a sortable header to request a sort. Drag a header to reorder or its right edge to resize. Both update the column slice directly. Set `MinWidth` and `Hidden` per column. `Frozen` pins leading visible columns while they fit.
- Double-click an editable cell. Enter or focus loss proposes a `GridEdit`; Escape cancels. Scrolling the editor entirely out of view discards its draft. Apply validation, undo and persistence in the application.
- `Layout` receives a clipped UI scoped by grid, row and column. Use `GridCell.Row` to index the **displayed** rows, or `Item.ID` to find the original record. Set `GridOptions.Style.RowHeight` to fit custom controls.
- Shift selects a range; Ctrl/Cmd toggles rows. Ctrl/Cmd+C copies visible columns in display order. `GridCopyText` produces the same tab-separated text, replacing embedded tabs and line breaks with spaces. `Copied` reports success from the window clipboard callback.
- Set `GridOptions.DisableTextCopy` when your application handles Copy. This skips row formatting and clipboard writes; inline editors retain normal text copying.
- `MiddleClicked` reports the stable row ID without selecting it. `TableStyle.FocusIndicator` and `TableStyle.KeyboardFocus` control the outer marks independently of the cursor border and selection stripe. See [collection interaction](collections.md#selection-and-activation).
- Ordinary drawing requests visible rows and cells. For large sources supply `Index(id) int` for fast lookup, returning `-1` for missing IDs. Keep this index in sync with filtering and sorting. Sparse drag groups use it to collect enabled rows in display order. Dense or unindexed groups, search and select-all can scan the source. See [scrolling measurements](../performance.md#collections-and-caches). Keep callbacks fast and avoid blocking I/O during layout. The file example loads metadata synchronously once per directory on opening Details.
