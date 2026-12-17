# Canvas

[Widgets](README.md) · `Canvas(height float32, draw func(*goi.Renderer, goi.Rect) error)`

Reserve a clipped drawing area. Coordinates are window-relative. Borrow the renderer only during drawing, restore changed render state and propagate errors. A completely hidden canvas can skip its callback.

```go
ui.Canvas(80, func(r *goi.Renderer, b goi.Rect) error {
    if err := r.SetDrawColor(45, 80, 120, 255); err != nil { return err }
    return r.RenderFillRect(&b)
})
```

Use `ui.DrawImage(img, b)` or `ui.DrawPaint(paint, b, radius)` to draw inside the current clip. For a full-window layer, call `ui.BackgroundCanvas` before declaring widgets. Inside a panel the drawing callback runs after the panel layout is known.

See [images and gradients](images.md#custom-drawing), [custom graphics](../graphics.md) and [InteractiveCanvas](interactive-canvas.md).

## Drawing helpers

`MeasureText(text, style...)` returns a `Rect` with advance width and line
height in logical units. It works during layout and drawing and never advances
the cursor. Explicit newlines are measured; `Wrap` uses the region width.

```go
ui.Canvas(80, func(_ *goi.Renderer, b goi.Rect) error {
    if err := ui.DrawRect(b, ui.Theme.Surface, 8); err != nil { return err }
    if err := ui.DrawBorder(b, ui.Theme.Muted, 1, 8); err != nil { return err }
    style := ui.HeadingStyle()
    style.Align = goi.AlignCenter
    return ui.DrawText("Overview", b, style)
})
```

`DrawText` fits text into window-coordinate bounds, centering a single line
vertically. With `Wrap` it breaks at the supplied width. `DrawLine(from, to,
color, width)` uses two `goi.Point` endpoints. `DrawCircle(center, radius, color)`
fills a circle. `DrawRect` and `DrawBorder` take an optional final corner
radius. All honor the canvas clip and return drawing errors.
