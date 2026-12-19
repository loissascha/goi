# ColorPicker

[Widgets](README.md) · `ColorPicker(id string, value *goi.Color, options ...goi.ColorPickerOptions) bool`

Run `go run ./examples/colors` to try the [three layouts with a shared color](../../examples/colors/main.go). For a toolbar or property inspector, start with a compact swatch:

```go
var accent = goi.Color{R: 105, G: 203, B: 183, A: 255}

func frame(ui *goi.UI) {
    ui.ColorPicker("accent", &accent, goi.ColorPickerOptions{
        Mode: goi.ColorPickerCompact, HideValue: true,
    })
    ui.Theme.Accent = accent
    ui.Progress(0.75)
}
```

Click the swatch or press Enter or Space when focused. Drag inside the wheel to select a hue and saturation. Red is at the top; the center is neutral. The vertical strip adjusts brightness. The horizontal strip and **A** field adjust opacity. The checkerboard shows transparency. `goi.Color` is `color.NRGBA`: set `A: 255` for opaque colors. The zero value is transparent.

## Choose a layout

| `Mode` | Controls |
|---|---|
| `ColorPickerSliders` (default) | Click the preview or press Enter on a channel to open the wheel. Drag each RGBA channel or use Left/Right and Home/End. `EditHex: true` also puts an editable hex field below the sliders. |
| `ColorPickerCompact` | One preview row. `HideValue: true` hides the hex label. Use a fixed-width column to limit the swatch width. |
| `ColorPickerExpanded` | The wheel, value strip, preview and manual inputs stay visible inline. |

`PreviewHeight` sets the preview row height in slider and compact modes. `PickerSize` sets the preferred wheel or square side (default 200 logical units). The editor fits the available width. Popups stay inside the window and scroll when space is short.

```go
ui.ColorPicker("paint", &paint, goi.ColorPickerOptions{
    Mode: goi.ColorPickerExpanded, Shape: goi.ColorSquare,
    Format: goi.ColorHSV, PickerSize: 240,
    Palette: []goi.Color{goi.HSV(20, .8, 1), goi.HSL(175, .7, .45)},
})
```

`ColorSquare` puts saturation on the horizontal axis and brightness on the vertical axis, with hue on the separate strip. Use Tab to move between controls. Left/Right change hue on the wheel or saturation on the square. Up/Down change saturation on the wheel or brightness on the square. The picker remembers the last hue through gray and black while the ID remains present. Selecting directly on the wheel at black starts at full brightness.

## Manual entry

`Format` selects the initial tab. The user can switch between `ColorHEX`, `ColorRGB` (0–255), `ColorHSV` and `ColorHSL` (degrees and whole percentages). Alpha uses 0–255. Text fields support selection, copy and paste.

Enter `#F80`, `F80A`, `ff8800` or `#FF8800CC`. The hash is optional; alpha comes last. RGB-only input preserves opacity. `HideAlpha` hides the alpha controls and preserves opacity even for RGBA input and palette selections. Valid drafts update the color live. Leaving an incomplete hex draft restores the color from the start of the edit.

## Preview and undo

`ColorPicker` returns true each frame the color changes, including restoration on Escape. In a popup, the left sample restores the original and the right shows the current color. **Done** or clicking outside commits. Escape cancels the entire popup. Tab stays inside until dismissal. Reserve IDs under `id+"/"` for internal controls.

Use `ui.State(id)` immediately after the picker to group undo and recent colors. Save the pre-call color on `EditStarted`, record it on `EditCommitted` if changed, and discard it on `EditCanceled`. A popup counts as one edit. Inline controls report individual edits. Keep recent colors in application state; the [example](../../examples/colors/main.go) stores six unique committed colors.

## Smaller building blocks

- `ui.ColorSwatch("sample", c)` returns true on activation. It has no built-in popup.
- `ui.ColorWheel("hue", &c, 180)` edits hue and saturation without the other controls.
- `goi.ParseHex(text)` returns `(Color, error)` and defaults missing alpha to 255. `goi.Hex(c)` returns uppercase `#RRGGBB` for opaque colors and `#RRGGBBAA` otherwise.
- `goi.HSV(h, s, v)` and `goi.HSL(h, s, l)` produce opaque colors. `goi.RGBToHSV(c)` and `goi.RGBToHSL(c)` ignore alpha. Helpers use `float32` degrees and fractions from 0 to 1.
