# Table

For sorting, editing and resizable columns, see [DataGrid](data-grid.md).

[Widgets](README.md) · `Table(id string, columns []goi.TableColumn, rows [][]string, selected *int, height float32, style ...goi.TableStyle) bool`

Supply at least one column. Missing cells are blank and extras are ignored. Height includes the fixed header. Selection, scrolling and change reporting match [ListView](list-view.md).

```go
rows := [][]string{{"Pier", "95%"}, {"Summit", "87%"}}
ui.Table("levels", goi.TableColumns("Station", "Level"), rows, &station, 160)
```

**Migrating from string headers:** replace an existing `headers []string` argument with `goi.TableColumns(headers...)` for equal widths and left-aligned text.

## Column widths and alignment

```go
columns := []goi.TableColumn{
    {Title: "Station", Width: goi.Flex(1)},
    {Title: "Level", Width: goi.Fixed(90), Align: goi.AlignRight, HeaderAlign: goi.AlignCenter},
}
ui.Table("levels", columns, rows, &station, 160)
```

The table reserves space only when the scrollbar is visible. As in [Split](split.md), fixed widths come first and flexible columns share the remaining space by weight. An omitted width is `Flex(1)`. If fixed columns alone exceed the available width, they shrink proportionally and flexible columns collapse. Width includes cell padding. Text clips at the padded bounds.

`Align` accepts `AlignLeft` (default), `AlignCenter` or `AlignRight`. The header follows the cell alignment unless you set `HeaderAlign`.

## Styling

```go
ui.Panel(goi.PanelStyle{
    BorderColor: ui.Theme.Muted, BorderWidth: 1, Radius: 12, Padding: 6,
}, func(p *goi.UI) {
    p.Theme.Radius = 6
    p.Table("levels", columns, rows, &station, 160, goi.TableStyle{
        HeaderBackground:    goi.Solid(p.Theme.Hover),
        HeaderText:          p.Theme.Text,
        HeaderSeparator:     p.Theme.Muted,
        AlternateBackground: goi.Solid(goi.Color{A: 16}),
        ColumnSeparator:     p.Theme.Hover,
        HeaderHeight:        40,
        RowHeight:           30,
        CellPadding:         8,
    })
})
```

The table uses `Theme.Surface` and `Theme.Radius`. A [Panel](panel.md) adds an outer border and scopes theme changes.

| Style fields | Defaults |
|---|---|
| `HeaderBackground`, `AlternateBackground` | `Theme.Header` when set; alternating fill is off by default and applies to the second, fourth, etc. rows. |
| `HeaderText`, `SelectionIndicator` | `Theme.Accent`. Set `HideSelectionIndicator` to hide the stripe. |
| `HoverBackground`, `SelectionBackground` | `Theme.Hover` and `Theme.Selection` (fallback: accent with alpha 65). Use `goi.Solid(goi.Color{})` for a transparent fill. |
| `SelectionText` | `Theme.OnSelection`, falling back to `Theme.Text` |
| `HeaderHeight`, `RowHeight` | `Theme.Height` and `Theme.RowHeight` (fallback: `Theme.Height`) |
| `HeaderSeparator`, `RowSeparator`, `ColumnSeparator` | Off until a color is supplied. `SeparatorWidth` defaults to 1 logical unit. |
| `CellPadding` | 10 logical units on each side. Use a negative value for no padding. |

Two views can share an index when their records have the same order. See [Data](../../examples/showcase/data.go).
