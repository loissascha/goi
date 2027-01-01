# Track 2: advanced widgets

[Backlog](development-tracks.md#track-2--advanced-widgets) · [Measurements](performance.md#advanced-widgets) · [Text and fonts](text-verification.md)

Run from the repository root. All three examples accept `-renderer software` and `-frames 5` for a short smoke test. Insert `-tags sdl3` before the package path to test SDL. Omit `-frames` for the walkthrough. The editors keep changes in memory. The chart export buttons create new temporary files and display their paths.

## 1. Notebook

```sh
go run ./examples/markdown
```

1. In Guide.md change the heading, edit the table and toggle `[x]` in the source. Check the preview and contents update together. Toggle the light theme. The Arabic and Hebrew quote uses the bundled DejaVu Sans fallback.
2. Drag from the first paragraph into the table. Copy and paste into the source or a scratch document. Expect plain text, newlines between paragraphs, tabs between cells and alt text for images. The preview is read-only. With preview focus, use Left/Right for caret movement, Up/Down to scroll, Ctrl/Cmd+A and C to copy and Enter on a link to activate it.
3. Follow **Jump to code**, then **Back to top**. The external link should only display its destination. On a tall display shorten the window to make the jump visible.
4. Open Journal.md from the tree. Scroll either side, search for `lake` in both directions, jump to a repeated Day heading and switch tabs. Scrolling synchronizes by fraction of the scroll range. Unvisited paragraph heights are estimates, so the two views can drift on long or image-heavy pages.
5. With a screen reader check the named preview, cross-block reading order and link activation. Platform bridges use the [bounded text preview](accessibility.md); long documents still need application navigation.

### API and content policy

`goi.NewRichDocument` takes `goi.RichBlock` values with `Runs` or `Cells`. Keep the input immutable. A `RichView` owns selection, scroll and layout caches. `Text`, `Contents`, `Find` and `Jump` use plain-text UTF-8 byte positions. Create a new document when source changes. The optional `github.com/loissascha/goi/markdown` package uses Goldmark with GFM extensions. Importing Goi alone does not import the parser.

```go
doc := goi.NewRichDocument(
    goi.RichBlock{Heading: 1, Anchor: "start", Runs: []goi.RichRun{{Text: "Notes"}}},
    goi.RichBlock{Runs: []goi.RichRun{{Text: "Back", Link: "#start"}}},
)
// Alternatively: doc := markdown.Parse(source)
var view goi.RichView
// In the frame:
if dest := u.RichText("notes", doc, &view, 320, goi.RichOptions{Name: "Notes"}); dest == "#start" {
    view.Jump(doc, dest)
}
```

- Treat destinations as untrusted. Goi never launches a browser, evaluates HTML or reads an image path. `markdown.Options.HTML` can convert raw HTML nodes to text. The default omits them. Validate protocols and hosts before adding any navigation.
- `RichOptions.Image` runs for visible image blocks. Return a cached image or nil. Schedule I/O separately and wake the window when ready. The notebook only accepts `local:spectrum`. Images follow their paragraph with reserved height (140 by default).
- `Highlight` returns sorted `TextSpan` offsets relative to the code block. `goi.GoHighlight` handles Go fences. `Draw` can replace a block, using `Kind` and `Height` for application content. Keep equivalent text in the runs for copy and accessible reading. The default renderer uses compatible bold/italic faces on simple lines, retaining regular advances. Shaped lines and custom fonts without variants use theme colors for emphasis.
- Goldmark handles malformed input and nested GFM constructs; conversion limits nesting to 128. Parsing still processes the whole source. For large inputs debounce edits, parse away from the frame, discard outdated results and limit source sizes. The notebook parses its small built-in examples synchronously.
- Math needs a formula layout engine, baseline alignment and accessible alternative text. Use a custom block for already-rendered formulas. Editable rich text would also require mapping runs to editable ranges, structured undo and paste handling. This release uses a separate plain source editor and selectable preview.

## 2. Signals

```sh
go run ./examples/plots
```

1. Let the dashboard run for a few seconds. It holds 240 samples per chart. CPU is the Go runtime's non-idle fraction of available CPU time, updated at garbage collection. Heap is live/unswept object bytes. Network sums received bytes across Linux `/proc/net/dev` interfaces on a worker; other systems show no network readings. Frame time is the interval between draws, including idle time. Missing values create gaps.
2. Open **Waveform**. Locate the spike near 7.84 seconds and gap around 10.2 seconds. Hover for a crosshair and original sample. The orange series uses the right axis. Scroll or pinch to zoom around the pointer, drag to pan, Shift-drag for a range, click a point and compare the rows below. Double-click or Home resets. With focus use Left/Right to step and Up/Down to zoom.
3. Check all nine gallery tabs. Export PNG and SVG and open the paths shown. Exports use the chart's configured axes and omit interactive overlays. The raster labels use a small fixed bitmap font; SVG uses the viewer's monospace font.

### API and workload

Import `github.com/loissascha/goi/plot`. Keep one `plot.View` per chart. `plot.Plot(u, "signal", points, &view, 250)` draws a sorted line. For multiple series use `plot.Chart{Series: []plot.Series{...}}` and `chart.Draw`. Set `Series.Right` for the secondary axis. `Axis.Format` overrides the tick formatter. Time uses Unix seconds in UTC; log axes require positive values. An unset range autoscales. `Bins` builds a histogram and `Values` supplies sequential x coordinates.

Call `view.Invalidate()` after changing series, labels, axes or annotations. `Reset` clears the user range. `NewRing(n)` stores a bounded single-owner stream; `points = ring.AppendTo(points[:0])` reuses chronological storage. Publish worker results to the UI before drawing. Never mutate a slice during drawing or export.

Use `Sorted: true` only with ascending finite x. Sorted linear-y lines and areas clip with a sample on either side and preserve endpoints, min, max and path breaks per pixel. A dense sequence of gaps can exceed four points per column. Other series can cost one visit per visible item. `Chart.Table(start,count)` exposes original samples, OHLC or grid cells for a paged textual alternative. Cartesian point controls work on `Series.Points`; radial and grid displays use the table for inspection. Export sizes are bounded to 160×110 through 8192 per axis and 16 megapixels total.

Box plots require defined quantile, whisker and outlier conventions. Radar and polar charts need angular ticks, wrapping and a separate hit test. These are future extensions; the current gallery covers Cartesian, radial slices and raster grids.

## 3. Workbench

```sh
go run ./examples/ide
# Optional, with a trusted gopls on PATH:
go run ./examples/ide -gopls gopls
```

1. Move the Editing and Go tools panes between edges. Try floating a pane on a multi-window backend. Find `greet`, replace all, go to line 5 and toggle the diff. The diff compares with the startup buffer. Restart to reset the sample.
2. Type `{` and Enter. Check pairing, indentation and bracket marks. Tab and Shift+Tab indent/outdent. Toggle comments with Ctrl/Cmd+/ or the button. Toggle whitespace and wrap. Click the gutter for a breakpoint, Shift-click for a bookmark. Fold lines 5–7, expand, then insert a function snippet and overwrite its selected name.
3. Ctrl/Cmd-click to add cursors, or use **Select column 1–4** on the sample. Type a replacement and undo it. Try a long paste and drag the overview. Check keyboard focus, IME composition and copying on each target platform.
4. With `gopls ready`, select `greet` in the original document. Request definition, references and hover. Expect a definition, two reference locations including the declaration, and a Go signature. Enter `greet` for symbol search; enter `welcome` for rename. **Apply to buffer** applies a returned edit. Formatting uses the same confirmation. Code actions list server proposals; the first available inline edit can be applied. Commands are never executed. Put the caret after `fmt.` to request completion. Introduce a misspelling and hover the diagnostic underline. Edit again while a query is pending to check stale results disappear.

### API and design choices

Keep a `goi.CodeEditor{Text: source}` and call `u.CodeEditor("source", &editor, height)`. The return value reports edits, including pending programmatic edits. `TextEditor`, `TextAreaOptions.Scroll`, history, IME, shaping and clipboard are shared with ordinary fields. Positions are UTF-8 bytes; line numbers start at 1. `Rectangle` counts grapheme columns from 0. `TabWidth` controls inserted spaces. `ToggleFold` takes inclusive line numbers. Edits expand folds; marks are line numbers the application can remap. Multiple selections support insertion and deletion; movement returns to the primary selection. `InsertSnippet` selects `${1:name}` or places the cursor at `$0`. `DiffLines` uses bounded lookahead, so repeated lines may produce a non-minimal diff.

`Highlighter.Update` reuses line tokens while source and incoming lexical state match. It rebuilds the flat span list on changes. The lightweight Go lexer tracks raw strings and block comments; it is intended for display, not validation. `go/scanner` gives compiler-compatible tokens but lacks resumable per-line lexical state. Chroma offers more languages with a larger dependency and lexer-specific state. An incremental syntax tree would help structural folds and semantic queries but adds grammar and edit synchronization requirements. Applications can use `TextAreaOptions.Spans` for another lexer.

`github.com/loissascha/goi/lsp` is a separate stdio JSON-RPC client. `At` and `Offset` convert UTF-8 and UTF-16. `Apply` validates ranges against one snapshot. The example runs a trusted external process in a disposable module, synchronizes whole document revisions, cancels superseded queries and rejects stale or foreign edits. It never writes changes to your project. A working directory is not a security sandbox. Language servers can run tools and read files with your privileges.

## Automated verification

```sh
go test . ./markdown ./plot ./lsp ./examples/markdown ./examples/plots ./examples/ide
GOI_GOPLS="$(command -v gopls)" go test -count=1 -v ./examples/ide -run TestGopls
go test ./markdown -fuzz FuzzParse -fuzztime=10s -parallel=4
```

The headless tests use Goi's software renderer and private clipboard. `TestRichAccessibleOrder` uses a recording bridge. `TestReduce` compares all 1,000 columns with the original million samples. `TestGopls` skips unless explicitly enabled. Check the [performance record](performance.md#advanced-widgets) for timings and the [roadmap](development-tracks.md#track-2--advanced-widgets) for remaining human checks.

### Results on 2027-01-01

- Linux amd64: `go test ./...`, `go test -tags sdl3 ./...`, `go vet ./...`, `sh scripts/check-backends.sh` and `CGO_ENABLED=0` tests with `goiwayland`, `goix11` and `goiwayland,goix11` passed. `NewHeadless` tests run on the Goi-owned backend. Selected race tests included all three examples and gopls v0.25.0. The Markdown fuzz run completed 793,685 inputs without a failure.
- All three examples opened and closed under Wayland software, Wayland GLES and SDL3 software. SDL3 reported `gles not available` for that explicit renderer. A headless screenshot review covered the guide, IDE and waveform. Native smoke tests only exercised startup, drawing and shutdown.
- All three examples cross-built for Windows amd64, macOS arm64 and js/wasm. These builds do not verify device behavior. The optional stdio server needs a desktop host.
- Manual review remains for real clipboard transfers, spoken output, physical pinch input, IME placement and floating-window focus. The walkthrough above can be run without changing any project files.
