# Reusable components and custom widgets

[Widgets](README.md) · [Layout](../layout.md) · [Canvas](canvas.md)

## Local IDs

`Scope(key, layout)` gives a component its own ID namespace. It adds no
decoration or spacing. Use stable keys and distinct local IDs. Nested scopes,
panels, columns, scroll areas and modal callbacks preserve the namespace.

```go
address := func(key string, city *string) {
    ui.Scope(key, func(form *goi.UI) {
        form.TextField("city", "City", city)
        if form.State("city").Changed { dirty = true }
        form.Tooltip("city", "Enter your city")
    })
}
address("billing", &billingCity)
address("shipping", &shippingCity)
```

## Widget state and focus

With `Options.ScreenReader` enabled, call `Describe` after `Widget` to supply a name, role and state. [Custom control example and Linux AT-SPI coverage](../accessibility.md#names-and-custom-controls).

Tab and Shift+Tab give the active control a clipped two-color outline, including custom widgets. See [keyboard navigation](../accessibility.md) for focus order and `AlwaysShowFocus`.

Call `State(id)` after declaring the control, in the same scope. The snapshot
has full `Bounds` and clipped `Visible` rectangles in window coordinates.
Pointer coordinates are relative to the full bounds. An undeclared ID returns
the zero value. Use the actual control ID for composite widgets, e.g.
`State("color/R")` for the red slider of a color picker.

- `Hovered`, `Pressed` (pointer capture), `Focused` and `Disabled` describe
  the current interaction. `Clicked` includes keyboard activation on buttons.
- `DoubleClicked` requires two nearby clicks on the same ID within 500 ms.
  `RightClicked` reports a context click, including when a menu is attached.
- `Changed` reports value or selection changes made by the widget. For example,
  `TextField` still returns submission while `State(id).Changed` reports edits.
- `FocusGained` and `FocusLost` compare the current focus with the last frame.
  `Focused(id)` is a shortcut for querying focus.
- [EditStarted, EditCommitted and EditCanceled](float-field.md#edit-lifecycle) group slider and numeric edits.

For initial keyboard focus, keep `initialized` outside the frame callback and request focus once the window is active, in the same scope as the target:

```go
if !initialized && ui.Window().State().Focused {
    ui.Focus("play")
    initialized = true
}
if ui.Button("play", "Play") { play() }
```

See the [draggable envelope](../../examples/envelope/main.go) for local handle hit tests, captured releases, clipping in a scroll area and drawing with the window-relative bounds.

Call `Focus("city")` on an event, before or after declaring the target. It
requests focus for this frame and reveals the control in its scroll area.
Already drawn controls reflect the change on the next draw. Missing or
disabled targets cannot take focus. `ClearFocus()` cancels the request and
releases keyboard focus. Modal content owns focus while open.

## Custom widgets

`Widget(id, height, draw)` gives you layout, clipping, focus and pointer capture
without painting a control surface. Its return value is available immediately.
Use `ctx.UI` for drawing inside the callback, including in deferred panels.

```go
state := ui.Widget("power", 48, func(ctx goi.WidgetContext) error {
    fill := ctx.Theme.Surface
    if ctx.Hovered { fill = ctx.Theme.Hover }
    if err := ctx.UI.DrawRect(ctx.Bounds, fill, 8); err != nil { return err }
    if ctx.Focused {
        if err := ctx.UI.DrawBorder(ctx.Bounds, ctx.Theme.Accent, 2, 8); err != nil {
            return err
        }
    }
    label := "Off"
    if powered { label = "On" }
    return ctx.UI.DrawText(label, ctx.Bounds, goi.LabelStyle{Align: goi.AlignCenter})
})
if state.Clicked { powered = !powered }
```

Keep application logic outside `draw`: the callback can run later inside a
panel, or be skipped when clipped. The context and renderer are borrowed for
the callback only. See the [interactive showcase](../../examples/showcase/canvas.go).
