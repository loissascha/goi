# GradientEditor and FontPicker

[Widgets](README.md) · [Studio example](../../examples/studio/main.go) · [ImageViewer](image-viewer.md)

## GradientEditor

Keep a sorted `goi.Gradient` and selected index outside the frame:

```go
sky := goi.Gradient{
    {Position: 0, Color: goi.Color{R: 32, G: 60, B: 115, A: 255}},
    {Position: 1, Color: goi.Color{R: 255, G: 195, B: 130, A: 255}},
}
stop := 0
```

In the frame, `if ui.GradientEditor("sky", &sky, &stop) { repaint() }` updates the artwork on live changes, including drag cancellation. Keep at least two stops with positions in `[0,1]`. Reserve IDs under `sky/`. The control can resize the slice. Copy it for independent document snapshots.

- Select a stop and open its [color swatch](color-picker.md). Drag between neighboring stops; Escape restores the drag's starting position.
- Double-click to insert a sampled color, or press **+** to split the widest interval between stops. **−** removes the selected stop.
- With the strip focused, Up/Down select, Left/Right move in steps of 0.01 and Delete removes.

`sky.Sample(t)` interpolates straight RGBA channels, extends the end colors and uses the last stop at a shared position for sharp transitions. Call `ui.DrawGradient(sky, bounds)` in a canvas for a horizontal fill in window coordinates. The [studio](../../examples/studio/main.go) samples each row to paint a vertical sky.

## FontPicker

Parse application-supplied OpenType or TrueType bytes once and keep them immutable. For example, import `golang.org/x/image/font/gofont/gomono`:

```go
mono, err := goi.NewTypeface("Go Mono", gomono.TTF)
if err != nil { log.Fatal(err) }
faces := []*goi.Typeface{nil, mono}
selected := 0
```

Use the selected face in a scoped theme:

```go
ui.FontPicker("font", faces, &selected)
t := ui.Theme
t.Typeface = faces[selected]
ui.WithTheme(t, func(v *goi.UI) { v.Label("Caption preview") })
```

The searchable picker returns true when the index changes. Keep the index valid when replacing the list. A nil entry restores the window font. Measurement, hit testing and rendering share the scoped face. Each window caches its own glyphs. The app supplies the catalog. A picker entry can also be a font stack.

## Font fallback

Run `go run ./examples/fonts` to [compare coverage](../../examples/fonts/main.go). The sample uses Go Regular for 22 distinct non-whitespace code points and DejaVu Sans for 25 more, including chess pieces, weather symbols, Georgian and Armenian letters. Disable the checkbox to see the missing codes. Use `go run ./examples/fonts -font /path/to/font.otf` to replace the second face.

Build an ordered stack once. This example imports `golang.org/x/image/font/gofont/goregular` and `github.com/go-fonts/dejavu/dejavusans`. You can supply your own immutable TTF or OTF bytes instead.

```go
primary, err := goi.NewTypeface("Go Regular", goregular.TTF)
if err != nil { log.Fatal(err) }
symbols, err := goi.NewTypeface("DejaVu Sans", dejavusans.TTF)
if err != nil { log.Fatal(err) }
stack := primary.WithFallbacks(symbols)

theme := goi.Dark()
theme.Typeface = stack
err = goi.Run(goi.Options{Title: "Forecast", Theme: &theme}, func(ui *goi.UI) {
    ui.Label("Today ☀   Tomorrow ☂")
})
if err != nil { log.Fatal(err) }
```

For just one editor, use `WithTheme` as above. Supplying a `Theme.Typeface` replaces the window font in that scope. Include your preferred primary explicitly. `WithFallbacks` keeps the original faces unchanged, expands nested stacks and skips nil or repeated faces. The first face with a glyph mapping wins. If none matches, Goi uses the primary font's missing-glyph behavior.

`stack.FaceFor('☂')` returns the original `symbols` pointer. A nil result indicates missing coverage. The app can use this to warn about unsupported text without changing the document. Ignore control characters and line breaks when checking for printable glyphs.

Measurement, wrapping, `TextIndexAt`, labels and editors share the same selection. Kerning applies only within one face. The stack uses a common baseline and reserves the largest ascent and descent. Increase explicit row heights or `TextAreaOptions.LineHeight` for taller fonts. Native renderers reuse identical glyph masks across face changes; the 1,024 × 1,024 glyph atlas can still fill with many distinct glyphs or sizes.

Selection currently operates per Unicode code point. A mapping does not guarantee correct combining-mark placement, ligatures, contextual forms, bidirectional ordering or multi-code-point emoji. There is no system font discovery or color emoji rendering. The example and tests import DejaVu Sans; ordinary Goi builds do not embed it. Include the [font license](../../examples/fonts/LICENSE-DejaVu) and [package license](../../examples/fonts/LICENSE-go-fonts) when redistributing the example.
