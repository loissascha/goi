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

The searchable picker returns true when the index changes. Keep the index valid when replacing the list. A nil entry restores the window font. Measurement, hit testing and rendering share the scoped face. Each window caches its own glyphs. The app supplies the catalog and chooses fonts with the required glyph coverage. System font discovery, automatic fallback and complex shaping remain outside this control.
