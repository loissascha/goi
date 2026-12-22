# Desktop integrations

[Application guide](guide.md) · [Widgets and layout](widgets/README.md)

Run `go run ./examples/showcase` on Windows, macOS or Linux and choose **Desktop**. The [showcase code](../examples/showcase/desktop.go) includes worker lifetime, cancellation, tray removal and error reporting.

Use `desktop.OpenDocuments` and `desktop.SaveDocument` across desktop, [browser](web.md#files-and-browser-services), [Android](android.md#open-save-and-share-documents) and [iOS](ios.md#files-network-and-media). Read a selected file on a worker with `doc.ReadAll(ctx, limit)` and use `doc.DisplayName()` for its label. Browser saves request a download. Android and iOS use system pickers and also support `desktop.ShareDocument`. The path-based examples below need native filesystem access.

| API | Availability |
|---|---|
| `ui.Dialog` | All Goi backends. Drawn with the current theme and ordinary keyboard-accessible buttons. |
| `goi.Options.OnDrop` | Wayland, X11, Cocoa and Win32. Leave nil to reject drops. |
| [`ui.DragFiles`](#drag-files-out) | Native Wayland, X11, Cocoa and Win32. Check `ui.Window().State().CanDragFiles`. |
| `github.com/loissascha/goi/desktop` | Desktop services use D-Bus on Linux, Cocoa on macOS and [Win32](win32.md) on Windows. [Clipboard support](#clipboard) also includes SDL3. |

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

## Folders and recent paths

`FileDialog.InitialDirectory` suggests an absolute starting folder to `OpenFiles` and `SaveFileWithOptions`. An empty value leaves placement to the desktop. Relative paths, invalid UTF-8 and NUL are rejected. Portals and native pickers may ignore the hint. Use `Directory: true` for folders and `Multiple: true` for multiple selections. Save takes a single filename. Directory mode cannot use extension filters.

```go
// Worker: capture lastFolder and the parent handle before starting.
paths, err := desktop.OpenFiles(desktop.WithParent(ctx, parent), desktop.FileDialog{
    Title: "Choose assets", Multiple: true, InitialDirectory: lastFolder,
})
```

Keep `var recent desktop.RecentPaths` in application state. On the UI goroutine, after a successful operation, call `recent.Add(path, 8)` for each path. Iterate newest first, use `recent.Remove(path)` to forget one, and assign `nil` to clear. Both methods return whether the list changed. `Add` accepts absolute paths, cleans them lexically and compares case-sensitively. A nonpositive limit uses ten entries. This slice is local to your app. Choose whether to persist it and revalidate paths before opening; no file is inspected or deleted.

## Clipboard

Import `github.com/loissascha/goi/desktop`. Use a worker and a context with a timeout, especially when another app owns the clipboard. **Each write replaces the system clipboard.** Request a specific format only in response to a user action.

On the web, text and PNG access depend on browser support, secure context and permissions. File-reference exchange requires a desktop backend.

| Read | Write | Payload |
|---|---|---|
| `ReadText(ctx)` | `WriteText(ctx, text)` | UTF-8 string. Win32 uses Unicode text and converts CRLF to LF on read. |
| `ReadImage(ctx)` | `WriteImage(ctx, img)` | `image.Image` encoded as PNG, including transparency. |
| `ReadFiles(ctx)` | `WriteFiles(ctx, paths)` | `[]string` of absolute local paths. File contents stay on disk. |

```go
// Inside a worker; results is a buffered channel of your result type.
ctx, cancel := context.WithTimeout(parentCtx, 5*time.Second)
defer cancel()
paths, err := desktop.ReadFiles(ctx)
results <- selection{paths: paths, err: err}
wake.RequestRedraw()
```

Treat pasted paths as untrusted input. Local URI lists use percent encoding and CRLF, support spaces and Unicode, and ignore comments, malformed entries and remote hosts. Windows accepts local drive paths. Supply 1–65,536 paths. Goi does no cut, move, overwrite or permission check. Your app decides what to do with the result.

| Backend | Exchange and ownership |
|---|---|
| Native X11 | A separate unmapped X11 window serves `TARGETS`, UTF-8, `image/png` or `text/uri-list` and incremental transfers. Ownership ends on replacement or process exit. No `xclip` required. |
| Native Wayland | A running Goi window uses its seat, recent key or click serial and `wl_data_device_manager`. The window loop services nonblocking pipes. A read can be canceled on focus loss or close. Issue one request at a time. Selection persistence after exit depends on the compositor or clipboard manager. |
| Native Cocoa | `NSPasteboard` uses `public.utf8-plain-text`, `public.png` and individual `public.file-url` items. |
| Native Win32 | `CF_UNICODETEXT`, Unicode `CF_HDROP` and registered `PNG`. If PNG is absent, reads try `CF_DIBV5` then `CF_DIB`. Writes also offer a 32-bit `CF_DIBV5` when it fits. |
| SDL3 window | Workers submit MIME requests to the SDL main thread. The OS driver determines available formats. Data providers can block the main thread during reads. Use a worker even for text. |
| Other builds | Linux uses `wl-copy`/`wl-paste` or `xclip` when no matching native service is active. macOS fallback uses `pbcopy`/`pbpaste` for text. Unsupported combinations return `ErrUnsupported`. |

Native X11 and Wayland also read `x-special/gnome-copied-files` when a URI list is absent. They offer this additional format with a `copy` header for lists that fit (up to 1 MiB on Wayland). A pasted `cut` header never authorizes deletion. Windows bitmap conversion supports uncompressed 24-bit BGR, opaque 32-bit BGRX and standard 32-bit BGRA bitfields with explicit alpha. Indexed images, embedded profiles and custom masks are unsupported.

Native providers can distinguish `ErrClipboardFormat` from `ErrUnavailable` (missing service or input serial). Helpers may report command errors for a missing format. Cancellation cannot undo an ownership change or interrupt every OS call. See [field shortcuts](widgets/menu-bar.md#keyboard-shortcuts).

Transfers are limited to 64 MiB, images to 16,384 pixels per side and 32 megapixels. PNG encoding and decoding are synchronous within the worker. Keep the image stable until the call returns. See [worker wakeups](editor.md#redraws).

## Try desktop exchange

Run `go run ./examples/exchange` from the repository root. Start with expendable clipboard contents. The [example](../examples/exchange/main.go) uses `Options.OnDemand`, one worker at a time, a buffered result channel and `Waker.RequestRedraw`.

1. Copy the sample note, paste into another editor and copy back a multilingual line. Press **Paste text**.
2. Copy the transparent gradient, paste into a PNG-capable editor and paste a PNG back. Zoom with the wheel. The demo limits previews to 4,096 pixels per side and text to 1 MiB.
3. Choose **Folder**, then **Files** (Ctrl/Cmd+O). The last picker location seeds the next dialog. Cancel once. Drop two local paths or paste a file manager selection.
4. Choose a recent path. **Copy files** publishes that selection. **Clear list** forgets history for this session; it leaves the current selection intact.
5. Leave the window idle. Hover **Files** for delayed help, then complete a copy. The toast should disappear without mouse movement. Try resizing and closing while a request is pending.
6. With files selected, drag **Drag files out** into a second native instance. Verify the count and names. Repeat with Escape and an unresponsive destination. Check that the clipboard still contains its previous value.
7. Move between displays of different densities. Check the scale label, text selection and pointer alignment. Enter fullscreen, disconnect the secondary display if convenient, and restore the window.

## Drag files out

```go
if ui.Window().State().CanDragFiles && len(selected) > 0 {
    ui.Button("export", "Drag files out")
    if ui.DragFiles("export", selected) {
        status = "Offered files for copying"
    }
}
```

Declare `DragFiles(id string, paths []string) bool` after the source widget every frame, in the same ID scope. Use a dedicated handle when other gestures already own a row. The primary button must still be held after moving four logical pixels. A successful handoff ends widget capture and suppresses the click. Calling it inside the button's click handler is too late.

Supply absolute local paths. The snapshot is limited to 65,536 references and 1 MiB encoded as a URI list. `false` covers an inactive gesture, invalid data, an unavailable backend or a refused start. `true` means Goi handed off a copy offer. The destination may reject it, copy files or open them. Never use the return value to delete originals or mark an export complete. The system clipboard is independent.

| Backend | Handoff |
|---|---|
| X11 | Direct XDND v3–5 targets, `XdndActionCopy` and a separate `XdndSelection`. Escape cancels before release. Five-second timeout after release. Proxy-only targets are unsupported. |
| Wayland | Requires `wl_data_device_manager` and the current pointer press serial. Uses implicit copy with data device v1/v2. The compositor controls cancellation. |
| Cocoa | AppKit drag session with one file URL per item. |
| Win32 | Explorer shell items and a copy-only `SHDoDragDrop` call. The native drag loop runs synchronously. Paths must resolve. |
| SDL3 | Use [clipboard file references](#clipboard) where available. No outgoing drag source. |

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

Set `Options.OnDrop: func(paths []string) { selected = paths }` to receive incoming files or folders before the next UI callback on the window goroutine. Cocoa reads `public.file-url` items from the drag pasteboard, independently of the clipboard. Wayland reads `text/uri-list` over a nonblocking pipe with a 1 MiB limit and a five-second deadline. Both decode local UTF-8 `file:` URLs and skip remote or malformed entries. Empty results produce no callback. Paths are not opened automatically. The destination is window-wide. See [outgoing copy gestures](#drag-files-out).

## Showcase checks

1. Pick a file with spaces or non-ASCII characters, pick several files, then a folder. Check the displayed paths. Dismiss a picker and verify the previous selection remains. Try **Cancel request** when the parent is interactive.
2. Use **Save as…** and choose a new filename. Verify that only the path changes. Select an existing file before testing **Open first selected file**.
3. Use **Open go.dev** and **Send notification**. Check the browser and notification history separately from the reported request status.
4. Open **Message** and dismiss it. In **Confirmation**, cancel once and then accept. Only accepting clears the paths.
5. Drag files from a file manager. Verify their order and names, then paste text into the gallery text field to check clipboard independence.
6. Choose **Show tray icon**, click the mint icon and check the activation time. Remove it, register it again and close the app. Check that removal and exit both clear the icon. On desktops without a watcher, verify an error appears and the other controls remain usable.
7. Restart with `-tray-only`. Check that no window appears until you choose **Open**. Edit a value, enable **Show backend in title**, close and reopen via **Pages → Widgets**. Verify the title and value persist. Use **Pages → Desktop** and **Close to tray**. Choose **Quit** with no window. Repeat with `-tray` and quit while the window is on another workspace.
