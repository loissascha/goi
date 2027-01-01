# Accessibility

[Application guide](guide.md) · [Example source](../examples/accessibility/main.go) · [Widget focus](widgets/widget.md#widget-state-and-focus) · [Themes](style.md)

## Try it without a mouse

```sh
go run ./examples/accessibility
```

The export preview uses in-memory settings and writes no files.

1. Tab to **File**, press Enter, Down and Enter to create a document. Tab to **High contrast**. Press Space, then Tab and Space to turn on **Reduce motion**. The activity indicator stops moving.
2. Tab through **Show focus after pointer clicks**, enter an **Image title**, then Tab through the format tabs to the preset list. Select **Print** with Down. Tab to JPEG quality and adjust it with Left. Return to the format tabs and select PNG. Verify that Tab now skips the disabled slider after the list.
3. Ensure **Include notes** is checked and Tab into the notes. Enter some text. Tab now indents. Press Esc to release the editor, then Tab to reach **Review export**. Shift+Tab would go back to **Include notes**.
4. Press Enter. The dialog starts on **Cancel**. Shift+Tab wraps to **Approve**. Press Enter to approve the preview, or Esc to dismiss. Focus returns to **Review export**.
5. Check the saved title, preset and notes below the button. Shorten the window and repeat. The focused control should scroll into view.

## Platform checks

Run `go run ./examples/accessibility -screen-reader` on desktop. Native Windows exposes a UI Automation fragment tree, macOS uses NSAccessibility elements, and Android exposes virtual children through `AccessibilityNodeProvider`. The mobile example opts in automatically. Use `go run ./cmd/goi-android -abi x86_64 -id io.goi.accessibility -o /tmp/goi-accessibility.apk ./examples/accessibility` for an x86_64 emulator. See the [verification matrix](text-verification.md#automated-checks-and-remaining-devices) for what has run on each platform.

The shared tree exposes visible menu entries and fixed-height collection items as actions, including standard table rows, tree items and plain data grid cells. A row action selects the item. Use application descriptions for custom cells. This is a flat representation; nested table navigation and full document traversal are still open. Keep private information out of names, descriptions and IDs.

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
- `ui.Theme.FocusIndicator` controls the short accent mark shown after a pointer click. Choose `goi.FocusNone` to hide it, `goi.FocusOutline` for an accent outline or `goi.FocusBar` for the usual left bar. `goi.FocusDefault` inherits the theme in `ListStyle` and `SurfaceStyle` and uses the bar on the theme itself. Use `WithTheme` to limit the change to one control or region. Custom widgets still draw their own pointer feedback.
- `ListCollection`, `TreeCollection`, `HorizontalCollection` and `GridView` accept `ListStyle.KeyboardFocus` to change the outer keyboard and D-pad ring independently of pointer focus. `DataGrid` uses `TableStyle.KeyboardFocus`. `FocusNone` leaves the cursor cell border visible.
- `AlwaysShowFocus` extends the Tab focus outline to pointer and programmatic focus. This accessibility outline takes precedence over `FocusIndicator` and `KeyboardFocus`, including `FocusNone`. The outline follows the visible portion of the active control, including custom widgets. It is drawn inside the control after layout. Leave room at the edges for the two strokes.
- `ReducedMotion` keeps `Spinner` static and suppresses its animation deadline. It also makes [horizontal collection arrows and scroll commands](widgets/collections.md#scroll-arrows-and-custom-controls) move immediately. A previously requested wake may still arrive. Toast expiration, worker wakes and application timers continue. Custom components can read `ui.Accessibility().ReducedMotion` and show a still frame or progress text instead of scheduling more animation.

## Keyboard checklist

- Declare controls in reading order. Tab follows registration order, including across columns. Disabled controls, zero-size controls and pointer-only grips do not take a Tab stop. Offscreen controls can still receive focus and scroll into view.
- Give each field a persistent label. Include keyboard instructions for nonstandard behavior such as an editor that consumes Tab. Esc leaves an indenting editor first; a second Esc can dismiss its dialog.
- Test forward and reverse traversal, activation with Space or Enter, arrow keys, focus restoration and resizing. Keep a keyboard alternative to pointer gestures. A custom `Widget` receives keyboard activation through `WidgetState.Clicked` unless it reserves the key for another operation.

## iOS VoiceOver

Set `goi.Options{ScreenReader: true}` to expose visible controls as UIKit accessibility elements. The [accessibility example](../examples/accessibility/main.go) opts in. Use `Describe` for controls that need a name. The adapter exposes names, descriptions, values, disabled and selected states, activation and adjustable controls. Password values are omitted. Only the active dialog is exposed while a modal is open.

Run `go run ./cmd/goi-ios -run -name Accessibility -id io.goi.accessibility ./examples/accessibility`. With VoiceOver enabled, toggle **High contrast**, increment **Image format**, check that **JPEG quality** is disabled, then activate **Review export** and **Approve**. Verify spoken labels and focus after dismissal.

The iOS backend follows Dynamic Type by scaling the whole interface from 0.8× to 2×, preserving the app and pinch scale. Reduce Motion disables touch inertia. Both preferences are independent of `ScreenReader`.

## Browser screen reader support

Set `goi.Options{ScreenReader: true}` to expose semantic controls through an ARIA tree alongside the canvas. The [web example](../examples/accessibility/main.go) enables it automatically:

```sh
go run ./cmd/goi-web -serve ./examples/accessibility
```

Open [the preview](http://127.0.0.1:8080/) and repeat the keyboard walkthrough with a screen reader. Check announcements for **High contrast**, changes to **Image title**, and focus when opening and closing **Review export**. The adapter is experimental. Menus and custom widgets can have limited semantics. Exposed labels and values are readable by page scripts; keep sensitive data out of descriptions.

## Linux screen reader support

```sh
go run ./examples/accessibility -screen-reader
```

Open an AT-SPI inspector such as Accerciser and find **Export preview**. Select **Image title** and inspect its name and value. Invoke `increment` on **Image format**. The format switches to PNG and **JPEG quality** loses its actions. Invoke `activate` on **Review export**. Only the dialog contents should remain. Activate **Approve** and verify that the page returns with **Review export** focused and the approved PNG message visible.

Enable the adapter per window with `goi.Options{ScreenReader: true}`. The default is off. On Linux, Goi connects to the accessibility bus asynchronously and publishes a flat list of visible controls in declaration order. If the bus is unavailable at startup, the application continues without the adapter.

**Privacy:** Clients on the accessibility bus can read exposed text and request actions. Password fields omit their values. Keep secrets out of labels, descriptions, placeholders and custom values. Names, descriptions and values longer than 4096 bytes are truncated at a UTF-8 boundary and marked with an ellipsis.

### Names and custom controls

Call `Describe` after declaring the control, in the same scope, every frame. A nonempty `Name` overrides the built-in label or placeholder. Label fields and icon-only buttons explicitly. A separate `Label` does not automatically name the next control.

```go
ui.TextField("title", "Untitled", &title)
ui.Describe("title", goi.Accessible{Name: "Image title"})

if ui.Widget("preview", 40, drawPreview).Clicked {
    playing = !playing
}
ui.Describe("preview", goi.Accessible{
    Name: "Play preview", Role: goi.RoleSwitch, Checked: playing,
    Description: "Start or pause playback.",
})
```

`Role`, `Checked` and `Value` describe custom widgets. Choose `RoleButton`, `RoleCheckbox`, `RoleRadio` or `RoleSwitch` for controls that respond to activation. A plain `Widget` supports focus. `EditText` supplies text semantics for a custom editor.

| Controls | Information and actions |
|---|---|
| Labels and labeled spinners | Text or status |
| Buttons, checkboxes, radio buttons and toggles | Name, applicable checked or mixed state, focus and activation |
| Text fields and text areas | Name, value preview, read-only or password state and focus |
| Sliders and tab strips | Current value or tab label, focus, increment and decrement |

Requests wake on-demand windows. Goi handles one queued action per frame through the existing keyboard paths. Application code still owns validation and state changes. Disabled controls have no actions. Modals and popovers replace the page while active; opening a menu suppresses the page until dismissal.

### Coverage and limits

AT-SPI Text supports character, word, logical line and paragraph queries, one selection, caret changes, and character geometry for visible lines in standard fields. AT-SPI uses character offsets; Goi converts them to UTF-8 bytes. Text queries cover a bounded preview (4096 bytes plus an ellipsis). Passwords omit the text interface. Single sliders expose Value bounds, increment and current value; changes go through the control's snapping rules. X11 provides screen coordinates; Wayland provides window-relative bounds because the compositor owns global placement.

The export walkthrough passed on private X11/Xvfb displays with native Goi, SDL3 and GoGPU. A libatspi client verified discovery, focus events, actions, disabled controls and dialog transitions. Spoken feedback with Orca and physical desktop testing remain open.

Run the opt-in registry test on Linux with `dbus-run-session`, the AT-SPI bus launcher and registry daemon, and Python GI bindings for Atspi. It creates a private session. Set `GOI_ATSPI_REGISTRYD` if the executable is outside `/usr/libexec/at-spi2/`.

```sh
GOI_ATSPI_LIVE=1 go test -count=1 -race ./internal/a11y -run TestRegistry
```

The ordinary test suite also covers password redaction, scoped custom widgets, stale actions, contrast ratios for selected palette pairs, clipped focus pixels, rapid and nested scrolling, modal entry, indentation escape and static spinner scheduling.
