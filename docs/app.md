# Frames, state and input

[Application guide](guide.md) · [Widgets and layout](widgets/README.md)

For simultaneous windows see [WindowGroup](multiple-windows.md). For a tray that survives closing the window see [App](tray.md).

Call `goi.Run` from `main` for a single window. Keep state outside the frame callback so it survives redraws. For example, this counter changes only when the button is activated:

```go
package main

import (
    "fmt"
    "log"

    "github.com/loissascha/goi"
)

func main() {
    count := 0
    err := goi.Run(goi.Options{Title: "Counter"}, func(ui *goi.UI) {
        ui.Label(fmt.Sprintf("Count: %d", count))
        if ui.Button("increment", "Add one") {
            count++
        }
    })
    if err != nil {
        log.Fatal(err)
    }
}
```

Call `Run` from `main`. The frame callback runs on the rendering thread; don't block it with I/O. For background work, send results through a channel and apply them in the frame callback. The `*UI` is valid for one frame. For CPU-heavy work, see [background tasks and Web Workers](workers.md) for a channel and redraw example.

## Controls and layout

See the [widget reference](widgets/README.md) for individual examples.

The first string on each interactive control is its **ID**. Give each control a unique, stable ID independent of its display label. For reorderable lists use a record key, not the current index. [Scope](widgets/widget.md) lets repeated components reuse local IDs. Duplicate or empty IDs in the same scope cause `Run` to return an error. Tab and Shift-Tab move focus in declaration order. Mouse-wheel scrolling is automatic when the page outgrows the window.

In a text field, click to place the caret or drag to select. Hold Shift with Left, Right, Home or End to extend the selection. Use Ctrl+A/C/X/V to select all, copy, cut and paste (Command on macOS). Typing or pasting replaces the selection. `TextField` strips pasted newlines; `TextArea` preserves them.

For pages that need shareable URLs, Back and Forward or deep links, attach a [router](routing.md) to the window. For local tabs, keep the page and its values outside the frame callback. Here the tabs stay above a scrollable stack, with a separate scroll position for each page:

```go
var page int
var offsets [2]float32
var notes string

func frame(ui *goi.UI) {
    ui.Tabs("pages", []string{"Notes", "About"}, &page)
    ui.ScrollArea("content", ui.AvailableHeight(), &offsets[page], func(body *goi.UI) {
        switch page {
        case 0:
            body.TextArea("notes", "Write here…", &notes, 160)
            body.Tooltip("notes", "Enter starts a new line")
        case 1:
            body.Label("About this app")
        }
    })
}
```

Next: [responsive layouts](layout.md) · [window controls](windows.md) · [keeping an app alive after closing a window](tray.md)
