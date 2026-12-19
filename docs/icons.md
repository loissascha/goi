# Window and launcher icons

[Application guide](guide.md) · [Widgets and layout](widgets/README.md)

Pass a square `image.Image` (1–1024 pixels per side), such as a decoded PNG, to `Options.Icon`. Leave it `nil` for the desktop default. The [canvas example](../examples/canvas/main.go) supplies a 64×64 triangle.

```go
opts := goi.Options{
    Title: "Sketch",
    Icon:  icon,
    AppID: "io.example.Sketch", // optional, Wayland app ID or X11 window class
}
```

| Backend | Where the running app can show the icon |
|---|---|
| Browser | `Options.Icon` sets the tab favicon. For [installed apps](web.md#install-and-run-offline), supply a square PNG with `goi-web -pwa -icon icon.png`. |
| GoGPU | X11, including XWayland. Goi scales images of 256 pixels or larger to 128×128 to fit GoGPU's X11 request. The current GoGPU version ignores runtime icons on native Wayland, Windows and macOS. |
| SDL3 | X11, Windows, macOS (application Dock icon) and Wayland with `xdg-toplevel-icon-v1`. |
| Goi X11 | X11 and XWayland window managers supporting `_NET_WM_ICON`. |
| Goi Wayland | Wayland with `xdg-toplevel-icon-v1`. `AppID` defaults to the executable name. |
| Goi Cocoa | macOS application Dock icon while the window is open. `AppOptions.Icon` supplies the default for both the window and the tray; override either with `Options.Icon` or `TrayOptions.Icon`. |
| Goi Win32 | Small and large window icons. `AppOptions.Icon` defaults both the window and tray icons. Embed a separate `.ico` resource for Explorer. |

If the desktop lacks runtime icon support, the app still opens. The desktop decides where icons appear. For an installed launcher, supply its icon separately through a Linux `.desktop` entry, Windows executable resource or macOS app bundle. On `goiwayland`, match the launcher filename to `AppID` (e.g. `io.example.Sketch.desktop`) and set `Icon=` in that file.

See [shipping an application](shipping.md) for installed launchers, [tray icons](tray.md) for background apps and [SVG icons](widgets/icons.md) for controls.
