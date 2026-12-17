# Splitter

[Widgets](README.md) · `Splitter(id string, fraction *float32, height float32, options ...goi.SplitterOptions) []*goi.UI`

Start two side-by-side panes. Initialize `fraction` to `float32(0.4)` for 40% of the usable width on the left. Drag the divider or focus it and use Left/Right for two percentage points at a time by default. `MinLeft` and `MinRight` replace the default 10–90% range with logical widths. If they cannot fit, both shrink proportionally. `KeyboardStep` is a fraction. `HandleWidth`, `HandleColor` and `HoverColor` style the divider.

```go
panes := ui.Splitter("divider", &fraction, 240)
panes[0].TreeView("tree", nodes, &selected, 240)
panes[1].TextArea("notes", "Write here…", &notes, 240)
ui.Separator()
```

Height sets the divider height and minimum group height. Taller content extends layout below the divider. As with [Split](split.md), finish both panes before resuming the parent. See [Workspace](../../examples/showcase/workspace.go) for narrow windows.
