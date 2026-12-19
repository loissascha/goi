# Tabs

For reorderable pages with stable IDs, dirty indicators and close requests, see [DocumentTabs](document-tabs.md).

[Widgets](README.md) · `Tabs(id string, labels []string, selected *int, style ...goi.TabsStyle) bool`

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

`TabItems` accepts `[]goi.Tab` in place of labels. It skips disabled tabs, returning selection `-1` if all tabs are disabled. `ContentWidth` sizes unspecified widths to their contents. Set a negative `IndicatorWidth` to remove the underline.

```go
ui.TabItems("tools", []goi.Tab{
    {Label: "Files", Icon: folder, Width: goi.Fixed(110)},
    {Label: "Preview", Width: goi.Flex(1), Disabled: !ready},
}, &page, goi.TabsStyle{SelectedBackground: goi.Solid(ui.Theme.Hover), Gap: 4})
```
