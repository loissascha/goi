# Themes and styling

[Application guide](guide.md) · [Widgets and layout](widgets/README.md)

Leave `Options.Theme` nil to use the system appearance when the window opens.
Goi checks the Windows app theme, macOS appearance, or Linux XDG Settings portal.
It defaults to dark when no preference is available. Open windows keep their theme.

For custom colors, call `goi.PrefersDark()` at startup and pass `Options{Theme: &theme}`.
An explicit theme skips the automatic lookup:

```go
theme := goi.Light()
if goi.PrefersDark() {
    theme = goi.Dark()
    theme.Accent = goi.Color{R: 236, G: 165, B: 80, A: 255}
} else {
    theme.Accent = goi.Color{R: 145, G: 76, B: 10, A: 255}
}
theme.Padding, theme.Gap = 24, 10
theme.Height, theme.FontSize = 44, 18
theme.Radius = 10
```

Use `Options.Scale` for an extra zoom factor. `Options.Font` accepts font bytes (for example via `go:embed`); the default Go Regular font is included. Set `ui.Theme` colors temporarily within a frame to style a section.

## Panels

Use a [panel](widgets/panel.md) to give a group of widgets its own background, padding and rounded corners:

```go
ui.Panel(goi.PanelStyle{
    Background: goi.LinearGradient(ui.Theme.Surface, ui.Theme.Background),
    Radius:     12,
    Padding:    16,
}, func(body *goi.UI) {
    body.Label("Storage")
    body.Label("12 GB available")
})
```

For a solid fill, use `Background: goi.Solid(ui.Theme.Surface)` or pass a custom `goi.Color` to `goi.Solid`. Set `BorderColor: ui.Theme.Hover` and `BorderWidth: 1` for a thin outline.

## Images and backgrounds

Use `ui.Image(photo, 180)` for a row or `ui.Background(goi.ImageBackground(photo))` for wallpaper. Backgrounds paint in declaration order, so put the window background first.

The [image demo](../examples/images/main.go) works without assets. Pass a file to try your own: `go run ./examples/images photo.jpg`. See [images and backgrounds](widgets/images.md) for decoding, fitting and custom drawing.
