# Sound playback

[Application guide](guide.md) · [Widgets and layout](widgets/README.md)

Run `CGO_ENABLED=0 go run ./examples/sound` to play an [embedded chime](../examples/sound/main.go), change its volume, repeat it or stop it. The optional `github.com/loissascha/goi/sound` package works independently of the window and renderer. Importing Goi alone doesn't link the audio driver.

For a one-shot file, call `sound.Play("notification.wav")` and check its error. For an alarm, load the clip once and keep it for the lifetime of the app:

```go
// Import _ "embed" and "github.com/loissascha/goi/sound".
//go:embed alarm.wav
var alarmWAV []byte

func run() error {
    alarm, err := sound.LoadBytes(alarmWAV)
    if err != nil {
        return err
    }
    defer alarm.Close()
    alarm.SetVolume(0.5) // 0 = mute, 1 = full volume
    alarm.SetLoop(true)
    return goi.Run(goi.Options{Title: "Alarm"}, func(ui *goi.UI) {
        if ui.Button("ring", "Ring") {
            if err := alarm.Play(); err != nil {
                log.Print(err)
            }
        }
        if ui.Button("stop", "Dismiss") {
            alarm.Stop()
        }
    })
}
```

`sound.Load(path)` also returns a reusable clip. `Play` opens the default device, then playback continues asynchronously. Playing the same clip again restarts it; use separate clips to overlap sounds. Check `Playing()` for activity and `Err()` for a later playback failure. `Stop()` keeps the clip ready for reuse. `Close()` stops it and releases its data.

For a [tray app](tray.md), keep the clip outside the window callback and call `Play` from a timer goroutine. Playback needs a running process but no open window or frame updates. A Go timer won't wake a sleeping computer.

Use short, uncompressed **8- or 16-bit PCM WAV** files with one or two channels. macOS uses AVFoundation, Windows uses WinMM, and Linux connects to PulseAudio or PipeWire's PulseAudio-compatible server. No external player or C compiler is required. To check the local audio device with muted playback, run `GOI_TEST_SOUND=1 CGO_ENABLED=0 go test -count=1 ./sound`.
