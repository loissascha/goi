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

See [images and gradients](images.md#custom-drawing), [custom graphics](../guide.md#custom-graphics) and [InteractiveCanvas](interactive-canvas.md).
