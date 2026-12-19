# Toolbars, status bars and inspectors

[Widgets](README.md) · [Notebook example](../../examples/workspace/main.go) · [DocumentTabs](document-tabs.md)

## Toolbar

`Toolbar` returns the activated `Tool.ID` or `""`. The tool IDs are normal widget IDs: use them for `State`, `Focus` and [Popover](popover.md). Supply unique IDs, or wrap repeated toolbars in `Scope`.

```go
action := ui.Toolbar([]goi.Tool{
    {ID: "new", Label: "New", Shortcut: goi.Shortcut{Mods: goi.ModShortcut, Key: 'N'}},
    {ID: "undo", Label: "Undo", Disabled: !canUndo},
    {ID: "grid", Label: "Grid", Active: showGrid, Tooltip: "Toggle grid lines"},
})
switch action {
case "new": newDocument()
case "undo": undo()
case "grid": showGrid = !showGrid
}
```

Tools size to their labels and optional `Icon`, or use an explicit `Width`. Buttons wrap to another row when space runs out. An optional `ButtonStyle` styles the strip. Disabled tools ignore clicks and shortcuts. Each [shortcut](menu-bar.md#keyboard-shortcuts) is consumed once, so bind shared commands in one place.

## StatusBar

`StatusBar` takes one row at `Theme.Height`. Give each `StatusItem` text, an optional icon, color, alignment and `Fixed` or `Flex` width. Unspecified widths share the remaining space. Long messages end in an ellipsis.

```go
rows := ui.SplitVertical(goi.Flex(1), goi.Fixed(ui.Theme.Height))
rows[0].ScrollArea("work", rows[0].AvailableHeight(), nil, drawPage)
rows[1].StatusBar(
    goi.StatusItem{Text: "Ready"},
    goi.StatusItem{Text: "100%", Width: goi.Fixed(90), Align: goi.AlignRight},
)
```

## Grouped properties

Keep the open flag in application state. `PropertyGroup` draws a disclosure and scopes its children to the group's ID. `Property` places a label beside any editor. A zero width allocates a third to the label. When the editor would have less than 120 logical units the label moves above it.

```go
ui.PropertyGroup("appearance", "Appearance", &expanded, func(g *goi.UI) {
    g.Property("Opacity", 84, func(field *goi.UI) {
        field.Slider("opacity", &opacity, 0, 1, goi.SliderOptions{Editable: true})
    })
    g.Checkbox("locked", "Locked", &locked)
})
```

For multi-object editing use [MixedCheckbox](checkbox.md#mixed-values). Place long groups in a [ScrollArea](scroll-area.md) inside a [Splitter](splitter.md).
