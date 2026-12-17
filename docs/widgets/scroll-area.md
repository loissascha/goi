# ScrollArea

[Widgets](README.md) · `ScrollArea(id string, height float32, offset *float32, layout func(*goi.UI), style ...goi.ScrollbarStyle)`

`Width` includes thumb padding. `Track`, `Thumb`, `HoverThumb`, `Radius`, `Padding` and `MinThumbSize` affect the scrollbar. Set `WidgetStyles.Scrollbar` to share geometry and appearance across lists, trees, tables and text areas.

Clips a vertical stack to `height`. Wheel motion goes to the innermost view first, then its parent at the edge. Drag the thumb or Tab to a control to reveal it. `offset` is a logical distance from the top; pass `nil` for automatic storage while present.

```go
ui.ScrollArea("history", 180, &offset, func(body *goi.UI) {
    for _, entry := range history {
        body.Label(entry)
    }
})
```

Use the child only inside the callback. The child uses the full width unless the previous frame overflowed. When overflow changes, the width adjusts on the next frame so the callback runs only once per frame. `body.Height` is the window viewport height.
