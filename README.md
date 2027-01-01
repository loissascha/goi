# Goi

Goi is an immediate-mode GUI library for Go desktop applications with experimental support for the [browser](docs/web.md), [Android](docs/android.md) and [iOS](docs/ios.md). Keep state in ordinary Go variables and declare controls in a frame callback. The default backend needs no SDL installation.

## Get started with the Goi CLI

**We recommend the [Goi CLI](docs/cli.md) for new projects.** It creates a Go module with a working app, an icon and a `goi.toml` file, then helps you run, test and package it.

Install [Go 1.27.4 or newer](https://go.dev/dl/), then run these commands wherever you want to create your project. No repository clone is needed.

```sh
go install github.com/loissascha/goi/cmd/goi@latest
goi new counter
cd counter
goi run
```

Click **Add one** and **Reset**, then close the window.

If `@latest` resolves to a release older than v1.15.0, use `go install github.com/loissascha/goi/cmd/goi@v1.15.0`. If your shell can't find `goi`, add Go's install directory (`go env GOBIN`, or `bin` under `go env GOPATH` if empty) to `PATH`.

| From your project directory | Run |
|---|---|
| Check your setup and compile the app | `goi doctor --check` |
| Preview in a [browser](http://127.0.0.1:8080/) | `goi serve web` |
| Build a package for your desktop | `goi package` |
| Create Flatpak, AppImage, DEB, RPM and tar.gz together | `goi package linux --format all --fetch-runtime` |

Packages appear in `dist/`. The all-formats Linux command needs `flatpak`, `rpmbuild` and `mksquashfs` and downloads a checksum-verified AppImage runtime.

**[CLI and packaging guide](docs/cli.md)** · [Linux setup and offline builds](docs/cli.md#linux) · [Example goi.toml](examples/starterchecklist/goi.toml) · [Support matrix](docs/release-checks.md)

## Installation

Already have a Go module? Add the library directly:

```sh
go get github.com/loissascha/goi
```

Starting from an empty directory? Run `go mod init example.com/hello` first. By default, Goi uses Cocoa on macOS, selects Wayland or X11 at runtime on Linux, and uses [Win32](docs/win32.md) on Windows. See [backends and renderers](docs/backends.md) for platform requirements and optional build tags.

## Explore Goi

**[Widgets and layout](docs/widgets/README.md)** · **[Application guide](docs/guide.md)** · **[Theme playground](docs/style.md#shared-themes)** · [Shipping an app](docs/shipping.md) · [Desktop roadmap](docs/widget-roadmap.md#round-6--desktop-integration)

**[v1.13.0: Form submission and mobile keyboard navigation](docs/releases/v1.13.0.md)** · [Upgrading from v1.11.x](docs/releases/v1.12.0.md#upgrading) · [Migrating from GoGPU](docs/backends.md#migrating-from-gogpu) · [Earlier releases](docs/releases/)

[WebView](docs/webview.md) · [Video playback](docs/video.md) · [Sound and microphone](docs/sound.md) · [Camera](docs/camera.md) · [Device coverage](docs/device-roadmap.md) · [Media release checklist](docs/media-release.md)

## Layout playground

Run `goi playground`. Edit the **Split & tabs** example, drag the divider and watch the measured column widths change. Try replacing `goi.Fixed(132)` with `goi.Dynamic()` or adding columns inside a tab. The [playground](cmd/goi-playground/README.md) previews a subset of Go using Goi's layout engine and keeps the last working preview while you type.

## Theme playground

Run `goi theme`. Edit colors, type exact dimensions and preview [shared themes and named regions](docs/style.md#shared-themes). The **Icons** tab compares [system icons, installed themes and bundled Lucide artwork](docs/widgets/icons.md). Run `go run ./examples/files` to see both preferences in a file browser with Goi's client-side title bar.

## Try the web showcase

For [optional routing and Back navigation](docs/routing.md), run `goi run --package ./examples/router` on desktop or `goi serve web --package ./examples/router -- -routes /` in a browser. Open a movie, reload the page and try Back.

Browser support starts with [v1.6.0](docs/releases/v1.6.0.md). [v1.7.0](docs/releases/v1.7.0.md) adds portable storage, Web Audio and browser file browsing. See [building a web app](docs/web.md#build-your-app) and [publishing to a static host](docs/web.md#publish-to-a-static-host).

From this repository, run `goi serve web --package ./examples/showcase` and open [localhost:8080](http://127.0.0.1:8080/). The experimental `goiweb` backend uses WebAssembly and defaults to WebGL 2 with automatic Canvas 2D fallback. Append `-- -renderer software` to force software rendering or `--format pwa` for offline packaging. [Build and host your own app](docs/web.md).

## Try iOS

On an Apple silicon Mac with full Xcode, [boot an iOS simulator](docs/ios.md#first-simulator-check) and run Checklist from this repository:

```sh
goi package ios --package ./examples/starterchecklist --id io.goi.checklist --name Checklist -- -run
```

For development builds on an [iPhone or iPad](docs/ios.md#physical-iphone-or-ipad), use Xcode development signing. See the [Android comparison](docs/ios-todos.md#android-comparison) and [Goi Hardware results](docs/ios-todos.md#physical-iphone-results).

## Try Android

The Android builder produces debug APKs by default and [signed release APKs and Android App Bundles](docs/android-release.md) for distribution. Set up the [Android toolchain](docs/android.md#setup), then [build your own app](docs/android.md#your-own-go-module) or try Tasks from this repository:

```sh
goi package android --package ./examples/todo --id io.goi.tasks --name Tasks
```

See [install on a phone](docs/android.md#usb-phone), [run on an emulator](docs/android.md#emulator), [Android TV and remotes](docs/android.md#android-tv-and-remote-navigation), [enable Internet access](docs/android.md#internet-access), [production release requirements](docs/android-release.md), [Android TODOs](docs/android-todos.md) and the [device roadmap](docs/device-roadmap.md).

## Hello, world

Save this as `main.go`. Run `goi run` on desktop or `goi serve web` for a [browser preview](http://127.0.0.1:8080/).

```go
package main

import (
    "log"

    "github.com/loissascha/goi"
)

func main() {
    err := goi.Run(goi.Options{Title: "Hello"}, func(ui *goi.UI) {
        ui.Label("Hello, world!")
        if ui.Button("close", "Close") {
            ui.Close()
        }
    })
    if err != nil {
        log.Fatal(err)
    }
}
```

## Run the demos

From the root of a clone of this repository, start the widget gallery:

```sh
go run ./examples/showcase
```

Resize the [gallery](examples/showcase/main.go) to see columns stack. Try the [waveform and draggable marker](examples/showcase/canvas.go), edit station notes in [Data](examples/showcase/data.go), or drag the divider in [Workspace](examples/showcase/workspace.go). [Pickers](examples/showcase/pickers.go) includes a simulated save with progress feedback. [Desktop](examples/showcase/desktop.go) demonstrates file dialogs, notifications and tray icons on [supported platforms](docs/desktop.md).

Press **Ctrl+I** (Cmd+I on macOS) to [inspect a widget](docs/inspector.md). Point at a control and press **Ctrl+U** (Cmd+U) to see its declaration in the embedded gallery source.

For a new project, [copy a starter into a fresh Go module](docs/starters.md). The text counter includes a [headless interaction and screenshot test](docs/testing.md). On Linux, [check both starter packages](docs/shipping.md#smoke-test-the-starters-on-linux) with `sh scripts/check-packaging.sh`.

| Run | Try |
|---|---|
| `go run ./examples/starterchecklist` | [Customize an embedded checklist](examples/starterchecklist/main.go) with progress and reset. |
| `go run ./examples/startertext` | [Count words and Unicode characters](examples/startertext/main.go), then run `go test ./examples/startertext` to check the screenshot. |
| `go run ./examples/todo` | [Add and complete tasks](examples/todo/main.go). Try [persistent tasks and session drafts](docs/storage.md) on desktop or web. |
| `go run ./examples/files [directory]` | [Browse folders](examples/files/main.go), sort the Details view, and drag selections into temporary bookmarks. For responsive poster grids, see [automatic row heights and `ImageRatio`](docs/widgets/collections.md#automatic-grid-row-heights). |
| `go run ./examples/themes` | [Create a shared theme](docs/style.md#shared-themes) with color pickers, metrics, named regions, editable TOML and a live preview. The desktop files example reads your selection. |
| `go run ./examples/iconset` | [Embed a custom icon set](docs/widgets/icons.md#embed-an-icon-set) in the executable. Preview the source files with `go run ./cmd/goi-theme -icons ./examples/iconset/tools`. |
| `go run ./examples/documents` | Open and save a text draft. Try system file pickers and sharing on [Android](docs/android.md#open-save-and-share-documents) or [iOS](docs/ios.md#files-network-and-media). |
| [Goi Hardware](examples/hardware/README.md) | Build one Android or iOS app to test input, files, networking, media and accessibility, then share the results. |
| `go run ./examples/forms` | [Schedule tasks](examples/forms/main.go) with autocomplete, date filters, editable cells and a column chooser. |
| `go run ./examples/exchange` | [Drag files into another app](docs/desktop.md#drag-files-out), choose folders, [exchange text, PNGs and file references](docs/desktop.md#clipboard) and try [on-demand rendering](docs/editor.md#on-demand-rendering). Copy replaces the system clipboard. |
| `go run ./examples/studio -smooth` | [Edit a landscape and caption](examples/studio/main.go) with a gradient, font picker, text search and a zoomable [image viewer](docs/widgets/image-viewer.md). Try [GPU filtering](docs/widgets/images.md#bilinear-filtering) with `-renderer gles` on Linux or `-renderer metal` on macOS. |
| `go run ./examples/workspace` | [Edit several notes](examples/workspace/main.go). Open the [command palette](docs/widgets/workspace.md#command-palette) with Ctrl/Cmd+K, switch toolbar presets and hide the inspector. |
| `go run ./examples/windows` | [Design a postcard](examples/windows/main.go) with a live preview. Try [two independent windows](docs/multiple-windows.md) on native Linux, Win32 and Cocoa, or a split view on other builds. |
| `go run ./examples/docking` | [Make a mountain print](examples/docking/main.go). Drag tool tabs between edges, float an inspector and [restore your workspace](docs/widgets/docking.md). |
| `go run ./examples/performance` | [Measure idle CPU, worker wakes and animation timing](docs/performance.md). Compare with `-on-demand=false`. |
| `go run ./examples/workers` | [Run a CPU task](docs/workers.md) with a shared pool of native goroutines or browser Web Workers. |
| `go test ./benchmarks -bench . -benchmem` | [Compare CPU workloads and run browser benchmarks](benchmarks/README.md) for scrolling, image uploads and rendering. |
| `go run ./examples/largeedit` | [Time edits](docs/performance.md#large-documents) in 10,000 wrapped paragraphs and a single 100,000-character line. |
| `go run ./examples/accessibility` | [Use the export preview without a mouse](docs/accessibility.md). Try visible focus, high contrast and reduced motion. |
| `go run ./examples/accessibility -screen-reader` | [Inspect controls and invoke actions through Linux AT-SPI](docs/accessibility.md#linux-screen-reader-support). |
| `go run ./examples/preferences` | [Remap shortcuts, switch languages and mirror the reading preferences layout](docs/preferences.md). |
| `go run ./examples/inspector` | [Resize a mixer and inspector](examples/inspector/main.go), edit a range, drag numeric values and scroll in two dimensions. |
| `go run ./examples/images` | [Compare fit modes and sampling](docs/widgets/images.md) or pass a PNG, JPEG or SVG path. |
| `go run ./examples/fonts` | [Verify international text, installed fonts, editing and accessibility](docs/text-verification.md). Toggle fallback and inspect missing Unicode characters. |
| `go run ./examples/layers` | [Reveal a sunset](examples/layers/main.go) with a draggable [alpha mask, opacity and blend modes](docs/widgets/surfaces.md). |
| `go run ./examples/vector` | [Bend a shooting star’s trail](examples/vector/main.go), rotate and zoom with [paths and transforms](docs/widgets/canvas.md#paths-and-transforms). |
| `go run ./examples/canvas` | [Drag a triangle](examples/canvas/main.go) and change the canvas height. |
| `go run ./examples/linked` | [Paint in two linked views](examples/linked/main.go), zoom at the pointer and pan with the middle button. |
| `go run ./examples/editor` | [Select words and lines](docs/editor.md#word-and-line-selection) with double clicks, triple clicks and drags in standard fields and a custom editor. |
| `go run ./examples/markdown` | [Edit Markdown](docs/advanced-widgets.md#1-notebook) with a selectable preview, contents and synchronized scrolling. |
| `go run ./examples/plots` | [Explore plots](docs/advanced-widgets.md#2-signals), live metrics and a million-sample waveform. |
| `go run ./examples/ide` | [Try the code editor](docs/advanced-widgets.md#3-workbench), diff and dockable tools. Add `-gopls gopls` for language features. |
| `go run ./examples/window` | [Control a window](examples/window/main.go) and try custom title bars on Win32, Cocoa, Wayland or X11. |
| `python3 scripts/try-layers.py panel` | Try a [native Wayland desktop panel](docs/layer-shell.md) in a [disposable nested KWin](docs/layer-shell-testing.md). |
| `python3 scripts/try-layers.py --sway showcase` | Explore the [desktop shell showcase](examples/layer-showcase/main.go) with native hover labels, calendar, launcher and mock settings in nested Sway. |
| `go run ./examples/sound` | [Play an embedded chime](examples/sound/main.go), adjust its volume or loop it. |
| `go run ./examples/stream` | [Generate stereo PCM](examples/stream/main.go) on a worker and adjust pitch and gain during playback. |
| `go run ./examples/microphone` | [Select an audio input and watch its level](docs/sound.md#microphone-input). Includes web, Android and macOS permission instructions. |
| `go run ./examples/webcam` | [Preview a webcam](docs/camera.md) on Linux or Windows. See the guide for macOS, Android and browser launch instructions. |
| `go run ./examples/webview` | [Embed local HTML or a website](docs/webview.md). Try `-html page.html` or `-app https://example.com`. |
| `go run ./examples/video` | [Play an embedded clip, local file or stream](docs/video.md) on Linux (Wayland/X11 with GStreamer), Windows amd64 or macOS. For Web use `go run ./cmd/goi-web -serve ./examples/video`. For Android use `go run ./cmd/goi-android -tv ./examples/video`; add `-abi armeabi-v7a` for a 32-bit Fire TV Stick. |
| `go run ./examples/envelope` | [Drag curve handles](examples/envelope/main.go), edit decimal parameters, undo changes and export JSON. |

Set `goi.Options{Renderer: "auto"}` to prefer acceleration with software fallback. Try `go run ./examples/canvas -renderer auto -frames 4` to print the backend and renderer, then exit. See [backend selection](docs/backends.md) and [tray startup modes](docs/tray.md#try-both-startup-modes) for more options.
