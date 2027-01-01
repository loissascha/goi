# International text and accessibility

[Track 1](development-tracks.md#track-1--text-editing-and-accessibility) · [Editor API](editor.md) · [Screen readers](accessibility.md) · [Measurements](performance.md#international-text)

## Verify the three examples

Run these from the repository root. Start with the embedded fonts so the first comparison is reproducible.

```sh
go run ./examples/fonts -renderer software
go run ./examples/fonts -system 'Noto Sans Devanagari,Noto Color Emoji'
go run ./examples/editor
go run ./examples/accessibility -screen-reader
```

1. **Fonts:** Toggle fallback. With DejaVu Sans enabled, check the accent over the second `e` in `Café`, joined Arabic forms and the order of `123` beside Hebrew. U+10FFFF intentionally has no glyph. Narrow the window and compare at 100%, 125% and 200%. On Linux try `-renderer gles`, on macOS `-renderer metal`. Compare line breaks, ink, clipping and selection with software.
2. **Installed fonts:** The second command enables a searchable picker. Unavailable families are logged and skipped. A Devanagari font is needed for `नमस्ते`; a suitable emoji font is needed for a single family or flag glyph. Check that the fallback change is visible, then Reset. Coverage counts are per code point; they cannot predict sequence support.
3. **Editor:** Click and drag across the Arabic, Hebrew and Latin runs in the custom field. Try horizontal scrolling with the size slider at 36. Paste `é 👍🏽 🇩🇪 👨‍👩‍👧‍👦` into Notes. Backspace once per group, undo, redo, Shift+arrow and triple-click a wrapped line. Up/Down should recover the preferred horizontal position after a short line. Test the same text in the single-line field.
4. **IME:** Use a real Chinese or Japanese input method and a font covering the language. Check the draft, clause selection, candidate position, Escape, commit exactly once, undo, then change fields during composition. Resize and scroll before committing. Repeat with `go run -tags sdl3 ./examples/editor`. To supply a different font without editing the example, use the editable Fonts sample with `-font /path/to/face.ttf` or `-system 'family'`.
5. **Accessibility:** Follow the [keyboard walkthrough](accessibility.md#try-it-without-a-mouse) first, then repeat using reader commands. Check spoken role, name, value, disabled state, privacy and focus after dismissing the review dialog. Record OS, backend, scale, font, IME or reader version, expected and actual output. The example saves a preview in memory only.

## Using the APIs

Keep fonts and catalogs outside the frame callback. Default desktop rendering uses application fonts. `SystemFonts()` explicitly scans installed fonts using go-text's cache. `Families()` returns a copy of the sorted normalized names. `SystemFontPicker` uses the catalog directly. `Load` selects the closest regular/italic style by weight and stretch; generic aliases `system-ui`, `sans-serif`, `serif` and `monospace` use short preference lists. Font files are limited to 128 MiB per load. Loading does I/O: for a slow filesystem, load on a worker and publish the result on the UI thread.

```go
catalog, err := goi.SystemFonts()
if err != nil { return err }
regular, err := catalog.Load("sans-serif", 400, false)
if err != nil { return err }
theme.Typeface = regular
if emoji, err := catalog.Load("Noto Color Emoji", 400, false); err == nil {
    theme.Typeface = regular.WithFallbacks(emoji)
}
```

Use `NewTypeface(name, data)` for bundled assets and keep the bytes immutable. For a variable font, call `face.WithAxes(map[string]float32{"wght": 650})` before building a fallback stack. Unknown four-byte tags have no effect. Prefer a single face covering a whole grapheme. `FaceFor` reports scalar coverage. Color rendering currently supports PNG bitmap strikes; COLR paint graphs and SVG emoji are outside this path. Fonts accepted only by go-text use Go Regular line metrics. Check unusual ascenders and descenders at your chosen line height.

`TextIndexAt`, `TextCaretX`, `TextSelectionX`, `MeasureText` and `DrawTextScrolled` take the same label style. Supply the entire logical line to caret and hit tests. Add the drawing origin and subtract scroll for each selection interval. A logical range can cover several disjoint intervals. Offsets are UTF-8 bytes. The editor clamps interior positions to the start of the grapheme; `MaxLength` counts code points and drops an inserted cluster that would straddle the limit. Visual arrows can visit distinct byte positions with the same X at a direction change. There is one caret per logical boundary; secondary bidi affinity is not exposed.

Simple Latin retains hinted advances. Complex runs use go-text segmentation, bidi levels and HarfBuzz shaping. Wrapping prefers spaces and falls back to cluster boundaries. Text areas reuse paragraph levels for shaped continuation lines. This is not dictionary-based line breaking. Long complex paragraphs still require paragraph-wide work; see the [cache limits](performance.md#international-text). Spellchecking would require language selection, dictionaries, licensing and a privacy policy for document access; it remains a separate opt-in design decision.

## Automated checks and remaining devices

```sh
go test . -run 'Grapheme|Shaped|Typography|ClusterLimits|Reader|NativeInputSurvivesSkippedDraws'
GOI_TEST_FONTS=1 go test -count=1 . -run TestSystemTypography -v
GOI_VARIABLE_FONT="$(go env GOMODCACHE)/github.com/go-text/typesetting@v0.3.5/font/testdata/Selawik-VF-Subset.ttf" go test -count=1 . -run TestTypographyAxes
GOI_GLES_LIVE=1 go test -count=1 . -run TestFontFallbackGLES
GOI_ATSPI_LIVE=1 go test -race -count=1 ./internal/a11y -run 'Registry|TextOffsets'
go test ./internal/backend/wayland -run TestIMEBatch
```

Linux amd64: headless tests check ink, clip and warm-frame equality. EGL compared software and GLES within two channel levels at 1×, 1.25× and 2×. The catalog returned 66 families. The Selawik test uses the dependency's fixture in place; no additional font is redistributed. The Fonts and Editor examples use [DejaVu](../examples/fonts/LICENSE-DejaVu) through [go-fonts](../examples/fonts/LICENSE-go-fonts).

| Backend | Evidence | Still needs a person or target host |
|---|---|---|
| Wayland | Software window smoke; simulated text-input-v3 enter, enable, batched commit/preedit and stale serial | Compositor and IME behavior, candidate placement, Orca. No surrounding text is sent; deletion requests are unsupported. |
| X11 | Pure-Go build and tests; XKB remains the default | With Fcitx5 running, try `GOI_X11_IME=fcitx5 go run -tags goix11 ./examples/editor`. Verify composition, timeout fallback and screen coordinates. No IBus adapter. |
| SDL3 | Software window smoke and suite | Repeat with native IMEs on each desktop. |
| Windows amd64 | Cross-build of IMM and UI Automation | Check WM_CHAR commit, selected clause, scale, Narrator and NVDA. UIA supports keyboard traversal, focus, invoke and toggle; point lookup and native text/range patterns remain open. |
| macOS arm64 | Cross-build of AppKit input and accessibility elements | Check marked text, cancellation, VoiceOver discovery/actions, frame positions, focus and Metal. |
| Android | x86_64 debug APK; Pixel 9 Pro emulator with TalkBack bound, UI Automator inspected virtual nodes and bounds | Spoken feedback, touch exploration, real keyboard composition and physical TV Next/Done/Back. |
| iOS | Shared mobile snapshot bridge; no Apple SDK on this host | Build, VoiceOver, Return and marked text on device. |
| Browser | js/wasm cross-build | ARIA, composition, zoom and keyboard placement in Chrome, Firefox and Safari. |

Cross-builds only establish compilation. On the muted Android emulator, UI Automator saw the File button, Web and Print rows, checkbox, slider and editor bounds. A simulated tap on File exposed only New document and Review export. Down and Enter created the document. Tapping Print changed the selected row and JPEG quality to 100%. These were injected input events. No screen-reader speech was verified.
