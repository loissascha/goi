# SVG icons

[Widgets](README.md) · [Label](label.md) · [Button](button.md) · [Canvas](canvas.md)

Import `_ "embed"` and put an SVG file next to your Go source. Parse it once
before calling `goi.Run`, then reuse the icon in every frame.

```go
//go:embed save.svg
var saveSVG []byte

func main() {
    save, err := goi.NewSVGIcon(saveSVG)
    if err != nil {
        log.Fatal(err)
    }
    err = goi.Run(goi.Options{Title: "Icons"}, func(ui *goi.UI) {
        ui.Icon(save, 32)
        ui.IconLabel(save, "Local copy")
        if ui.IconButton("save", save, "Save") {
            ui.Toast("Saved", 0)
        }
        if ui.IconButton("quick", save, "") {
            ui.Toast("Quick save", 0)
        }
        ui.Tooltip("quick", "Quick save")
    })
    if err != nil {
        log.Fatal(err)
    }
}
```

`Icon` reserves the requested height and aligns left. Labels and buttons use
`Theme.FontSize` and `Theme.Gap`. An empty button label centers the icon;
use a [fixed column](split.md) for a compact toolbar button. All default to `Theme.Text`.

Pass `IconStyle{Tint: c, Align: goi.AlignRight}` to `Icon`. `IconLabel` and `IconButton` take `LabelStyle` and `ButtonStyle` respectively. Both support `IconSize`, `IconTint`, `IconGap` and `TrailingIcon`; alignment positions the icon and text together.

For custom placement and color, use window coordinates inside a canvas:

```go
ui.Canvas(48, func(_ *goi.Renderer, bounds goi.Rect) error {
    return ui.DrawIcon(save, bounds, ui.Theme.Accent)
})
```

Use simple SVGs with a `viewBox`, paths or basic shapes, like the
[showcase checkmark](../../examples/showcase/check.svg). Goi uses the SVG
subset supported by `oksvg`. It preserves aspect ratio and opacity, replacing
all colors (including `currentColor`) with a single tint. Each window caches
the masks at display scale, up to 128 pixels per side. Larger icons scale up
from that resolution.
