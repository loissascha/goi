# Images and backgrounds

[Widgets](README.md) · [Runnable example](../../examples/images/main.go)

For interactive preview, use [ImageViewer](image-viewer.md). For multiple color stops, see [GradientEditor and DrawGradient](studio.md).

To combine photos, vector artwork or masks before display, use an [offscreen Surface](surfaces.md).

Use `Image` for a picture in the layout or `Background` for a layer behind the window's controls. Both work without a canvas.

```sh
go run ./examples/images                 # built-in illustration
go run ./examples/images photo.jpg       # your own PNG or JPEG
go run ./examples/images examples/images/logo.svg
```

## Display a picture

`Image` and `StyledImage` use bilinear filtering by default. For crisp pixel art, use `ImageNearest` or set `ImageOptions.Filter` to `goi.ImageFilterNearest`. Try the **Nearest-neighbor sampling** checkbox in the example to compare both modes. SVGs are rasterized at the target size with either setting.

```go
ui.Image(photo, 240, goi.ImageCover)
ui.ImageNearest(sprite, 120)
ui.StyledImage(sprite, 120, goi.ImageOptions{Radius: 8, Filter: goi.ImageFilterNearest})
```

Use `ui.StyledImage(photo, 180, goi.ImageOptions{Fit: goi.ImageCover, Radius: 12, BorderWidth: 1, BorderColor: ui.Theme.Muted})` for rounded images. `Tint` multiplies image colors. The border follows the fitted image.

### Size an image by aspect ratio

`ImageRatio` divides the available width by the supplied **width / height** ratio. At 160 logical units wide, a 2:3 poster reserves 240 units of height. Use a floating-point literal in Go: `2/3` alone evaluates to zero.

```go
ui.ImageRatio(poster, 2.0/3)                   // Show the entire poster.
ui.ImageRatio(preview, 16.0/9, goi.ImageCover) // Crop to fill a wide box.
```

The ratio sets the box size. The optional fit mode controls how the image fills that box, with the same bilinear sampling and `ImageContain` default as `Image`. Pass a nil image while loading to keep the space reserved. A zero, negative or non-finite ratio adds no row.

In a [grid with automatic row heights](collections.md#automatic-grid-row-heights), the box follows the cell's content width. Add a wrapping label below the image and Goi includes both in the row height.

### Loading thumbnails in a worker

For downloaded posters or photos, call `goi.ReadImageNRGBA` from an existing background goroutine. It returns `*image.NRGBA` ready for the image cache. For example, after checking the HTTP status:

```go
defer resp.Body.Close()
poster, err := goi.ReadImageNRGBA(resp.Body)
if err != nil {
    return nil, err
}
return poster, nil
```

Keep network requests and cache eviction in your application. Decode outside the cache lock, publish the result safely and request a redraw for on-demand windows. Reuse the same pointer across frames. No second pixel conversion is needed.

The reader buffers up to 16 MiB of encoded data and accepts at most 16,777,216 pixels. On the [web](../web.md#image-decoding), the call can wait for a browser worker. **Never wait for it in a frame or JavaScript event callback.** For pixel-exact editing, prefer `DecodeImage`: browser decoders can handle color profiles, orientation and transparent pixels differently.

### Loading a local file

Decode the file **once**, before `goi.Run`. `LoadImage` reads PNG, JPEG, GIF and other registered raster formats. Use `goi.DecodeImage(data)` for embedded bytes.

```go
package main

import (
    "log"

    "github.com/loissascha/goi"
)

func main() {
    photo, err := goi.LoadImage("photo.jpg")
    if err != nil {
        log.Fatal(err)
    }
    err = goi.Run(goi.Options{Title: "Preview"}, func(ui *goi.UI) {
        ui.Image(photo, 240)
        ui.Label("Evening in the hills")
    })
    if err != nil {
        log.Fatal(err)
    }
}
```

`Image` uses the available width and reserves the requested height in logical units. The image is centered. Pass an optional third argument to choose how it fits:

| Fit | Result | Useful for |
|---|---|---|
| `goi.ImageContain` | Keeps the whole image visible. Extra space shows the surface underneath. | Logos, photos, previews |
| `goi.ImageCover` | Fills the area and crops opposite edges equally. | Wallpapers, thumbnails |
| `goi.ImageStretch` | Fills the area by scaling width and height independently. | Textures where proportions don't matter |

`Image` and `DrawImage` default to **contain**. `ImageBackground` defaults to **cover**. A nil or empty image draws nothing; an `Image` row still occupies its height.

You can also pass a generated image, an `image.Image` decoded from embedded bytes, or a subimage.

## SVG logos and illustrations

Load the logo once with `goi.LoadSVGImage("logo.svg")` or
`goi.NewSVGImage(data)` for embedded bytes. Check the error before drawing.

```go
logo, err := goi.LoadSVGImage("logo.svg")
if err != nil {
    log.Fatal(err)
}
err = goi.Run(goi.Options{Title: "Logo"}, func(ui *goi.UI) {
    ui.Image(logo, 160, goi.ImageContain)
})
```

`Image`, `StyledImage`, `DrawImage` and image backgrounds preserve SVG
colors and rasterize at display scale. The longest side is limited to 4096
pixels to bound memory use. Other `image.Image` consumers see a raster
based on the viewBox. `currentColor` defaults to black. For theme-aware
controls, see [widget icons](icons.md).

## Window backgrounds

Call `Background` on the root UI **before** your widgets. It fills the content area, including the padding, without moving the layout cursor or receiving input. It stays fixed when the window scrolls. Later calls paint over earlier ones.

```go
ui.Background(goi.ImageBackground(photo))
// Darken the photo so white text remains readable.
ui.Background(goi.Solid(goi.Color{A: 150}))
ui.Theme.Text = goi.Color{R: 255, G: 255, B: 255, A: 255}
ui.Label("Evening in the hills")
```

Each of these returns a `goi.Paint` usable on a window or [panel](panel.md):

- `goi.Solid(color)` fills with one color.
- `goi.LinearGradient(top, bottom)` blends vertically.
- `goi.RadialGradient(center, edge)` blends outward to an ellipse touching all four sides. The corners keep the edge color.
- `goi.ImageBackground(photo, goi.ImageContain)` fits the whole picture instead of cropping it.

`goi.Color` uses straight RGBA channels from 0 to 255. **Set `A: 255` for opaque colors**; omitted alpha is zero. The window starts each frame with `Theme.Background` beneath your layers.

## Custom drawing

Use `BackgroundCanvas` for a custom full-window layer. `DrawPaint` and `DrawImage` also work in [Canvas](canvas.md) and [InteractiveCanvas](interactive-canvas.md). They use window coordinates and respect the current clip.

```go
ui.BackgroundCanvas(func(_ *goi.Renderer, b goi.Rect) error {
    if err := ui.DrawPaint(goi.RadialGradient(ui.Theme.Hover, ui.Theme.Background), b); err != nil {
        return err
    }
    corner := goi.Rect{X: b.X + b.W - 120, Y: b.Y + 20, W: 100, H: 100}
    return ui.DrawPaint(goi.ImageBackground(photo), corner, 12)
})
```

For square corners you can simply call `ui.DrawImage(photo, corner, goi.ImageCover)`. For textured triangles, borrow `tex, err := ui.ImageTexture(photo)` and pass `tex` to `r.RenderGeometry`. Use `TexCoord` from `(0,0)` at the top left to `(1,1)` at the bottom right and white vertex colors (`R`, `G`, `B`, `A` all `1`) to preserve the image colors. The texture belongs to Goi; don't modify, destroy or keep it after the frame.

## Bilinear filtering

For canvas drawing, use `DrawImageLinear` for the same smoothing as `Image`. The optional fit argument works like `DrawImage` and defaults to `ImageContain`. `DrawImage` and `ImageBackground` retain their existing renderer defaults. For an interactive preview, set `ImageViewerOptions{Smooth: true}`. Leave **Smooth** off for pixel art.

```go
ui.Canvas(240, func(_ *goi.Renderer, bounds goi.Rect) error {
    return ui.DrawImageLinear(photo, bounds, goi.ImageCover)
})
```

GLES and Metal sample four neighboring pixels and weight their colors by alpha. Each draw clamps samples to its own atlas rectangle. You can draw the same image with different filters in one frame. Ordinary images, text and overlays keep their existing sampling.

For sources wider or taller than 2,048 pixels, the GPU path can upload just the visible source region, rounded out to 256-pixel boundaries with room for neighboring samples. Small pans within that region reuse the upload. A region change or `DynamicImage` update can refresh the entire region. This still requires an application-supplied `image.Image`; Goi does not stream tiles from disk.

Software and SDL3 cache CPU-resampled previews. In scrolling views, small uncropped images with standard immutable sources can reuse the full scaled thumbnail as the visible portion changes. This cache holds up to 16 MiB of scaled pixels per window and drops unused thumbnails after the frame. Reuse the same decoded image pointer to benefit.

Other images use a preview of the visible destination. This fallback also handles oversized GPU regions (over 16 megapixels or too large for the atlas). Canvas previews are reused in draw order; the viewer uses its widget ID. Large moving views cost more on the CPU. Strong reductions may differ between renderers because bilinear sampling has no mipmaps. Normal texture limits apply to the preview itself.

Tinted or rounded `StyledImage` widgets also use the cached CPU preview for bilinear filtering. Rounded images cache the full fitted rectangle so clipping preserves their corners.

Compare the same [Studio](../../examples/studio/main.go) scene:

```sh
go run ./examples/studio -renderer software -smooth
go run ./examples/studio -renderer gles -smooth   # native Linux
go run ./examples/studio -renderer metal -smooth  # native macOS
```

Wheel over the sun, pan, toggle **Smooth** and change a sky color. Check the original pixel readout and the caption while zoomed. Use **1:1** to restore physical pixel size.

## Image lifetime and size

Reuse the same decoded image across frames. Goi caches standard Go image pointers while they're in use. Treat their pixels as immutable; supply a **new image** when the picture changes. Custom image values that can't be compared are uploaded on each use.

### Frequently changing pixels

For a preview, video frame or painting, keep a fixed-size buffer and wrap it once:

```go
pixels := image.NewNRGBA(image.Rect(0, 0, 800, 640))
preview := goi.NewDynamicImage(pixels)
// In the frame, before drawing the image:
if changed {
    renderInto(pixels)
    preview.MarkDirty()
}
ui.Image(preview, 320)
```

`MarkDirtyRect(region)` limits the source copy to the union of changes in source coordinates. Use `MarkDirty()` after a full render. Both take effect on the next use in a new frame. `DrawImage` and `ImageTexture` accept the same wrapper. Keep the buffer stable during the frame; transfer worker results to the frame goroutine before updating it. Create a new wrapper when resizing.

`*image.NRGBA` avoids conversion and supports allocation-free native atlas updates. Native renderers and SDL dynamic images default to nearest sampling. `DrawImageLinear` also accepts `DynamicImage`. GLES and SDL can upload subregions. Atlas growth, relocation or other renderers may require larger transfers or full redraws. Run `go test . -bench=BenchmarkViewportPixels -benchmem` to measure CPU placement separately from presentation.

Fit modes affect display size, not memory use. Resize large originals before passing them to Goi, especially for thumbnail grids. Native renderers pack visible pictures into a shared texture up to 8192 × 8192 pixels, with the first 1024 rows reserved for text and icons. Device limits may be lower. A texture that cannot fit returns an error through `Run` or the drawing helper.
