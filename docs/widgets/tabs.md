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

## Using Tabs with a router

When tabs are your main navigation, let the [router](../routing.md) own the current page. Derive `selected` from `nav.Path()` on every frame and call `Push` only when `Tabs` returns true. Reloading a page or using Back and Forward then updates the highlight without adding a history entry.

```go
nav := goi.NewRouter("/")
labels := []string{"Home", "Movies", "Shows"}
paths := []string{"/", "/movies", "/shows"}

err := goi.Run(goi.Options{Router: nav}, func(ui *goi.UI) {
    selected := 0
    path := nav.Path()
    for i, root := range paths[1:] {
        if path == root || strings.HasPrefix(path, root+"/") {
            selected = i + 1
            break
        }
    }

    if ui.Tabs("main", labels, &selected) {
        nav.Push(paths[selected])
    }

    // Render from the current route, even if a navigation guard vetoed Push.
    if params, ok := nav.Match("/movies/:id"); ok {
        ui.Label("Movie " + params["id"])
        ui.RouteLink("all-movies", "All movies", "/movies")
        return
    }
    switch nav.Path() {
    case "/":
        ui.Label("Home")
    case "/movies":
        ui.RouteLink("movie", "Movie 42", "/movies/42")
    case "/shows":
        ui.Label("Shows")
    default:
        ui.Label("Page not found")
    }
})
```

Import `strings` for `HasPrefix`. The trailing slash in `root+"/"` keeps Movies highlighted on `/movies/42` without matching `/movies-extra`. Unmatched paths highlight Home in this example. Clicking an already selected tab leaves the selection unchanged, so the detail page provides an explicit **All movies** link.

## Keyboard and D-pad focus

`Tabs` and `TabItems` outline one tab at a time. Keyboard arrows select the page immediately. D-pad Left/Right browse without wrapping; Select opens the focused page. The underline stays on the active page while you browse.

To replace the outline with a highlight:

```go
ui.Tabs("pages", []string{"Home", "Shows", "Movies"}, &page, goi.TabsStyle{
    FocusBackground: goi.Solid(ui.Theme.Hover),
    FocusText:       ui.Theme.Text,
    KeyboardFocus:   goi.FocusNone,
})
```

`FocusBackground` and `FocusText` override the focused tab's usual colors. `KeyboardFocus` controls only the focus mark. Leave a visible highlight when hiding it so remote users can see where Select will land. `AlwaysShowFocus` restores the two-tone outline.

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
