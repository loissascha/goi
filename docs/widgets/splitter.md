# Splitter

Use [Sidebar](workspace.md#sidebar) for a left or right inspector that can disappear completely and remember its preferred width.

[Widgets](README.md) · `Splitter(id string, fraction *float32, height float32, options ...goi.SplitterOptions) []*goi.UI`

Start two side-by-side panes. Initialize `fraction` to `float32(0.4)` for 40% of the usable width on the left. Drag the divider or focus it and use Left/Right for two percentage points at a time by default. `MinLeft` and `MinRight` replace the default 10–90% range with logical widths. If they cannot fit, both shrink proportionally. `KeyboardStep` is a fraction. `HandleWidth`, `HandleColor` and `HoverColor` style the divider.

```go
panes := ui.Splitter("divider", &fraction, 240)
panes[0].TreeView("tree", nodes, &selected, 240)
panes[1].TextArea("notes", "Write here…", &notes, 240)
ui.Separator()
```

Height sets the divider height and minimum group height. Taller content extends layout below the divider. As with [Split](split.md), finish both panes before resuming the parent. See [Workspace](../../examples/showcase/workspace.go) for narrow windows.

## Stacked and collapsible panes

```go
rows := ui.Splitter("horizontal-divider", &top, 480, goi.SplitterOptions{
    Stacked: true, MinTop: 140, MinBottom: 100,
    Collapsible: true, ResetFraction: 0.65,
})
if top > 0 { rows[0].Label("Preview") }
if top < 1 { rows[1].Label("Timeline") }
```

Stacked mode clips the panes to their shares of the supplied height. Use Up/Down to adjust. `MinTop` and `MinBottom` set minimum heights. `Collapsible` enables Home/End or dragging to an edge to collapse a pane. Skip the collapsed content when the fraction is zero or one. Double-click or press Enter to restore `ResetFraction` (defaults to half for collapsible panes). A positive `ResetFraction` also enables reset without collapse. Escape cancels an active drag.

Keep the fractions in application state. The [inspector](../../examples/inspector/main.go) nests both orientations, uses `AvailableHeight()` for scrolling content and saves the ratios on request.
