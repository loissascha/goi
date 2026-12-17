# MenuBar

[Widgets](README.md) · `MenuBar(id string, menus []goi.MenuItem, style ...goi.MenuStyle)`

`MenuStyle` controls bar and popup paints, text colors, borders, item height, padding, minimum popup width and visible item count. The popup retains the theme of its declaring region.

Draw an in-window menu bar. A heading opens its `Submenu` or runs its `Action`. Use `Disabled` or `Separator` for inactive entries and dividers. For checkable entries supply the current `Checked` value every frame and store changes in `OnToggle`.

```go
ui.MenuBar("commands", []goi.MenuItem{
    {Label: "View", Submenu: []goi.MenuItem{
        {Label: "Grid", Checkable: true, Checked: grid,
            OnToggle: func(on bool) { grid = on }},
        {Separator: true},
        {Label: "Reset zoom", Action: func() { zoom = 1 }},
    }},
})
```

Focus with Tab and open with Enter or Down. Up/Down skip disabled entries. Left/Right switch headings or navigate nested menus. Enter activates; Escape dismisses. Menus draw above scroll areas. Actions run in the current frame; keep them short.

See [ContextMenu](context-menu.md) for reusing commands and [tray menus](../tray.md) for desktop integration.
