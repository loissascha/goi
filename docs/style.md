# Themes and styling

[Application guide](guide.md) · [Widgets and layout](widgets/README.md)

Leave `Options.Theme` nil to use the system appearance when the window opens.
Goi checks the Windows app theme, macOS appearance, or Linux XDG Settings portal.
It defaults to dark when no preference is available. Open windows keep their theme.

Use `theme := goi.HighContrast()` for a high-contrast dark palette. See [visual preferences](accessibility.md#set-visual-preferences) for focus outlines and reduced motion.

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

Use [NewTypeface, FontPicker and Theme.Typeface](widgets/studio.md#fontpicker) to switch fonts within a window. Set `theme.Typeface = primary.WithFallbacks(symbols, other)` to supply [additional glyphs](widgets/studio.md#font-fallback). Build the stack once before the frame loop.

## Presets

Presets return ordinary `LabelStyle` or `ButtonStyle` values using the current
region's theme. Customize the result without changing any other control:

```go
ui.Label("Account", ui.HeadingStyle())
ui.Label("Only you can see these details.", ui.CaptionStyle())
if invalid { ui.Label("Enter an email address.", ui.ErrorStyle()) }

save := ui.PrimaryButton()
save.Radius = 12
ui.Button("save", "Save changes", save)
ui.Button("cancel", "Cancel", ui.OutlineButton())
```

`GhostButton()` has a transparent resting surface. `DangerButton()` and
`ErrorStyle()` use `Theme.Danger`. `PrimaryButton()` uses `Theme.Accent` and
chooses black or white text by contrast unless `Theme.OnAccent` is set.

## Widget styles and scoped defaults

Most controls accept one optional style, or options with a `Style` field when
behavior is configurable. The short calls still use the built-in appearance.
Use `Theme.Styles` to share defaults across a window:

```go
theme := goi.Dark()
theme.Styles = &goi.WidgetStyles{
    Button:    goi.ButtonStyle{Align: goi.AlignCenter, Radius: 10},
    Scrollbar: goi.ScrollbarStyle{Width: 10, Padding: 2},
    TextField: goi.TextFieldStyle{BorderWidth: 1, FocusBorderColor: theme.Accent},
    Table:     goi.TableStyle{RowHeight: 32},
}
// Pass &theme in goi.Options.Theme.
```

Nonzero fields on a call override the corresponding sheet fields. Colors,
paints and nested structs are each a single field. Zero values (including
`false`) inherit. To clear a sheet setting, copy the sheet and reset that
field. Use `goi.Solid(goi.Color{})` for an explicitly transparent paint.
Where a radius or padding inherits a nonzero default, a negative value
requests square corners or no padding. `Surface` supplies shared backgrounds
and outlines for standard interactive controls, underneath widget styles.

```go
ui.Label("Storage", goi.LabelStyle{FontSize: 24, Height: 36})
ui.Label("Choose a destination for saved files.", goi.LabelStyle{
    Text: ui.Theme.Muted, FontSize: 14, Wrap: true, Height: 20,
})
ui.Space(8)
ui.Disabled(path == "", func(body *goi.UI) {
    if body.Button("save", "Save", goi.ButtonStyle{
        Background: goi.Solid(body.Theme.Accent),
        Text: body.Theme.Background, HoverText: body.Theme.Text,
        DisabledBackground: goi.Solid(body.Theme.Surface),
    }) {
        save(path)
    }
})
```

`Disabled` still runs layout. Its controls skip queued actions, pointer hits,
keyboard focus and tab stops, including through panels, splits and scroll
areas. `WithTheme` uses the same scoped layout without adding a surface.
Use the callback's UI for the whole region. A theme copy shares the pointer
to its stylesheet, so copy the sheet too before editing its fields:

```go
compact := ui.Theme
compact.Height, compact.Gap, compact.FontSize = 30, 4, 14
var sheet goi.WidgetStyles
if compact.Styles != nil { sheet = *compact.Styles }
sheet.Button.Radius = -1
compact.Styles = &sheet
ui.WithTheme(compact, func(body *goi.UI) {
    body.Button("browse", "Browse")
})
```

Font sizes are in logical units. Measurement, wrapping, hit testing and glyph
rendering use the same size, including inside panels. The window caches glyphs
by physical size while in use.

See the [widget references](widgets/README.md) for individual options and the
[showcase](../examples/showcase) for working examples. When migrating code
that stores UI methods as function values, include the new variadic parameter
in the type or use a wrapper. Use keyed literals for extensible structs.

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
