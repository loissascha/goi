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

## Fitting a tab strip

Inside a `Dynamic()` column or a [Box with `FitContent`](../layout.md#aligning-a-stack-with-box),
equal-width tabs each reserve enough room for the widest label. To size each
tab to its own label, pass `goi.TabsStyle{ContentWidth: true}` to `Tabs`.
Both modes include icons, padding and gaps.

```go
ui.Box(goi.BoxStyle{
    Height:          ui.AvailableHeight(),
    FitContent:      true,
    HorizontalAlign: goi.AlignCenter,
    VerticalAlign:   goi.AlignBottom,
}, func(b *goi.UI) {
    b.Tabs("main_menu_tabs", []string{"Home", "Shows", "Movies", "Collections"}, &page)
})
```

Leave `ContentHeight` unset so the box measures the strip's height and can
move it to the bottom. Setting `ContentHeight` equal to `Height` leaves no
space for vertical alignment.

## Individual tabs

`TabItems` accepts `[]goi.Tab` in place of labels. It skips disabled tabs, returning selection `-1` if all tabs are disabled. `ContentWidth` sizes unspecified widths to their contents. Set a negative `IndicatorWidth` to remove the underline.

```go
ui.TabItems("tools", []goi.Tab{
    {Label: "Files", Icon: folder, Width: goi.Fixed(110)},
    {Label: "Preview", Width: goi.Flex(1), Disabled: !ready},
}, &page, goi.TabsStyle{SelectedBackground: goi.Solid(ui.Theme.Hover), Gap: 4})
```
