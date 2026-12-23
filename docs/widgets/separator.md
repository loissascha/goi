# Separator

[Widgets](README.md) · `Separator(style ...goi.SeparatorStyle)`

Use `goi.SeparatorStyle{Thickness: 2, Inset: 12, Color: ui.Theme.Muted}` for a heavier, inset rule.

Draw a one-unit horizontal divider in `Theme.Divider`, falling back to `Theme.Surface`. On a parent it resumes layout below the tallest column.

```go
ui.Label("General")
ui.Separator()
ui.Label("Advanced")
```
