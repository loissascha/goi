# TextField

[Widgets](README.md) · `TextField(id, placeholder string, value *string, options ...goi.TextFieldOptions) bool`

Edits update the string immediately. Enter returns true; it does not add a newline. Click or drag to position the caret or select. Shift extends keyboard selection. Use Home/End and Ctrl+A/C/X/V (Command on macOS). Pasted newlines are removed.

Double-click a word or triple-click the field to select the line. Hold the second press and drag to select whole words. See [word navigation and deletion](../editor.md#word-and-line-selection).

```go
submitted := ui.TextField("name", "Your name", &draft)
if ui.Button("apply", "Apply") || submitted {
    name = draft
}
```

Pass `TextFieldOptions{Editor: &editor}` to keep an application-owned `goi.TextEditor` selection. Only `Anchor` and `Cursor` are shared; field options still control editing. Use [Select and Find](text-area.md#search-and-highlighting) with UTF-8 byte offsets. Shift-click extends selection. SDL3 displays [IME composition](../editor.md#composition) and masks provisional password text.

Declare the button first in the `||` expression so Enter never skips drawing it. Use [Form and SubmitButton](form.md) for a shared default action and mobile Next navigation. See [TextArea](text-area.md) for paragraphs.

```go
ui.TextField("search", "Search…", &query, goi.TextFieldOptions{
    LeadingIcon: searchIcon, Clearable: true, MaxLength: 80,
    Style: goi.TextFieldStyle{BorderWidth: 1, FocusBorderColor: ui.Theme.Accent},
})
```

`ReadOnly` permits selection and copy. `Password` masks the display and suppresses copying and cutting; the application still owns the original string. `MaxLength` limits inserted Unicode code points. A style can override text, placeholder, caret, selection, padding, alignment, font size and focus appearance.
