# TextField

[Widgets](README.md) · `TextField(id, placeholder string, value *string) bool`

Edits update the string immediately. Enter returns true; it does not add a newline. Click or drag to position the caret or select. Shift extends keyboard selection. Use Home/End and Ctrl+A/C/X/V (Command on macOS). Pasted newlines are removed.

```go
submitted := ui.TextField("name", "Your name", &draft)
if ui.Button("apply", "Apply") || submitted {
    name = draft
}
```

Declare the button first in the `||` expression so Enter never skips drawing it. See [TextArea](text-area.md) for paragraphs.
