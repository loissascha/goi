// The WAV is bundled in the executable. No working directory or asset path
// is required when launching the example.
package main

import (
	_ "embed"
	"fmt"
	"log"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/sound"
)

//go:embed chime.wav
var chime []byte

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	clip, err := sound.LoadBytes(chime)
	if err != nil {
		return err
	}
	defer clip.Close()
	volume := float32(0.5)
	clip.SetVolume(volume)
	loop := false
	background := false
	var playErr error
	return goi.Run(goi.Options{Title: "Sound", Width: 420, Height: 320, ScreenReader: goi.Backend == "goiweb"}, func(ui *goi.UI) {
		if sound.BackgroundPlaybackSupported() && ui.Checkbox("background", "Background audio (next Play)", &background) {
			playErr = clip.SetBackgroundPlayback(background)
		}
		ui.Label(fmt.Sprintf("Chime volume: %.0f%%", volume*100))
		if ui.Slider("volume", &volume, 0, 1) {
			clip.SetVolume(volume)
		}
		if ui.Checkbox("loop", "Repeat", &loop) {
			clip.SetLoop(loop)
		}
		if ui.Button("play", "Play from start") {
			playErr = clip.Play()
		}
		if ui.Button("stop", "Stop") {
			clip.Stop()
		}
		switch {
		case playErr != nil:
			ui.Label(playErr.Error())
		case clip.Playing():
			ui.Label("Submitted " + clip.Position().String() + " / " + clip.Duration().String())
		case clip.Err() != nil:
			ui.Label(clip.Err().Error())
		default:
			ui.Label("Ready")
		}
	})
}
