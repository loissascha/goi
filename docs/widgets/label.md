# Label

[Widgets](README.md) · `Label(text string, style ...goi.LabelStyle)`

Draw one line using `Theme.Text` in a row of `Theme.Height`. Long labels clip at the available width. Labels have no ID or focus stop.

```go
ui.Label("Current station", goi.LabelStyle{Text: ui.Theme.Accent, FontSize: 22})
ui.Label(description, goi.LabelStyle{
    Align: goi.AlignCenter, Wrap: true, Height: 22, MaxLines: 3, Ellipsis: true,
})
```

`Height` is the height per line. `Wrap` respects explicit newlines and breaks long words when necessary. Use `Ellipsis` alone for a single truncated line.
