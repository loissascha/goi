# Application guide

[Get started with the Goi CLI](../README.md#get-started-with-the-goi-cli) · [Hello, world](../README.md#hello-world) · [Run the demos](../README.md#run-the-demos) · [Widgets and layout](widgets/README.md)

Start with [frames, state and input](app.md) to build a small app. For individual controls and layout helpers, use the [widget reference](widgets/README.md).

| Task | Guide |
|---|---|
| Start a new project | [Create an app with `goi new`](cli.md), [copyable checklist and text counter](starters.md), [packaging smoke test](shipping.md#smoke-test-the-starters-on-linux) |
| Navigate between pages | [Routes, Back, deep links, browser reloads and saved history](routing.md) |
| Run in a browser | [Build a WebAssembly app](web.md#build-your-app), [test the software fallback](web.md#rendering-input-and-accessibility), [enable offline use](web.md#install-and-run-offline) |
| Keep CPU-heavy work out of a frame | [Register a task, configure the pool and cancel work](workers.md) |
| Run on Android | [Build your app](android.md#your-own-go-module), [USB phone](android.md#usb-phone), [emulator](android.md#emulator), [release checklist](android-release.md) |
| Run on iOS | [Simulator](ios.md#first-simulator-check), [iPhone or iPad](ios.md#physical-iphone-or-ipad), [device coverage](ios-todos.md) |
| Find a widget's source or debug its layout | [Gallery source viewer, ID, bounds, clipping and keyboard focus](inspector.md) |
| Test an app without a display | [Headless input, controlled time and screenshot comparison](testing.md), [working test](../examples/startertext/main_test.go) |
| Support keyboard navigation and visual preferences | [Focus outlines, high contrast and reduced motion](accessibility.md), [keyboard walkthrough](accessibility.md#try-it-without-a-mouse) |
| Expose controls to assistive technology | [Browser ARIA](accessibility.md#browser-screen-reader-support), [Linux AT-SPI](accessibility.md#linux-screen-reader-support), [iOS VoiceOver](accessibility.md#ios-voiceover), [naming fields and custom widgets](accessibility.md#names-and-custom-controls) |
| Customize shortcuts and localize the interface | [Shortcut overrides, longer labels and mirrored rows](preferences.md) |
| Build an app | [Frames and state](app.md), [widget IDs and keyboard input](app.md#controls-and-layout), [responsive layouts](layout.md), [panels](widgets/panel.md) |
| Fit controls to their contents | [Dynamic rows and columns](layout.md#content-sizing), [align a stack with Box](layout.md#aligning-a-stack-with-box) |
| Navigate with a remote | [Tab focus and activation](widgets/tabs.md#keyboard-and-d-pad-focus), [grid navigation](widgets/collections.md), [Android TV launcher and controls](android.md#android-tv-and-remote-navigation) |
| Display icons and photos | [System, file, raster and SVG icons](widgets/icons.md), [image sampling](widgets/images.md#display-a-picture), [decode thumbnails in the background](widgets/images.md#loading-thumbnails-in-a-worker) |
| Share a document between windows | [WindowGroup, focus, redraw and close requests](multiple-windows.md), [postcard editor and preview](../examples/windows/main.go) |
| Arrange detachable tools | [DockSpace, tab groups and saved layouts](widgets/docking.md), [High country print studio](../examples/docking/main.go) |
| Build reusable controls | [Local IDs, widget state and focus](widgets/widget.md), [custom widgets](widgets/widget.md#custom-widgets) |
| Edit images and captions | [ImageViewer, pan, zoom and pixel inspection](widgets/image-viewer.md), [GradientEditor, DrawGradient and FontPicker](widgets/studio.md) |
| Edit and search documents | [TextEditor selection, Find, indentation and TextSpan highlights](widgets/text-area.md#search-and-highlighting), [IME composition and caret positioning](editor.md#composition) |
| Build a desktop workspace | [Command palette](widgets/workspace.md#command-palette), [toolbar configuration](widgets/workspace.md#configured-toolbar), [collapsible sidebar](widgets/workspace.md#sidebar), [document tabs and unsaved changes](widgets/document-tabs.md), [mixed checkboxes](widgets/checkbox.md#mixed-values) |
| Show poster rows or a filmstrip | [HorizontalCollection inside a vertical page](widgets/collections.md#horizontal-collections) |
| Build a file or asset browser | [ListCollection, TreeCollection, GridView, multiple selection and drag-and-drop](widgets/collections.md), [read-only file browser](../examples/files/main.go) |
| Scroll several lists or grids as one page | [AutoHeight and ScrollArea](widgets/collections.md#scroll-several-collections-together) |
| Build a responsive poster gallery | [Size each grid row to its tallest cell](widgets/collections.md#automatic-grid-row-heights), [reserve space with ImageRatio](widgets/images.md#size-an-image-by-aspect-ratio), [scrolling benchmarks](performance.md#gridview-row-heights) |
| Display and edit rows | [DataGrid: sorting, frozen columns, custom cells and copying](widgets/data-grid.md), [file details example](../examples/files/details.go) |
| Build a scheduling form | [ComboBox and MultiSelect](widgets/combo-box.md), [date ranges, time and date-time fields](widgets/date-picker.md#compact-fields), [schedule example](../examples/forms/main.go) |
| Pick and edit colors | [Compact swatches, wheels, squares, HEX/RGB/HSV/HSL entry](widgets/color-picker.md), [palette and recent colors example](../examples/colors/main.go) |
| Edit text on a canvas | [Caret placement, selection and custom drawing](editor.md), [runnable example](../examples/editor/main.go) |
| Handle held keys and multi-selection | [Key transitions, temporary tools and click modifiers](editor.md#keys-and-selection) |
| Sleep while idle and wake for changes | [Options.OnDemand, timers and worker wakeups](editor.md#on-demand-rendering), [redraw deadlines](editor.md#redraws), [CPU and frame benchmarks](performance.md) |
| Manage overlays | [Anchored popovers and focus](widgets/popover.md), [modal timing, dismissal and scoped IDs](widgets/dialog.md#modal-timing) |
| Add keyboard shortcuts | [Window shortcuts, focused controls and menu accelerators](widgets/menu-bar.md#keyboard-shortcuts) |
| Edit precise values | [FloatField and edit lifecycle](widgets/float-field.md), [nonlinear sliders](widgets/slider.md), [text undo and redo](editor.md#undo-and-redo) |
| Build an inspector | [Vertical, bipolar and range sliders](widgets/slider.md), [numeric dragging](widgets/number-field.md), [stacked panes](widgets/splitter.md), [two-axis scrolling](widgets/scroll-area.md#two-axis-scrolling) |
| Build a draggable curve | [Envelope, grouped undo and keyboard editing](../examples/envelope/main.go), [save with overwrite confirmation](../examples/envelope/save.go) |
| Style the interface | [Theme playground and shared settings](style.md#shared-themes), [named regions](style.md#named-regions), [fonts and scaling](style.md), [button and label presets](style.md#presets), [images and backgrounds](widgets/images.md) |
| Manage windows | [Sizing, fullscreen and titles](windows.md), [custom title bars](windows.md#title-bars), [window and launcher icons](icons.md) |
| Protect unsaved work | [Intercept close requests and prompt to save, discard or cancel](widgets/window.md#protect-unsaved-changes) |
| Save settings, drafts and documents | [Persistent and session storage](storage.md), [Android files and sharing](android.md#open-save-and-share-documents), [iOS Files and sharing](ios.md#files-network-and-media), [browser documents](web.md#files-and-browser-services) |
| Use desktop services | [File pickers, launching and notifications](desktop.md), [messages and file drops](desktop.md#messages-and-file-drops) |
| Exchange files and clipboard content | [UTF-8, PNG and file references](desktop.md#clipboard), [picker starting folders and RecentPaths](desktop.md#folders-and-recent-paths), [exchange example](../examples/exchange/main.go) |
| Keep running after a window closes | [Tray icons, menus and app lifetime](tray.md) |
| Play audio | [WAV clips](sound.md), [generated PCM, position and fades](sound.md#generated-clips), [continuous streaming](sound.md#persistent-output) |
| Play video | [Player setup](video.md), [interactive overlays](video.md#custom-overlays), [subtitles](video.md#subtitles), [audio tracks](video.md#embedded-audio-tracks), [thumbnails](video.md#frame-extraction) |
| Capture media | [Microphone input](sound.md#microphone-input), [webcam frames and live preview](camera.md) |
| Draw custom content | [Custom graphics](graphics.md), [Canvas](widgets/canvas.md), [InteractiveCanvas](widgets/interactive-canvas.md) |
| Pan, zoom and paint | [Mouse buttons, wheel capture, stylus pressure and motion samples](widgets/interactive-canvas.md#navigation-and-painting) |
| Position precise artwork | [Cursors, tilt and pixel alignment](widgets/interactive-canvas.md#cursors-and-pixel-alignment) |
| Update live previews | [Reuse image buffers and mark changed regions with `DynamicImage`](widgets/images.md#frequently-changing-pixels) |
| Choose a platform backend | [Backends, renderers and build tags](backends.md) |
| Ship to users | [Publish a static web app](web.md#publish-to-a-static-host), [build and package for Windows, Linux and macOS](shipping.md), [sign and notarize a macOS app](macos-packaging.md) |

Try **Round 11** with `go run ./examples/showcase`. Press Ctrl/Cmd+I to [inspect a widget](inspector.md), then Ctrl/Cmd+U to open its source. [Copy a starter](starters.md) and run its [headless screenshot test](testing.md).

Try [Rounds 10C and 10D](preferences.md) with `go run ./examples/preferences`. Assign both actions the same shortcut, correct the conflict, then switch to German and mirror the layout.

Try [Round 10B on Linux](accessibility.md#linux-screen-reader-support) with `go run ./examples/accessibility -screen-reader`. Use an AT-SPI inspector to change the format and approve the preview.

Try [Round 10A keyboard navigation](accessibility.md) with `go run ./examples/accessibility`. Press Tab and Space to switch to high contrast. Enable notes, then use Esc followed by Tab to leave the indented editor and review the export.

Try [Round 9C text selection](editor.md#word-and-line-selection) with `go run ./examples/editor`. Double-click `mountain_lake`, triple-click the wrapped paragraph, then hold the last click and drag. The same gestures work in the custom label below the slider.

Try [Round 9B large documents](performance.md#large-documents) with `go run ./examples/largeedit`. Click in a paragraph, type and check the edit time below the document. Switch to **100,000 characters** and try Home, End and Shift+Left. See the [scrolling and cache measurements](performance.md#collections-and-caches) for file browsers and image editors.

Try [Round 9A performance checks](performance.md) with `go run ./examples/performance`. Leave the window visible and untouched until it closes. Run again with `-on-demand=false` to compare idle CPU and wake times. `Options.OnDemand` now works with SDL3 too.

Try [Round 8C docking](widgets/docking.md) with `go run ./examples/docking`. Drag **Sky** to the opposite edge. Drop **Terrain** in the center to float it on native Linux or Win32. Choose **Save layout**, **Reset**, then **Restore**. To keep the layout between runs, pass `-layout workspace.json` and click **Save layout**.

Try [Round 8B multiple windows](multiple-windows.md) with `go run ./examples/windows`. Change the destination in the editor, then click **Next palette** in the preview. Close either window and reopen it from the other. Native Linux and Win32 use two windows. Other builds show both views side by side.

Try [Round 8A workspace layouts](widgets/workspace.md) with `go run ./examples/workspace`. Press Ctrl/Cmd+K, type `reading` and press Enter to switch notes. Resize the inspector and press Ctrl/Cmd+I twice. Choose **View → Minimal**, edit a note and use Ctrl/Cmd+S to checkpoint it even with the button hidden. Ctrl/Cmd+J toggles wrapping. Drag tabs to reorder them, Ctrl+Tab to switch and Ctrl/Cmd+W to test the discard prompt. The [notebook](../examples/workspace/main.go) keeps documents, checkpoints and layout settings in memory.

Try [Round 7D font fallback](widgets/studio.md#font-fallback) with `go run ./examples/fonts`. Toggle DejaVu Sans to see which symbols and letters Go Regular lacks. Paste your own sample or pass `-font /path/to/your.ttf` to check a different fallback. The [example](../examples/fonts/main.go) counts distinct non-whitespace code points and lists missing Unicode values.

Try [Round 7C compositing](widgets/surfaces.md) with `go run ./examples/layers`. Drag across the night sky to reveal a sunset. Switch off **Alpha mask**, choose **Screen** and reduce **Opacity**. The [example](../examples/layers/main.go) keeps both original images intact and rebuilds one offscreen preview when settings change.

Try [Round 7B paths and transforms](widgets/canvas.md#paths-and-transforms) with `go run ./examples/vector`. Drag a circular handle to bend the shooting star’s trail. Rotate and zoom, then drag the square at the star’s center. The [example](../examples/vector/main.go) keeps the points in local coordinates and maps pointer input through the inverse transform. Toggle **Guides** to inspect the artwork or **Reset** to start over.

Run `go run ./examples/exchange` to try [Round 6](widget-roadmap.md#round-6--desktop-integration). Choose **Files** with Ctrl/Cmd+O, then pull **Drag files out** into a second instance. [UI.DragFiles](desktop.md#drag-files-out) offers the selection for copying. Both examples keep references in memory. An external file manager may actually copy files. **Copy files** replaces your clipboard; **Paste files** reads it. Move the window between displays and watch the scale in the header. See the [walkthrough](desktop.md#try-desktop-exchange).

Try [Round 7A image filtering](widgets/images.md#bilinear-filtering) with `go run ./examples/studio -smooth`. Add `-renderer gles` on native Linux or `-renderer metal` on native macOS to compare with `-renderer software`. Zoom in on the sun, toggle **Smooth**, pan across the ridge and change a sky color stop. Hover to read the original pixel color. The [landscape editor](../examples/studio/main.go) also lets you pick a caption font, search for `the` and use **Next** to select each match. The artwork and caption live in memory.

Run `go run ./examples/forms` to schedule a task in memory. Type an owner or choose a suggestion, pick a date and enter the time. Double-click a task or owner to edit it. Try hiding a column, dragging a header and sorting by date. In `go run ./examples/files`, switch to **Details** to try the same grid on a read-only directory listing.

Run `go run ./examples/linked` from the repository root to try the [linked painting example](../examples/linked/main.go). Paint in either pane to update both views, zoom with the wheel, then close the window to try the discard prompt.

Run `go run ./examples/inspector` to try [a visual mixer](../examples/inspector/main.go). Drag the vertical faders, type a frequency, use Shift while dragging a numeric grip, and press Space on the playback range to switch handles. **Save layout** stores only the pane ratios in `goi/examples/inspector.json` under the user configuration directory on desktop, or [IndexedDB](storage.md) in a browser. The demo opens no audio device.

## Backend development

See the [widget and desktop roadmap](widget-roadmap.md) for delivered features, the current round and validation work across backends.

| Platform | Implementation and testing |
|---|---|
| All | [Code map](backends.md#where-the-backend-code-lives), [platform parity checklist](platform-parity.md) |
| Linux | [Wayland support and limitations](wayland.md), [Wayland testing](wayland-testing.md), [desktop surfaces](layer-shell.md) |
| macOS | [Cocoa setup and testing](macos-bringup.md) |
| Windows | [Win32 setup, migration and testing](win32.md) |
