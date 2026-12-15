# TextArea

[Widgets](README.md) · `TextArea(id, placeholder string, value *string, height float32) bool`

Returns true on edits. Enter inserts a newline. Soft wraps adapt to width without changing the string. Up/Down navigate visual lines, and the viewport follows the caret. Clipboard and selection work as in [TextField](text-field.md), with multiline paste.

```go
if ui.TextArea("notes", "Write here…", &notes, 160) {
    dirty = true
}
```

Use separate IDs for separate documents. See [station notes](../../examples/showcase/data.go).
