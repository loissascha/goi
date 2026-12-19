# Spinner

[Widgets](README.md) · `Spinner(label string, style ...goi.SpinnerStyle)`

`Size`, `Thickness`, `Color`, `Text` and `Gap` style the indicator and label. `Speed` is a multiplier.

With [reduced motion](../accessibility.md#set-visual-preferences), `Spinner` draws a static indicator and label without scheduling animation frames.

Draw an animated indicator while work is pending. The spinner occupies one standard control row and uses the theme accent. Pass `""` to omit the label.

```go
if loading {
    ui.Spinner("Fetching stations…")
} else {
    ui.Label("Ready")
}
```

Keep the frame callback responsive: run slow work separately and read results from a channel without blocking. For a known completion fraction use [Progress](progress.md). The [Pickers demo](../../examples/showcase/pickers.go) simulates a delay using a deadline.
