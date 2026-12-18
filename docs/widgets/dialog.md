# Dialog

[Widgets](README.md) · `Dialog(id, title, message, accept, cancel string, options ...goi.DialogOptions) goi.DialogResult`

Show an in-window prompt instead of ordinary controls while `confirm` is true. Keep `confirm` and `notes` outside the frame. An empty accept label defaults to OK; an empty cancel label hides that button. Reserve `id+"/accept"` and `id+"/cancel"`.

```go
if confirm {
    switch ui.Dialog("clear", "Notes", "Clear all notes?", "Clear", "Cancel") {
    case goi.DialogAccepted:
        notes, confirm = "", false
    case goi.DialogCanceled:
        confirm = false
    }
    return // also handles DialogPending
}
confirm = ui.Button("ask", "Clear notes")
```

Use `DialogOptions` for title/message styles, accept/cancel button styles and `StackButtons`. For a centered overlay above a visible page, declare one `Modal` per window:

```go
if ui.Button("ask", "Clear notes") { confirm = true }
ui.Modal("prompt", &confirm, goi.ModalOptions{Width: 420, DismissOutside: true}, func(m *goi.UI) {
    switch m.Dialog("clear", "Notes", "Clear all notes?", "Clear", "Cancel") {
    case goi.DialogAccepted:
        notes, confirm = "", false
    case goi.DialogCanceled:
        confirm = false
    }
})
```

The callback runs after page layout. Use its UI handle and unique IDs. `Height` includes panel padding; tall content scrolls. Pointer and keyboard focus stay inside the overlay. Escape dismisses unless `KeepOnEscape` is set. Use `Backdrop` and `Panel` for custom paints.

### Modal timing

Keep `open` outside the frame callback. Escape and permitted outside clicks set it to false during `Modal`. Apply and Cancel run later, so handle their effects inside the callback. `CloseModal` sets the same flag from nested layouts. Here `preview` and `saved` are strings and `open` is a bool:

```go
if ui.Button("edit", "Edit") { preview, open = saved, true }
ui.Modal("design", &open, goi.ModalOptions{DismissOutside: true}, func(m *goi.UI) {
    m.Scope("dialog", func(form *goi.UI) {
        form.TextField("title", "Title", &preview)
        if form.Button("apply", "Apply") {
            saved = preview
            form.CloseModal()
        }
        if form.Button("cancel", "Cancel") { form.CloseModal() }
    })
})
```

Checking `open` immediately after `Modal` misses button actions in that frame. Give a reused sidebar form a separate `ui.Scope("sidebar", ...)`; a modal shares the page's widget ID namespace.
