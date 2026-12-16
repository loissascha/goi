# Columns and responsive layouts

[Application guide](guide.md) · [Widgets and layout](widgets/README.md)

Widgets stack vertically by default. `Columns` gives you side-by-side stacks with the same API as the parent. Pass each one to a helper or draw directly into it:

```go
cols := ui.Columns(3)
g.inputs(cols[0])
g.settings(cols[1])
g.preview(cols[2])

ui.Separator() // Below the tallest column, including nested groups.
```

For unequal widths, use `Split`. In this example the button gets 110 logical units and the field takes the rest. Below the breakpoint both controls use the parent, so they stack without duplicating any widget code:

```go
field, button := ui, ui
if ui.Width >= 420 {
    form := ui.Split(goi.Flex(1), goi.Fixed(110))
    field, button = form[0], form[1]
}
submitted := field.TextField("draft", "What needs doing?", &draft)
if button.Button("add", "Add task") || submitted {
    // Add the task.
}
```

`Split` reserves `Theme.Gap` between columns, then fixed widths. `Flex(2)` takes twice the remaining space of `Flex(1)`. With only fixed columns, unused space stays on the right. If fixed widths exceed the available space, they shrink proportionally and flexible columns get zero width. Switch to a stacked layout before controls become too narrow.

- **Nesting:** `ui.Width` is the window width at the root and the allocated width inside a column. Each column inherits a copy of the parent theme. All dimensions use logical units.
- **Lifetime:** The next widget or layout group on the parent finishes its columns. Use the handles before that point and only in the current frame. No `EndRow` is needed.
- **Input:** IDs are shared across regions. Keep IDs stable when rearranging widgets to preserve focus. Tab order follows declaration order.

See the [gallery](../examples/showcase/main.go) for equal columns, nested header buttons and a live `Split` width comparison. The [TODO form](../examples/todo/main.go) pairs a flexible text field with a fixed-width button.

See also [panels](widgets/images.md#panels), [scroll areas](widgets/scroll-area.md) and [splitters](widgets/splitter.md).
