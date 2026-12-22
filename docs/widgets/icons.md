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
use a [fixed column](split.md) for a compact toolbar button. The default tint follows the text color.

Pass `IconStyle{Tint: c, Align: goi.AlignRight}` to `Icon`. `IconLabel` and `IconButton` take `LabelStyle` and `ButtonStyle` respectively. Both support `IconSize`, `IconTint`, `IconGap` and `TrailingIcon`; alignment positions the icon and text together.

For custom placement and color, use window coordinates inside a canvas:

```go
ui.Canvas(48, func(_ *goi.Renderer, bounds goi.Rect) error {
    return ui.DrawIcon(save, bounds, ui.Theme.Accent)
})
```

## Colors and theming

`goi.IconAuto` is the default. A `fill="#ff9900"` stays orange while a
`stroke="currentColor"` follows the tint. A shape with no fill specified
uses SVG's default black fill. `goi.IconOriginal` resolves `currentColor`
to black. To keep the old behavior for an existing fixed-color asset, use
`goi.IconMonochrome` or change the SVG paint to `currentColor`.

```go
ui.Icon(logo, 48)
ui.Icon(logo, 48, goi.IconStyle{Mode: goi.IconMonochrome, Tint: ui.Theme.Accent})
ui.IconLabel(logo, "Account", goi.LabelStyle{IconMode: goi.IconOriginal})
ui.IconButton("brand", logo, "Home", goi.ButtonStyle{IconMode: goi.IconOriginal})
```

`goi.LoadSVGIcon("save.svg")` loads from disk. For a wide logo or large
illustration, see [SVG images](images.md#svg-logos-and-illustrations).
Goi supports the SVG subset handled by `oksvg`. It caches monochrome masks
up to 128 physical pixels per side and scales them for larger widgets.
Full-color artwork uses the image cache.

## Optional Lucide icons

Import `github.com/loissascha/goi/icons/lucide` for a
[small collection](../../icons/lucide/icons.go) of embedded icons.
Include the [license notices](../../icons/lucide/LICENSE) when distributing them.

```go
ui.Icon(lucide.Home, 24)
ui.IconLabel(lucide.Folder, "Documents")
if ui.IconButton("save", lucide.Save, "Save") {
    ui.Toast("Saved", 0)
}
```
