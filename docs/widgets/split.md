# Split

[Widgets](README.md) · `Split(sizes ...goi.ColumnSize) []*goi.UI`

After gaps, `Fixed(width)` reserves logical units, `Dynamic()` fits the widest child, and `Flex(weight)` shares the remainder by positive weight. When space runs out, dynamic columns shrink proportionally before fixed columns. Use the same handle lifetime as [Columns](columns.md).

```go
cols := ui.Split(goi.Dynamic(), goi.Fixed(120), goi.Flex(1))
cols[0].Label("Station")
cols[1].Label("Frequency")
cols[2].Label("Notes")
```

Dynamic columns use the previous frame's [content measurements](../layout.md#content-sizing). Use [SplitVertical](../layout.md#remaining-space) to divide the remaining height with the same sizing rules. See [responsive layouts](../layout.md) for stacking on narrow windows.
