# Panel

[Widgets](README.md) · `Panel(style goi.PanelStyle, layout func(*goi.UI))`

`PaddingX` and `PaddingY` override `Padding` independently (negative removes padding on that axis). `MinHeight` includes padding.

Use a panel to group related widgets on a shared background. For example, a settings section can keep its heading and controls together. Declare `showGrid` and `snapToGrid` as booleans outside the frame callback.

```go
ui.Panel(goi.PanelStyle{
    Background:  goi.Solid(goi.Color{R: 30, G: 35, B: 45, A: 255}),
    BorderColor: ui.Theme.Hover,
    BorderWidth: 1,
    Padding:     16,
    Radius:      12,
}, func(body *goi.UI) {
    body.Label("Grid settings")
    body.Checkbox("grid/show", "Show grid", &showGrid)
    body.Checkbox("grid/snap", "Snap to grid", &snapToGrid)
})
```

For a built-in heading and border, use [GroupBox](group-box.md).

## Layout

A panel takes the available width and grows to fit its contents, including the tallest column. `body.Width` gives you the inner width after padding. `Theme.Gap` separates sibling widgets.

Panels can nest inside other panels, [columns](columns.md) and [scroll areas](scroll-area.md). Each panel gets a copy of the parent's theme and shares its widget IDs and input. Use `body` only inside the layout callback, which runs once. [Canvas](canvas.md) callbacks draw after layout, before the outermost `Panel` returns.

## Panel style

- `Padding` adds space on all sides of the contents. It defaults to zero.
- `Radius` rounds the background and border. It defaults to zero and does not clip children.
- Set `BorderColor` and a positive `BorderWidth` to draw a border. The default width is zero. The border draws inside the panel over its contents without changing layout. Use padding to keep widgets clear of the border and corners.
- `Background` defaults to `Theme.PanelColor()`, the explicit panel fill or the midpoint between window and control surfaces. Choose a [solid color, gradient or image](images.md#window-backgrounds), or use `goi.Solid(goi.Color{})` for a transparent group.
