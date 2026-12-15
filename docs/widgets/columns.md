# Columns

[Widgets](README.md) · `Columns(n int) []*goi.UI`

Create equal-width vertical stacks separated by `Theme.Gap`. Populate siblings in any order until resuming the parent, which closes all children and advances below the tallest one. Children copy the theme and share IDs.

```go
cols := ui.Columns(2)
cols[0].Label("Name")
cols[1].TextField("name", "Your name", &name)
ui.Separator()
```

Zero returns no columns. Use [Split](split.md) for unequal widths.
