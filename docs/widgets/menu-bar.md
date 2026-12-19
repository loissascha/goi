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
        {Label: "Reset zoom", Shortcut: goi.Shortcut{Mods: goi.ModShortcut, Key: 'R'},
            Action: func() { zoom = 1 }},
    }},
})
```

Focus with Tab and open with Enter or Down. Up/Down skip disabled entries. Left/Right switch headings or navigate nested menus. Enter activates; Escape dismisses. Menus draw above scroll areas. Actions run in the current frame; keep them short.

See [ContextMenu](context-menu.md) for reusing commands and [tray menus](../tray.md) for desktop integration.

### Keyboard shortcuts

For user preferences, see [`ParseShortcut` and `BindShortcuts`](../preferences.md#bind-commands-by-stable-id). Apply the resulting `Shortcut` to the corresponding menu item.

`MenuBar` displays and dispatches shortcuts, including enabled submenu actions. Tray entries do not register shortcuts. You can also handle a command directly:

```go
if ui.Shortcut(goi.ModShortcut, 'S') { save() }
if ui.Shortcut(goi.ModShortcut | goi.ModShift, 'Z') { redo() }
if ui.LocalShortcut("view", goi.ModNone, 'B') { selectBrush() }
```

Declare local bindings every frame in the widget's scope. The previous frame's focused binding takes precedence over a window binding. Each press is consumed once. Letters match case-insensitively with exact modifiers. `ModShortcut` means Cmd on macOS and Ctrl elsewhere. Use letters for portability: GoGPU exposes key identifiers, Win32 maps letters and digits, and other backends depend on the active layout. System shortcuts can take precedence.

Text editors reserve typing, clipboard and undo/redo combinations. An active popup blocks application shortcuts and a modal limits shortcuts to its own UI. Keep actions short.

Use the platform shortcut modifier alone for A/C/X/V in fields. Extra modifiers and key repeats do not trigger clipboard actions. On Cocoa, declaring Cmd+W in a menu or with `Shortcut` lets a document handle the key. Without a binding or overlay, Cmd+W retains the native Close action. Try [workspace](../../examples/workspace/main.go) with a modified note and the discard dialog open.

`ui.Shortcut(goi.ModNone, goi.KeySpace)` works with no focused control, a focused slider, or a widget with `CanvasOptions.UseSpace`. Focused buttons retain Space activation. `KeyEscape` first dismisses a popup, cancels captured input or leaves an editor. A modal keeps Escape inside the overlay. Use `Shortcut` for one action per press; `KeyPressed` observes input without consuming it. See [streaming playback](../../examples/stream/main.go).
