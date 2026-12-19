# DocumentTabs

[Widgets](README.md) · [Notebook example](../../examples/workspace/main.go) · [Tabs and TabItems](tabs.md)

Use `DocumentTabs` when pages can move, change names or close. Keep the slice and active ID between frames. Each document needs a unique, nonempty ID. Labels may repeat. Set `Icon`, `Dirty`, `Disabled` and `NoClose` per tab.

```go
var tabs = []goi.DocumentTab{
    {ID: "notes", Label: "Notes"},
    {ID: "brief", Label: "Brief"},
}
var active, pending string
var text = map[string]string{"notes": "", "brief": ""}

func frame(ui *goi.UI) {
    if pending != "" {
        switch ui.Dialog("ask", "Close document?", "Discard this draft?", "Discard", "Cancel") {
        case goi.DialogAccepted:
            tabs = slices.DeleteFunc(tabs, func(t goi.DocumentTab) bool { return t.ID == pending })
            delete(text, pending)
            pending = ""
        case goi.DialogCanceled:
            pending = ""
        }
        return
    }
    r := ui.DocumentTabs("docs", tabs, &active,
        goi.DocumentTabsOptions{Shortcuts: true, MinWidth: 140})
    if r.Close != "" { pending = r.Close }
    if active != "" {
        ui.Scope(active, func(page *goi.UI) {
            draft := text[active]
            if page.TextArea("body", "Write here…", &draft, 240) {
                text[active] = draft
                for i := range tabs {
                    if tabs[i].ID == active { tabs[i].Dirty = true }
                }
            }
        })
    }
}
```

This snippet uses Go's `slices` package. The [notebook](../../examples/workspace/main.go) uses a [Modal](dialog.md) to block other controls during confirmation and separately handles [window close requests](window.md#protect-unsaved-changes).

- `Changed` reports a change to `*active`. If the ID is missing or disabled, the first enabled tab becomes active. With no enabled tabs the ID is empty.
- Drag a tab onto another tab to move it. `Reordered` reports an in-place change to the slice. Store document data by ID so the order can change independently.
- **×** requests a close even on an inactive tab. `Close` contains that tab's ID for one frame. Ignore the request to veto it, or save the ID while waiting for confirmation. `Dirty` draws a dot; the application decides when to prompt.
- The strip takes one focus stop. Left/Right cycle, Home/End jump, Shift+Left/Right reorder and Delete requests a close. Enable `Shortcuts` on one strip per window for Ctrl+Tab, Ctrl+Shift+Tab and Ctrl/Cmd+W while editing.
- Below `MinWidth` per tab (default 132 logical units), side arrows browse the visible tabs without switching documents. Keyboard selection reveals the active tab. `Style` uses the tab theme's colors, height, padding, radius and indicator width.
