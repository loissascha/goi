# Inspect a gallery control

Run `go run ./examples/showcase`. Use **Ctrl** for the shortcuts below, or
**Command** on macOS.

1. On **Widgets**, press **Ctrl+I** or activate **Inspect**. Point at **Apply
   title** with the name field empty. Its outline shows the disabled control;
   **Hit** stays empty. Keep the pointer there and press **Ctrl+U** to see
   the line that declares the button. Press **Esc**, type a name in the field
   and point there again to see the enabled ID.
2. Shorten the window and scroll until a control is partly visible. Point at
   its remaining edge. **Full** and **Visible** show `x, y` and `width × height`
   in logical window coordinates. The outline follows the visible rectangle.
3. Press **Ctrl+I** again to follow focus. Use **Tab** and **Shift+Tab** to
   inspect controls with the pointer stationary. **Hit** still tracks the
   pointer. A third **Ctrl+I** turns inspection off.
4. Focus the page tabs and use **Left** or **Right**. **Source** or **Ctrl+U**
   opens the current page’s Go file near its layout function. While inspecting
   a page control, **Ctrl+U** selects its call site when available. On Widgets,
   **Tab** from the text and **Enter** switches between `main.go` and
   `canvas.go`. Select and copy text as usual. **Escape** closes the viewer.

The [source viewer](../examples/showcase/source.go) embeds files at build time
and expands tabs to four spaces for display. It works offline and pauses the
gallery inspector while open. Dismiss menus and dialogs before using gallery
shortcuts. The separate [mixer example](../examples/inspector) is unchanged.

## Add the overlay to a window

Keep the state outside the frame callback:

```go
var inspector goi.Inspector
var enabled bool

func frame(ui *goi.UI) {
    if ui.Shortcut(goi.ModShortcut, 'I') {
        enabled = !enabled
    }
    if enabled {
        ui.Inspect(&inspector)
    }
    // Lay out the application as usual.
}
```

Set `inspector.FollowFocus = true` for keyboard inspection. Goi updates the
other fields after layout, including deferred modal and panel controls. Read
them on the next frame. Omitting `Inspect` leaves the previous snapshot intact.
The overlay adds no input targets and reserves no shortcuts.

`ID` is the selected control, `FocusID` the keyboard focus, and `HitID` the
enabled target at the pointer. The pointer view checks disabled controls only
when no enabled control is hit. A hit describes geometry; a drag may still be
captured by another control. Empty IDs indicate no matching target. Quoted IDs
show internal scope prefixes: `"\x004:form:apply"` comes from `Scope("form", …)`
and local ID `"apply"`. Use the local ID inside its scope for `UI.State`.

Call `Inspect` before declaring the controls. `File` and `Line` come from
the first application frame outside Goi during registration. The overlay
shows only the filename and line. The path in `File` depends on build flags
such as `-trimpath`. A helper shared by several controls can produce the same
source location. A missing location falls back to the gallery page source.

The overlay covers registered controls. Plain labels, individual canvas shapes
and native menus have no independent target. Long IDs can be cut off in the
overlay; the snapshot retains the complete strings.
