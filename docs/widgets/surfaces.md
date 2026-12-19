# Offscreen surfaces, masks and blend modes

[Application guide](../guide.md) · [Drawing paths](canvas.md#paths-and-transforms) · [Afterglow example](../../examples/layers/main.go)

Run `go run ./examples/layers`. Drag the spotlight from the sun to the lake, turn off **Alpha mask**, choose **Screen** and lower **Opacity**. Compare **Multiply** and **Difference**. **Reset** restores the original composition. Add `-renderer gles` on native Linux or `-renderer metal` on native macOS to change how the preview is displayed.

## Build a preview

`goi.NewSurface(width, height)` creates a transparent, CPU-backed image in pixels. You can use it without a window. Keep your original layers, stacking order and undo history in the application. Allocate a preview once and rebuild it from the originals when the document changes:

```go
func rebuild(dst *goi.Surface, base, light, mask image.Image, opacity float32) error {
    dst.Clear(goi.Color{})
    if err := dst.Composite(base, image.Point{}, 1); err != nil {
        return err
    }
    return dst.Composite(light, image.Point{}, opacity, goi.CompositeOptions{
        Mode: goi.BlendScreen, Mask: mask,
    })
}
```

`Composite` places the top-left pixel of the source at the destination `image.Point`. It clips to the surface, including for negative offsets. There is no scaling. Pass opacity from 0 (invisible) to 1 (full strength). Invalid opacity or mode returns an error before drawing. Use `Clear` to replace pixels, including transparent ones. Normal blending skips transparent source pixels.

`Surface.Image()` returns the same live [DynamicImage](images.md#frequently-changing-pixels) across edits. Finish editing before the first UI draw using that image in a frame. Changes automatically mark the affected rectangle. Draw it in a canvas or pass it to `ImageViewer`:

```go
ui.Canvas(280, func(_ *goi.Renderer, b goi.Rect) error {
    return ui.DrawImageLinear(preview.Image(), b)
})
```

For file export, pass `preview.Image()` to `png.Encode`. Synchronize access if using workers; avoid concurrent writes during display or encoding. For an independent copy, composite the image into a fresh transparent surface at full opacity.

## Make a mask from a path

`Mask` accepts any `image.Image`. Only alpha matters: opaque black and opaque white both reveal the source. Use `image.Alpha` for a grayscale coverage map. A nil mask reveals everything. Source and mask align at their respective `Bounds().Min`, including subimages. Coverage outside the mask is zero. Effective alpha is source alpha × mask alpha × opacity.

`Surface.FillPath` and `Surface.StrokePath` use [the canvas path rules](canvas.md#paths-and-transforms) in surface pixels. For example, reveal a photo through a curved strip:

```go
func reveal(dst *goi.Surface, photo image.Image) error {
    size := photo.Bounds().Size()
    mask, err := goi.NewSurface(size.X, size.Y)
    if err != nil {
        return err
    }
    w, h := float32(size.X), float32(size.Y)
    var curve goi.Path
    curve.MoveTo(goi.Point{Y: h * .7})
    curve.QuadTo(goi.Point{X: w * .5}, goi.Point{X: w, Y: h * .7})
    if err := mask.StrokePath(&curve, goi.Color{A: 255}, h * .3); err != nil {
        return err
    }
    return dst.Composite(photo, image.Point{}, 1, goi.CompositeOptions{Mask: mask.Image()})
}
```

## Choose a blend mode

The color modes use source-over alpha. Only overlapping coverage uses the blend function. Colors are mixed in encoded RGB and stored as 8-bit straight-alpha NRGBA.

| Mode | Effect |
|---|---|
| `BlendNormal` (default) | Paint the source over the destination. |
| `BlendMultiply` | Darken by multiplying channels; white leaves colors unchanged. |
| `BlendScreen` | Lighten by multiplying inverse channels; black leaves colors unchanged. |
| `BlendOverlay` | Multiply dark destination channels and screen light ones to increase contrast. |
| `BlendDarken`, `BlendLighten` | Choose the lower or higher value per channel. |
| `BlendDifference` | Take absolute channel differences. Useful for comparing aligned opaque images. |
| `BlendErase` | Reduce destination alpha by the effective source coverage. Source color is ignored. |

Use the surface's own `Image()` as a source or mask for a snapshot of the affected area before that operation. For repeated edits, keeping separate originals avoids accumulating rounding and opacity changes.

## Size and performance

Each surface uses four bytes per pixel, up to 8,192 pixels per axis and 16,777,216 pixels total (64 MiB). Paths, format conversion and self-copies may need temporary storage. [Renderer atlas limits](images.md#image-lifetime-and-size) apply when displaying the result. Prefer `*image.NRGBA` layers and `*image.Alpha` masks. `go test . -run '^$' -bench BenchmarkSurfaceComposite -benchmem` measures compositing separately from presentation.
