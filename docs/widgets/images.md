# Images, backgrounds and panels

[Widgets](README.md) · [Runnable example](../../examples/images/main.go)

Use `Image` for a picture in the layout, `Background` for a layer behind the window's controls, and `Panel` for a group of controls on its own surface. All three work without a canvas.

```sh
go run ./examples/images                 # built-in illustration
go run ./examples/images photo.jpg       # your own PNG or JPEG
```

## Display a picture

Decode the file **once**, before `goi.Run`. Go's standard library uses the blank imports to register the PNG and JPEG decoders.

```go
package main

import (
    "image"
    _ "image/jpeg"
    _ "image/png"
    "log"
    "os"

    "github.com/loissascha/goi"
)

func main() {
    f, err := os.Open("photo.jpg")
    if err != nil {
        log.Fatal(err)
    }
    photo, _, err := image.Decode(f)
    f.Close()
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

You can also pass a generated image, an `image.Image` decoded from embedded bytes, or a subimage. For monochrome SVGs that follow the theme, see [icons](icons.md).

## Window backgrounds

Call `Background` on the root UI **before** your widgets. It fills the content area, including the padding, without moving the layout cursor or receiving input. It stays fixed when the window scrolls. Later calls paint over earlier ones.

```go
ui.Background(goi.ImageBackground(photo))
// Darken the photo so white text remains readable.
ui.Background(goi.Solid(goi.Color{A: 150}))
ui.Theme.Text = goi.Color{R: 255, G: 255, B: 255, A: 255}
ui.Label("Evening in the hills")
```

Each of these returns a `goi.Paint` usable on a window or panel:

- `goi.Solid(color)` fills with one color.
- `goi.LinearGradient(top, bottom)` blends vertically.
- `goi.RadialGradient(center, edge)` blends outward to an ellipse touching all four sides. The corners keep the edge color.
- `goi.ImageBackground(photo, goi.ImageContain)` fits the whole picture instead of cropping it.

`goi.Color` uses straight RGBA channels from 0 to 255. **Set `A: 255` for opaque colors**; omitted alpha is zero. The window starts each frame with `Theme.Background` beneath your layers.

## Panels

`Panel` takes the available width and grows to fit its contents, including the tallest column. Put widgets on the callback's `*goi.UI`:

```go
ui.Panel(goi.PanelStyle{
    Background: goi.LinearGradient(ui.Theme.Surface, ui.Theme.Background),
    Radius:     14,
    Padding:    16,
}, func(card *goi.UI) {
    card.Image(photo, 160, goi.ImageCover)
    card.Label("Evening in the hills")
    if card.Button("preview/close", "Close") {
        card.Close()
    }
})
```

Omit `Background` to use `Theme.Surface`. For a transparent group use `goi.Solid(goi.Color{})`. `Radius` rounds the background only; use `Padding` to keep children clear of the corners. Both default to zero. `Theme.Gap` separates siblings.

Panels nest inside other panels, [columns](columns.md) and [scroll areas](scroll-area.md). Each panel gets a copy of the parent's theme and shares its widget IDs and input. `card.Width` is the inner width after padding. The layout callback runs once. Canvas callbacks inside panels draw after layout, before the outermost `Panel` returns.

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

## Image lifetime and size

Reuse the same decoded image across frames. Goi caches standard Go image pointers while they're in use. Treat their pixels as immutable; supply a **new image** when the picture changes. Custom image values that can't be compared are uploaded on each use.

Fit modes affect display size, not memory use. Resize large originals before passing them to Goi, especially for thumbnail grids. Native renderers pack visible pictures into a shared texture up to 8192 × 8192 pixels, with the first 1024 rows reserved for text and icons. Device limits may be lower. A texture that cannot fit returns an error through `Run` or the drawing helper.
