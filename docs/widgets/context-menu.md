# ContextMenu

[Widgets](README.md) · `ContextMenu(id string, items []goi.MenuItem, style ...goi.MenuStyle)`

Uses the same popup styling as [MenuBar](menu-bar.md).

Call after an interactive widget using its **existing ID**. Right-click the widget to open a menu at the pointer. The menu takes no layout space. Clicking outside or pressing Escape dismisses it.

```go
if ui.Button("output", "Output") { muted = !muted }
ui.ContextMenu("output", []goi.MenuItem{
    {Label: "Mute", Checkable: true, Checked: muted,
        OnToggle: func(on bool) { muted = on }},
    {Label: "Reset volume", Action: func() { volume = 50 }},
})
```

Right-clicking does not trigger the target's primary action. Keyboard navigation and nested items work as in [MenuBar](menu-bar.md). See [Workspace](../../examples/showcase/workspace.go) for a shared command list.
