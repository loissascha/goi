# ImageViewer

[Widgets](README.md) · [Studio example](../../examples/studio/main.go) · [Static and dynamic images](images.md)

Keep one `goi.ImageView` per view. Its zero value fits the whole image and follows resizes.

```go
if ui.Button("fit", "Fit") {
    view = goi.ImageView{}
}
r := ui.ImageViewer("photo", img, 320, &view, goi.ImageViewerOptions{
    Smooth: smooth,
    Overlay: func(v *goi.UI, r goi.ImageViewResult) error {
        return v.DrawBorder(r.Image, v.Theme.Accent, 1)
    },
})
if r.Inside {
    ui.Label(fmt.Sprintf("%d, %d  %s", r.Pixel.X, r.Pixel.Y, goi.Hex(r.Color)))
}
```

Drag with the left or middle button to pan. The viewer captures the wheel: vertical movement zooms around the pointer and horizontal movement pans. With focus, arrows pan, Home fits and Enter centers at one physical pixel per source pixel.

`Pan` is a logical offset from center. A positive `Zoom` fixes logical units per source pixel; `r.Zoom` reports the effective value even in fit mode. Use `1/ui.Scale()` for 1:1, and `MinZoom`, `MaxZoom` and `Background` to customize the view.

`Viewport` and the full, unclipped `Image` rectangle use window coordinates. `Pointer` is local to the viewport. When `Inside` is true, `Pixel` includes `img.Bounds().Min` and `Color` is the original straight-alpha pixel, independent of overlays and filtering. To draw over pixel `p`, subtract `img.Bounds().Min`, multiply by `r.Zoom`, then add the image origin.

`Overlay` runs under the viewport clip and may be deferred or skipped. Use it only for drawing. Nearest sampling is the default. `Smooth` resamples the visible region on the CPU using approximate bilinear interpolation. It caches the result between unchanged frames; large moving views cost more. Use [DynamicImage](images.md#frequently-changing-pixels) and mark changes before drawing mutable pixels. Renderer image and atlas limits still apply.
