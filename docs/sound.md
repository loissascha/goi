# Sound playback and capture

[Application guide](guide.md) · [Widgets and layout](widgets/README.md) · [Media release checklist](media-release.md)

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

On Windows, a missing WinMM endpoint is reported when opening the device. A running Windows Audio service alone does not provide an output. For a VM, expose an audio device to the guest before running the muted tests. See [Windows results and remaining checks](audio-followups.md#next-validation).

## Android playback

Build with the [Android toolchain](android.md#setup). The optional `goi/sound` package uses the Goi Activity and cgo. Foreground playback needs no manifest permission or builder flag.

```sh
go run ./cmd/goi-android -id io.goi.chime -name Chime -o dist/android/chime.apk ./examples/sound
go run ./cmd/goi-android -id io.goi.stream -name Stream -o dist/android/stream.apk ./examples/stream
adb -e install -r dist/android/chime.apk
adb -e shell am start -W -n io.goi.chime/io.goi.GoiActivity
```

Use `-d` for a USB phone. Substitute `stream` for `chime` in the ADB commands for a continuous stereo tone. Start at low volume. **Mute** changes gain; the stream stays open until closed or interrupted.

Each playing clip or stream has its own `AudioTrack` on the system media route. They share audio focus. Check `Play` or `NewStream` for setup errors, including focus denial. Activity pause, reported focus loss or Android's headphones-disconnected (`AUDIO_BECOMING_NOISY`) event releases active tracks. Check `Sound.Err()` or `Stream.Done()` and `Stream.Err()`. When the user wants to resume, call `Play` again or close the interrupted stream and create a new one. Playback does not restart automatically.

For a silent emulator check, build `./cmd/goi-android/testdata/audiocheck` with `-id io.goi.audiocheck`. Tap **Check muted playback** and expect **PASS: short clips and stereo stream**. See [hardware checks](audio-followups.md).

### Background playback

On [iOS](ios.md#files-network-and-media), foreground clips and streams use the playback category, which allows audio in Silent mode. Foreground-only output stops on backgrounding. For background playback, use the same build flag and per-session opt-in below. Background Audio Queue playback registers Play, Pause, Toggle and Stop with Control Center. A system interruption or disconnected output ends playback; restart explicitly. Video and background PCM share one set of system controls. See [iPhone playback and microphone results](audio-followups.md#capture-checks-and-follow-ups).

On Android, build with `-background-playback` and check `sound.BackgroundPlaybackSupported()` before offering the option. In `examples/sound`, check **Background audio (next Play)** and **Repeat**, then play and press Home. Ordinary playback still stops on Activity pause.

Call `clip.SetBackgroundPlayback(true)` before `clip.Play()` or open `sound.NewBackgroundStream(opts)` instead of `sound.NewStream(opts)` in response to a user action while visible. Check setup errors. Only one background session per process can own the notification, including [video](video.md#background-playback). Feed PCM from a goroutine independent of UI frames. System Pause keeps the output open and can block writes when the queue fills. Stop ends the output; handle interruption and call `Stream.Close()` even if the producer goes idle. Use `clip.Stop()` to end a loop.

The service publishes Play/Pause and Stop controls and holds a partial wake lock during playback. It does not restart after process death or enable microphone capture.

## Microphone input

In [the meter example](../examples/microphone/main.go), select a source and click **Start listening**. It displays the level and frame counts without saving or playing audio. Stop with **Stop listening** or Escape. Refresh devices while stopped to pick up a newly attached microphone.

| Platform | Run or build | Capture and permissions |
|---|---|---|
| Linux | `go run ./examples/microphone` | PulseAudio or PipeWire Pulse. A source with `Monitor` set captures playback. |
| iOS | `go run ./cmd/goi-ios -run -id io.goi.meter -name Meter -microphone "Show the live input level." ./examples/microphone` | For [device builds](ios.md#physical-iphone-or-ipad), add `-device` and `-team` with their IDs. Close background playback before opening the default microphone. |
| Windows | `go run ./examples/microphone` | WinMM. Allow desktop apps to access the microphone in Windows privacy settings. |
| macOS | `go run ./cmd/goi-bundle -name Meter -id io.goi.meter -microphone "Show the live input level." ./examples/microphone` | Open `dist/Meter.app`. The [bundler](macos-packaging.md) adds `NSMicrophoneUsageDescription` and the audio-input entitlement. Include both when packaging independently. |
| Browser | `go run ./cmd/goi-web -serve ./examples/microphone` | Open on localhost or HTTPS. Call `NewInput` from a user action. The browser may hide IDs and labels until access is granted. Refresh after stopping. |
| Android | `go run ./cmd/goi-android -microphone -id io.goi.meter -name Meter -o dist/meter.apk ./examples/microphone` | [Install the APK](android.md). The optional flag declares `RECORD_AUDIO` and enables the JNI bridge. The Activity asks for access at capture time. One `AudioRecord` at a time; Android treats a selected device as a routing preference. Pausing releases capture; start again on return. |

Call `sound.InputDevices()` on a worker to list sources without starting capture. Pass a returned `ID` as `DeviceID`, or leave it empty for the system default. Refresh IDs after device changes. Desktop adapters are independent of the window backend. Android requires the Goi Activity and cgo. On unsupported targets, including Android without cgo, enumeration and valid capture requests return `sound.ErrInputUnsupported`.

```go
// From the Start button:
func start(ctx context.Context, consume func([]int16), done chan<- error) error {
    in, err := sound.NewInput(sound.InputOptions{SampleRate: 48000, Channels: 1})
    if err != nil { return err }
    go func() { done <- listen(ctx, in, consume) }()
    return nil
}

func listen(ctx context.Context, in *sound.Input, consume func([]int16)) error {
    defer in.Close()
    buf := make([]int16, 480)
    for {
        n, err := in.Read(ctx, buf)
        if err != nil { return err }
        consume(buf[:n]) // copy to retain beyond the next read
    }
}
```

Use a buffered `done` channel and check both setup and read errors. Browser and Android permission requests can still be pending when `NewInput` returns. `Read` can return a partial buffer and counts **frames**; for interleaved stereo use `buf[:2*n]`. Canceling a read leaves capture running until `Close`. Closing discards buffered data and unblocks a pending read. To change devices, close and reopen.

The queue defaults to 50 ms, configurable with `QueueFrames` up to ten seconds. When full, it drops the oldest frames. Check `DroppedFrames()` for gaps introduced by this queue. Device and browser buffering add latency. Browser capture currently uses Web Audio's deprecated `ScriptProcessorNode` with 1,024-frame blocks; main-thread stalls can interrupt delivery. See [validation and remaining hardware checks](audio-followups.md).

## Web Audio

Goi v1.7.0 adds browser output to the optional `goi/sound` package. Run `go run ./cmd/goi-web -serve ./examples/sound` for a bundled WAV or substitute `./examples/stream` for generated stereo PCM. Start at low volume and click **Play from start** or **Play**.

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
