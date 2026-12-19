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

## Paths and transforms

Run `go run ./examples/vector` to [edit a shooting star](../../examples/vector/main.go). Drag the circles to adjust the cubic Bézier controls or the squares to move its endpoints. Try **Rotate** and **Zoom**, then hide **Guides**. Add `-renderer gles` on native Linux or `-renderer metal` on native macOS.

Build a `Path` in local coordinates and pass a `Transform` to each draw. This leaf uses a cubic curve for one side and a quadratic for the other:

```go
var leaf goi.Path
leaf.MoveTo(goi.Point{X: -48})
leaf.CubicTo(goi.Point{X: -20, Y: -42}, goi.Point{X: 24, Y: -32}, goi.Point{X: 48})
leaf.QuadTo(goi.Point{Y: 50}, goi.Point{X: -48})
leaf.Close()

ui.Canvas(160, func(_ *goi.Renderer, b goi.Rect) error {
    view := goi.Transform{}.Rotate(-0.4).Translate(b.X+b.W/2, b.Y+b.H/2)
    if err := ui.FillPath(&leaf, goi.Color{R: 62, G: 186, B: 145, A: 255}, view); err != nil {
        return err
    }
    return ui.StrokePath(&leaf, goi.Color{R: 21, G: 92, B: 80, A: 255}, 2, view)
})
```

- Start each contour with `MoveTo`. Add `LineTo`, `QuadTo` or `CubicTo` segments. `Close` connects the end to the start. Segment commands outside a contour are ignored. `Reset` reuses storage. You can rebuild a path between draws in the same frame.
- `FillPath` closes open contours for filling and uses nonzero winding. Reverse the direction of an inner contour to cut a hole. `StrokePath` leaves open ends round and uses round joins. Stroke width is in logical units after transformation. Multiply it by your zoom to scale the stroke with the artwork.
- The zero `Transform` is the identity. Operations return new values in call order: `goi.Transform{}.Scale(z, z).Rotate(angle).Translate(cx, cy)` scales about the origin, rotates clockwise in radians and finally moves the origin to `(cx, cy)`. `view.Apply(point)` gives a window point. Omitting the transform uses window coordinates directly.

Inside `InteractiveCanvas`, add the canvas origin before converting the pointer to local coordinates. A zero scale has no inverse:

```go
if back, ok := view.Inverse(); ok {
    local := back.Apply(goi.Point{X: b.X + p.X, Y: b.Y + p.Y})
    // Compare local with the application's anchors.
    _ = local
}
```

Goi rasterizes antialiased coverage on the CPU at display scale and draws the result through the current renderer. Unchanged draws reuse their images in draw order. The canvas clip limits the raster allocation. Each fill or stroke can occupy up to 8,192 pixels per side and 16,777,216 pixels total, subject to the [shared image atlas limits](images.md#image-lifetime-and-size). Large, frequently changing paths can be expensive. Keep transformed control points within ±1,000,000 physical pixels and propagate drawing errors.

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
