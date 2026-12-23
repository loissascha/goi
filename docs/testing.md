# Headless interaction and screenshot tests

[Application guide](guide.md) · [Text counter test](../examples/startertext/main_test.go) · [Reference PNG](../examples/startertext/testdata/counter.png) · [Starter apps](starters.md)

Run [WebAssembly tests and Chromium checks](web.md#checks) locally when needed. The Node tests cover Go packages, and the optional Playwright suite checks input, rendering and browser services. Go builds and deployed apps do not need npm.

For native Android, [build and install a debug APK](android.md), then run the [device checks](android.md#device-checks). Browser tests on Android exercise a separate backend.

Run the text counter test from the Goi checkout without a display, GPU or clipboard:

```sh
go test -count=1 -v ./examples/startertext -run '^TestCounter$'
```

The test calls the same `counter()` function as the desktop app. It tabs into the editor, commits `one two`, clicks **Exclude whitespace** and checks that the frame matches the saved screenshot showing two words and six characters.

![Expected text counter frame](../examples/startertext/testdata/counter.png)

## Test an interaction

Put this in a `_test.go` file in your application, adjusting the package name. The headless renderer is available in default builds. SDL3 uses its own renderer, so keep the `!sdl3` constraint when running a backend matrix.

```go
//go:build !sdl3

package main

import (
    "testing"

    "github.com/loissascha/goi"
)

func TestPublish(t *testing.T) {
    published := false
    win, err := goi.NewHeadless(goi.HeadlessOptions{Width: 360, Height: 180}, func(ui *goi.UI) {
        if ui.Button("publish", "Publish") {
            published = true
        }
    })
    if err != nil { t.Fatal(err) }
    t.Cleanup(win.Close)
    if _, err := win.Draw(); err != nil { t.Fatal(err) }
    if err := win.Click("publish"); err != nil { t.Fatal(err) }
    if _, err := win.Draw(); err != nil { t.Fatal(err) }
    if !published { t.Fatal("publish was not activated") }
}
```

Use one goroutine per window. `Draw` runs the callback once, consumes queued input and returns an independent `*image.RGBA`. Draw before the first interaction to register controls. Draw again after a layout change before clicking newly visible controls. A deferred modal close or a programmatic focus reveal can take a further draw to settle.

- `Click("save", "project", "row")` targets `save` inside nested `Scope` keys `project`, then `row`. It uses the center of the visible bounds. Missing, disabled, clipped-out and covered targets return an error. For a canvas or a particular cell, use `Move(x, y)` followed by `Button(true)` and `Button(false)`. Insert motion and draws between press and release for a drag. `Scroll(dx, dy)` acts at the pointer. Coordinates are logical window units.
- `Press(goi.KeyTab, goi.ModShift)` sends a press and release. Use `goi.ModShortcut` for platform commands. The harness keeps clipboard text private; draw after copying or cutting before pasting. `Text("café")` commits text directly. For focus and selection assertions, record `ui.State(id)` or `ui.Focused(id)` in the callback.
- Set `HeadlessOptions.Router` to test [navigation](routing.md). `win.Back()` returns true when Goi handles Back and false when the host should handle it. Draw again to inspect the restored page, focus and scroll position.
- For [content-sized layouts](layout.md#content-sizing), draw again after changing labels or adding controls. Nested layouts may take several frames to settle before a screenshot or click.
- `ui.Close()` produces a final frame and sets `win.Closed()`. Further draws return an error. Always call `win.Close()` to release resources.

## Control the inputs

The defaults are 720 × 520 logical units, scale 1, `Dark()`, embedded Go Regular and noon UTC on January 1, 2000. `HeadlessOptions` accepts `Width`, `Height`, `Scale`, `Theme`, `Font` and `Time`. Screenshot dimensions are the rounded logical dimensions times the scale. The maximum is 16,384 pixels per side and 32 Mi pixels total.

Use `ui.Now()` for time-dependent application drawing. `win.Advance(80*time.Millisecond)` advances only this window's clock. Call `Draw` to see the next spinner phase. Tooltips, toast expiry, calendar defaults, click timing and undo grouping use the same clock. Redraw requests do not start a loop. External `time.Now()`, timers, worker results, random input, system fonts and file access remain under application control.

## Compare and update screenshots

Import `github.com/loissascha/goi/goitest` in the test. After checking the error from `frame, err := win.Draw()`, call:

```go
goitest.Screenshot(t, "testdata/preview.png", frame, false)
```

The helper compares decoded pixels exactly. It reports size differences or the count and bounding rectangle of changed pixels. Keep failure output with Go's `-artifacts` flag. Choose an existing output directory:

```sh
mkdir -p test-output
go test -count=1 -artifacts -outputdir "$PWD/test-output" ./examples/startertext
```

Look under `test-output/_artifacts` for `*.actual.png` and, for same-size mismatches, `*.diff.png`. The mask shows changed pixels in pink. A missing reference fails the test. To see the failure, change a label in a copy of the starter, run the test and inspect the artifacts.

Only pass `true` for the last argument to deliberately write or replace a reference. The starter connects this argument to a test flag:

```sh
go test -count=1 ./examples/startertext -run '^TestCounter$' -update
```

Review the resulting PNG before committing it. Pin the toolchain, font files, dependencies and architecture in CI when comparing exact pixels. Headless frames use Goi's software renderer. Continue testing real window management, platform key translation, native IME, clipboard exchange, accessibility services, display scaling and GPU presentation on the relevant desktops.
