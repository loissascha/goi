# ScrollArea

## Two-axis scrolling

Keep a `goi.ScrollState` across frames or pass `nil` for automatic offset storage. `ScrollArea2D` takes viewport height followed by minimum content width. The child lays out at least that wide. The content height follows the widgets declared inside it. The two scrollbars appear independently.

```go
var board goi.ScrollState

func frame(ui *goi.UI) {
    if ui.Button("last", "Last channel") {
        board.Reveal = &goi.Rect{X: 1100, Y: 0, W: 100, H: 38}
    }
    ui.ScrollArea2D("board", 240, 1200, &board, func(body *goi.UI) {
        for i, col := range body.Columns(12) {
            col.Label(fmt.Sprintf("Channel %d", i+1))
        }
    })
}
```

Set `Offset.X` or `Offset.Y` before layout to scroll directly. `Reveal` brings a content-relative rectangle into view once and is then cleared. Read `Visible` for the viewport in content coordinates and `ContentHeight` for the measured height. Tab reveals nested controls on both axes. Drag either scrollbar or use horizontal wheel input; Shift-wheel scrolls sideways. An [InteractiveCanvas](interactive-canvas.md) with `CaptureWheel` keeps priority over the container.

Desktop scrolling moves 120 logical pixels per discrete wheel notch over 120 ms. Precise pixel input, browser wheel distances and captured canvas deltas keep their original units.

## Vertical scrolling

[Widgets](README.md) · `ScrollArea(id string, height float32, offset *float32, layout func(*goi.UI), style ...goi.ScrollbarStyle)`

`Width` includes thumb padding. `Track`, `Thumb`, `HoverThumb`, `Radius`, `Padding` and `MinThumbSize` affect the scrollbar. Set `WidgetStyles.Scrollbar` to share geometry and appearance across lists, trees, tables and text areas.

Use `Hidden` to keep the full content width even when the page starts to overflow. The track has no hit area. Wheel, touch and D-pad scrolling still work. `ScrollArea2D` applies the option to both axes.

```go
ui.ScrollArea("home", ui.AvailableHeight(), &offset, drawHome, goi.ScrollbarStyle{Hidden: true})
```

For a shared setting use `WidgetStyles.Scrollbar.Hidden`. Individual widgets also accept `HideScrollbar` on `CollectionOptions`, `ListStyle` (including `TreeStyle.Rows`), `TableStyle` (including `GridOptions.Style` for both axes of `DataGrid`) and `TextAreaOptions`. Hiding a parent scrollbar leaves nested widgets' styles alone.

Clips a vertical stack to `height`. Wheel motion goes to the innermost view first, then its parent at the edge. Drag the thumb or Tab to a control to reveal it. `offset` is a logical distance from the top; pass `nil` for automatic storage while present.

```go
ui.ScrollArea("history", 180, &offset, func(body *goi.UI) {
    for _, entry := range history {
        body.Label(entry)
    }
})
```

To [scroll several collections together](collections.md#scroll-several-collections-together), give `ScrollArea` a positive viewport height and pass `goi.AutoHeight` to each `GridView`, `ListCollection`, `TreeCollection`, `ListView` or `ListItems` inside it.

Use the child only inside the callback. The child uses the full width unless space is reserved for a scrollbar. When overflow changes, the width adjusts on the next frame so the callback runs only once per frame. If width-dependent content fits only at the narrower width, the area keeps that width to prevent the scrollbar from flickering. `body.Height` is the window viewport height.
