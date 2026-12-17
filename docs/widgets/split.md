# Split

[Widgets](README.md) · `Split(sizes ...goi.ColumnSize) []*goi.UI`

After gaps, `Fixed(width)` reserves logical units and `Flex(weight)` shares the remainder by positive weight. Oversized fixed columns shrink proportionally. Use the same handle lifetime as [Columns](columns.md).

```go
cols := ui.Split(goi.Fixed(120), goi.Flex(1), goi.Flex(2))
cols[0].Label("Station")
cols[1].Label("Frequency")
cols[2].Label("Notes")
```

Use [SplitVertical](../layout.md#remaining-space) to divide the remaining height with the same sizing rules. See [responsive layouts](../layout.md) for stacking on narrow windows.
