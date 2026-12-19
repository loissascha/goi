# Desktop widget roadmap

[Application guide](guide.md) · [Widget reference](widgets/README.md) · [Editor follow-ups](editor-followups.md) · [Audio follow-ups](audio-followups.md)

Keep existing simple calls working. Put specialized workflows in runnable examples. For shared changes, run the [backend checks](../AGENTS.md) and record actual runtime coverage separately. The highest outstanding editor priority is native clipboard ownership and interoperability. Native audio device, loopback latency and device-loss checks remain open.

## Round 1 — Collections and interaction

- [x] [Stable selection and item events](widgets/collections.md) shared across lists, grids and trees. Test range anchors after filtering and reordering, disabled items, keyboard navigation and nested controls.
- [x] Visible-cell layouts, icons, thumbnails, lazy branches, context targets, keyboard search and reveal.
- [x] In-window drag groups, multi-item drops, before/after/into indicators, edge scrolling, Escape and same-tree cycle guards.
- [x] [Read-only file browser](../examples/files/main.go) with a folder tree, list/grid switching and editable temporary bookmarks.
- [ ] Follow-ups: measure large multi-selections, variable-height rows and provider-backed collections. Explore rubber-band selection, F2 across backends, lazy thumbnail loading, general widget drag sources and cross-window transfers. Validate touchpads, scaled displays and native focus loss.

## Round 2 — Creative controls and layout (next)

- [ ] Extend sliders with vertical and bipolar layouts, nonlinear mappings, precision adjustments, reset, snapping and exact entry. Add a two-handle range control with keyboard operation.
- [ ] Add numeric dragging while retaining typed drafts, cancellation and one undo operation per gesture.
- [ ] Support horizontal and two-axis scrolling, programmatic reveal, stacked splitters, pane collapse, minimum sizes and reset. Exercise these in a resizable inspector with persistent layout.

## Round 3 — Data and forms

- [ ] Build an interactive data grid on the selection model: sortable and resizable headers, column visibility/order, frozen columns, custom cells, editing, copy and large data sources. Try a file details view.
- [ ] Add editable combo boxes, autocomplete, rich choices and multiple selection.
- [ ] Add compact date entry with an anchored calendar, year/month navigation, ranges and clearable values. Explore time and date-time fields. Reuse shared popup behavior from Round 4 as needed.

## Round 4 — Desktop workspaces

- [ ] Document tabs with stable IDs, dirty indicators, vetoable close, reordering, overflow and keyboard cycling.
- [ ] Compose toolbars, status bars and grouped property inspectors, including mixed checkbox states.
- [ ] Unify anchored popovers, clipping, focus restoration and dismissal. Evaluate docking after nested splitters and document tabs are proven.

## Round 5 — Advanced editors

- [ ] Improve shared text editing, including IME, selection APIs, search, indentation and large documents. Evaluate styled spans, gutters and diagnostics in a separate editor.
- [ ] Add an image viewer with pan, zoom, fit, pixel inspection and overlays after validating per-image filtering.
- [ ] Explore font picking and gradient editing using real editor examples. Keep painting, synthesis and document history in applications.
