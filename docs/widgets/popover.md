# Popover

[Widgets](README.md) · [Toolbar](workspace.md#toolbar) · [Modal dialogs](dialog.md)

Declare the anchor first, then call `Popover` in the same scope every frame. Keep the open flag and any draft outside the frame. The panel adds no space to the parent layout.

```go
if ui.Button("rename", "Rename…") {
    draft, open = name, true
}
canceled := ui.Popover("rename", &open, func(p *goi.UI) {
    submit := p.TextField("name", "Name", &draft)
    if p.Button("apply", "Apply") || submit {
        name, open = draft, false
    }
}, goi.PopoverOptions{Width: 280, Height: 112})
if canceled { draft = name }
```

The panel opens below the visible anchor when possible, flips above it when needed and stays inside the window. Defaults are 300 × 200 logical units with 10 units of padding. Set negative `Padding` to remove it. Tall content scrolls. A surrounding column or scroll area does not clip the panel.

The first focusable control receives focus on opening. Child IDs are scoped to the anchor. Tab stays in the panel. Set `*open = false` to finish. Clicking outside dismisses the panel and consumes the click. Escape cancels it. Closing restores focus to the anchor when available.

The return value reports cancellation, including loss of a visible anchor. `ui.State(anchor)` also exposes `EditStarted`, `EditCommitted` and `EditCanceled`. The application decides when to apply or undo edits. An outside click closes the example without applying its draft.

One anchored panel can own input at a time, including inside a modal. Use ordinary buttons, fields and other inline controls inside it. Nested panels, including popup color and date pickers, are unsupported.
