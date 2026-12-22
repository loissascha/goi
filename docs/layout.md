# Columns and responsive layouts

[Application guide](guide.md) · [Widgets and layout](widgets/README.md)

Set `ui.Direction = goi.RightToLeft` before layout to place column zero on the right. See [translated labels and mirrored rows](preferences.md#translate-labels-and-mirror-rows) for inheritance, alignment and text limitations.

Widgets stack vertically by default. `Columns` gives you side-by-side stacks with the same API as the parent. Pass each one to a helper or draw directly into it:

```go
cols := ui.Columns(3)
g.inputs(cols[0])
g.settings(cols[1])
g.preview(cols[2])

ui.Separator() // Below the tallest column, including nested groups.
```

For unequal widths, use `Split`. Here the button gets enough space for its label and padding, and the field takes the rest. Below the breakpoint both controls use the parent, so they stack without duplicating any widget code:

```go
field, button := ui, ui
if ui.Width >= 420 {
    form := ui.Split(goi.Flex(1), goi.Dynamic())
    field, button = form[0], form[1]
}
submitted := field.TextField("draft", "What needs doing?", &draft)
if button.Button("add", "Add task") || submitted {
    // Add the task.
}
```

`Split` reserves `Theme.Gap` between columns, then `Fixed` widths, then `Dynamic` widths. `Flex(2)` takes twice the share of `Flex(1)` from what remains. When space runs out, flexible columns get zero width, then dynamic columns shrink proportionally. Fixed columns shrink only if they exceed the available space on their own. Switch to a stacked layout before controls become too narrow.

- **Nesting:** `ui.Width` is the window width at the root and the allocated width inside a column. Each column inherits a copy of the parent theme. All dimensions use logical units.
- **Lifetime:** The next widget or layout group on the parent finishes its columns. Use the handles before that point and only in the current frame. No `EndRow` is needed.
- **Input:** IDs are shared across regions. Keep IDs stable when rearranging widgets to preserve focus. Tab order follows declaration order.

See the [gallery](../examples/showcase/main.go) for equal columns, nested header buttons and a live `Split` width comparison. The [TODO form](../examples/todo/main.go) pairs a flexible text field with a content-sized button.

See also [panels](widgets/panel.md), [scroll areas](widgets/scroll-area.md) and [splitters](widgets/splitter.md).

## Content sizing

`Dynamic()` measures a column's widest child or a vertical stack's height,
including gaps between rows. For example, both ends of a search bar can
adapt to translated text:

```go
cols := ui.Split(goi.Dynamic(), goi.Flex(1), goi.Dynamic())
cols[0].Label("Search:")
cols[1].TextField("query", "Search files…", &query)
if cols[2].Button("find", "Find") {
    search(query)
}
```

Labels use unwrapped text width. Buttons and choices include icons, indicators,
gaps and padding. Panels add their padding to the widest child. A nested split
includes gaps and enough space to preserve its flex proportions.
Text fields reserve at least eight times their font size plus padding and
accessories, expanding for a longer placeholder. Typing leaves the width stable.
Canvases default to a square. Controls without a natural width use eight times
the theme font size. Wrap custom content in `Box` with an explicit `ContentWidth`
to supply a preferred width.

Goi runs widget logic once per frame. Dynamic tracks start at `Theme.Height`
before space constraints and use measurements from the previous frame in
declaration order. A change requests another frame. In headless tests, draw
again after changing content or reordering measured regions. Wrapping and
nested layouts can take additional frames to settle. Avoid choosing a dynamic
track's contents based on its own allocated size; that can cause oscillation.

## Remaining space

`AvailableWidth()` is the usable content width after padding and any scroll
gutter. `AvailableHeight()` measures from the next row to the region's bottom,
including the effect of pending columns without closing them. It is independent
of scroll position. `Height` still means the window viewport height.

```go
parts := ui.SplitVertical(goi.Dynamic(), goi.Flex(1), goi.Dynamic())
header, body, footer := parts[0], parts[1], parts[2]
header.Label("Notes", header.HeadingStyle())
body.Center(640, func(editor *goi.UI) {
    editor.TextArea("edit", "Write…", &notes, editor.AvailableHeight())
})
footer.Label(status, footer.CaptionStyle())
```

`SplitVertical` uses the same fixed, dynamic and weighted sizes as `Split`, with
`Theme.Gap` between stacks. Each stack clips drawing and input to its allocated
height. Content never pushes the next stack down. For overflowing content,
put a `ScrollArea` in that stack. With only fixed heights, later widgets on
the parent can use the space below the group. Finish the stacks before resuming
the parent, just like columns.

`Center(maxWidth, layout)` centers a stack horizontally, shrinking it to fit
narrow windows. It adds no padding or background. To fill a page below ordinary
widgets, pass `ui.AvailableHeight()` directly to a list, editor or scroll area.

## Aligning a stack with Box

`Box` positions its children as a group. For example, this centers a form
in the remaining space. The heading and field keep their shared left edge.

```go
ui.Box(goi.BoxStyle{
    Height:          ui.AvailableHeight(),
    FitContent:      true,
    HorizontalAlign: goi.AlignCenter,
    VerticalAlign:   goi.AlignMiddle,
}, func(form *goi.UI) {
    form.Label("Your profile", form.HeadingStyle())
    form.TextField("name", "Display name", &name)
})
```

- `Width` defaults to the available width. A narrower box starts at the
  leading edge. `ContentWidth` defaults to the box width. Both shrink to fit.
- `FitContent: true` fits the inner stack to its widest child using the same
  [content sizing](#content-sizing) as `Dynamic()`. The outer box keeps its
  width. An explicit `ContentWidth` overrides `FitContent`.
- `HorizontalAlign` places the stack at the leading edge by default. Choose
  `AlignLeft`, `AlignCenter` or `AlignRight` to position a narrower stack.
  To center text within a label, use `LabelStyle{Align: goi.AlignCenter}`.
- `Height` defaults to fitting the stack. A positive height reserves space
  and clips drawing and input. `AlignTop` (default), `AlignMiddle` and
  `AlignBottom` distribute spare height. Oversized stacks start at the top.
- `Box` adds no padding, background, border or ID scope. Use `Panel` around
  it for a background, or `Center` for simple horizontal centering.

For automatic middle or bottom alignment, Goi measures the stack once per
frame and requests a redraw when its position changes. The first frame starts
at the top. Changes to content height or the order of measured boxes can take
one frame to settle. In headless tests, draw a second frame before capturing
the result. Set `ContentHeight` to a known stack height for immediate placement,
including gaps between rows. With automatic measurement, `AvailableHeight()`
inside the stack starts at the full box height, so filling it leaves no spare
space for vertical alignment.
