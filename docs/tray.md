# Tray icons and application lifetime

[Application guide](guide.md) · [Widgets and layout](widgets/README.md)

Tray menus work on Linux with a StatusNotifier host, with the default Cocoa backend on macOS and with the experimental [Win32 backend](win32.md). Other platforms return `desktop.ErrUnsupported` when registering a tray icon.

On Windows, run `go run -tags goiwin32 ./examples/showcase -tray-only`. Check the notification area overflow if the icon is hidden. Left-click to activate and right-click for the menu. Choose **Quit** to remove the icon and stop the app.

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

## Opening, closing and quitting

- **Startup:** call `SetTray` before `App.Run`. The tray is optional. `Run` registers it once and returns an error if registration fails. With no window the loop sleeps without creating a renderer or Wayland connection. Without a tray, arrange for a worker to call `OpenWindow` or `Quit`.
- **Identity:** `AppOptions.ID`, `Name` and `Icon` default the window's `AppID`, `Title` and `Icon`. Window options can override these. The tray uses the same ID and allows title and image overrides. ID defaults to the executable basename and name defaults to ID. `goiwayland` sends the ID to `xdg_toplevel.set_app_id`; match it to the installed `.desktop` filename without the suffix. This does not set GoGPU's OS application identity.
- **Close:** the title-bar close button, `ui.Close()` and `App.CloseWindow()` release the window and renderer. Keep persistent state outside the frame, as with `draft` above. `Options.OnClose` handles window resources, not app shutdown. `QuitOnLastWindowClose: true` exits after the last window closes unless a replacement is queued.
- **Open:** only one window can be active. `OpenWindow` returns false for a duplicate, a nil frame or a stopped app. `CloseWindow` followed by `OpenWindow` queues a replacement after teardown. Opening does not raise an existing window or unminimize it on Wayland.
- **Menu:** `MenuItem` supports `Action`, `Disabled`, `Separator`, nested `Submenu` lists and `Checkable` entries with initial `Checked` state. `OnToggle func(bool)` receives the new state instead of `Action` when provided. The menu structure is fixed at registration. Linux uses `com.canonical.dbusmenu`; the host controls placement and gestures. Watcher restart does not automatically re-register the icon.
- **Threading:** call `App.Run` once on the main goroutine. Tray callbacks run serially with UI frames and may run without a window. Keep them short. `OpenWindow`, `CloseWindow` and `Quit` can also be called from workers. On `goiwayland` they wake the event loop even while drawing is suspended. GoGPU and SDL3 service app requests during their update loops.
- **Quit:** `App.Quit()` closes any window, stops tray dispatch and unregisters the icon before `Run` returns. Stop application-owned workers separately.

## Using desktop.NewTray directly

Tray registration is independent of window and launcher icons. With the lower-level `desktop.NewTray` API, listen for `tray.Activated`, `tray.Actions` and `tray.Done`. Activations coalesce while unread. Each value received from `Actions` is a menu callback to run on your application goroutine. `Done` reports connection closure. The application API above handles these channels for you.

## Try both startup modes

On Linux with a StatusNotifier tray host, try either startup mode:

```sh
CGO_ENABLED=0 go run ./examples/showcase -tray
CGO_ENABLED=0 go run ./examples/showcase -tray-only
```

On macOS, try the [AppKit backend](macos-bringup.md) with software rendering:

```sh
CGO_ENABLED=0 go run ./examples/showcase -tray
CGO_ENABLED=0 go run ./examples/showcase -tray-only
```

`-tray` opens the gallery immediately. `-tray-only` starts with just the mint tray icon. Choose **Open** or **Pages → Desktop** from the tray, close the window and reopen it. **Quit** exits the process.
