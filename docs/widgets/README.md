# Widgets and layout

[Hello, world](../../README.md) · [Application guide](../guide.md) · [Live showcase](../../examples/showcase)

Use the examples inside `func(ui *goi.UI)` unless they define their own frame function. Declare persistent variables **outside** the callback. Draw controls every frame, even when another event has already fired. The UI and its child regions expire at the end of the frame.

Give each interactive widget a unique, stable string ID. IDs are shared across columns and scroll areas. Use a record key when rows can move. Tab and Shift-Tab follow declaration order. Sizes are logical units; controls stack vertically and the window scrolls automatically.

| Task | Reference |
|---|---|
| Display | [Label](label.md), [SVG icons](icons.md), [Separator](separator.md), [Progress](progress.md), [Spinner](spinner.md), [Toast](toast.md) |
| Images and styling | [Image](images.md), [Background and gradients](images.md#window-backgrounds), [Panel](images.md#panels) |
| Actions and help | [Button](button.md), [IconButton](icons.md), [Dialog](dialog.md), [Tooltip](tooltip.md) |
| Choices | [Checkbox](checkbox.md), [Toggle](toggle.md), [Radio](radio.md), [Select](select.md), [Slider](slider.md) |
| Input | [TextField](text-field.md), [TextArea](text-area.md), [NumberField](number-field.md) |
| Pickers | [ColorPicker](color-picker.md), [DatePicker](date-picker.md) |
| Menus | [MenuBar](menu-bar.md), [ContextMenu](context-menu.md) |
| Navigation | [Tabs](tabs.md), [Disclosure](disclosure.md), [ScrollArea](scroll-area.md) |
| Data | [ListView](list-view.md), [Table](table.md), [TreeView](tree-view.md) |
| Layout | [GroupBox](group-box.md), [Columns](columns.md), [Split](split.md), [Splitter](splitter.md), [Row](row.md) |
| Drawing | [Canvas](canvas.md), [InteractiveCanvas](interactive-canvas.md) |
| Window | [Window and Close](window.md), [title bars](../guide.md#wayland-and-cocoa-title-bars), [themes](../guide.md#style) |
