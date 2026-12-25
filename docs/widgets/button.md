# Button

[Widgets](README.md) · `Button(id, label string, style ...goi.ButtonStyle) bool`

Returns true on a click released inside the control, Enter or Space. Keep the ID constant when changing the label.

Use [SubmitButton inside a Form](form.md) to connect Enter in a text field to a button.

```go
if ui.Button("exit", "Close window", goi.ButtonStyle{
    Background: goi.Solid(goi.Color{}), BorderColor: ui.Theme.Muted,
    BorderWidth: 1, Align: goi.AlignCenter, Radius: 8,
}) {
    ui.Close()
}
ui.Tooltip("exit", "Close this window")
```

`Button` and `IconButton` share normal, hover, pressed and disabled paints and text colors. Use [Disabled](../style.md#widget-styles-and-scoped-defaults) to prevent interaction.
