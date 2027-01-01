# Development tracks

[Desktop surfaces milestone](layer-shell.md) — native Wayland client, five
focused examples and an [integrated showcase](../examples/layer-showcase/main.go).
[Automated checks and remaining device tests](layer-shell-testing.md).
Native clipboard interoperability remains the highest open [desktop editor priority](editor-followups.md#next-priorities).

[Widget roadmap](widget-roadmap.md) · [Editor priorities](editor-followups.md#next-priorities) · [Platform checks](platform-parity.md) · [Performance](performance.md)

Use this as the development backlog. Start with **Track 1**. Charts, release checks and the CLI can proceed independently. Build rich text and the code editor on the same text geometry used by ordinary controls. Keep the existing simple calls and optional package boundaries. API names below are proposals until linked to a reference.

Check off only the scope demonstrated by a test or reproducer. Link the example, docs and results, including the backend and device. Keep cross-builds, automated runtime tests and human verification separate. Record comparable before/after timings and allocations, including cold loads, warm frames and cache limits. For every new interactive control include keyboard use, focus, accessible names/actions and headless tests.

## Track 1 — Text, editing and accessibility

[Verification guide and platform matrix](text-verification.md) · [Benchmark record](performance.md#international-text). Partial features remain unchecked below. The highest outstanding [Pici priority](editor-followups.md#next-priorities) is native clipboard interoperability.

### 1A. Shared layout and rendering

- [ ] Baseline ASCII, multilingual and long-document measurement, drawing, wrapping, hit testing and edits. Compare software and accelerated rendering with fixed fonts; track cache growth under changing text and sizes.
- [x] Evaluate pure-Go shaping and segmentation (go-text, x/text). Preserve desktop builds without cgo and existing UTF-8 byte offsets. Map source bytes to graphemes, shaped clusters, glyph IDs, visual runs and caret positions. `TestShapedGeometry`, `TestShapedWrappingAndArrows` and the Linux backend matrix.
- [ ] Shape contextual Arabic, Indic conjuncts, combining marks and ligatures. Resolve paragraph direction and mixed Hebrew/Arabic, English, digits and punctuation. Break lines without splitting clusters and reorder each line in paragraph context.
- [ ] Share results across labels, canvas, fields, text areas and custom editors. Test measurement, painted pixels, clipping, styled spans, disjoint selection rectangles, zoom and inverse hit testing. Keep a measured simple-text path, bounded caches and visible-line work for large documents.
- [x] Extend [Fonts](../examples/fonts) with a reproducible multilingual specimen, including decomposed accents, flags, family emoji, mixed directions and missing characters. [Font requirements and pixel tests](text-verification.md): `TestTypographyPixels`, `TestFontFallbackGLES`.

### 1B. Fonts and editing

Implemented `SystemFonts`, `SystemFontPicker`, `WithAxes`, grapheme editing, word movement, mixed-direction visual stops, preferred X and platform input adapters. `TestSystemTypography`, `TestTypographyAxes`, `TestGraphemeEdits`, `TestClusterLimitsAndWords` and `TestIMEBatch` cover Linux and simulated input. Pending: native font discovery on Windows/macOS, real CJK keyboards, complex wrap and secondary caret affinity checks.

- [ ] Discover Linux, Windows and macOS fonts on demand. Resolve aliases, family, weight and style; expose discovery to the picker. Allow deterministic embedded-only operation. Test unavailable, corrupt and duplicate fonts.
- [ ] Select fallback by cluster/script, support variable axes and color emoji. Validate fallback metrics, missing glyph reporting, licensing of fixtures and bounded font loading.
- [ ] Move, select and delete by grapheme in standard and custom editors. Preserve byte offsets; specify length limits and behavior for programmatic offsets. Test decomposed text, emoji modifiers, flags, ZWJ sequences, undo and redo.
- [ ] Add visual bidi navigation, Unicode word boundaries, line/paragraph selection, horizontal preference across wrapped lines, selection while scrolling, indentation and platform shortcuts. Check passwords, paste and undo grouping. Evaluate optional spellchecking separately.
- [ ] Complete IME preedit, selected segment, commit, cancellation, focus and candidate rectangle handling through scrolling and transforms. Compare SDL3 with Win32, Cocoa, Wayland, X11, Android, iOS and browser composition. Verify real CJK keyboards in [Editor](../examples/editor). Track physical Android TV Next/Done/Back and iOS Return in [follow-ups](editor-followups.md).

### 1C. Accessibility

`TestReaderItemsAndMenu`, `TestReaderRanges`, `TestTextOffsets` and the live Linux registry test cover menu isolation, visible rows, slider and selection requests, offsets and privacy. Android emulator node discovery passed. [Example and remaining checks](accessibility.md#platform-checks): desktop and mobile speech, native actions, hierarchy and long-document ranges.

- [ ] Extend the [shared semantics](accessibility.md) with stable identities, hierarchy, bounds, names, roles, states, values, activation, adjustment, announcements and focus synchronization. Test password redaction, modal isolation, custom controls and removal of stale nodes.
- [ ] Expose text ranges and selections using the shared layout; support menus, table cells, virtualized rows and trees without materializing the entire dataset. Test native offset conversions and scrolling to offscreen focus.
- [ ] Implement Windows UI Automation (Narrator/NVDA), Cocoa NSAccessibility (VoiceOver) and Android virtual nodes (TalkBack). Check discovery, traversal, actions and focus events separately on each.
- [ ] Complete Linux AT-SPI Text/Value and screen coordinates (Orca), iOS VoiceOver navigation and browser ARIA. Validate contrast, text scaling and reduced motion.
- [ ] Extend [Accessibility](../examples/accessibility): open a menu, create and edit a document, select a row, adjust a slider, save through a dialog and return focus. Record keyboard-only and spoken results per platform.

## Track 2 — Advanced widgets

[Walkthrough, API choices and limits](advanced-widgets.md) · [Benchmark record](performance.md#advanced-widgets). Implemented against Track 1 byte offsets and layout. Checked items below cover implementation and automated verification. Human checks are listed separately.

### 2A. Rich text and Markdown

- [x] Selectable `RichDocument` with styled runs, paragraphs, links, images, lists, tables, theme inheritance and cross-block copy. Go construction and optional [Goldmark parser](../markdown). `TestRichSelectionAndLinks`.
- [x] Render headings, emphasis, strikeout, inline/fenced code, numbered, bullet and task lists, quotes, rules, links, images and tables. Application control over activation, raw HTML and images. `TestGFM`, `TestNotebook`.
- [x] Anchors, contents, search, syntax highlighting, lazy images, visible-block layout and custom renderers. [Math and editing evaluation](advanced-widgets.md#api-and-content-policy). `FuzzParse`, `TestRichLazy`, `TestRichAccessibleOrder`.
- [x] [Split Markdown editor](../examples/markdown) with file tree, tabs, source, live preview, proportional scroll sync, search and theme switching.
- [ ] Check selection, scroll alignment, real clipboard exchange and spoken link order on target desktops.

### 2B. Optional `goi/plot`

- [x] [Simple and multi-series APIs](../plot), linear/time axes, tick formatting, labels, legends, line, area, bar, scatter and histogram plots. Streaming ring, autoscale and reset. `TestDashboard`, `TestGallery`.
- [x] Wheel/pinch input through canvas scrolling, pan, crosshairs, tooltips, point/range selection, annotations and multiple vertical axes. Keyboard navigation and `Chart.Table`. `TestInteract`, `TestAxesExport`.
- [x] Visible clipping, extrema-preserving reduction, buffer reuse and static layers. `BenchmarkMillion` and `TestReduce` cover 1,000 pixels, gaps, spikes, original extrema and ring updates.
- [x] Log scales, pie/donut, heatmaps, candlesticks, spectrograms and PNG/SVG export. [Box, radar and polar evaluation](advanced-widgets.md#api-and-workload). [Live dashboard and waveform](../examples/plots).
- [ ] Verify physical pinch gestures, chart announcements and device-scale readability.

### 2C. Code editor

- [x] Reuse TextEditor and TextArea geometry, history, spans, scrolling and search. Gutter, active line, monospace style, configurable tabs/wrap, indentation guides, auto-indent, bracket matching/pairing, comments, whitespace, replace and go-to-line. `TestCodeEditor`.
- [x] [Scanner, Chroma and incremental parser comparison](advanced-widgets.md#api-and-design-choices). Incremental line token reuse; `TestIncrementalGo`, `BenchmarkCodeHighlight` and `BenchmarkGoScanner10k` cover multiline state, distant edits, 10,000 paragraphs and a 100,000-character line.
- [x] Multiple cursors, rectangular selection, folding, bookmarks, breakpoint gutter, minimap, diagnostics, hover, completion, snippets and diff views. `TestCodeMarksAndDiff`, `TestWorkbench`.
- [x] [Optional LSP](../lsp) with UTF-16, cancellation and stale response tests. [Dockable mini IDE](../examples/ide) with gopls definition, references, rename, formatting, actions and workspace symbols. `TestGopls` ran against gopls v0.25.0 on Linux.
- [ ] Verify native editing, focus across floating panes, IME candidate placement and spoken feedback. No Pici workaround removed.

## Track 3 — CLI, distribution and release confidence

2027-01-01: [CLI and examples](cli.md) · [Verification, support matrix and outstanding checks](release-checks.md) · [Benchmarks](performance.md#cli-and-packaging). The unchecked items below include remaining device and distribution checks.

### 3A. One entry point

- [x] Unified commands and shared compatibility builders. [Consumer tests](../scripts/check-goi.sh) compare Wasm and service workers, build from local source and test a published module.
- [x] Optional validated [goi.toml](../examples/starterchecklist/goi.toml), defaults and flag overrides. `TestManifest` checks invalid input and redaction. Signing credentials stay external.
- [x] `doctor` checks Go, toolchains, packagers, SDKs and runtime indicators separately from device permissions. Linux and Android `--check` builds passed.

### 3B. Linux packages — first distribution priority

- [x] Shared Linux installation tree, desktop, icon, MIME, AppStream, notices and tar. `TestLinuxMetadata`, desktop-file-validate and AppStream passed. [Runtime requirements](cli.md#linux).
- [x] All five Linux formats built for amd64 and arm64 starter, plus amd64 Localstream. [Flatpak](../scripts/check-flatpak.sh) installed, launched, updated and removed with a private user installation; X11 forced separately. Moved AppDir, FUSE and extracted AppImage ran.
- [x] DEB control and payload, RPM spec and architecture, [install, upgrade, config retention and removal](../scripts/check-upgrades.sh) on Debian, Ubuntu, Fedora and openSUSE.
- [ ] Run offline Flatpak manifest with SDK, exercise real file portals and media permissions, verify menus and associations on clean desktops, missing runtimes, signed repository updates and arm64 execution.

### 3C. Other targets

- [x] Built Windows ZIP and NSIS, debug Android APK and disposable signed APK/AAB, ran Android SDK emulator checks and Chromium static/PWA tests including worker updates. Apple adapters cross-built; native validation remains.

- [ ] Windows: portable ZIP, version resources, icon, DPI manifest, shortcuts, associations and an installer with upgrade/uninstall. Choose one installer tool first; support optional signing and verify on clean Windows.
- [ ] macOS: reuse [goi-bundle](macos-packaging.md), automate universal app, entitlements, Developer ID signing, notarization, stapling and DMG creation. Verify Gatekeeper on a separate machine.
- [ ] Android: reuse [signed APK/AAB support](android-release.md). Verify Play internal delivery and an update preserving data on phone and TV, including permissions and media.
- [ ] iOS: add version/build, entitlements, privacy declarations, distribution profiles, archive and IPA export. Validate with Xcode, App Store Connect and TestFlight, including upgrades.
- [ ] Web: exercise [static and PWA deployment](web.md), subpaths, offline reload, cache updates, browser fallback and mobile browsers.

### 3D. Reliability

- [x] Added [PR, scheduled and tag workflows](../.github/workflows/verify.yml), linted with actionlint. Local Linux checks passed. Confirm hosted runs, particularly Windows and Apple jobs.
- [x] [Support matrix and compatibility policy](release-checks.md#compatibility-policy). Localstream tests passed; Pici, Soundi and Phil unavailable.

- [ ] PR checks: default/SDL3 tests, cgo-free Linux variants, backend selection, headless screenshots, native desktop smoke tests, Wasm/browser and starter packaging. Start with [existing scripts](../scripts).
- [ ] Scheduled checks: emulators/simulators, renderers, memory and teardown, large documents and dependency compatibility. Release checks: published module in a fresh consumer, signed artifacts, clean installs and updates, documentation examples and benchmark comparison.
- [x] [Goi Hardware](../examples/hardware) now exports build, OS, backend, renderer, scale, estimated logical DPI and ratings. `TestHardwareNavigation` covers report fields and navigation. Verify new pages on hardware.
- [ ] Highest open desktop editor priority: [native clipboard interoperability](editor-followups.md#next-priorities), including large transfers, blocked providers and shutdown. Use a disposable clipboard. [Audio hardware](audio-followups.md): Windows physical speaker/microphone, latency, unplug and restart remain open.
- [ ] Repeat consumer checks against the published tag. Record evidence before retiring any workaround.
