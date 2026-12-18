# Desktop integrations

[Application guide](guide.md) · [Widgets and layout](widgets/README.md)

Run `go run ./examples/showcase` on Windows, macOS or Linux and choose **Desktop**. The [showcase code](../examples/showcase/desktop.go) includes worker lifetime, cancellation, tray removal and error reporting.

| API | Availability |
|---|---|
| `ui.Dialog` | All Goi backends. Drawn with the current theme and ordinary keyboard-accessible buttons. |
| `goi.Options.OnDrop` | Wayland, X11, Cocoa and Win32. Leave nil to reject drops. |
| `github.com/loissascha/goi/desktop` | All Linux builds via D-Bus, `goicocoa` on macOS and [`goiwin32`](win32.md) on Windows. Other builds return `desktop.ErrUnsupported`. |

On Windows, use a worker for native Open and Save dialogs. Pass `DesktopParent` through `WithParent` and cancel the context when the window closes. Explorer file drops use `WM_DROPFILES`. Windows controls the visibility of notification balloons.

On Linux, a plain Goi window needs no session bus. File pickers and launching need `org.freedesktop.portal.Desktop` and a working portal backend, notifications need `org.freedesktop.Notifications`, and tray registration needs `org.kde.StatusNotifierWatcher`. Each service can fail independently. A missing Linux service returns its connection or D-Bus error.

On macOS, file panels and tray registration require a running Cocoa loop. Request one panel at a time from a worker. `WithParent` presents it as a sheet on the current window; an expired handle returns an error. Closing the window cancels its pending picker. `NSWorkspace` launches URLs and regular files. Bundled applications request notification permission through UserNotifications. Unbundled executables such as `go run` use macOS’s `osascript display notification` command, so the sender and notification preferences may differ.

## Filters and clipboard

```go
opts := desktop.FileDialog{Title: "Export", Filters: []desktop.FileFilter{
    {Name: "PNG image", Extensions: []string{"png"}},
}}
path, err := desktop.SaveFileWithOptions(ctx, opts, "art.png")
```

`OpenFiles` accepts the same filters. Use bare extensions. Cocoa combines groups into one allowed list. Filters guide the picker; validate the result and handle overwrite policy before writing. Use `errors.Is` for `desktop.ErrCanceled` (dismissal), `context.Canceled`, `desktop.ErrUnsupported` and `desktop.ErrUnavailable` (including missing Linux session bus or portal service). Wrapped service errors retain diagnostics. Other errors may require user attention.

The [envelope exporter](../examples/envelope/save.go) snapshots the data and parent, runs the picker on a worker, appends `.json` if needed and tries exclusive creation. If the **final** path exists, a scoped modal asks before replacement. The worker wakes the window after sending its result. Cancellation can prevent a write before it begins; it cannot roll back an already opened file.

`desktop.ReadImage(ctx)` and `desktop.WriteImage(ctx, img)` exchange PNG on Linux. `ReadText` and `WriteText` exchange UTF-8 on Linux and macOS. Run on a worker with a timeout. Linux uses **wl-clipboard** (`wl-copy`, `wl-paste`) when `WAYLAND_DISPLAY` is set, otherwise **xclip** with `DISPLAY`. Missing helpers return `ErrUnavailable`. A helper maintains selection ownership after successful writes. Canceling a context cannot undo a published selection. macOS text uses `pbcopy` and `pbpaste`. Other combinations return `ErrUnsupported`. Ordinary text fields continue using their backend clipboard.

Transfers are limited to 64 MiB, images to 16,384 pixels per side and 32 megapixels. PNG encoding and decoding are synchronous within the worker. Keep the image stable until the call returns. See [worker wakeups](editor.md#redraws).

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
| `desktop.OpenFile(ctx, path)` | Opens an existing regular file with its associated application. |
| `desktop.OpenURL(ctx, url)` | Asks the desktop to open an HTTP or HTTPS link. Success means the request was accepted. |
| `desktop.Notify(ctx, app, title, body)` | Plain-text notification with the desktop's default timeout. A server may suppress display. |
| `desktop.NewTray(ctx, desktop.TrayIcon{ID: "example", Title: "Example", Image: icon})` | Registers a square `image.Image` (1–1024 pixels per side). The context covers registration. After success, call `tray.Close()` on removal or shutdown. |

For a tray that outlives the window, see [tray icons and application lifetime](tray.md).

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

Set `Options.OnDrop: func(paths []string) { selected = paths }` to receive incoming files or folders before the next UI callback on the window goroutine. Cocoa reads `public.file-url` items from the drag pasteboard, independently of the clipboard. Wayland reads `text/uri-list` over a nonblocking pipe with a 1 MiB limit and a five-second deadline. Both decode local UTF-8 `file:` URLs and skip remote or malformed entries. Empty results produce no callback. Paths are not opened automatically. Outgoing drags, per-widget destinations and move operations are not implemented.

## Showcase checks

1. Pick a file with spaces or non-ASCII characters, pick several files, then a folder. Check the displayed paths. Dismiss a picker and verify the previous selection remains. Try **Cancel request** when the parent is interactive.
2. Use **Save as…** and choose a new filename. Verify that only the path changes. Select an existing file before testing **Open first selected file**.
3. Use **Open go.dev** and **Send notification**. Check the browser and notification history separately from the reported request status.
4. Open **Message** and dismiss it. In **Confirmation**, cancel once and then accept. Only accepting clears the paths.
5. Drag files from a file manager. Verify their order and names, then paste text into the gallery text field to check clipboard independence.
6. Choose **Show tray icon**, click the mint icon and check the activation time. Remove it, register it again and close the app. Check that removal and exit both clear the icon. On desktops without a watcher, verify an error appears and the other controls remain usable.
7. Restart with `-tray-only`. Check that no window appears until you choose **Open**. Edit a value, enable **Show backend in title**, close and reopen via **Pages → Widgets**. Verify the title and value persist. Use **Pages → Desktop** and **Close to tray**. Choose **Quit** with no window. Repeat with `-tray` and quit while the window is on another workspace.
