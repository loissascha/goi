# Commands, toolbars, sidebars and inspectors

[Widgets](README.md) · [Notebook example](../../examples/workspace/main.go) · [DocumentTabs](document-tabs.md)

Run `go run ./examples/workspace`. Use **Commands** or Ctrl/Cmd+K to search for a document or action. Try `reading`, `word wrap` or `inspector`. In **View**, choose **Standard**, **Editing** or **Minimal**. Drag the divider and hide or restore the inspector with Ctrl/Cmd+I. The example accepts `-renderer software`, `-renderer gles` on native Linux or `-renderer metal` on native macOS.

## Command palette

`CommandPalette` uses the same `[]goi.Tool` as a toolbar. Keep the open flag and command handling in the application. Give tools stable, unique, nonempty IDs. Here `open` and `queued` live across frames:

```go
var open bool
var queued string

frame := func(ui *goi.UI) {
    if queued != "" {
        runCommand(queued)
        queued = ""
    }
    tools := []goi.Tool{
        {ID: "new", Label: "New note", Shortcut: goi.Shortcut{Mods: goi.ModShortcut, Key: 'N'}},
        {ID: "save", Label: "Checkpoint", Tooltip: "Save a copy in memory", Disabled: !canSave()},
    }
    if id := ui.Toolbar(tools); id != "" {
        runCommand(id)
    }
    if ui.Shortcut(goi.ModShortcut, 'K') {
        open = true
    }
    ui.CommandPalette("commands", &open, tools, func(id string) { queued = id })
}
```

The palette focuses its search field on opening. Every query word must occur in the label or tooltip, in any order, ignoring case. The list preserves tool order, omits disabled tools and marks active ones with a dot. An empty label falls back to the ID. Shortcuts are displayed as hints; the toolbar or application registers them.

Up/Down moves the highlight while typing. Enter or a single click closes the palette and invokes the callback once. Escape or an outside click dismisses it. Reopening starts with an empty query. The palette uses the window's [modal](dialog.md) overlay. Show only one modal at a time. Its callback runs after the main layout, so queue actions that need to rebuild the UI. Recheck document IDs and permissions when applying them.

## Configured toolbar

```go
order := []string{"save", "new"}
if id := ui.ConfiguredToolbar(tools, order); id != "" {
    runCommand(id)
}
```

The application can persist a list of IDs separately from the tools. A nil order shows the original list. An empty non-nil slice hides every button. Unknown IDs and repeated entries are skipped. Hidden buttons keep their shortcuts; disable a tool to prevent activation. Keep an entry point for customization visible in every preset. See **View** in the [notebook](../../examples/workspace/main.go).

## Sidebar

For multiple tools sharing a resizable edge, including detachable tabs and layout restoration, see [DockSpace](docking.md).

Keep a `goi.SidebarState` across frames. Its zero value opens a right sidebar at 30% of usable width. `Fraction` always describes the sidebar share, including on the left. Set `SidebarOptions.Left` for a navigation pane.

```go
if ui.Shortcut(goi.ModShortcut, 'I') {
    inspector.Hidden = !inspector.Hidden
}
h := ui.AvailableHeight()
body, side := ui.Sidebar("divider", &inspector, h, goi.SidebarOptions{
    MinContent: 250, MinSidebar: 220, DefaultFraction: .32,
})
body.TextArea("body", "Start writing…", &text, h)
if side != nil {
    side.ScrollArea("properties", h, nil, drawInspector)
}
```

The first region always contains the main content. Hiding the sidebar removes its divider and gives all space to the main region. The preferred fraction survives hiding and temporary window constraints. Drag the divider or focus it and use Left/Right. Escape cancels a drag. Double-click or Enter restores the default fraction. Minimum widths default to 160 for content and 120 for the sidebar; they shrink proportionally if necessary. Both regions are clipped to the given height. Finish them before resuming the parent, as with [Split](split.md).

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
