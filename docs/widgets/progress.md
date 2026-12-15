# Progress

[Widgets](README.md) · `Progress(fraction float32)`

Display a fraction clamped to 0–1. Use [Slider](slider.md) for interactive changes. Apply background work results in the frame callback.

```go
ui.Label("3 of 10 files")
ui.Progress(3.0 / 10)
```
