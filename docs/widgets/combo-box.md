# ComboBox and MultiSelect

[Widgets](README.md) · [Select](select.md) · [Schedule example](../../examples/forms/main.go)

```go
var owner string
var reviewers goi.Selection
var people = []goi.CollectionItem{
    {ID: "a", Label: "Avery", Subtitle: "Design"},
    {ID: "j", Label: "Jordan", Subtitle: "Operations"},
}

func frame(ui *goi.UI) {
    ui.ComboBox("owner", "Owner", &owner, people,
        goi.ComboBoxOptions{FreeText: true, RowHeight: 50})
    ui.MultiSelect("reviewers", "Reviewers", people, &reviewers,
        goi.ComboBoxOptions{Clearable: true})
}
```

`ComboBox` stores a label, so use unique labels. Click or type to open suggestions. Use arrows and Enter to choose, or Escape to discard the draft. With `FreeText`, Enter accepts typed text unless you navigated to a suggestion. An outside click accepts free text or an exact enabled match. `Clearable` allows an empty value. Suggestions support icons, subtitles and disabled rows.

`MultiSelect` stores stable IDs in a [Selection](collections.md). Filter the popup, click rows to toggle them, or Tab to the list and use arrows and Space. Changes are live. Done or an outside click keeps them; Escape restores the original selection. `Clearable` adds a Clear button.

Both controls return true on value changes. `MaxVisibleItems` defaults to six. `Filter(item, query)` replaces case-insensitive label matching for nonempty queries. Reserve child IDs under `id+"/"`.
