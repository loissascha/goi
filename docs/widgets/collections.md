# Lists, trees and grids

[Widgets](README.md) · [File browser source](../../examples/files/main.go) · [Widget roadmap](../widget-roadmap.md)

Try `go run ./examples/files ./examples`. Select a folder, Shift-click another, drag the group into Bookmarks, then switch to List. Reorder bookmarks by dragging. Right-click a bookmark to edit its label; Enter saves it. Double-click a folder to browse it or a file to see its size and modification time. The example reads directories synchronously, treats symlinks as files and stores bookmarks in memory. It never writes to the filesystem.

## Choose a view

For [large collections](../performance.md#collections-and-caches), flat views access the application's slice directly. `TreeCollection` rebuilds its index of expanded rows each frame, reusing cleared storage. Collapse unused branches to reduce traversal.

`ListCollection`, `GridView`, `HorizontalCollection` and `TreeCollection` take the same arguments and return `CollectionResult`. For an index into a slice of strings, [ListView](list-view.md) is simpler. [TreeView](tree-view.md) supports single selection with automatic clearing on collapse.

```go
var selected goi.Selection
var grid bool
var items = []goi.CollectionItem{
    {ID: "assets", Label: "Assets", Branch: true},
    {ID: "logo", Label: "Logo", Subtitle: "SVG"},
    {ID: "notes", Label: "Notes", Subtitle: "Text"},
}

func frame(ui *goi.UI) {
    switched := ui.Toggle("grid", "Show grid", &grid)
    view := ui.ListCollection
    opts := goi.CollectionOptions{Multi: true, Style: goi.ListStyle{RowHeight: 52}}
    if grid {
        view = ui.GridView
        opts.MinCellWidth, opts.Style.RowHeight = 120, 110
    }
    if switched { opts.Reveal = selected.Cursor }
    result := view("files", items, &selected, 260, opts)
    if result.Activated != "" {
        // Open the item identified by result.Activated.
    }
}
```

Give each item a stable nonempty ID unique across the collection, including descendants. The default content supports `Label`, `Subtitle`, `Icon` and `Thumbnail` (`image.Image`, fitted inside the cell). Set `Disabled` to block interaction. `Style` uses `ListStyle`. The grid fits as many columns as possible after reserving the scrollbar. `MinCellWidth` defaults to 120 and fixed grid row height to 112 logical units.

For large folders, construct `set := icons.Global()` before opening the
window. In the frame, supply icons only for visible entries. This example
uses trusted absolute paths as IDs and marks directories with `Branch`:

```go
wake, scale := ui.Waker(), ui.Scale()
ui.ListCollection("files", items, &selected, ui.AvailableHeight(), goi.CollectionOptions{
    Icon: func(item goi.CollectionItem) *goi.Icon {
        return set.Preview(icons.Request{
            Path: item.ID, Directory: item.Branch, Size: 32, Scale: scale,
        }, wake).Icon
    },
})
```

The callback also supplies `Layout` with the resolved `cell.Item.Icon`.
Returning nil preserves the original icon. An existing thumbnail skips the
callback. See [file icons and fallbacks](icons.md#system-and-file-icons).

## Horizontal collections

Use `HorizontalCollection` for a filmstrip or a row of posters. Give each row a stable widget ID and keep its `Selection` across frames. The page scrolls vertically, and each row remembers its own horizontal offset.

```go
var watchingSelection, recentSelection goi.Selection

func home(ui *goi.UI, watching, recent []goi.CollectionItem) (activated string) {
    opts := goi.CollectionOptions{
        CellWidth: 160, ActivateOnSingleClick: true,
        Layout: func(tile *goi.UI, cell goi.CollectionCell) {
            tile.ImageRatio(cell.Item.Thumbnail, 2.0/3)
            tile.Label(cell.Item.Label)
        },
    }
    ui.ScrollArea("home", ui.AvailableHeight(), nil, func(page *goi.UI) {
        page.Label("Continue watching")
        a := page.HorizontalCollection("watching", watching, &watchingSelection, 300, opts)
        page.Label("Recently added")
        b := page.HorizontalCollection("recent", recent, &recentSelection, 300, opts)
        activated = a.Activated
        if b.Activated != "" {
            activated = b.Activated
        }
    })
    return activated
}
```

`CellWidth` defaults to 120 logical units. The positive height includes the horizontal scrollbar when needed. The row never wraps; `AutoHeight`, `AutoRowHeight`, `MinCellWidth` and `Style.RowHeight` do not size these tiles. Omit `Layout` for the default grid tile.

Swipe horizontally, use a trackpad, Shift+wheel or drag the scrollbar. Ordinary wheel motion scrolls the page. Left/Right moves between enabled items; Home/End jumps to either end. D-pad Up/Down moves between rows, and Select activates the cursor. Set `Reveal` to an item ID for one frame to bring it into view without changing selection.

Only visible tiles request icons and layout, including partially visible tiles. For a memory-limited TV, reuse the item slices and look up thumbnails from a bounded cache inside `Layout`. Queue missing images asynchronously and request a redraw when ready. Keeping a decoded `Thumbnail` on every item keeps all those images alive. See [measurements on Android TV](../performance.md#horizontal-collections-2026-12-26).

### Scroll arrows and custom controls

Set `Arrows: &goi.ScrollArrows{}` for a pair of themed buttons. They appear only when the row overflows. Each click moves one tile without selecting it. The buttons reserve space at the sides, disable at the ends and add no Tab or D-pad stops. `HideScrollbar` independently removes the track and gives its height back to the tiles. On vertical collections the same option gives the rows the full width. For a scrolling parent, set [`ScrollbarStyle.Hidden`](scroll-area.md) on the parent itself.

```go
ui.HorizontalCollection("movies", movies, &selection, 280, goi.CollectionOptions{
    CellWidth: 160, HideScrollbar: true,
    Arrows: &goi.ScrollArrows{
        OnHover: true, Step: 320,
        LeftIcon: previousIcon, RightIcon: nextIcon,
        Style: goi.ButtonStyle{Height: 40, Radius: 20},
    },
})
```

`OnHover` overlays the available directions while the pointer is over the row. Use the side buttons for touch screens. Omit either `*goi.Icon` to use the built-in chevron. Load custom icons once outside the frame.

For buttons elsewhere on the page, keep one `HorizontalScroll` per row. Queue commands before declaring the collection:

```go
var scroll goi.HorizontalScroll
var selection goi.Selection

func recent(ui *goi.UI, movies []goi.CollectionItem) {
    switch ui.Toolbar([]goi.Tool{
        {ID: "previous", Label: "Previous", Disabled: !scroll.CanScrollLeft()},
        {ID: "next", Label: "Next", Disabled: !scroll.CanScrollRight()},
    }) {
    case "previous":
        scroll.ScrollBy(-320)
    case "next":
        scroll.ScrollBy(320)
    }
    ui.HorizontalCollection("recent", movies, &selection, 280, goi.CollectionOptions{
        Scroll: &scroll, CellWidth: 160, HideScrollbar: true,
    })
}
```

`ScrollBy` adds a relative distance. `ScrollTo` replaces queued movement with an absolute destination. Both use logical units and the wheel animation, or move immediately with `ReducedMotion`. `JumpTo` always moves immediately. Layout clamps the destination and applies item `Reveal` or keyboard navigation last. After layout, `Offset` and `MaxOffset` report the current position and limit. `movies[scroll.First:scroll.End]` includes partially visible items and is empty for a clipped-out row. Controls above the row see the preceding frame's values.

## Scroll several collections together

Pass `goi.AutoHeight` (`-1`) as the height of `GridView`, `ListCollection` or `TreeCollection` to fit all rows. The window or enclosing `ScrollArea` handles scrolling. For example, two grids can share a page:

```go
ui.ScrollArea("home", ui.AvailableHeight(), &offset, func(page *goi.UI) {
    opts := goi.CollectionOptions{MinCellWidth: 160, AutoRowHeight: true}
    page.Label("Recently added")
    page.GridView("recent", recent, &recentSelection, goi.AutoHeight, opts)
    page.Label("Continue watching")
    page.GridView("watching", watching, &watchingSelection, goi.AutoHeight, opts)
})
```

Each grid wraps at the available width without reserving its own scrollbar. Layout and icon callbacks still run only for visible rows. Keyboard navigation, grid D-pad moves and `Reveal` bring the item into view through the parent. With automatic row heights, the page extent can adjust as unseen rows are measured. Use a positive height for an independently scrolling collection.

## Automatic grid row heights

Set `AutoRowHeight` to give each row the height of its tallest cell. This works with either a fixed viewport or `goi.AutoHeight`. For example, reserve a portrait poster above a title that can wrap:

```go
ui.GridView("movies", items, &selected, ui.AvailableHeight(), goi.CollectionOptions{
    MinCellWidth: 160,
    AutoRowHeight: true,
    Layout: func(u *goi.UI, c goi.CollectionCell) {
        u.Theme.Gap = 4
        u.ImageRatio(c.Item.Thumbnail, 2.0/3, goi.ImageContain)
        u.Label(c.Item.Label, goi.LabelStyle{
            Text: c.Text, Align: goi.AlignCenter, Wrap: true,
        })
    },
})
```

`ImageRatio` takes width divided by height. It uses the available content width after horizontal padding and reserves the same space for a nil image while it loads. With the default grid layout, a thumbnail or icon gets a square allocation above the text.

Goi measures the widgets in each visible row once per frame, excluding the trailing gap. Size widgets from their content or available width. `Bounds.H` and `AvailableHeight()` are estimates during layout, so using them to size the content can create a feedback loop. Canvas painting waits until the row height is known.

`Style.RowHeight` supplies the initial estimate and the fallback for an empty row. After the first measurement, unseen rows use that height. The scrollbar can adjust as rows come into view. Goi schedules another frame if the scrollbar changes the available width or a reveal needs correction. Offscreen heights are estimates until those rows return to view.

## Selection and activation

`result.MiddleClicked` reports the stable ID on middle-button release over the same enabled item in the same view. This leaves selection, cursor and keyboard focus unchanged. For example, open that ID in a background tab. `DataGrid` reports the same event for rows.

Set `CollectionOptions.ActivateOnSingleClick` to `true` to open an item with one plain click or tap. Handle `result.Activated` for clicks, taps, Enter and remote Select. The second click of a double-click won't open the item again. Modifier-clicks and Space still handle selection. The default is double-click activation.

In a focused `GridView`, D-pad arrows move between tiles and scroll the cursor into view. If there is no cursor, the first arrow selects the first enabled tile. At an edge, focus can move to a neighboring control. D-pad navigation works with either activation setting.

To hide the collection's pointer bar and outer keyboard or D-pad ring independently, use `FocusNone`:

```go
opts := goi.CollectionOptions{
    Style: goi.ListStyle{
        FocusIndicator: goi.FocusNone,
        KeyboardFocus:  goi.FocusNone,
    },
}
```

These settings preserve the cursor cell border and selection stripe. Set `HideSelectionIndicator: true` to hide the stripe. `KeyboardFocus` defaults to the two-tone ring. Use `FocusBar` or `FocusOutline` for an accent mark. [AlwaysShowFocus](../accessibility.md#set-visual-preferences) restores the two-tone ring even with `FocusNone`.

For a checkable list, set both `Multi` and `ToggleOnClick` in `CollectionOptions`. A plain click toggles one item and arrow keys move the cursor without clearing other choices. [MultiSelect](combo-box.md) uses this behavior in a popup. The file browser's Details view shares its selection with [DataGrid](data-grid.md).

Keep the `Selection` outside the frame. Use `Set(ids...)`, `Set()` to clear, and `Contains(id)`. Sorting, filtering and collapsing branches preserve IDs. Remove deleted IDs in the application. `Cursor` tracks keyboard focus within the view; `Anchor` starts a range. Set `Reveal` for one frame to scroll to an ID already present in the displayed hierarchy.

| Input | Effect |
|---|---|
| Click / double-click / Enter | By default, select / activate / activate the cursor item |
| Arrow keys, Home, End | Move to an enabled item; grid Up/Down move by rows |
| Type a label prefix | Search by prefix, ignoring case; resets after one second |
| Ctrl/Cmd-click or Space with `Multi` | Toggle membership |
| Shift-click or Shift+arrow with `Multi` | Select a range in current display order, skipping disabled items |
| Ctrl/Cmd+Shift with `Multi` | Add a range to the selection |
| Ctrl/Cmd+A with `Multi` | Select all enabled items in the current filtered, expanded view |
| Right-click | Report `Context`; keep the group if the item is already selected |

`Changed` and `ui.State(id).Changed` track changes to the selection IDs during the call. `Activated`, `Context` and `Toggled` contain the last corresponding item ID this frame. Call [ContextMenu](context-menu.md) after the collection with the same widget ID every frame. Store the context ID if the menu needs it later.

## Trees and custom content

`TreeCollection` updates `Expanded` on the supplied items. Click the marker to expand or collapse independently of selection. Left collapses or moves to the parent; Right expands or moves to a child. Supply `Children` or set `Branch: true` to show a marker before loading children. On `Toggled`, look up the item and populate its children when opening. `Indent` controls the spacing per level.

`Layout` runs only for visible cells, replacing their default content. Each callback receives a clipped UI scoped by collection and item ID. Use the same local IDs in different rows. Child controls handle their own clicks. Leave space for the row itself if it should also support selection and dragging.

```go
opts.Layout = func(row *goi.UI, c goi.CollectionCell) {
    parts := row.Split(goi.Flex(1), goi.Fixed(72))
    parts[0].Label(c.Item.Label, goi.LabelStyle{Text: c.Text, Ellipsis: true})
    if parts[1].Button("open", "Open") { openItem(c.Item.ID) }
}
```

Keep drafts in application state because offscreen widgets leave the frame. Apply structural changes after the collection returns. The [example](../../examples/files/main.go) shows inline bookmark editing. For large directories, cache metadata and load thumbnails asynchronously. Only visible cells get layout callbacks; trees still index expanded nodes, and building a multi-item drag selection scans the current items.

## Drag-and-drop within one window

Set `DragGroup` on the source and the same nonempty `DropGroup` on the destination. Set both for reordering. Dragging a selected item carries the enabled selected IDs in display order, excluding filtered and collapsed descendants. Dragging an unselected item carries that item alone. Move near the top or bottom of a destination to scroll. Escape cancels.

```go
opts := goi.CollectionOptions{Multi: true, DragGroup: "assets", DropGroup: "assets"}
result := ui.ListCollection("assets", items, &selected, 280, opts)
if d := result.Drop; d != nil {
    // Validate d.Source, d.IDs and d.Target against current application data.
    // Apply the requested operation once, including any undo bookkeeping.
}
```

`Drop.Source` is the source's local widget ID. Use distinct local names when multiple sources share a group. `DropBefore` and `DropAfter` identify insertion positions relative to `Target` (vertical in lists, horizontal in grids). `DropInto` means the middle of a branch, or empty space when `Target == ""`. `Modifiers` records the release modifiers. Same-view drops onto the dragged items or their descendants are rejected. Validate permissions, ancestry and stale IDs across views in your application.

Goi reports a request; the application owns copying, moving, undo and persistence. For transfers across applications, see [UI.DragFiles](../desktop.md#drag-files-out), [desktop file drops](../desktop.md#messages-and-file-drops) and [clipboard file references](../desktop.md#clipboard).
