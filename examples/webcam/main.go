// Command webcam previews a selected camera without recording or using audio.
package main

import (
	"log"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/examples/internal/webcam"
)

func run() error {
	frame, stop := webcam.New()
	defer stop()
	return goi.Run(goi.Options{Title: "Webcam preview", Width: 820, Height: 640, ScreenReader: goi.Backend == "goiweb"}, frame)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
