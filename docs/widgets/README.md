# Widgets and layout

[Hello, world](../../README.md) · [Application guide](../guide.md) · [Live showcase](../../examples/showcase)

Use the examples inside `func(ui *goi.UI)` unless they define their own frame function. Declare persistent variables **outside** the callback. Draw controls every frame, even when another event has already fired. The UI and its child regions expire at the end of the frame.

Give each interactive widget a unique, stable string ID. IDs are shared across columns and scroll areas. Use a record key when rows can move. Tab and Shift-Tab follow declaration order. Sizes are logical units; controls stack vertically and the window scrolls automatically.

See [widget defaults and scoped styles](../style.md#widget-styles-and-scoped-defaults) for `WidgetStyles`, `WithTheme`, `Disabled` and `Space`. The examples below use optional final styles and options; omit them for the default behavior.

| Task | Reference |
|---|---|
| Debug and test | [Inspect a widget and open its source](../inspector.md), [headless input and screenshot tests](../testing.md) |
| Components | [Scope, State, focus and custom widgets](widget.md) |
| Accessibility | [Keyboard traversal, high contrast and reduced motion](../accessibility.md), [accessible names, roles and actions](../accessibility.md#names-and-custom-controls) |
| Advanced editors | [ImageViewer](image-viewer.md), [FontPicker, GradientEditor and DrawGradient](studio.md), [font fallback](studio.md#font-fallback), [selection, search, indentation and styled spans](text-area.md#search-and-highlighting), [TextComposition](../editor.md#composition) |
| Desktop workspaces | [DockSpace and saved layouts](docking.md), [DocumentTabs](document-tabs.md), [CommandPalette, ConfiguredToolbar and Sidebar](workspace.md#command-palette), [Toolbar, StatusBar and properties](workspace.md), [MixedCheckbox](checkbox.md#mixed-values), [Popover](popover.md) |
| Display | [Label](label.md), [System, raster and SVG icons](icons.md), [Separator](separator.md), [Progress](progress.md), [Spinner](spinner.md), [Toast](toast.md) |
| Images and backgrounds | [Image](images.md), [ImageRatio](images.md#size-an-image-by-aspect-ratio), [DrawImageLinear](images.md#bilinear-filtering), [Surface, masks and blend modes](surfaces.md), [Background and gradients](images.md#window-backgrounds) |
| Actions and help | [Button](button.md), [IconButton](icons.md), [Dialog](dialog.md), [Tooltip](tooltip.md) |
| Choices | [Checkbox](checkbox.md), [Toggle](toggle.md), [Radio](radio.md), [Select](select.md), [Slider and RangeSlider](slider.md) |
| Input | [Form and SubmitButton](form.md), [TextField](text-field.md), [TextArea](text-area.md), [NumberField](number-field.md), [FloatField](float-field.md) |
| Editable choices | [ComboBox and MultiSelect](combo-box.md) |
| Pickers | [ColorPicker, ColorSwatch and ColorWheel](color-picker.md), [DatePicker, DateField, DateRangeField, TimePicker and DateTimeField](date-picker.md) |
| Menus | [MenuBar](menu-bar.md), [ContextMenu](context-menu.md) |
| Navigation | [RouteLink and Back](../routing.md), [Tabs](tabs.md), [Disclosure](disclosure.md), [ScrollArea and ScrollArea2D](scroll-area.md) |
| Data | [ListView](list-view.md), [Table](table.md), [DataGrid](data-grid.md), [TreeView](tree-view.md) |
| File and asset browsers | [ListCollection, TreeCollection, GridView, Selection and drag-and-drop](collections.md), [automatic grid row heights](collections.md#automatic-grid-row-heights) |
| Scrolling a page of lists or grids | [AutoHeight and shared scrolling](collections.md#scroll-several-collections-together) |
| Layout | [Box](../layout.md#aligning-a-stack-with-box), [Panel](panel.md), [GroupBox](group-box.md), [Columns](columns.md), [Split](split.md), [SplitVertical, Center and available space](../layout.md#remaining-space), [Splitter](splitter.md), [Row](row.md) |
| Drawing | [Canvas and drawing helpers](canvas.md), [Path and Transform](canvas.md#paths-and-transforms), [InteractiveCanvas](interactive-canvas.md), [Widget](widget.md#custom-widgets) |
| Window | [Window and Close](window.md), [title bars](../windows.md#title-bars), [themes](../style.md) |
