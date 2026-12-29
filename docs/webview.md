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
| Linux X11 and Wayland | Installed Chromium or Chrome. Set `GOI_CHROMIUM` to the browser executable if needed. | Both backends cross-built. Chromium transport and drawing exercised on macOS with Brave. Linux desktop input and performance still need testing. |
| Android | System WebView. Build with `-internet` for websites. | API 35 emulator: local page, touch counter, Go script and HTTPS navigation. Physical device checks pending. |
| iOS | System WKWebView. Prefer HTTPS under App Transport Security. | iPhone 18 Pro simulator: embedded HTML and script title. Physical device checks pending. |
| WebAssembly | Sandboxed iframe with scripts and forms enabled. | Local `srcdoc` and JavaScript counter verified in Chromium. |
| SDL3, headless and other targets | `webview.ErrUnsupported` | Provide a fallback in the application. |

Linux starts one headless browser process per view with a temporary profile. It uses private pipes, keeps the Chromium sandbox enabled, disables downloads and decodes JPEG frames on the CPU. This adds latency and memory use. Primary pointer, wheel and basic keyboard input are implemented; check complex text input separately. Browser wrappers must preserve file descriptors 3 and 4.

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
GOI_TEST_CHROMIUM=1 go test -count=1 ./internal/chromium
```

`-check` loads the offline page, waits for `Local ready`, runs a script from Go, verifies `From Goi` and exits. For a manual pass, increment the counter, enter text, scroll to the link and return with Back. Resize or rotate, switch focus between the address bar and the page, then try **Run JS** on the local page. Report the OS, browser/runtime version, Goi backend and renderer, and which step failed.
