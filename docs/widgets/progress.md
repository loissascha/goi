# Progress

[Widgets](README.md) · `Progress(fraction float32, style ...goi.ProgressStyle)`

Set `Height`, `Radius`, `Background` and `Fill` for a custom track. Supplying a visible `Text` color adds a centered percentage; allow enough height for the font.

Display a fraction clamped to 0–1. Use [Slider](slider.md) for interactive changes. Apply background work results in the frame callback.

```go
ui.Label("3 of 10 files")
ui.Progress(3.0 / 10)
```
