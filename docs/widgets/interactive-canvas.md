# InteractiveCanvas

[Widgets](README.md) · `InteractiveCanvas(id string, height float32, draw func(*goi.Renderer, goi.Rect, goi.Pointer) error, options ...goi.CanvasOptions)`

Adds focus, hit testing and pointer capture to [Canvas](canvas.md). `Hovered` tracks the visible area. `Held` continues outside during a drag. `Clicked` includes keyboard activation. Pointer coordinates are **local**: add the canvas origin before drawing.

```go
ui.InteractiveCanvas("marker", 100, func(r *goi.Renderer, b goi.Rect, p goi.Pointer) error {
    if !p.Hovered { return nil }
    mark := goi.Rect{X: b.X+p.X-3, Y: b.Y+p.Y-3, W: 6, H: 6}
    if err := r.SetDrawColor(255, 255, 255, 255); err != nil { return err }
    return r.RenderFillRect(&mark)
})
```

`PointerMove` samples include `DeltaX` and `DeltaY` in logical units since the preceding pointer event. For ready-made image navigation, see [ImageViewer](image-viewer.md).

### Navigation and painting

```go
ui.InteractiveCanvas("view", 300, func(r *goi.Renderer, b goi.Rect, p goi.Pointer) error {
    if p.Down(goi.MiddleButton) {
        if p.Modifiers.Shift() { pan(p.DeltaX, p.DeltaY) } else { orbit(p.DeltaX, p.DeltaY) }
    }
    if p.WheelY != 0 { zoomAt(p.WheelAt.X, p.WheelAt.Y, p.WheelY) }
    return drawView(r, b)
}, goi.CanvasOptions{CaptureWheel: true})
```

`Widget` accepts the same options. Buttons capture independently. `JustPressed` and `JustReleased` can both be true after a quick click. Clear a drag on `Cancelled` (for example after focus loss). `DeltaX/Y` accumulate motion; `WheelX/Y` accumulate logical scroll distances, positive right and down. Wheel capture only consumes scrolling over the visible control. Leave it off for ordinary scrolling in a parent view.

For strokes, enable `Samples: true` and iterate `p.Samples()` in order. Each sample has local coordinates, button state, modifiers, pen data and a delivery timestamp. The slice lasts through the current draw. Up to 4,096 samples are retained per control; further samples replace the last entry. The [linked views example](../../examples/linked/main.go) locks a stroke to its starting pane and updates the shared image before drawing either pane.

Set `Pen: true` for tablet input on Linux. Use `p.Pen.HasPressure` before reading `p.Pen.Pressure` (0–1 including zero). Keep a default brush size when unavailable. IDs are local to the backend and may change after reconnection. Tool buttons, eraser and proximity depend on the driver.

- X11 samples the last active stylus via XI2 once per pointer input frame. This adds a server round trip for detected tablets. Samples in a frame share pressure. Detection relies on the device name and `Abs Pressure` axis. Proximity is inferred from the active device.
- Wayland uses `zwp_tablet_manager_v2` where advertised. SDL3 consumes pen events directly. Win32 uses pointer pen messages, Cocoa uses tablet-point mouse events and GoGPU depends on its event provider.
- Hardware and compositors can combine events. Test with your intended tablet and retain mouse controls.

`PointerSample.Kind` is `PointerPress`, `PointerMove`, `PointerRelease`, `PointerCancel` or `PointerWheel`. `Button` identifies the changed button or canceled mask; `Buttons` gives the resulting state. Use release coordinates for a final endpoint outside the control. On cancellation discard the stroke. With wheel capture, each wheel sample carries its own local position and `WheelX/Y`; `p.WheelAt` holds the last wheel position. Use either samples or accumulated deltas to avoid applying input twice.

### Cursors and pixel alignment

Set `CanvasOptions.Cursor` on a `Widget` or `InteractiveCanvas`, for example `goi.CursorCrosshair` or `goi.CursorGrab`. The zero value keeps automatic selection. `CursorDefault` requests an arrow. Resize, move, grabbing, wait and not-allowed shapes use the closest available platform cursor. Cocoa uses cursor rectangles with arrow fallbacks, Wayland requires the cursor-shape protocol, and GoGPU currently ignores the option. Check `Pen.HasTilt` before using `TiltX/Y` in degrees (Wayland, SDL3, Win32 and some GoGPU providers).

`ui.Scale()` gives framebuffer pixels per logical unit, including configured scaling. `ui.SnapToPixel(x)` aligns a window coordinate. `ui.SnapRect(b)` rounds both edges independently. Add the canvas origin before snapping. A one-pixel fill is `1/ui.Scale()` logical units wide.
