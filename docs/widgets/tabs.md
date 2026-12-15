# Tabs

[Widgets](README.md) · `Tabs(id string, labels []string, selected *int) bool`

One focus stop. Left/Right wrap; Home/End jump to the ends. Returns true on change. Render only the selected page, keeping its state outside the frame. An empty label slice draws nothing.

```go
ui.Tabs("pages", []string{"Notes", "About"}, &page)
switch page {
case 0:
    ui.TextArea("notes", "Write here…", &notes, 160)
case 1:
    ui.Label("About this app")
}
```

Place a [ScrollArea](scroll-area.md) below the tabs for a fixed header.
