# GroupBox

[Widgets](README.md) · `GroupBox(title string, layout func(*goi.UI), style ...goi.PanelStyle)`

`PanelStyle.Heading` accepts a `LabelStyle`. `HeadingIcon` and `HeadingSeparator` add an icon and a colored rule.

Group related controls under an accent heading with a padded border. Height follows the contents, including nested columns. Use `body` only inside the callback. It inherits the theme and shares IDs with the rest of the window.

```go
ui.GroupBox("Playback", func(body *goi.UI) {
    body.Toggle("monitor", "Monitor signal", &monitor)
    body.Label("Gain (%)")
    body.NumberField("gain", &gain, 0, 100)
})
```

By default, the background is transparent and the square border uses `Theme.Hover` at width 1. Padding follows `Theme.Gap`, with a minimum of 6 on the left and right.

Pass a [PanelStyle](panel.md#panel-style) after the callback to replace those defaults. The heading still uses `Theme.Accent`. For example, to follow the theme's corner radius and padding:

```go
ui.GroupBox("Playback", func(body *goi.UI) {
    body.Toggle("monitor", "Monitor signal", &monitor)
}, goi.PanelStyle{
    Background:  goi.Solid(ui.Theme.Surface),
    BorderColor: ui.Theme.Hover,
    BorderWidth: 1,
    Radius:      ui.Theme.Radius,
    Padding:     ui.Theme.Padding,
})
```

With an explicit style, omitting `BorderWidth` removes the border and omitting `Background` uses `Theme.Surface`. Use `goi.Solid(goi.Color{})` for transparency.

For collapsible sections, use [Disclosure](disclosure.md).
