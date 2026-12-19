# Keyboard navigation and visual preferences

[Application guide](guide.md) · [Example source](../examples/accessibility/main.go) · [Widget focus](widgets/widget.md#widget-state-and-focus) · [Themes](style.md)

## Try it without a mouse

```sh
go run ./examples/accessibility
```

The export preview uses in-memory settings and writes no files.

1. Press Tab. A black and white outline marks **High contrast**. Press Space, then Tab and Space to turn on **Reduce motion**. The activity indicator stops moving.
2. Tab through **Show focus after pointer clicks** and **Image title** to the format tabs. Right selects PNG. Tab skips the disabled JPEG slider and reaches **Include notes**.
3. Press Space and Tab to enter the notes. Tab now indents. Press Esc to release the editor, then Tab to reach **Review export**. Shift+Tab would go back to **Include notes**.
4. Press Enter. The dialog starts on **Cancel**. Shift+Tab wraps to **Approve**. Press Enter to approve the preview, or Esc to dismiss. Focus returns to **Review export**.
5. Shorten the window and repeat. The focused control should scroll into view.

## Set visual preferences

```go
theme := goi.HighContrast()
prefs := goi.AccessibilityOptions{ReducedMotion: true, AlwaysShowFocus: true}
err := goi.Run(goi.Options{Title: "Preview", Theme: &theme, OnDemand: true}, func(ui *goi.UI) {
    ui.SetAccessibility(prefs)
    ui.Spinner("Preparing preview…")
})
```

Call `SetAccessibility` before laying out controls each frame. Columns, scoped components, panels and dialogs share the settings. Keep preferences in application state and request a redraw after changing them. Without a call, each frame starts with the zero values. These settings are independent of operating system preference detection.

- `HighContrast()` returns a dark theme with white text, outlined surfaces and yellow accents. It keeps the standard layout dimensions. Check custom colors, selection styles, images and disabled controls separately. Switching `ui.Theme` during a callback changes subsequent controls; the window has already cleared its background. The example repaints the background when switching.
- `AlwaysShowFocus` extends the Tab focus outline to pointer and programmatic focus. The outline follows the visible portion of the active control, including custom widgets. It is drawn inside the control after layout. Leave room at the edges for the two strokes.
- `ReducedMotion` keeps `Spinner` static and suppresses its animation deadline. A previously requested wake may still arrive. Toast expiration, worker wakes and application timers continue. Custom components can read `ui.Accessibility().ReducedMotion` and show a still frame or progress text instead of scheduling more animation.

## Keyboard checklist

- Declare controls in reading order. Tab follows registration order, including across columns. Disabled controls, zero-size controls and pointer-only grips do not take a Tab stop. Offscreen controls can still receive focus and scroll into view.
- Give each field a persistent label. Include keyboard instructions for nonstandard behavior such as an editor that consumes Tab. Esc leaves an indenting editor first; a second Esc can dismiss its dialog.
- Test forward and reverse traversal, activation with Space or Enter, arrow keys, focus restoration and resizing. Keep a keyboard alternative to pointer gestures. A custom `Widget` receives keyboard activation through `WidgetState.Clicked` unless it reserves the key for another operation.

## Coverage

The walkthrough was exercised on X11/Xvfb with native Goi, SDL3 and GoGPU. Tests cover contrast ratios for selected palette pairs, clipped focus pixels, rapid and nested scrolling, modal entry, indentation escape and static spinner scheduling. Physical desktop and assistive technology testing remain open. This checkpoint does not expose a screen reader tree or native accessibility actions.
