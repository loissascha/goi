# ColorPicker

[Widgets](README.md) · `ColorPicker(id string, value *goi.Color, options ...goi.ColorPickerOptions) bool`

`EditHex` adds a field accepting `#RRGGBBAA` (the hash is optional). `HideAlpha` preserves the existing alpha and uses `#RRGGBB`. `PreviewHeight` changes the swatch row.

Edit red, green, blue and alpha independently. Drag a channel or use Tab to focus it, Left/Right for one-unit changes and Home/End for 0/255. The preview shows the color over black and white alongside its `#RRGGBBAA` value. The method returns true when the color changes.

```go
var accent = goi.Color{R: 105, G: 203, B: 183, A: 255}

func frame(ui *goi.UI) {
    ui.ColorPicker("accent", &accent)
    ui.Theme.Accent = accent
    ui.Progress(0.75)
}
```

`goi.Color` is `color.NRGBA`: use `A: 255` for opaque colors. The zero value is transparent. Reserve IDs under `id+"/"` for the four channel controls.
