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

## Images and panels

With a decoded `image.Image` named `photo`, you can build a card directly in the frame callback:

```go
ui.Background(goi.LinearGradient(ui.Theme.Surface, ui.Theme.Background))
ui.Panel(goi.PanelStyle{Padding: 16, Radius: 12}, func(card *goi.UI) {
    card.Image(photo, 180, goi.ImageCover)
    card.Label("Evening in the hills")
})
```

Run `go run ./examples/images` to compare fit modes and try a photo as wallpaper. See [images, backgrounds and panels](docs/widgets/images.md) for loading files and styling cards.
