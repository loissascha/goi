# Label

[Widgets](README.md) · `Label(text string)`

Draw one line using `Theme.Text` in a row of `Theme.Height`. Long labels clip at the available width. Labels have no ID or focus stop.

```go
previous := ui.Theme.Text
ui.Theme.Text = ui.Theme.Accent
ui.Label("Current station")
ui.Theme.Text = previous
```
