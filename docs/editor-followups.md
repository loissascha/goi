# Editor follow-ups

Pici reported against v1.1.1 on Linux X11 software. This pass started at `5283d5b` (v1.1.1 plus one commit). See [application guide](guide.md) for available APIs. Check off work only with evidence. Pici is a separate application; its tests and workaround removals have **not** been verified here.

## Advanced editor validation

- [x] Linux X11 and SDL3 on Xvfb: `go run ./examples/studio` (add `-tags sdl3` before the package). Drag a gradient stop, toggle Smooth, wheel over the landscape and drag to pan. Try the searchable font list, Next and Tab in the caption. `advanced_editor_test.go` covers selection, undo, a 100,001-line layout, synthetic preedit/commit/cancel, font cache cleanup, stop cancellation, source coordinates, dynamic preview reuse and software checkerboards at 1×, 1.25× and 2×. No Pici workaround removal verified.
- [ ] Repeat on physical fractional-DPI displays, Wayland, Cocoa and Win32. Compare smooth preview cost and alpha against application resampling. `ImageViewer` smooths on the CPU; general renderer filtering remains open.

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

- [ ] **Native clipboard ownership and interoperability.** `desktop/clipboard.go` currently calls Linux helpers and macOS text commands. Replace helper dependence where possible. Integrate X11 `TARGETS`/`INCR` and Wayland data offers, serials and selection ownership with the existing window loops. Add Windows Unicode, PNG and DIB, Cocoa pasteboard and SDL MIME support. Distinguish missing formats from missing services. Bound memory, cancel blocked reads, test ownership replacement, large images, window teardown and losing focus. Keep explicit MIME exchange as a separate extension. Run `GOI_CLIPBOARD_LIVE=1 go test -count=1 ./desktop -run TestClipboardLive` **only on a disposable clipboard**; also paste the transparent 2×2 image into a different app. Pici could retire its private PNG bridge.
- [ ] **IME and transformed text.** SDL3 forwards preedit and its selected segment and accepts window-coordinate carets from `TextComposition`. `go run -tags sdl3 ./examples/editor` exercises font zoom, scrolling and hit testing. Verify CJK input, combining characters, candidate positioning, clipboard and focus changes with real IMEs. Extend preedit to other backends and compare with Pici's sidebar `TextArea` before removing it.
- [ ] **On-demand frame mode.** Existing deadlines wake native loops; periodic frames remain enabled. Add opt-in sleep after verifying tooltip delay, spinner, toast expiry, caret, modal changes, expose/resize and app dispatch. Check `redraw.go`, Linux `Pacer`, Cocoa `Clock`, Win32 waits and SDL/GoGPU loops. Measure idle draws while paused, a 105 ms cel deadline, earliest of several deadlines, completion after a worker result and teardown races. Pici can then stop polling continuously.
- [ ] **Input parity.** Exercise held Space through an entire drag, modifier-only changes, Ctrl/Cmd+Z with editor and modal focus, and press/repeat/release across draws on each backend. Verify X11 repeat pairs split between event batches, Win32/GoGPU punctuation and keyboard layouts. Record native times where reliable. Test overflow of 4,096 samples, simultaneous buttons, a scrolling parent and release beyond the window with actual final coordinates. Check hardware trackpad units and separate layer scrolling. Recheck Pici's Keys field and gradient endpoint.
- [ ] **Tablet hardware.** Test pressure, tilt, eraser, cancellation, pen buttons and switching back to a mouse. X11 still polls per input frame and infers proximity; investigate XI2 event decoding and tilt. Cocoa needs tilt and eraser coverage. Confirm tilt units, direction and zero-angle availability across providers before promising parity.

## Rendering and desktop

- [ ] **Per-image nearest/linear filtering.** Address atlas padding, batch samplers, alpha and software parity first. Test a checkerboard beside unrelated atlas pixels at 1×, 1.25× and 2×. Check dynamic image reuse, release, resizing and unchanged frames. Compare `BenchmarkViewportPixels` with `GOI_GLES_LIVE=1 go test ./internal/render/gles -bench BenchmarkGLESImageUpload`; add SDL and end-to-end present timing. Pici currently resamples on the CPU.
- [ ] **Cursors.** Add GoGPU shapes when supported; test Cocoa capture, missing Wayland cursor-shape protocol, fallback shapes and restoration. For image cursors define hotspot, DPI and resource ownership.
- [ ] **Choosers and close.** Live-test filters, missing portal, cancellation, parent ownership and overwrite prompts. Avoid inferring guaranteed overwrite status from a filesystem check. Exercise OS close and application quit with multiple dirty tabs, canceled Save As and resource retention. GoGPU needs an earlier OS close notification for veto.
- [ ] **Controls and layout.** Test 100% and 8192 px at multiple font sizes and scales. Consider minimum-width measurement and compact steppers. Extend modal diagnostics beyond page/modal if useful; define same-frame submission and external-close semantics before adding a dismissal callback. Test reusable selection anchors after filtering/reordering. Build an example with resizable, keyboard-adjustable splits, persistent inspector position and Tab order before designing docking.
- [ ] **Accessibility.** Design stable semantics for icon buttons and custom controls with roles, names, focus, values and actions. Validate native AT-SPI, UI Automation and macOS accessibility with screen readers. Start with keyboard navigation and visible focus.
- [ ] **Color management.** Document verified color/alpha assumptions first. Gather display-profile and multi-monitor fixtures before considering ICC conversion, wide gamut or HDR. No color defect was established.

## Reproduction record

On Linux, this pass verified `examples/editor` typing, Backspace and Shift ranges and `examples/linked` painting, zoom, reset and close prompts on native X11 and SDL3 under Xvfb. The X11 helper passed PNG and UTF-8 round trips. Shared regression coverage is in `interaction_test.go`; the Wayland tool test uses synthetic protocol frames. Windows and macOS were cross-compiled. Run the backend matrix in [AGENTS.md](../AGENTS.md) after shared changes.

For each application upgrade, record Goi revision, backend and renderer, reproducer, test result, and the Pici workaround removed or retained. Run Pici's own tests and a live drawing session. Preserve clipped `Widget` capture, SVG, menus, modal focus and desktop dialogs.
