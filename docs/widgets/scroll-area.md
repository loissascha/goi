# ScrollArea

[Widgets](README.md) · `ScrollArea(id string, height float32, offset *float32, layout func(*goi.UI))`

Clips a vertical stack to `height`. Wheel motion goes to the innermost view first, then its parent at the edge. Drag the thumb or Tab to a control to reveal it. `offset` is a logical distance from the top; pass `nil` for automatic storage while present.

```go
ui.ScrollArea("history", 180, &offset, func(body *goi.UI) {
    for _, entry := range history {
        body.Label(entry)
    }
})
```

Use the child only inside the callback. It reserves room for a scrollbar. `body.Height` is the window viewport height.
