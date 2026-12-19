# Editor follow-ups

Pici reported against v1.1.1 on Linux X11 software. This pass started at `5283d5b` (v1.1.1 plus one commit). See [application guide](guide.md) for available APIs. Check off work only with evidence. Pici is a separate application; its tests and workaround removals have **not** been verified here.

## Desktop exchange validation

- [x] Round 6B, private Xvfb: send `file:///tmp/one%20two` and `file:///tmp/three` from **Drag files out** to another Goi process and a GTK 3 URI target. Both received the list. `xclip` still read the GNOME copy offer after the GTK drop. `TestXdndSource` covers delayed status, acceptance, rejection, cancellation, timeout and replacement. `TestFileDragSource` simulates the Wayland press, pipe write, simultaneous clipboard ownership and cancellation.
- [x] SDL3 with an active window on Xvfb: exchanged text, PNG and file references with `xclip` through SDL. `TestClipboardService` covers copying before free, limits, cancellation and close. `TestClipboardDIB` checks padded top-down rows, transparency, truncation and dimensions without a Windows desktop.
- [x] Changing `Xft.dpi` through 120, 192 and 96 updated the exchange label to 1.25×, 2× and 1×. `TestX11DecorationScale` checks title bars and size hints. `TestOutputTransitions` simulates multiple Wayland outputs, removal and a preferred scale. `TestClipboardModifiers`, `TestScopedShortcuts` and `TestDocumentCloseKey` cover editing, menu and modal routing.
- [ ] Repeat on physical mixed-DPI monitors. Check drag hot spots, text selection and restored bounds after disconnecting a fullscreen display. Test Ctrl/Cmd+O and field copy, cut and paste with Shift, AltGr and repeat. In workspace, check Cmd+W with a dirty document and a modal. No application workaround removal verified.

- [x] Linux X11 and SDL3 on private Xvfb displays: run `go run ./examples/exchange` (add `-tags sdl3` before the package). Copy text and PNG to `xclip`, verify the gradient is 240×120 with alpha, paste two URI entries including a space and copy the selection back. SDL3 used external Linux helpers. Keep the external selection owner alive for format probes. `TestClipboardLive` passed on a disposable X11 clipboard, including a transparent 2×2 PNG, Unicode and file references.
- [x] `TestDesktopSelection` exchanges 1.5 MB via X11 `INCR`, checks `TARGETS`, type rejection, limits and replacement. `TestDesktopClipboard` and `TestClipboardWorkerLifetime` simulate Wayland offers, input serials, binary reads, focus loss and teardown. `TestDropFilesEncoding` checks Unicode Win32 file lists and truncation. No application workaround removal verified.
- [x] Native X11: `TestOnDemandWake` drew four times in one run including startup and a worker wake after 180 ms. In `examples/exchange` the copy toast expired and delayed Files tooltip appeared without further movement. `TestOnDemandWidgetDeadlines` checks spinner, tooltip and toast scheduling. These are local checks, not CPU guarantees.
- [ ] Follow the [walkthrough](desktop.md#try-desktop-exchange) on a Wayland compositor, Cocoa and Win32. Verify picker folder hints, clipboard managers, owner exit, actual file managers and transparent PNGs in another editor. Cross-compiles do not validate native interactions.

## Advanced editor validation

- [x] Round 8A: `go run ./examples/workspace` on X11/Xvfb with software, GLES and SDL3 software. Ctrl+K from the editor, search `read`, Enter, type into Reading list, toggle the inspector twice with Ctrl+I, choose **View → Minimal**, then Ctrl+S with Checkpoint hidden. Verified the edit, dirty indicator and checkpoint. `workspace_layout_test.go` covers focus restoration, dismissal, changing commands, scrolling, toolbar ordering and sidebar drag cancellation. Repeat on Wayland, Cocoa and Win32. No application workaround removal verified.

- [x] Round 7D font fallback: `go run ./examples/fonts` on X11/Xvfb with software, GLES and SDL3 software. Toggle fallback, edit the sample, reset and resize to 400×420. DejaVu Sans supplies 25 distinct code points missing from Go Regular. `GOI_GLES_LIVE=1 EGL_PLATFORM=surfaceless go test -count=1 . -run TestFontFallback` covers glyph selection, UTF-8 hit testing, wrapping, cache release and software/GLES readback at 1×, 1.25× and 2×. `TestFontFallbackToggle` previously exhausted the native atlas on toggle 24 at 2×. Reusing identical masks now passes 60 switches with a scale change. No Pici workaround removal verified.
- [ ] Verify real multilingual documents, shaping, bidirectional carets and IME preedit on hardware. Check atlas capacity with large distinct CJK glyph sets. Clipboard interoperability remains the highest outstanding desktop validation priority.

- [x] Round 7A: `GOI_GLES_LIVE=1 EGL_PLATFORM=surfaceless go test -count=1 . -run 'TestLinearImageGLES|TestLargeLinearWindowGLES'` on Linux AMD radeonsi. Compared GLES readback to software at 1×, 1.25× and 2× with transparent colored pixels, filter changes, nearest draws and dynamic updates. Panned a 10,000-pixel-wide source across a tile boundary with a 1,024-pixel-wide atlas. `TestLinearCanvasCache` checks crop, fit, refresh and release.
- [x] X11 on Xvfb: [Studio comparison](widgets/images.md#bilinear-filtering) at fit and after eight wheel steps. In the 530×315 landscape sample, RGB channels differed by at most one level between software and GLES. No Pici workaround removal verified.

- [x] Linux X11 and SDL3 on Xvfb: `go run ./examples/studio` (add `-tags sdl3` before the package). Drag a gradient stop, toggle Smooth, wheel over the landscape and drag to pan. Try the searchable font list, Next and Tab in the caption. `advanced_editor_test.go` covers selection, undo, a 100,001-line layout, synthetic preedit/commit/cancel, font cache cleanup, stop cancellation, source coordinates, dynamic preview reuse and software checkerboards at 1×, 1.25× and 2×. No Pici workaround removal verified.
- [ ] Repeat on physical fractional-DPI displays, Wayland, Cocoa and Win32. Verify the Metal shader on macOS; Go cross-compilation only embeds its source. Compare smooth preview cost and alpha against application resampling.

## Desktop workspace validation

- [x] X11 and SDL3 on Xvfb: `go run ./examples/workspace` (add `-tags sdl3` before the package). Open View, press Escape, drag a tab, focus the editor, press Ctrl+Tab, type a character and press Ctrl+W. Cancel kept the edited note. Toggle All documents → Line numbers and narrow the window to 590 logical units. Both backends showed the active dirty tab and overflow arrows. `desktop_widgets_test.go` covers keyboard reordering, cancellation, disabled actions and popover focus inside a modal. No application workaround removal verified.
- [ ] Check Ctrl+Tab, close accelerators, focus restoration and overflow on Wayland, Cocoa and Win32 with scaled text. Native clipboard ownership and interoperability remain the highest open editor priority.

## Data and forms

- [x] X11 and SDL3 on Xvfb: `go run ./examples/forms` (add `-tags sdl3` before the package). Pick an owner, open the date popup, press Right and Enter, double-click a title, type a replacement, press Enter and sort by Task. `go run ./examples/files` also shows Details. `data_forms_test.go` covers 100,000 virtual rows, copy through a test callback, editing, keyboard navigation and cancellation. No application workaround removal verified.
- [ ] Check actual clipboard exchange across applications, native Wayland, Cocoa and Win32, scaled fonts and IME. Native clipboard ownership remains the first editor priority.

## Creative controls and layout

- [x] Linux X11 and SDL3 on Xvfb: `go run ./examples/inspector` (add `-tags sdl3` before the package). Reveal channel 12, drag a fader and the playback range, adjust numeric grips, move both splitters, save layout and relaunch with the same temporary configuration directory. Both backends saved and restored the divider positions. `creative_test.go` covers nested wheel capture, focus reveal, range constraints and cancellation. No application workaround removal verified.
- [ ] Repeat on physical trackpads, Wayland, Cocoa and Win32. Verify Shift-wheel and native horizontal deltas, capture loss and keyboard reachability with scaled fonts and collapsed panes.

## Collection validation

- [x] Linux X11 and SDL3 on Xvfb: `go run ./examples/files ./examples` (add `-tags sdl3` before the package). Shift-select three folders, drag to Bookmarks and switch to List. Both views kept the three IDs. On both backends, right-clicking a single bookmark, choosing Rename, typing a replacement and pressing Enter changed only the bookmark label. `collection_test.go` covers filtered anchors, disabled rows, branch navigation, scoped cells, edge scrolling, rejected drops and Escape. No application workaround removal verified.
- [ ] [Widget roadmap](widget-roadmap.md): repeat on Wayland, Cocoa and Win32, including capture loss and fractional scale. Check Pici layer selection against its actual data before retiring any private controls.

## Color picker validation

- [x] Linux X11 software and SDL3 on Xvfb: `go run ./examples/colors` (add `-tags sdl3` before the package). Open the compact swatch, select a different hue and press Escape. Both previews returned to the original color. Scoped scroll areas, modal dismissal and short-window dragging also have regression tests. No application workaround removal verified.
- [ ] Repeat on physical fractional-DPI displays, Wayland, Cocoa and Win32. Verify keyboard entry and clipboard exchange in a scrolled modal. Check Pici and 3dpntr integration before retiring private pickers. Evaluate canvas sampling separately from system-wide eyedroppers, CSS functional syntax and wider color spaces.

## Next priorities

- [ ] **Native clipboard interoperability.** First priority: complete [desktop exchange validation](#desktop-exchange-validation), including Windows DIB/DIBV5 in other editors, SDL driver support, large transfers, blocked providers and application shutdown. Keep arbitrary MIME exchange separate. Run `GOI_CLIPBOARD_LIVE=1 go test -count=1 ./desktop -run TestClipboardLive` **only on a disposable clipboard**. The test runs without a window; test native Wayland and SDL through the interactive example. Verify Pici before retiring its PNG bridge.
- [ ] **IME and transformed text.** SDL3 forwards preedit and its selected segment and accepts window-coordinate carets from `TextComposition`. `go run -tags sdl3 ./examples/editor` exercises font zoom, scrolling and hit testing. Verify CJK input, combining characters, candidate positioning, clipboard and focus changes with real IMEs. Extend preedit to other backends and compare with Pici's sidebar `TextArea` before removing it.
- [ ] **On-demand frame mode.** `Options.OnDemand` is opt-in on native loops. Verify caret, modal changes, expose/resize and app dispatch on real desktops. Measure paused draws, a 105 ms cel deadline and teardown races with Pici. Evaluate SDL/GoGPU support separately.
- [ ] **Input parity.** Exercise held Space through an entire drag, modifier-only changes, Ctrl/Cmd+Z with editor and modal focus, and press/repeat/release across draws on each backend. Verify X11 repeat pairs split between event batches, Win32/GoGPU punctuation and keyboard layouts. Record native times where reliable. Test overflow of 4,096 samples, simultaneous buttons, a scrolling parent and release beyond the window with actual final coordinates. Check hardware trackpad units and separate layer scrolling. Recheck Pici's Keys field and gradient endpoint.
- [ ] **Tablet hardware.** Test pressure, tilt, eraser, cancellation, pen buttons and switching back to a mouse. X11 still polls per input frame and infers proximity; investigate XI2 event decoding and tilt. Cocoa needs tilt and eraser coverage. Confirm tilt units, direction and zero-angle availability across providers before promising parity.

## Rendering and desktop

- [x] Round 7C: `go run ./examples/layers` on X11/Xvfb with software, GLES and SDL3 software. Moved the spotlight, disabled the mask, selected Screen, adjusted opacity and verified Reset restored the canvas. `GOI_GLES_LIVE=1 EGL_PLATFORM=surfaceless go test -count=1 . -run TestSurface` covers alpha math, clipping, path masks, self-copies, single-pixel refresh and bilinear preview parity at 1×, 1.25× and 2×. `BenchmarkSurfaceComposite` (Ryzen 7 9800X3D, 800×500, 80% opacity) measured about 2.95 ms normal and 4.32 ms masked screen, zero allocations per operation, excluding presentation. No Pici workaround removal verified.
- [ ] Check nearest sampling at fractional scales: in `TestSurfaceGLES` substitute `DrawImage` for `DrawImageLinear`. At 1.25× on AMD radeonsi a sample exactly between texels can select a different neighbor than software. Check physical displays, Metal and GoGPU before claiming pixel equality.

- [x] Round 7B: `go run ./examples/vector` on X11/Xvfb with software, GLES and SDL3 software. Dragged a Bézier handle, rotated, zoomed and hid guides; Reset restored identical canvas pixels on each renderer. `GOI_GLES_LIVE=1 EGL_PLATFORM=surfaceless go test -count=1 . -run 'TestPath|TestTransform'` compares software and GLES at 1×, 1.25× and 2× and checks winding, transparency, clipping, cache release and inverse mapping. Physical displays, Metal and GoGPU presentation still need runtime checks. No application workaround removal verified.

- [ ] **Per-image filtering follow-up.** Verify Metal and evaluate native SDL and GoGPU sampling. Compare `BenchmarkViewportPixels` with `GOI_GLES_LIVE=1 go test ./internal/render/gles -bench BenchmarkGLESImageUpload`; add SDL and end-to-end present timing. Pici currently resamples on the CPU.
- [ ] **Cursors.** Add GoGPU shapes when supported; test Cocoa capture, missing Wayland cursor-shape protocol, fallback shapes and restoration. For image cursors define hotspot, DPI and resource ownership.
- [ ] **Choosers and close.** Live-test filters, missing portal, cancellation, parent ownership and overwrite prompts. Avoid inferring guaranteed overwrite status from a filesystem check. Exercise OS close and application quit with multiple dirty tabs, canceled Save As and resource retention. GoGPU needs an earlier OS close notification for veto.
- [ ] **Controls and layout.** Test 100% and 8192 px at multiple font sizes and scales. Consider minimum-width measurement and compact steppers. Extend modal diagnostics beyond page/modal if useful; define same-frame submission and external-close semantics before adding a dismissal callback. Test reusable selection anchors after filtering/reordering. Build an example with resizable, keyboard-adjustable splits, persistent inspector position and Tab order before designing docking.
- [ ] **Accessibility.** Design stable semantics for icon buttons and custom controls with roles, names, focus, values and actions. Validate native AT-SPI, UI Automation and macOS accessibility with screen readers. Start with keyboard navigation and visible focus.
- [ ] **Color management.** Document verified color/alpha assumptions first. Gather display-profile and multi-monitor fixtures before considering ICC conversion, wide gamut or HDR. No color defect was established.

## Reproduction record

On Linux, this pass verified `examples/editor` typing, Backspace and Shift ranges and `examples/linked` painting, zoom, reset and close prompts on native X11 and SDL3 under Xvfb. The X11 helper passed PNG and UTF-8 round trips. Shared regression coverage is in `interaction_test.go`; the Wayland tool test uses synthetic protocol frames. Windows and macOS were cross-compiled. Run the backend matrix in [AGENTS.md](../AGENTS.md) after shared changes.

For each application upgrade, record Goi revision, backend and renderer, reproducer, test result, and the Pici workaround removed or retained. Run Pici's own tests and a live drawing session. Preserve clipped `Widget` capture, SVG, menus, modal focus and desktop dialogs.
