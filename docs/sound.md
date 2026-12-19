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

Use uncompressed **8- or 16-bit PCM WAV** files with one or two channels. macOS uses Audio Queue Services, Windows uses WinMM, and Linux connects to PulseAudio or PipeWire's PulseAudio-compatible server. No external player or C compiler is required. To check the local audio device with muted playback, run `GOI_TEST_SOUND=1 CGO_ENABLED=0 go test -count=1 ./sound`.

## Web Audio

The development checkout after v1.6.0 adds browser output to the same optional `goi/sound` package. Run `go run ./cmd/goi-web -serve ./examples/sound` for a bundled WAV or substitute `./examples/stream` for generated stereo PCM. Start at low volume and click **Play from start** or **Play**.

Call `Play` or `NewStream` from a user action so the browser can start an `AudioContext`. Use `LoadBytes` with embedded or [user-selected files](web.md#files-and-browser-services). The web backend accepts mono and stereo at 8,000–96,000 Hz, subject to browser support. Check both the initial error and the later `Err()` result. If the context stays suspended for two seconds, playback ends with an error; offer another play action.

Goi schedules short PCM blocks on the Web Audio clock with roughly 60 ms of lookahead. Submitted frames can lead audible playback. Long main-thread stalls or background timer throttling can cause gaps. Stop clips or close streams you no longer need. The [browser suite](web.md#checks) uses muted output; test audible timing on the target device.

## Generated clips

`sound.NewPCM` copies signed `[]int16` samples. The input may be reused immediately. Pass the sample rate in Hz (1–384000, subject to device support) and channel count (1 or 2). A frame contains one mono sample or an interleaved left/right pair. Empty and incomplete frames are rejected.

```go
samples := make([]int16, 44100/4)
for i := range samples {
    samples[i] = int16(4000 * math.Sin(2*math.Pi*440*float64(i)/44100))
}
tone, err := sound.NewPCM(samples, 44100, 1)
if err != nil { return err }
defer tone.Close() // keep the owning function alive through playback
if err := tone.Play(); err != nil { return err }
```

`SampleRate()`, `Channels()`, `Frames()` and `Duration()` describe one pass. `PlayFromFrame(n)` restarts at frame `n`, corresponding to sample `2*n` in stereo. Later loops cover the whole clip. Use a worker for frequent restarts: both `Play` and `PlayFromFrame` open the default device.

`PositionFrames()` and `Position()` report the cursor **submitted to the backend**. This may lead what you hear. At a loop boundary the cursor wraps; a finished one-shot reaches its duration. `Stop` freezes it. A successful `Play` resets it. For completion check `Playing()` and `Err()`.

Both clips and streams support `SetVolume` and `FadeTo(gain, duration)`, with linear gain clamped to 0–1. A fade advances once per frame across all channels. A new target interrupts the ramp. Changes apply when filling upcoming blocks; already submitted audio cannot be changed. Set the initial clip gain before `Play`, then call `FadeTo` during playback.

## Persistent output

Run `go run ./examples/stream` to try the [stereo tone generator](../examples/stream/main.go). It starts muted. One worker maintains oscillator phase while the UI updates pitch and ramps gain. For layered audio, mix upcoming frames against a shared application-owned frame counter.

```go
out, err := sound.NewStream(sound.StreamOptions{
    SampleRate: 44100, Channels: 2, QueueFrames: 2205,
})
if err != nil { return err }
defer out.Close()
block := make([]int16, 512*2)
for {
    renderStereo(block)
    if _, err := out.Write(ctx, block); err != nil { return err }
}
```

- `NewStream` waits for device setup and starts one output. Use a single producer outside the UI callback. `Write` copies interleaved samples and waits for space in a bounded queue. Reuse the block on return. The count is in **frames**, including partial success on cancellation.
- `QueueFrames` defaults to 50 ms and is capped at ten seconds. Smaller queues reduce queued work but tolerate shorter producer stalls. Device buffers add latency. `QueuedFrames()` excludes frames already submitted.
- Short requests are padded with silence. `Underruns()` counts short requests after the first write. `SubmittedFrames()` includes silence from startup. These counters do not measure physical device dropouts or speaker latency.
- `Done()` closes on exit. Check `Err()` for a backend failure. Cancel the producer context to interrupt a blocked write. `Close()` stops output, discards pending frames and unblocks writers; it is safe to repeat. Join the producer during shutdown. For a finite sound that should finish naturally, use a clip.
- The package works without a window. Applications own stream lifetime. See [audio follow-ups](audio-followups.md) for platform validation and performance checks.
