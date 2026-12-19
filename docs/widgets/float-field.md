# FloatField

Set `DragSpeed: 0.01` for a dedicated horizontal grip that changes the value by 0.01 per logical pixel. Shift reduces speed tenfold. Escape restores the starting value. Dragging over the text still selects it. See [numeric dragging](number-field.md#numeric-dragging).

[Widgets](README.md) · [NumberField](number-field.md) · [Envelope demo](../../examples/envelope/main.go)

`FloatField` edits a `float32` within inclusive finite bounds. Valid drafts update the bound value immediately. The return value reports a change to that value, including clamping. Incomplete drafts like `-` and `0.` stay editable. Use a decimal point. Enter or leaving the field commits a valid draft; Escape or finishing an invalid draft restores the starting value. Replacing the bound value externally discards the old draft.

```go
before := duration
if ui.FloatField("duration", &duration, 0, 120, goi.FloatFieldOptions{
    Step: 0.01, Precision: 3, Suffix: "s",
}) {
    updatePreview(duration)
}
state := ui.State("duration")
if state.EditStarted { original = before }
if state.EditCommitted && duration != original { recordUndo(original) }
```

Keep `original` across frames. Up/Down and the step buttons commit immediately. `Step` defaults to 1. `Precision` controls unfocused decimal places (1–9, zero for shortest). `Format func(float32) string` overrides the unfocused display. Neither changes the stored precision. `Prefix`, `Suffix`, `Style` and `HideButtons` work like `NumberField`. Narrow fields hide the buttons automatically. Reserve the IDs `id+"/less"` and `id+"/more"`.

## Edit lifecycle

`FloatField`, `NumberField` and `Slider` expose `EditStarted`, `EditCommitted` and `EditCanceled` in `ui.State(id)`. Read these after declaring the control, even on frames when the return value is false. Start and commit can coincide. A slider drag starts at press, commits on release (including outside the control), and restores its starting value on cancellation. A keyboard adjustment can start and commit in one frame. These flags summarize a frame; keep document history in your application.
