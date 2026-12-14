# Desktop integrations

Run `CGO_ENABLED=0 go run -tags goicocoa ./examples/showcase` on macOS or `CGO_ENABLED=0 go run -tags goiwayland ./examples/showcase` on Linux and choose **Desktop**. The [showcase code](../examples/showcase/desktop.go) includes worker lifetime, cancellation, tray removal and error reporting.

| API | Availability |
|---|---|
| `ui.Dialog` | All Goi backends. Drawn with the current theme and ordinary keyboard-accessible buttons. |
| `goi.Options.OnDrop` | `goiwayland` and `goicocoa`. Leave nil to reject drops. |
| `github.com/loissascha/goi/desktop` | All Linux builds via D-Bus, and `goicocoa` on macOS. Other builds return `desktop.ErrUnsupported`. |

On Linux, a plain Goi window needs no session bus. File pickers and launching need `org.freedesktop.portal.Desktop` and a working portal backend, notifications need `org.freedesktop.Notifications`, and tray registration needs `org.kde.StatusNotifierWatcher`. Each service can fail independently. A missing Linux service returns its connection or D-Bus error.

On macOS, file panels and tray registration require a running Cocoa loop. Request one panel at a time from a worker. `WithParent` presents it as a sheet on the current window; an expired handle returns an error. Closing the window cancels its pending picker. `NSWorkspace` launches URLs and regular files. Bundled applications request notification permission through UserNotifications. Unbundled executables such as `go run` use macOS’s `osascript display notification` command, so the sender and notification preferences may differ.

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

Tray registration is independent of window and launcher icons. With the lower-level `desktop.NewTray` API, listen for `tray.Activated`, `tray.Actions` and `tray.Done`. Activations coalesce while unread. Each value received from `Actions` is a menu callback to run on your application goroutine. `Done` reports connection closure. The application API below handles these channels for you.

## Application lifetime and tray menus

`goi.Run` still returns when its single window closes. Use `goi.NewApp` when the process should own the tray and outlive its windows. This example starts without a window. Pass a square `image.Image` to `runApp` from `main`.

On `goicocoa`, opening a window makes the app visible in the Dock and Cmd+Tab. Minimizing the window or hiding the app (Cmd+H) keeps it there. Closing the window removes the Dock icon while the menu-bar item stays available. Dock **Quit** and Cmd+Q quit the whole app. `AppOptions.Name` labels the application menu; the installed name and Finder icon come from the `.app` bundle.

The [macOS packaging tutorial](macos-packaging.md) shows how to build a signed `.app`, match its bundle identifier to `AppOptions.ID`, configure a Finder icon and test notification permissions. System quit requests also work during menu-bar-only startup and between windows.

```go
func runApp(icon image.Image) error {
    app := goi.NewApp(goi.AppOptions{
        ID: "io.example.Notes", Name: "Notes", Icon: icon,
    })
    var draft string
    open := func() {
        app.OpenWindow(goi.Options{}, func(ui *goi.UI) {
            ui.TextField("draft", "Type something…", &draft)
            if ui.Button("close", "Close to tray") {
                ui.Close()
            }
        })
    }
    if err := app.SetTray(goi.TrayOptions{
        Activate: open,
        Menu: []goi.MenuItem{
            {Label: "Open", Action: open},
            {Label: "Close window", Action: app.CloseWindow},
            {Separator: true},
            {Label: "Quit", Action: app.Quit},
        },
    }); err != nil {
        return err
    }
    // Call open() here to start with a visible window instead.
    return app.Run()
}
```

- **Startup:** call `SetTray` before `App.Run`. The tray is optional. `Run` registers it once and returns an error if registration fails. With no window the loop sleeps without creating a renderer or Wayland connection. Without a tray, arrange for a worker to call `OpenWindow` or `Quit`.
- **Identity:** `AppOptions.ID`, `Name` and `Icon` default the window's `AppID`, `Title` and `Icon`. Window options can override these. The tray uses the same ID and allows title and image overrides. ID defaults to the executable basename and name defaults to ID. `goiwayland` sends the ID to `xdg_toplevel.set_app_id`; match it to the installed `.desktop` filename without the suffix. This does not set GoGPU's OS application identity.
- **Close:** the title-bar close button, `ui.Close()` and `App.CloseWindow()` release the window and renderer. Keep persistent state outside the frame, as with `draft` above. `Options.OnClose` handles window resources, not app shutdown. `QuitOnLastWindowClose: true` exits after the last window closes unless a replacement is queued.
- **Open:** only one window can be active. `OpenWindow` returns false for a duplicate, a nil frame or a stopped app. `CloseWindow` followed by `OpenWindow` queues a replacement after teardown. Opening does not raise an existing window or unminimize it on Wayland.
- **Menu:** `MenuItem` supports `Action`, `Disabled`, `Separator`, nested `Submenu` lists and `Checkable` entries with initial `Checked` state. `OnToggle func(bool)` receives the new state instead of `Action` when provided. The menu structure is fixed at registration. Linux uses `com.canonical.dbusmenu`; the host controls placement and gestures. Watcher restart does not automatically re-register the icon.
- **Threading:** call `App.Run` once on the main goroutine. Tray callbacks run serially with UI frames and may run without a window. Keep them short. `OpenWindow`, `CloseWindow` and `Quit` can also be called from workers. On `goiwayland` they wake the event loop even while drawing is suspended. GoGPU and SDL3 service app requests during their update loops.
- **Quit:** `App.Quit()` closes any window, stops tray dispatch and unregisters the icon before `Run` returns. Stop application-owned workers separately.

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
