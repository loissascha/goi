# Desktop widget roadmap

[Application guide](guide.md) · [Widget reference](widgets/README.md) · [Editor follow-ups](editor-followups.md) · [Audio follow-ups](audio-followups.md)

Keep existing simple calls working. Put specialized workflows in runnable examples. For shared changes, run the [backend checks](../AGENTS.md) and record actual runtime coverage separately. The highest outstanding editor priority is native clipboard ownership and interoperability. Native audio device, loopback latency and device-loss checks remain open.

## Round 1 — Collections and interaction

- [x] [Stable selection and item events](widgets/collections.md) shared across lists, grids and trees. Test range anchors after filtering and reordering, disabled items, keyboard navigation and nested controls.
- [x] Visible-cell layouts, icons, thumbnails, lazy branches, context targets, keyboard search and reveal.
- [x] In-window drag groups, multi-item drops, before/after/into indicators, edge scrolling, Escape and same-tree cycle guards.
- [x] [Read-only file browser](../examples/files/main.go) with a folder tree, list/grid switching and editable temporary bookmarks.
- [ ] Follow-ups: measure large multi-selections, variable-height rows and provider-backed collections. Explore rubber-band selection, F2 across backends, lazy thumbnail loading, general widget drag sources and cross-window transfers. Validate touchpads, scaled displays and native focus loss.

## Round 2 — Creative controls and layout

- [x] [Slider and RangeSlider](widgets/slider.md): vertical and bipolar layouts, logarithmic and quadratic mappings, precision adjustments, reset, snapping, exact entry and keyboard handle selection.
- [x] [Numeric dragging](widgets/number-field.md#numeric-dragging) with typed drafts, cancellation and edit events for one undo operation per gesture.
- [x] [Two-axis scrolling](widgets/scroll-area.md#two-axis-scrolling), programmatic reveal, [stacked splitters](widgets/splitter.md), pane collapse, minimum sizes and reset. [Resizable inspector](../examples/inspector/main.go) with persistent layout.
- [ ] Check physical trackpads, fractional scaling and capture loss on native desktops. Evaluate custom mappings, vertical range editing on narrow tracks and default-value reset for paired ranges in real applications.

## Round 3 — Data and forms

- [x] [DataGrid](widgets/data-grid.md) with sortable, resizable and reorderable headers, hidden and frozen columns, custom cells, edit requests, copy and virtualized rows. [File details](../examples/files/details.go).
- [x] [ComboBox and MultiSelect](widgets/combo-box.md) with autocomplete, rich suggestions and filtering.
- [x] [Date, range, time and date-time fields](widgets/date-picker.md#compact-fields) with a shared anchored panel, month/year entry and clearing. [Schedule example](../examples/forms/main.go).
- [ ] Check native clipboard exchange, large selections, keyboard access in narrow grids and localized date entry on physical desktops.

## Round 4 — Desktop workspaces

- [x] [DocumentTabs](widgets/document-tabs.md) with stable IDs, dirty indicators, close requests, pointer and keyboard reordering, overflow and keyboard cycling.
- [x] [Toolbar, StatusBar, PropertyGroup and Property](widgets/workspace.md) with [mixed checkboxes](widgets/checkbox.md#mixed-values). Try the [multi-document notebook](../examples/workspace/main.go).
- [x] [Popover](widgets/popover.md) shares anchored positioning, scrolling, focus restoration and dismissal with the color, date and choice panels.
- [ ] Check scaled displays and native desktop input. Evaluate docking with real applications that need to move tabs between panes or windows. The current notebook uses a splitter and a single document strip.

## Round 5 — Advanced editors

- [x] [Shared selection, search, indentation, cached line layout and styled spans](widgets/text-area.md#search-and-highlighting). TextArea's existing line numbers and optional underlines cover the studio's needs. [SDL3 composition](editor.md#composition) separates drafts from committed input.
- [x] [ImageViewer](widgets/image-viewer.md) with fit, pan, cursor-centered zoom, pixel inspection, clipped overlays and optional CPU smoothing. Software tests compare nearest and smooth previews at 1×, 1.25× and 2×.
- [x] [FontPicker and GradientEditor](widgets/studio.md) in the [studio](../examples/studio/main.go). The application supplies fonts, paints the picture and owns document history.

## Next review

- [ ] Prioritize [native clipboard ownership and interoperability](editor-followups.md#next-priorities). Verify real IME candidate placement on SDL3 and extend composition to native backends.
- [ ] Profile edits in large wrapped documents and very long lines. Revisit incremental layout, interactive diagnostic gutters and a dedicated editor with a real application.
- [ ] Measure smooth pan and zoom on high-DPI displays before adding renderer-level filtering. Check the [remaining backend and hardware work](editor-followups.md) before retiring application workarounds.
