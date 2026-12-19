# Custom editing and input

[Application guide](guide.md) · [Widget](widgets/widget.md) · [Run the editor example](../examples/editor/main.go)

Run `go run ./examples/editor` from the repository root. Click inside the label, drag a selection and type or paste. Below it, try Shift and Ctrl (Command on macOS) on the rows.

Keep a `goi.TextEditor` and a string per editable object across frames. Register the widget first, call `EditText` every frame, then draw the updated value. `EditText` reuses that ID. A `Widget` drawing callback may run before editing, so the example uses the returned bounds and draws afterward.

```go
box := ui.Widget("title", 48, nil, goi.CanvasOptions{
    Cursor: goi.CursorText, UseSpace: true,
})
editor.HitTest = func(line string, x, y float32) int {
    return ui.TextIndexAt(line, x)
}
if ui.EditText("title", &title, &editor) {
    dirty = true
}
editor.HitTest = nil // release this frame's UI
if err := ui.DrawText(title, box.Bounds); err != nil { log.Print(err) }
```

`HitTest` receives local logical coordinates. Reverse your artwork transform and subtract any text padding before measuring. Pass the same label style to `TextIndexAt`, `MeasureText` and `DrawText`. `Cursor` and `Anchor` are UTF-8 byte offsets. `Select(anchor, cursor)` changes them; `Selection()` sorts them and `SelectedText(title)` returns the selected substring. Paint your own caret and highlight. The example uses a single line without horizontal scrolling.

`Multiline` enables line breaks and vertical navigation by rune column on explicit lines. Supply your own line hit test. `MaxLength` counts runes; zero is unlimited. `ReadOnly` allows selection and copying. See [search and highlighting](widgets/text-area.md#search-and-highlighting) for sharing a selection with standard fields.

## Word and line selection

Run `go run ./examples/editor`. The gestures work automatically in `TextField`, `TextArea` and custom `EditText` widgets with `HitTest`. Leave `HitTest` nil if your application handles pointer selection itself.

| Gesture | Result |
|---|---|
| Click or drag | Place the caret or select a range. Shift-click keeps the existing anchor. |
| Double-click | Select the word under the pointer. Hold the second press and drag to extend by whole words. |
| Triple-click | Select the logical line, including soft wraps and excluding the final newline. Hold the third press and drag to extend by lines. |
| Ctrl+Left or Right | Move by word. Add Shift to extend the selection. |
| Ctrl+Backspace or Delete | Delete the selection, or delete to the previous or next word boundary. |

On macOS use **Option** for word operations. Command with those arrows or deletion keys acts on line boundaries. Repeated presses must land in the same control within 500 ms and four logical units of the previous press. A fourth click starts over.

Letters, numbers, combining marks and underscores form words. Consecutive spaces and consecutive punctuation or symbols each form separate runs. This is a simple Unicode grouping rule; it does not do language-specific segmentation. Custom editors select at the byte position returned by their hit test.

Double-click a numeric draft to select its entire value, including sign and decimal point. Password fields select the entire masked value and keep copy and cut disabled. Read-only text supports selection and copy. In a [data grid](widgets/data-grid.md), double-click an editable cell to open its editor, then double-click within the editor to select a word.

## Composition

SDL3 delivers provisional IME text separately from committed edits. `TextField` and `TextArea` display it automatically. After `EditText`, custom controls can call `draft := ui.TextComposition("title", caret)` every frame. Pass a logical window rectangle after applying zoom, scroll and padding. Draw `draft.Text` separately, highlighting `draft.Text[draft.Start:draft.End]` (UTF-8 bytes). Never append it to the document. Commit arrives through normal input; cancellation or focus loss clears the draft.

Try `go run -tags sdl3 ./examples/editor` and adjust the font size to exercise caret tracking and horizontal scrolling. Other backends keep their existing text input paths and return empty composition. Candidate placement depends on the platform IME. Use a font covering your input language; editing still works by code point and lacks complex shaping.

## Undo and redo

Focused `TextField`, `TextArea`, numeric drafts and `EditText` handle Ctrl/Cmd+Z and Ctrl/Cmd+Shift+Z or Ctrl/Cmd+Y before document shortcuts. History restores the selection and groups consecutive typing within 750 ms. Paste and cut form separate edits. Each undo or redo stack retains up to 64 snapshots and 1 MiB of text. Larger edits, external value changes and removing the control clear history. Password and read-only fields retain no history.

## Keys and selection

Use [shortcuts](widgets/menu-bar.md#keyboard-shortcuts) for commands. Use `ui.KeyDown(goi.KeySpace)` for a held pan tool and `CanvasOptions{UseSpace: true}` to prevent Space from also activating that widget. Check `state.Focused` for a local tool. `KeyPressed` and `KeyReleased` report transitions since the last draw. `KeyEvents()` borrows the ordered slice for this frame; each entry has `Key`, `Down`, `Repeat` and `Modifiers`. Reading is non-consuming. Focus loss clears held keys; use `KeyDown` for any state that must stop on blur. Editors and popups suppress these queries and modals exclude the underlying page.

Use uppercase or lowercase letters, named navigation keys such as `KeyLeft`, or printable runes where the backend supplies them. Win32 and GoGPU have narrower printable key coverage, particularly punctuation. Key events are unsuitable for reconstructing typed text.

`ui.Modifiers()` reports the current state. Use `state.ClickModifiers` for the latest activation even when Shift was released before the draw. The example uses `mods.Shift()` for ranges and `mods&goi.ModShortcut != 0` for toggles. Keep the range anchor and selected item IDs in application state when sorting or filtering.

## Redraws

`ui.RequestRedraw()` requests another frame. `ui.RequestRedrawAfter(d)` and `ui.RequestRedrawAt(next)` schedule a wakeup. The earliest pending deadline wins. Reissue outstanding deadlines each frame; keep an absolute animation deadline to avoid drift:

```go
if playing {
    for !now.Before(next) {
        advance()
        next = next.Add(105 * time.Millisecond)
    }
    ui.RequestRedrawAt(next)
}
```

Initialize `next` to the current time on play or resume. To publish a worker result, use a buffered channel and capture only the waker:

```go
wake := ui.Waker()
go func() {
    result := renderPreview(snapshot)
    select {
    case results <- result:
        wake.RequestRedraw()
    case <-ctx.Done():
    }
}()
```

Start the worker once per request and poll `results` in the frame callback. The waker becomes inert after close. Requests respect platform pacing and visibility. A deadline is a wakeup hint, with no guarantee of exact presentation time.

## On-demand rendering

Set `goi.Options{OnDemand: true}` for apps that can wait for input between changes. Native X11, Wayland, Cocoa and Win32 stop periodic draws after two unchanged frames. SDL3 and GoGPU allow two follow-up frames after startup, input or a redraw request. Input, window events, application dispatch, redraw deadlines and worker wakes can resume drawing. The zero value keeps the existing periodic behavior.

On Goi's native backends `FrameInterval` still limits the active rate and on-demand mode takes precedence over `IdleInterval`. SDL3 and GoGPU keep their own pacing. Widgets schedule their own tooltip, spinner and toast deadlines. For application animation, schedule the next frame using the [deadline example](#redraws). For a worker, send the result **before** calling `wake.RequestRedraw()`. If you only check a channel each frame without a wake, the result may wait until the next input event.

Try [desktop exchange](desktop.md#try-desktop-exchange) and the [performance probe](performance.md). When porting an application, check idle playback, paused previews, timer expiry, resize, modal dismissal and close with work in flight. A changing frame counter can prevent native idle detection. On SDL3 and GoGPU changing the picture alone doesn't schedule another draw. Explicitly request redraws for continuous animation.
