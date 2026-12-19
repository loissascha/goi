# TextArea

[Widgets](README.md) · `TextArea(id, placeholder string, value *string, height float32, options ...goi.TextAreaOptions) bool`

`TextAreaOptions` accepts the same `Style`, `ReadOnly` and `MaxLength` as [TextField](text-field.md). `LineHeight` controls visual line spacing, `LineNumbers` labels logical lines and `NoWrap` follows the caret horizontally instead of wrapping.

Returns true on edits. Enter inserts a newline. Soft wraps adapt to width without changing the string. Up/Down navigate visual lines, and the viewport follows the caret. Clipboard and selection work as in [TextField](text-field.md), with multiline paste.

```go
if ui.TextArea("notes", "Write here…", &notes, 160) {
    dirty = true
}
```

Double-click a word or triple-click a logical line. Hold the last press and drag to extend by words or lines, including across soft wraps. See [selection and keyboard shortcuts](../editor.md#word-and-line-selection).

Use separate IDs for separate documents. See [station notes](../../examples/showcase/data.go).

## Search and highlighting

Keep `var editor goi.TextEditor` beside the document. The [studio example](../../examples/studio/main.go) combines search, highlighting and line numbers.

```go
if ui.Button("next", "Next") && editor.Find(notes, query, false) {
    ui.Focus("notes")
}
ui.TextArea("notes", "Write here…", &notes, 220, goi.TextAreaOptions{
    Editor: &editor, LineNumbers: true, Indent: 2, Spans: highlights,
})
```

`Find` selects the next exact, case-sensitive match after the selection. Pass `true` to search backward. It wraps once and leaves the selection unchanged on failure. `Select(anchor, cursor)`, `Selection()` and `SelectedText(notes)` use UTF-8 byte positions. Focus the area to reveal a programmatic selection. Shift-click extends it.

`Indent` opts into Tab insertion and block indentation (up to 32 spaces per step). Shift+Tab removes up to one step or one leading tab. A selection ending at the next line's start leaves that line alone. Press Esc, then Tab or Shift+Tab to [move focus out of the editor](../accessibility.md). Zero keeps normal focus traversal.

Pass sorted, non-overlapping `[]goi.TextSpan` values with byte ranges `[Start, End)`. Set `Text` for color and `Underline` for diagnostics or search marks. Zero colors keep the normal text and omit the underline. Compute spans from the incoming string; the area skips stale decorations on the frame that changes it.

Unchanged areas reuse line breaks and line numbers. With stable metrics and available width, Goi can rewrap only the changed paragraphs. Long `NoWrap` lines cache advance measurements to speed up caret placement and horizontal scrolling. An explicit `Focus` before `TextArea` reveals the caret even if its byte position hasn't changed.

Try [large edits](../performance.md#large-documents) with `go run ./examples/largeedit`. Each edit still produces a string. Fields larger than 1 MiB exceed [built-in history limits](../editor.md#undo-and-redo); keep document history in your application. See [composition](../editor.md#composition) for SDL3 input.
