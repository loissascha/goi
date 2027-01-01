# Multiple windows

For panels, docks and other Wayland shell surfaces, see
[`layer.App`](layer-shell.md). It shares one display connection across surfaces.

[Application guide](guide.md) · [Postcard example](../examples/windows/main.go) · [Window controls](windows.md) · [Tray app](tray.md)

Run `go run ./examples/windows`. Type a destination, resize the title and toggle the sailboat. Click **Next palette** in the preview to update the editor. Watch the focus labels as you move between windows. Close either view and use **Reopen** in the other. The postcard lives in memory until both windows close.

`goi.SupportsMultiWindow` is true on native Linux (X11 and Wayland), Win32 and macOS (Cocoa). On SDL3 the example uses `goi.Run` with a split view. On SDL3 builds `WindowGroup.Open` returns false and `Run` reports an unsupported backend. See [runtime coverage](editor-followups.md#advanced-editor-validation).

On macOS, `WindowGroup.Run` pumps all windows on the main AppKit thread. Each window can use software or Metal. Use the **Window** menu to switch views, **⌘W** to request closing the focused window and **⌘Q** to request closing the group. A file sheet with a `DesktopParent` blocks only its parent. The group shares one application menu and Dock icon.

## One model, two views

For tools that can move between a tab group and a separate native window, [DockSpace](widgets/docking.md) manages the tool windows in your group.

Use one group per application. Queue the initial windows and call `Run` once from `main`. Each frame receives its own `UI`. Here both views capture the same string:

```go
package main

import (
    "log"
    "github.com/loissascha/goi"
)

func main() {
    title := "Portofino"
    group := goi.NewWindowGroup()
    edit := func(u *goi.UI) {
        before := title
        u.TextField("title", "Destination", &title)
        if title != before {
            group.RequestRedraw("preview")
        }
    }
    preview := func(u *goi.UI) { u.Label(title, u.HeadingStyle()) }
    if !goi.SupportsMultiWindow {
        if err := goi.Run(goi.Options{Title: "Postcard"}, func(u *goi.UI) {
            edit(u)
            preview(u)
        }); err != nil {
            log.Fatal(err)
        }
        return
    }
    group.Open("editor", goi.Options{Title: "Editor", OnDemand: true}, edit)
    group.Open("preview", goi.Options{Title: "Preview", OnDemand: true}, preview)
    if err := group.Run(); err != nil {
        log.Fatal(err)
    }
}
```

## Focus and updates

- `u.Window().State().Focused` reports desktop focus. Keyboard input, widget IDs, shortcuts, modal overlays and scroll positions belong to each window. A modal in one window leaves its peer usable.
- The group runs frame, modal, drop, close-request and cleanup callbacks one at a time. They can share application data directly. They can run on different threads. Keep them short and never wait for another window's callback. Use channels or synchronization for worker data.
- With `OnDemand`, call `group.RequestRedraw(id)` after changing shared state, or pass `""` to wake all views. Opening and finishing a window wakes peers automatically. Workers can call group methods. Keep `UI` and `Window` handles inside the frame and renderer resources local to their window. Treat shared startup options, fonts and icons as immutable.

## Opening and closing

`Open` accepts new windows before or during `Run`. Use a stable nonempty ID. A duplicate ID, nil frame or stopped group returns false. `IsOpen` includes pending and closing windows. The ID becomes reusable after teardown; the surviving view can then offer a reopen button. Opening an existing ID does not raise its window.

`Close(id)` cancels a queued open or asks the running window to close. `Quit()` requests closure of every current window. Each `OnCloseRequest` can veto independently. Use `u.ConfirmClose()` after saving or discarding and `u.CancelClose()` to stay open. If a document needs one decision for all windows, coordinate that decision in the application before calling `Quit`.

`Run` returns when the last window finishes, or immediately for an empty group. A startup or rendering error stops the other loops without close prompts and returns the failing window ID with the error. Keep unsaved work in the application model. Use [App](tray.md) for a tray process that waits without an open window.
