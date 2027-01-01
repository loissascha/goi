# Widget and desktop roadmap

**Next: [Development tracks and TODOs](development-tracks.md)** — text and accessibility, advanced widgets, CLI and distribution.

[Application guide](guide.md) · [Widget reference](widgets/README.md) · [Editor follow-ups](editor-followups.md) · [Audio follow-ups](audio-followups.md)

**Current: [Round 11 — Developer experience](#round-11--developer-experience).** Rounds 1–5 delivered the widget set. Rounds 6–11 focus on using it in desktop applications. Each checkpoint includes a runnable example or reproducer, a reference, automated checks and a list of remaining platform tests. Checkmarks indicate implementation with the documented scope. Record runtime coverage separately from [build and dependency checks](../AGENTS.md).

Keep existing simple calls working. Leave filesystem operations, document history, painting and synthesis with applications. Native clipboard interoperability is the highest outstanding editor priority. Native audio device, loopback latency and device-loss checks remain open.

## Round 1 — Collections and interaction

- [x] [Stable selection and item events](widgets/collections.md) shared across lists, grids and trees. Test range anchors after filtering and reordering, disabled items, keyboard navigation and nested controls.
- [x] Visible-cell layouts, icons, thumbnails, lazy branches, context targets, keyboard search and reveal.
- [x] [Automatic GridView row heights](widgets/collections.md#automatic-grid-row-heights) and [ImageRatio](widgets/images.md#size-an-image-by-aspect-ratio). [Measured scrolling](performance.md#gridview-row-heights) with 100,000 items and variable heights on Linux.
- [x] [AutoHeight](widgets/collections.md#scroll-several-collections-together) for lists, grids and expanded trees. [Benchmarks](performance.md#parent-scrolled-collections-2026-12-25) cover four stacked grids and parent scrolling through 100,000 items.
- [x] In-window drag groups, multi-item drops, before/after/into indicators, edge scrolling, Escape and same-tree cycle guards.
- [x] [Read-only file browser](../examples/files/main.go) with a folder tree, list/grid switching and editable temporary bookmarks.
- [ ] Follow-ups: measure large multi-selections and provider-backed collections. Check automatic grid heights with live thumbnails on physical devices. Explore rubber-band selection, F2 across backends, lazy thumbnail loading, general widget drag sources and cross-window transfers. Validate touchpads, scaled displays and native focus loss.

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

## Round 6 — Desktop integration

### 6A · Clipboard, file picking and idle windows

- [x] [Text, PNG and file references](desktop.md#clipboard) on the four Goi-owned desktop backends, including X11 incremental transfer and Wayland selection ownership.
- [x] [Picker starting folders and application-owned RecentPaths](desktop.md#folders-and-recent-paths). Try `go run ./examples/exchange` with the [walkthrough](desktop.md#try-desktop-exchange).
- [x] Bring [opt-in on-demand rendering](editor.md#on-demand-rendering) forward from Round 9. Preserve default pacing and wake for timers, input and worker results.
- [ ] **Next validation:** repeat the [exchange checks](editor-followups.md#desktop-exchange-validation) on physical desktops. Verify alpha, file references, ownership replacement, cancellation, focus and idle behavior across applications.

### 6B · Dragging files and desktop parity

- [x] [Outgoing file drags](desktop.md#drag-files-out) on native backends. Try **Drag files out** in `go run ./examples/exchange`. X11 tests cover acceptance, rejection, cancellation, timeout and ownership loss.
- [x] [Clipboard compatibility](desktop.md#clipboard): Windows bitmap conversion, SDL3 MIME exchange and GNOME copied-file lists.
- [x] Live desktop-wide X11 DPI updates, Wayland integer output tracking and Win32 fullscreen restoration after a display disconnect. The exchange example shows the effective scale.
- [x] [Keyboard shortcuts](widgets/menu-bar.md#keyboard-shortcuts): prevent modified and repeated clipboard edits, and let document bindings handle Cmd+W on Cocoa.
- [ ] [Physical checks](editor-followups.md#desktop-exchange-validation): verify Windows, Cocoa and Wayland interoperability, mixed-DPI monitor changes, actual file managers and keyboard layouts. X11 per-monitor DPI and Wayland fractional scaling remain open.

## Round 7 — Rendering and graphics

### 7A · Image filtering

- [x] [DrawImageLinear and smooth previews](widgets/images.md#bilinear-filtering) on GLES and Metal, with cached CPU fallback. Large GPU sources use a tile-aligned visible region. Compare [Studio](../examples/studio/main.go) and test GLES readback against software at 1×, 1.25× and 2×.
- [ ] Verify Metal shaders and physical Retina displays. Measure pan and zoom with real editor documents. [Validation details](editor-followups.md#advanced-editor-validation).

### 7B · Vector drawing

- [x] [Paths and transforms](widgets/canvas.md#paths-and-transforms), quadratic and cubic Béziers, antialiased fills, round strokes and inverse pointer mapping. Try the [shooting star editor](../examples/vector/main.go). Compare software and GLES at 1×, 1.25× and 2×.

### 7C · Compositing

- [x] [Offscreen surfaces, vector masks and blend modes](widgets/surfaces.md). Move a feathered mask in [Afterglow](../examples/layers/main.go). CPU compositing works without a window. Compare bilinear previews across software and GLES at 1×, 1.25× and 2×.

### 7D · Text rendering and input

- [x] Ordered [font fallback and Unicode coverage](widgets/studio.md#font-fallback) for drawing, measurement, wrapping and hit testing. Try the editable [font sample](../examples/fonts/main.go).
- [ ] Shape text in script and direction runs. Check ligatures, combining marks, bidirectional layout and selection at UTF-8 cluster boundaries.
- [ ] Verify real IME candidate placement on SDL3 and extend composition to native backends.

## Round 8 — Advanced application layouts

- [x] 8A: [Command palette, configurable toolbars and collapsible sidebars](widgets/workspace.md). Try Ctrl/Cmd+K, the View presets and Ctrl/Cmd+I in [Workspace](../examples/workspace/main.go).
- [x] 8B first checkpoint: [WindowGroup](multiple-windows.md) on native Linux and Win32. Independent window lifetimes, focus and redraw with serialized callbacks. [Postcard editor and preview](../examples/windows/main.go) includes a single-window fallback.
- [x] 8B Cocoa: shared AppKit event loop, independent software and Metal views, focus, close vetoes, reopening and floating dock tools.
- [ ] 8B parity: verify live Wayland and Win32 focus, close vetoes and reopening. Extend simultaneous windows to SDL3 with shared event routing.
- [x] 8C first checkpoint: [DockSpace](widgets/docking.md) with two resizable tab groups, drag targets, independent floating windows on WindowGroup backends and application-owned layout restoration. [High country](../examples/docking/main.go) recalls detached tools and skips missing panes. The desktop places floating windows on startup.
- [ ] Verify 8C across real monitor removal and DPI changes, Wayland and Win32. Evaluate nested splits and dragging native windows back into a dock.

## Round 9 — Performance and efficiency

- [x] 9A: [Idle CPU, wake and animation probe](performance.md), SDL3 and GoGPU on-demand drawing, warm frame benchmarks and lower widget allocation costs. Measured on private X11/Xvfb.
- [ ] Repeat 9A on physical Wayland, Cocoa and Win32 desktops.
- [x] 9B: [Large edits and long lines](performance.md#large-documents), incremental paragraph layout, [collection scrolling and texture/glyph churn](performance.md#collections-and-caches). Run `go run ./examples/largeedit` for live edit timing and use the benchmarks for repeatable comparisons.
- [x] 9C: [Word and line selection](editor.md#word-and-line-selection), dragging by selection unit and word navigation/deletion. Try `go run ./examples/editor` with standard and custom controls.
- [ ] Measure edits near the start of one very long paragraph, whole-string replacement costs and large-tree traversal in applications.
- [ ] Use a real document editor to assess incremental layout, interactive diagnostic gutters and a dedicated editor.

## Round 10 — Accessibility and application polish

- [x] 10A: [Keyboard navigation, focus indicators, high contrast and reduced motion](accessibility.md). Try `go run ./examples/accessibility` with Tab, Shift+Tab, Space, arrows, Esc and Enter.
- [x] 10B: [Control roles, names, values and actions with opt-in Linux AT-SPI](accessibility.md#linux-screen-reader-support). Inspect `go run ./examples/accessibility -screen-reader`.
- [ ] Validate speech with Orca, expand text, menu and collection support, and add Windows UI Automation and macOS accessibility adapters. Verify with NVDA and VoiceOver.
- [ ] Continue keyboard checks for complex editors and docking. Verify visual preferences on physical desktops and evaluate native preference detection.
- [x] 10C: [Configurable shortcuts](preferences.md#bind-commands-by-stable-id) with portable modifiers, conflict checks and unbinding.
- [x] 10D: [English and German translations, responsive fields and mirrored rows](preferences.md#translate-labels-and-mirror-rows). Try both checkpoints with `go run ./examples/preferences`.
- [ ] Extend direction support to complex layouts and validate bidirectional text, shaping and editing with native speakers.

## Round 11 — Developer experience

- [x] 11A: [Inspect widget IDs, bounds, clipping, focus and Go call sites](inspector.md). In `go run ./examples/showcase`, press Ctrl/Cmd+I, hover a widget and press Ctrl/Cmd+U.
- [x] 11B: [Headless interaction and screenshot comparisons](testing.md) with an embedded font, fixed scale and manual clock. Run `go test -count=1 ./examples/startertext`.
- [x] 11C: [Checklist and text counter starters](starters.md). [Packaging smoke test](shipping.md#smoke-test-the-starters-on-linux) in fresh consumer modules: extracted Linux apps on Xvfb, Windows amd64 and macOS arm64 cross-builds. DZGOI compiled using a temporary local Goi replacement.
- [ ] Test installation and signing on clean target desktops, exercise real applications interactively and complete [remaining hardware work](editor-followups.md). Native clipboard interoperability remains the highest outstanding editor priority.
