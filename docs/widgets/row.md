# Row

[Widgets](README.md) · `Row(columns ...func())`

Each callback temporarily uses the same receiver as its own equal-width column. Layout resumes below the tallest column. Prefer [Columns](columns.md) when passing regions to helpers.

```go
ui.Row(
    func() { ui.Label("Status") },
    func() { ui.Label("Ready") },
)
```
