# Goi

Goi is an immediate-mode GUI library for desktop Go applications. Keep state in ordinary Go variables and declare controls in a frame callback. The default backend needs no SDL installation.

**[Widgets and layout](docs/widgets/README.md)** · [Application guide](docs/guide.md) · [Desktop services](docs/desktop.md) · [Sound](docs/guide.md#sound-playback)

## Hello, world

In a Go module, run `go get github.com/loissascha/goi`, save this as `main.go`, then run `go run .`.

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

From a clone, run `go run ./examples/showcase` to try the controls. See the [application guide](docs/guide.md) for examples, backend selection, window controls, styling and graphics.
