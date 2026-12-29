# WebView

The optional `github.com/loissascha/goi/webview` package displays an interactive HTML document or website in a Goi layout. This first version is experimental. The [example](../examples/webview) starts offline and includes a text field, a JavaScript counter and an HTTPS link.

```sh
go run ./examples/webview
go run ./examples/webview -html examples/webview/local.html
go run ./examples/webview -app https://example.com
go run ./examples/webview -app -html my-page.html
```

`-app` hides the toolbar. On desktop, `-html` reads the file into memory once. To ship a local app, embed the page in your Go binary:

```go
package main

import (
    _ "embed"
    "log"

    "github.com/loissascha/goi"
    "github.com/loissascha/goi/webview"
)

//go:embed index.html
var page string

func main() {
    browser := webview.New()
    defer browser.Close()
    browser.LoadHTML(page)
    err := goi.Run(goi.Options{
        Title: "My app", Width: 900, Height: 680, OnDemand: true,
    }, func(u *goi.UI) {
        if s := browser.State(); s.Err != nil {
            u.Label(s.Err.Error())
        }
        browser.View(u, 0)
    })
    if err != nil {
        log.Print(err)
    }
}
```

`LoadHTML` also accepts a string literal, for example `browser.LoadHTML("<html><body>Hello</body></html>")`. Inline CSS, JavaScript and data URLs work offline. The page has no filesystem base directory. Bundle relative assets into the HTML, use absolute URLs, or navigate to an HTTP server that serves the whole application. Browser origin rules, including CORS, still apply. For phone layouts add `<meta name="viewport" content="width=device-width, initial-scale=1">`.

To open a website instead, replace `LoadHTML` with:

```go
if err := browser.Navigate("https://example.com"); err != nil {
    log.Fatal(err)
}
```

## Lifetime and navigation

- Keep one `webview.New()` result per browser, owned by one window. Call `View` once per layout. Zero height uses the available height; a positive value specifies logical units. Use separate views in columns for multiple pages.
- Call `LoadHTML` or `Navigate` once per change. Calling them every frame restarts navigation. Issue `Back`, `Forward`, `Reload`, `Stop` and `Eval` from the UI callback. The next visible `View` submits queued commands.
- `State()` reports `Title`, `URL`, `Loading`, `CanGoBack`, `CanGoForward` and `Err`. Navigation is asynchronous. A successful `Navigate` means the address was accepted. Check `State().Err` for engine or loading failures.
- Clipping preserves the page. Omitting `View` for a frame releases its browser; showing it again reloads the last explicitly supplied source and loses in-page state. `Close` permanently retires the view. Closing the window releases all its children.
- Native views sit above the canvas. Goi hides them while its modal, panel or popup is open. Avoid overlapping other Goi drawing with a native view. Linux draws browser frames directly into the canvas.

## JavaScript and trust

The page's own scripts run automatically. After the page loads, `browser.Eval("document.body.style.background = 'honeydew'")` queues a script in the current document on native targets. The example changes the document title, which Goi reads through `State()`. Script execution has no result callback. There is no JavaScript-to-Go binding, download API, cookie manager or navigation allowlist in this version.

`Navigate` accepts absolute HTTP(S) URLs. This check covers the initial request only. Links and redirects can leave the original origin. Treat titles, URLs and page contents as untrusted. Never pass secrets to `Eval`, concatenate user input into scripts or use page metadata to authorize native actions. Use trusted HTML for local apps. Browser storage and cookies follow the platform's policies and may persist.

## Platform checks

| Target | Engine and requirements | Validation |
| --- | --- | --- |
| macOS | Cocoa, system WKWebView loaded on first use | Local HTML and Go script evaluation on software and Metal; synthetic native click reached the page. |
| Windows amd64 | Win32, Microsoft Edge WebView2 Runtime. WebView2 limits `NavigateToString` to 2 MB. | Cross-built; test the runtime and child window placement on Windows. |
| Linux X11 and Wayland | System WebKitGTK 4.1 (GTK3), loaded on first use. | Local HTML and Go evaluation on both backends with software and GLES. [Linux details](#linux-runtime) below. |
| Android | System WebView. Build with `-internet` for websites. | API 35 emulator: local page, touch counter, Go script and HTTPS navigation. Physical device checks pending. |
| iOS | System WKWebView. Prefer HTTPS under App Transport Security. | iPhone 18 Pro simulator: embedded HTML and script title. Physical device checks pending. |
| WebAssembly | Sandboxed iframe with scripts and forms enabled. | Local `srcdoc` and JavaScript counter verified in Chromium. |
| SDL3, headless and other targets | `webview.ErrUnsupported` | Provide a fallback in the application. |

On the web, sites may block framing via CSP or `X-Frame-Options`. An iframe load event does not guarantee that the website allowed embedding. The sandbox prevents inspecting the document and running `Eval` or `Stop`. The toolbar tracks only sources opened by Goi, including for Back, Forward and Reload. The embedded page can still run its own scripts.

Use the matching builders from this checkout:

```sh
go run ./cmd/goi-android -internet -id io.goi.webview -name WebView -o WebView.apk ./examples/webview
go run ./cmd/goi-ios -run -id io.goi.webview -name WebView ./examples/webview
go run ./cmd/goi-web -serve ./examples/webview
```

See [Android setup](android.md), [iOS device signing](ios.md) and [Web hosting](web.md). For desktop smoke tests:

```sh
go run ./examples/webview -check -renderer software
GOI_TEST_COCOA=1 go test -count=1 -run '^TestCocoaWebView$' ./internal/backend/cocoa
CGO_ENABLED=0 GOI_TEST_WEBKIT=1 go test -count=1 -run '^TestWebKitGTK$' ./webview
GOI_TEST_CHROMIUM=1 go test -count=1 ./internal/chromium
```

`-check` loads the offline page, waits for `Local ready`, runs a script from Go, verifies `From Goi` and exits. For a manual pass, increment the counter, enter text, scroll to the link and return with Back. Resize or rotate, switch focus between the address bar and the page, then try **Run JS** on the local page. Report the OS, browser/runtime version, Goi backend and renderer, and which step failed.

## Linux runtime

Install the distribution's WebKitGTK 4.1 runtime (WebKit 2.40 or newer for `evaluate_javascript`) with its normal dependencies, including WebKit's helper processes and sandbox support. Keep the system package updated.

| Distribution | Runtime package |
| --- | --- |
| Debian / Ubuntu | `libwebkit2gtk-4.1-0` |
| Fedora | `webkit2gtk4.1` |
| Arch | `webkit2gtk-4.1` |
| openSUSE Tumbleweed | `libwebkit2gtk-4_1-0` |

No browser installation, headers, engine bundle or version build tag is needed. The first visible view uses purego to open `libwebkit2gtk-4.1.so.0` and check its symbols. Missing libraries or display initialization failures appear in `State().Err`. Applications without a visible WebView never initialize WebKit. `CGO_ENABLED=0` works. For development comparisons only, set `GOI_WEBVIEW=chromium` and optionally `GOI_CHROMIUM=/path/to/browser` to use the old headless pipe/JPEG driver. There is no automatic browser fallback.

Goi still owns the Wayland or X11 window. A locked thread services GTK's default GLib context for the process lifetime. Each view has a sandbox-enabled ephemeral WebKit context and a [GTK3 offscreen window](https://docs.gtk.org/gtk3/class.OffscreenWindow.html). Closing the view destroys its widget tree. WebKit runs its own subprocesses. GTK initialization and JavaScriptCore's signal handlers are process-wide; applications that already drive GTK or use SIGUSR1 should check compatibility. JavaScriptCore reported replacing the handler for signal 10 on this machine.

GTK damage delivers opaque Cairo pixels to reusable Goi image buffers. The normal canvas applies clipping and placement, including in columns. WebKit hardware acceleration is disabled for this offscreen surface. GLES uploads changed frames; the path still converts pixels on the CPU. Limit each viewport to 8192 pixels per side and 16 megapixels total. Two Goi pixel buffers alone can reach 128 MiB at that limit.

Input uses GDK events and Goi focus. Ctrl+A selects all. Ctrl+C/X/V transfer plain text through Goi's desktop clipboard. Copy and cut read the main document's selection in an isolated script world; password inputs are excluded. Rich formats, cross-origin frame selections, IME composition, complex key layouts and browser-specific shortcuts are limited. Tab follows Goi focus traversal. Context menus, script dialogs and file chooser UI are suppressed.

### Engine selection

- **WebKitGTK 4.1** supplies both offscreen damage and public GTK3 input events. This lets both backends share one driver without reparenting a GTK widget or exposing a second desktop window.
- **WebKitGTK 6.0** uses GTK4. Its [migration guide](https://docs.gtk.org/gtk4/migrating-3to4.html) documents removal of offscreen GDK surfaces and public event construction. Widget snapshots alone would leave input and hosting unresolved. **4.0** uses GTK3 but pulls in libsoup 2, which conflicts with libsoup 3 in the same process. Neither ABI is selected as a fallback.
- **[WPE WebKit](https://wpewebkit.org/about/architecture.html)** is a strong future option for high-rate rendering. WPEPlatform (default since 2.54) has a headless target. A [custom platform](https://blogs.igalia.com/llepage/the-wpe-platform-api/) can receive SHM buffers for software or import DMA-BUF via EGLImage for GLES. Goi would need to negotiate formats, retain buffers until presentation, return render/release notifications, integrate input and clipboard, and add an external texture path. Older libwpe/WPEBackend-fdo uses a separate export and frame-completion API. WPE was unavailable locally. No WPE performance claim is based on these GTK tests.

### Linux validation, 2026-12-29

openSUSE Tumbleweed amd64: WebKitGTK 4.1 and 6.0 both installed at 2.54.4, GTK3 3.24.53; no 4.0 or WPE. Ran `CGO_ENABLED=0 go run -tags goiwayland ./examples/webview -check -renderer software` and repeated with `goix11`, `gles` and both combinations. `TestWebKitGTK` checked two independent views, CSS pixels, synthetic click, typing and Backspace, Go evaluation, loopback HTTP, history, reload, stopping a pending request, connection failure and recovery. X11/Xvfb with synthetic desktop input also exercised the counter, address-field focus, text clipboard in both directions, wheel, resize and `https://example.com`. Xvfb's GLES run lacked hardware acceleration. Wayland desktop clipboard, physical keyboard/IME, fractional scaling and visual clipping in nested layouts still need manual verification. Linux arm64 cross-built only. See [measurements](performance.md#linux-webview-2026-12-29).
