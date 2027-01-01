# Window controls

[Application guide](guide.md) · [Widgets and layout](widgets/README.md)

For windows that can sleep between changes, see [Options.OnDemand and worker wakeups](editor.md#on-demand-rendering).

Use [`Options.OnCloseRequest`](widgets/window.md#protect-unsaved-changes) to check for unsaved work before teardown.

`Options.MinWidth`, `MinHeight`, `MaxWidth` and `MaxHeight` set windowed size limits in logical pixels. Zero leaves a dimension unconstrained. Goi clamps the initial size to the limits. Set `FixedSize: true` to request a non-resizable window. `Maximized: true` starts maximized and cannot be combined with `FixedSize` or `Fullscreen`. Desktop window managers can override size hints.

```go
w := ui.Window()
state := w.State()
if ui.Button("full", "Toggle fullscreen") {
    w.SetFullscreen(!state.Fullscreen)
}
if ui.Button("save", "Save") {
    w.SetTitle("Notes — saved")
}
```

`ui.Window()` is valid during the frame callback, including in columns. `State()` reports `Title`, `Resizable`, `Focused`, `Maximized` and `Fullscreen`. Desktop state changes are asynchronous. Call `Minimize()`, `Maximize()` or `Restore()` on user actions. `Restore()` requests normal windowed mode. Wayland has no minimized-state query or unminimize request; reopen a minimized window from the desktop.

<a id="wayland-and-cocoa-title-bars"></a>

## Title bars

`goi.DecorationsAuto` (the zero value) uses the native title bar on Win32, Cocoa and X11. On Wayland it asks the compositor for server decorations, falling back to Goi if unavailable or declined. `goi.DecorationsClient` lets Goi draw the title bar outside fullscreen on all four. SDL3 keeps its platform decorations.

On [Win32](win32.md), the system caption follows the Windows app theme at startup. Custom bars use Windows hit testing for dragging and edge resizing.

Try the [window demo](../examples/window/main.go) with a custom gradient bar and left-hand controls, the standard Goi style, or automatic decorations. The [files example](../examples/files/main.go) requests client decorations and loads the [shared theme](style.md#shared-themes). Its default title bar uses `Theme.Header` and `Theme.Divider` when set, falling back to `Surface` and `Hover`.

```sh
CGO_ENABLED=0 go run ./examples/window
CGO_ENABLED=0 go run ./examples/window -standard
CGO_ENABLED=0 go run ./examples/window -auto
```

### Window button placement

Leave `Options.TitleBar` nil for Goi-drawn controls to follow the user's
`appearance.toml` (on Linux, `$XDG_CONFIG_HOME/goi/appearance.toml` or
`~/.config/goi/appearance.toml`). No theme selection or import is required.

```toml
window_buttons = "left"
```

| Value | Layout in left-to-right order |
|---|---|
| `"auto"` or omitted | Desktop preference, then left on macOS and right elsewhere |
| `"left"` | Close, Minimize, Maximize on the left |
| `"right"` | Minimize, Maximize, Close on the right |
| `"close:minimize,maximize"` | Close on the left; Minimize and Maximize on the right |

Custom layouts separate the two sides with `:`. List each button at most
once and include at least one. `"close:"` shows only Close. Fixed-size
windows skip Maximize. Desktop-specific menu buttons and spacers are ignored
when detecting the layout.

On Linux, automatic detection uses KWin's `kwinrc`, GNOME-family, Cinnamon
or MATE `gsettings`, or Xfce's `xfconf-query` according to the active desktop.
GTK 4 and 3 `settings.ini` provide a fallback on desktops without a resolved
layout. When the config root exists and watches are available, open Linux
client bars reload changes to `appearance.toml` and `kwinrc`. An invalid edit
keeps the previous layout; invalid startup settings use the platform default.
Reopen the window for other desktop changes or on Windows and macOS.

To try this, run `go run ./examples/window -standard`. An explicit
`Options.TitleBar` always wins, including a style from `DefaultTitleBar`.
For a custom style that takes a snapshot of the preference, assign the
two slices from `theme.WindowButtons()` to `bar.Left` and `bar.Right`.
The function also returns an error for invalid settings.

### Custom title bars

```go
bar := goi.DefaultTitleBar(goi.Dark())
bar.Height = 46
bar.CenterTitle = true
bar.ButtonRadius = 12
bar.Background = goi.Color{R: 28, G: 37, B: 62, A: 255}
bar.Left = []goi.WindowButton{goi.CloseButton}
bar.Right = []goi.WindowButton{goi.MinimizeButton, goi.MaximizeButton}
opts := goi.Options{
    Title: "Notebook", Decorations: goi.DecorationsClient, TitleBar: &bar,
}
```

Use `ui.Window().State().ClientDecorated` to see which mode is active. The title bar sits above the content: `ui.Height`, canvas coordinates and pointer positions stay content-relative. On macOS, drag the bar to move the window or double-click to zoom and restore. AppKit controls edge resizing, so `ResizeMargin` only applies to Wayland. See [custom drawing and behavior](wayland.md#client-decorations) for paint callbacks and layout details.

See [window and launcher icons](icons.md) and [closing a window to the tray](tray.md).
