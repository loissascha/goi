# InteractiveCanvas

[Widgets](README.md) · `InteractiveCanvas(id string, height float32, draw func(*goi.Renderer, goi.Rect, goi.Pointer) error)`

Adds focus, hit testing and pointer capture to [Canvas](canvas.md). `Hovered` tracks the visible area. `Held` continues outside during a drag. `Clicked` includes keyboard activation. Pointer coordinates are **local**: add the canvas origin before drawing.

```go
ui.InteractiveCanvas("marker", 100, func(r *goi.Renderer, b goi.Rect, p goi.Pointer) error {
    if !p.Hovered { return nil }
    mark := goi.Rect{X: b.X+p.X-3, Y: b.Y+p.Y-3, W: 6, H: 6}
    if err := r.SetDrawColor(255, 255, 255, 255); err != nil { return err }
    return r.RenderFillRect(&mark)
})
```
