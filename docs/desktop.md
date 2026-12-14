# Desktop integrations

Run `CGO_ENABLED=0 go run -tags goiwayland ./examples/showcase` and choose **Desktop**. The [showcase code](../examples/showcase/desktop.go) includes worker lifetime, cancellation, tray removal and error reporting.

| API | Availability |
|---|---|
| `ui.Dialog` | All Goi backends. Drawn with the current theme and ordinary keyboard-accessible buttons. |
| `goi.Options.OnDrop` | `goiwayland` only. Leave nil to reject drops. |
| `github.com/loissascha/goi/desktop` | All three builds on Linux. Uses pure Go D-Bus; no GTK or Qt linkage. On other platforms service calls return `desktop.ErrUnsupported`. |

Desktop services are optional. A plain Goi window needs no session bus. File pickers and launching need `org.freedesktop.portal.Desktop` and a working portal backend, notifications need `org.freedesktop.Notifications`, and tray registration needs `org.kde.StatusNotifierWatcher`. Each service can fail independently. A missing Linux service returns its connection or D-Bus error.

## Calling desktop services

The calls wait for a result **on the calling goroutine**. Start them from a worker, copy inputs before starting it, and consume results on the frame goroutine. Never hold a `*goi.UI`, `goi.Window` or renderer across frames. For example:

```go
type selection struct {
    paths []string
    err   error
}
answers := make(chan selection, 1)
ctx, cancel := context.WithCancel(context.Background())
defer cancel()
pending := false
err := goi.Run(goi.Options{}, func(ui *goi.UI) {
    select {
    case answer := <-answers:
        pending = false
        if !errors.Is(answer.err, desktop.ErrCanceled) {
            fmt.Println(answer.paths, answer.err)
        }
    default:
    }
    if !pending && ui.Button("open", "Choose files") {
        pending = true
        parent := desktop.WithParent(ctx, ui.Window().State().DesktopParent)
        go func() {
            paths, err := desktop.OpenFiles(parent, desktop.FileDialog{
                Title: "Choose files", Multiple: true,
            })
            answers <- selection{paths, err}
        }()
    }
})
```

`WithParent` is optional. On Wayland, an exported parent handle lets the desktop associate the dialog with its window. The handle can be empty before export or when unsupported. It expires on window close. Cancel the context to stop waiting and request closure of a pending portal dialog. User dismissal returns `desktop.ErrCanceled`; caller cancellation returns the context error. A result becomes visible on the next frame, which can be delayed by idle throttling or a hidden window.

| Call | Contract |
|---|---|
| `desktop.OpenFiles(ctx, desktop.FileDialog{Title: "Open"})` | Returns a slice of absolute local paths. `Multiple` enables multi-select; `Directory` selects folders. Remote or malformed results return an error. |
| `desktop.SaveFile(ctx, "Save as", "draft.txt")` | Returns one path. The app decides what to write and handles write errors. |
| `desktop.OpenFile(ctx, path)` | Passes a readable regular file descriptor to the portal. The desktop chooses the handler. |
| `desktop.OpenURL(ctx, url)` | Asks the desktop to open an HTTP or HTTPS link. Success means the request was accepted. |
| `desktop.Notify(ctx, app, title, body)` | Plain-text notification with the desktop's default timeout. A server may suppress display. |
| `desktop.NewTray(ctx, desktop.TrayIcon{ID: "example", Title: "Example", Image: icon})` | Registers a square `image.Image` (1–1024 pixels per side). The context covers registration. After success, call `tray.Close()` on removal or shutdown. |

Tray registration is independent of the window and launcher icons. Listen for `tray.Activated` and `tray.Done` in a worker. Activations coalesce while unread; `Done` reports connection closure. A successful registration doesn't guarantee a visible panel icon. There is no tray menu, automatic re-registration after a watcher restart, or click-to-unminimize operation. The showcase reports clicks on the next visible frame.

## Messages and file drops

Use the dialog as the entire frame while a prompt is pending. This keeps underlying widgets out of focus and hit testing. An empty cancel label gives a one-button message.

```go
if confirming {
    switch ui.Dialog("clear", "Confirm", "Clear the list?", "Clear", "Cancel") {
    case goi.DialogAccepted:
        paths = nil
        confirming = false
    case goi.DialogCanceled:
        confirming = false
    }
    return
}
```

Set `Options.OnDrop: func(paths []string) { selected = paths }` to receive incoming files or folders before the next UI callback on the window goroutine. Goi accepts `text/uri-list` anywhere in the window, decodes local UTF-8 `file:` URLs and skips comments, remote entries and malformed paths. Empty results produce no callback. The transfer has its own nonblocking pipe, a 1 MiB limit and a five-second deadline. Paths are not opened automatically. Outgoing drags, per-widget destinations and move operations are not implemented.

## Showcase checks

1. Pick a file with spaces or non-ASCII characters, pick several files, then a folder. Check the displayed paths. Dismiss a picker and verify the previous selection remains. Try **Cancel request** when the parent is interactive.
2. Use **Save as…** and choose a new filename. Verify that only the path changes. Select an existing file before testing **Open first selected file**.
3. Use **Open go.dev** and **Send notification**. Check the browser and notification history separately from the reported request status.
4. Open **Message** and dismiss it. In **Confirmation**, cancel once and then accept. Only accepting clears the paths.
5. Drag files from a file manager. Verify their order and names, then paste text into the gallery text field to check clipboard independence.
6. Choose **Show tray icon**, click the mint icon and check the activation time. Remove it, register it again and close the app. Check that removal and exit both clear the icon. On desktops without a watcher, verify an error appears and the other controls remain usable.
