# Dialog

[Widgets](README.md) · `Dialog(id, title, message, accept, cancel string) goi.DialogResult`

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
