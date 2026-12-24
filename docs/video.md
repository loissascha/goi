# Video playback (Linux, Android, iOS, macOS, Windows and Web)

[Platform coverage, porting steps and release checks](media-release.md) · [iOS playback](#ios) · [Android background playback](#background-playback)

The optional `github.com/loissascha/goi/video` package plays one video per window on Linux (Wayland and X11), Android, iOS, macOS (Cocoa), Windows amd64 (Win32) and Web. Other targets, including the SDL3 backend, return `video.ErrUnsupported` when opening a player. Each platform's player handles decoding and synchronized audio independently of `goi/sound`. Container and codec support depend on the device.

## Display sleep

Visible video playback automatically asks the system to keep the display on,
including during seeks and temporary buffering. Pause, completion, failure,
removing the view and backgrounding release the request. Continuing background
audio does not require the display to stay on. This applies to inline and
fullscreen playback. System policies can still lock or dim the screen.

Android uses the video `TextureView`'s `keepScreenOn` flag. Rebuild the APK
with the updated `goi-android` tool; no additional permission or playback
service is required. Windows uses per-player display and system power requests.
iOS and macOS use AVPlayer's display sleep prevention. Wayland uses
`zwp_idle_inhibit_manager_v1` when available. X11 suspends the server screen
saver with MIT-SCREEN-SAVER. X11 and Wayland without the protocol also request
`org.freedesktop.ScreenSaver` inhibition on the session bus. Browsers can
deny the Screen Wake Lock API or omit it outside secure contexts; playback
continues with the browser's own media policy.

## Linux

```sh
CGO_ENABLED=0 go run -tags goiwayland ./examples/video
CGO_ENABLED=0 go run -tags goix11 ./examples/video -renderer gles
go run ./examples/video -subtitle examples/video/german.srt examples/video/check.mp4
```

The default combined build chooses [Wayland or X11](backends.md#linux-wayland-and-x11). Both support software and GLES. The first visible view loads GStreamer 1.x (`libgstapp-1.0.so.0`) at runtime. Package the base and good plugins for `playbin`, `appsink`, conversion, audio output, MP4 and HTTP(S), plus decoders for your media. The fixture needs H.264 and AAC, commonly supplied by the GStreamer libav plugin. Check your distribution's codec packages. No GStreamer headers or C compiler are needed to build. Check `p.State().Err` after presenting the view for missing plugins or a failed source.

GStreamer schedules the picture and sound together. A worker supplies the latest RGBA picture to Goi, which draws the fitted image, captions and controls in order. GLES uploads a separate video texture; software scales into the window buffer. Both paths copy decoded pixels. The masked URL field accepts a direct HTTP(S) stream or a sidecar subtitle URL. You can also pass `-` and supply the stream URL on stdin. Use HTTPS for credentials and a server with byte-range support for seeking.

X11 unmapping and Wayland `xdg_toplevel` suspension release the decoder by default. Returning prepares the picture paused. On Wayland, a compositor can suspend a fully covered window and older compositors may never signal suspension. Focus loss alone leaves playback unchanged. Set `p.SetBackgroundPlayback(true)` to keep the playback clock and soundtrack active during suspension. Removing the view or closing the window still releases the player.

The demo hides the pointer with the fullscreen controls after three seconds of inactivity. Custom players can call `u.Window().HideCursor()` each frame while the controls are hidden. Omit the call to restore the pointer. Wayland requires the cursor-shape protocol for restoration. If the picture plays silently, check the desktop mixer's per-application mute as well as the player volume.

When a session bus is available the player registers an MPRIS session. It exposes a generic “Video” title, position, duration, volume and rate. Desktop clients can play, pause, toggle, stop, skip or set the position. The source path and URL stay out of MPRIS metadata. If the shell forwards media keys to the focused window, Goi also handles Play/Pause, Pause, Stop and ten-second rewind or forward steps directly.

### Linux checks

```sh
GOI_TEST_VIDEO=1 go test -count=1 -race ./video
sh scripts/check-linux-audio.sh
GOI_TEST_MPRIS=1 dbus-run-session -- go test -count=1 ./video -run LinuxSession
GOI_GLES_LIVE=1 EGL_PLATFORM=surfaceless go test -count=1 ./internal/render/gles -run VideoComposition
GOI_TEST_VIDEO_WINDOW=1 CGO_ENABLED=0 go test -count=1 -tags goiwayland ./video -run LinuxVideoWindow
GOI_TEST_VIDEO_WINDOW=1 CGO_ENABLED=0 go test -count=1 -tags goix11 ./video -run LinuxVideoWindow
```

The first command uses a synchronized fake audio sink and requires FFmpeg for the frame checks. The last two open muted windows on the selected display. Use an unlocked session where the compositor delivers frame callbacks. Set `GOI_TEST_VIDEO_FULLSCREEN=1` alongside `GOI_TEST_VIDEO_WINDOW=1` to exercise fullscreen and restore with a window manager. Check the [media release checklist](media-release.md) separately for audible playback and physical displays.

The [loopback script](../scripts/check-linux-audio.sh) uses `dbus-run-session`, PipeWire, `pipewire-pulse`, WirePlumber's `policy` profile, `pactl` and GStreamer's `pulsesink`. It starts a private server with a null sink and records only its monitor. It checks which tones reach the output after track changes, gain and mute, and reports their timing relative to decoded flashes. Speaker, Bluetooth and display latency are outside this measurement. On non-seekable streams buffered audio may finish before a track change takes effect; paused changes wait for Play.

## Windows

```powershell
$env:CGO_ENABLED = '0'
go run ./examples/video
go run ./examples/video -subtitle ./examples/video/german.srt ./examples/video/check.mp4
```

The default Win32 backend uses Media Foundation and DirectComposition. No extra Go dependency or bundled decoder is required. Windows N may need the Media Feature Pack. Start with H.264/AAC MP4. Check `State().Err` after presenting the view. Windows arm64 and 386 playback are still unsupported.

Paste a direct HTTP(S) URL into the masked field and choose **Open stream**. Use **Add subtitles** for a sidecar URL or **Test clip** to restore the embedded clip. For automation, pass `-` and supply the URL on stdin. Prefer HTTPS for credentials. Seeking during download depends on the server's byte-range support.

Minimizing normally releases the player and restores it paused near the last reported time. Call `SetBackgroundPlayback(true)` to retain the native player while minimized. Layout stops and the window checks active playback roughly every 250 ms. Removing the view or closing the window releases playback. When available, Windows system media controls show a generic “Video” title, timeline and playback rate. They support play, pause, stop, seek, fast forward and rewind. See [Win32 implementation and tests](win32.md#video).

If HTTP(S) preparation or active playback stalls for 20 seconds, check `State().Err` and reopen the source to retry. A paused, ready player can stay paused indefinitely.

## Frame extraction

On Linux or Win32 amd64, call `frame, err := p.FrameAt(ctx, 5*time.Second, image.Pt(160, 90))` on a worker. `frame.Image` is a caller-owned NRGBA still fitted inside the bounds without enlargement. Use `image.Point{}` for full resolution. `Position` is relative to the first video sample; `Timestamp` preserves the native presentation time. The reader returns the first sample at or after the request (1 µs rounding tolerance), or `io.EOF`.

Windows opens a separate Media Foundation Source Reader. Linux runs `ffprobe` and `ffmpeg` from `PATH` for each request, independently of GStreamer. Use a recent FFmpeg with PNG encoding, `showinfo` and `-fps_mode`. Requests serialize per player without moving playback. Cancel obsolete requests when scrubbing; a synchronous native read may finish before cancellation takes effect. Local files and `OpenReader` clips work. Remote URLs and other backends return `ErrUnsupported`.

## Web

```sh
go run ./cmd/goi-web -serve ./examples/video
```

Open [the demo](http://127.0.0.1:8080/) and press **Play**. If the browser requires a direct gesture, use **Click to play** on the picture. Try pausing, moving the slider, resizing and switching tabs. Hiding the page stops playback; returning prepares the video paused at the last reported position. Try [Canvas 2D](http://127.0.0.1:8080/?goi-renderer=software) as well as the default WebGL 2 renderer.

Paste a direct HTTP(S) media URL into the masked field and select **Open stream**. **Test clip** returns to the embedded MP4. URLs are visible to the browser; keep credentials out of the Wasm bundle. Browser mixed-content, network access and media policies apply. Use `OpenReader` for finite clips rather than local paths. It copies the entire clip to a Blob; `Close` revokes the object URL. For large remote files, use `Open` so the browser can request ranges.

## macOS

```sh
go run ./examples/video
CGO_ENABLED=0 go run ./examples/video -renderer metal ./examples/video/check.mp4
```

The first command stages an embedded MP4. Pass a path or direct HTTP(S) URL after the flags to override it. For authenticated URLs, copy the URL to the clipboard and run `pbpaste | go run ./examples/video -renderer metal -` to read one line from stdin instead of putting credentials in command-line arguments.

The default Cocoa renderer and Metal both display an `AVPlayerLayer` beneath the Goi surface. AVFoundation loads on first use. Minimizing or hiding the window releases the player; restoring it prepares the clip paused at the last reported position. Use the green window button to test native fullscreen. See [Cocoa validation](platform-parity.md#cocoa-progress).

## iOS

On an [iPhone 12 Pro Max running iOS 26.3](ios-todos.md#physical-iphone-results), the user confirmed video and audio playback, subtitles, audio language switching, seeking, background audio and increased playback speed.

[Run the simulator example](ios.md#files-network-and-media). AVPlayer handles playback. The active session registers play, pause, toggle, stop, seek and ten-second skips. Interruptions and audio route loss pause playback. Resume explicitly. Without the build flag and per-player background opt-in, leaving the foreground pauses video. With both enabled, the video layer detaches and audio can continue.

## Android

With the [Android toolchain](android.md) configured:

```sh
go run ./cmd/goi-android -tv -abi armeabi-v7a,arm64-v8a,x86_64 \
  -id io.goi.tvvideo -name "TV Video" -o dist/android/tvvideo.apk ./examples/video
adb install -r dist/android/tvvideo.apk
adb shell am start -n io.goi.tvvideo/io.goi.GoiActivity
```

The [example](../examples/video/main.go) starts paused. Select Play, compare the beep with the flashing white square, pause, skip five seconds, then try the slider with Left/Right. Replay after completion. By default Home releases the decoder and stops audio. Returning to the same process prepares the clip paused at the saved position. Persist watch history separately for process death.

### Android media controls

The prepared foreground player automatically registers an Android `MediaSession` named `GoiVideo`. This works with inline and custom controls. Dedicated Play, Pause and Play/Pause operate independently of widget focus. Rewind and Fast Forward skip 10 seconds per key-down, including repeats, without starting paused playback. A session controller can also seek to an absolute position. Media commands count toward `UI.InputActivity()` so the example reveals its controls.

The session publishes duration and playback state (position, speed and available actions), never the source URL. Playback requests audio focus and pauses on focus loss or an Android headphones-disconnected notification. Resume explicitly with Play. Pausing releases audio focus but keeps the foreground session available. By default leaving the Activity releases both; returning to the same process restores the position paused.

### Background playback

Build `go run ./cmd/goi-android -background-playback ./examples/video`. Select **Continue audio in background**, start playback, then press Home. The video surface detaches; the soundtrack and media controls continue without UI frames. Open the app to restore the picture. Stop ends the background session. Leaving while already paused releases the player as usual.

Use `video.BackgroundPlaybackSupported()` to decide whether to offer this setting and check `p.SetBackgroundPlayback(true)` before playing. Disable it with `p.SetBackgroundPlayback(false)`. The Android foreground service is shared with [sound](sound.md#background-playback). Continue presenting the player while the app is visible. This mode does not create a floating picture-in-picture window.

To check on a connected device, open the player, confirm `GoiVideo` is the current media button session with `adb shell dumpsys media_session`, then try `adb shell media dispatch play`, `adb shell media dispatch pause`, `adb shell input keyevent KEYCODE_MEDIA_FAST_FORWARD` and `adb shell media dispatch rewind`. Check the physical remote separately with the controls hidden.

## Add a player

```go
p, err := video.Open(pathOrURL)
if err != nil {
    return err
}
defer p.Close()
return goi.Run(goi.Options{Title: "Player", OnDemand: true}, func(u *goi.UI) {
    video.View(u, p, 240)
    video.Controls(u, "transport", p)
})
```

Open once outside layout. `Open` accepts a native file path or a direct HTTP(S) URL. For embedded data use `video.OpenReader(bytes.NewReader(clip))`; this copies the clip to a temporary file or browser Blob released by `Close`. Preparation begins when the view is visible. Check `p.State().Err` for asynchronous errors. `Play`, `Pause` and `Seek(time.Duration)` work with custom controls. State includes position, duration, readiness, playback, buffering and completion. Progress updates wake on-demand windows during playback.

Video views scale the picture to fit. Removing the view or scrolling it fully out of sight interrupts playback. Android's [background option](#background-playback) handles Activity pause, not removal from the layout. Playback seeks are approximate. For independent stills see [frame extraction](#frame-extraction).

## Custom overlays

Use `video.Overlay` instead of `video.View` to fill the remaining layout region and draw normal Goi widgets over the picture. Use `video.OverlayHeight(u, p, 240, layout)` for a fixed-height row. Keep the same player when changing layouts.

```go
video.Overlay(u, p, func(o *goi.UI) {
    o.Center(180, func(row *goi.UI) {
        if p.State().Playing {
            if row.Button("toggle", "Pause") {
                p.Pause()
            }
        } else if row.Button("toggle", "Play") {
            p.Play()
        }
    })
})
```

The callback runs during layout. Use `AvailableHeight`, `Space`, `Columns`, `Panel`, custom canvases or `video.Controls` as usual. Widgets share the window's input, focus and ID namespace. The native decoder and subtitles sit behind the widgets, so leave space near the bottom for captions. Hiding controls is application state: keep the video in layout and skip the widgets. Request a redraw if an action changes a part of the layout already drawn.

Choose **Expand player** in the [demo](../examples/video/main.go) to try the [custom player](../examples/video/player.go). **Fullscreen** toggles the window's fullscreen mode; **Restore** returns to the inline layout without reopening the video. The controls hide after three seconds of uninterrupted playback. Move the pointer, tap or press a remote direction to bring them back. `u.InputActivity()` lets an on-demand layout distinguish input from playback updates.

| Key | Action |
|---|---|
| K | Play or pause |
| J / L | Skip back / forward 10 seconds |
| M | Mute or restore the previous volume |
| F | Toggle fullscreen |
| Escape | Exit fullscreen or restore the inline player |

On TV, use Left/Right to move across the toolbar without changing volume. Press Select on **Volume** to open the slider, then Left/Right to adjust in 5% steps. Back or **Done** returns focus to Volume and keeps the new level. The timeline has its own row, so Left/Right seeks immediately there. Use Up to leave it.

`p.SetVolume(0.5)` sets player gain independently of the system volume. `p.SetSpeed(1.5)` requests 1.5× playback without starting a paused player. Both default to 1. `State.Volume` and `State.Speed` report the requested values, clamped to 0–1 and 0.5–2 respectively. Device and browser restrictions can limit the actual gain or supported rates.

The underlying `u.Stack(height, layers...)` also works without video. Each callback starts at the same origin and is clipped to the row and its parent viewport. Layers paint in order and reserve the row only once. Use a non-interactive background behind controls.

## Embedded audio tracks

After preparation, `p.AudioTracks()` lists the choices exposed by the decoder. `video.Controls` adds a cycling **Audio** button when there are multiple choices. The expanded example offers a menu. Switch while playing or paused without reopening the video, seeking or changing subtitles.

```go
// In a custom controls layout:
for _, track := range p.AudioTracks() {
    if u.Button(fmt.Sprintf("audio-%d", track.ID), track.Label) {
        if err := p.SelectAudioTrack(track.ID); err != nil {
            log.Print(err)
        }
    }
}
```

`p.State().AudioTrackID` is the decoder's current choice (zero if unknown). `AudioTrackErr` reports asynchronous selection failures separately from video errors. Use the IDs for this player only. `Language` may be a locale tag, a three-letter language code or unknown. Do not rely on labels being unique.

The HTTP response or file must contain the alternate tracks. A server that sends only one language must offer another stream or include the other tracks before a client can select them. On the Web, this requires `HTMLMediaElement.audioTracks`. Safari exposes it; browsers without it still play their default audio. This API does not mix external sound files.

Try the embedded clip: the English-tagged AAC track plays one high beep per second, the German-tagged track two lower beeps. Check both directions while playing, then pause, switch again and resume at the same position.

## Subtitles

Register tracks once after opening the player. `video.Controls` automatically adds a button that cycles through the tracks in registration order and back to Off. Subtitles start off unless you select a track.

```go
if err := p.AddSubtitle(video.Subtitle{
    ID: "en", Label: "English", Language: "en",
    Source: "https://media.example.org/movie.en.vtt",
}); err != nil {
    return err
}
if err := p.AddSubtitle(video.Subtitle{
    ID: "de", Label: "Deutsch", Language: "de",
    Data: germanSRT, // []byte, for example from go:embed
}); err != nil {
    return err
}
if err := p.SelectSubtitle("de"); err != nil {
    return err
}
```

Use `p.SelectSubtitle("")` to turn captions off. For custom controls, `p.Subtitles()` lists IDs, labels and languages without source URLs or file contents. `p.State()` reports `SubtitleID`, `SubtitleLoading` and `SubtitleErr`. A failed track does not stop video playback. Select it again to retry.

- Provide exactly one of `Data` or `Source`. `Data` is parsed immediately. File paths (native only) and absolute HTTP(S) URLs load asynchronously on first selection. Switching tracks or closing the player cancels pending downloads. Successfully parsed tracks stay cached for the player's lifetime.
- Text must be UTF-8 WebVTT or SubRip (SRT), at most 8 MiB per track. HTTP requests have a 20-second timeout. Browsers require CORS permission to fetch cross-origin subtitle text, even when the video itself plays. For authenticated requests with custom headers, fetch the bytes in your application and pass `Data`.
- Captions follow the media position, including after pauses and seeks. Overlapping cues and line breaks are supported. Text is displayed as plain text; styling, custom cue positioning, and extraction from video containers are outside this first version.

Try the embedded [English WebVTT](../examples/video/english.vtt) and [German SRT](../examples/video/german.srt) with the test clip. Check 0, 5 and 15 seconds and the gap from 10 to 12 seconds. On macOS try `go run ./examples/video -subtitle ./examples/video/german.srt ./examples/video/check.mp4`. In the browser, paste a subtitle URL into the same masked field after opening a video and choose **Add subtitles**.

## Network test

On Android build again with `-internet` for HTTPS. For an HTTP development server also pass `-http-host 127.0.0.1` and use `adb reverse tcp:18483 tcp:18483` to reach a host server on port 18483. The host exception applies to Android network security policy for the whole debug app. Use HTTPS for actual credentials.

After launching once, override the example's source in the app's private files directory:

```sh
adb shell am force-stop io.goi.tvvideo
echo 'http://127.0.0.1:18483/api/movies/stream?id=7&token=sample%2Btoken' |
  adb shell 'run-as io.goi.tvvideo sh -c "cat > files/video-source.txt"'
adb shell am start -n io.goi.tvvideo/io.goi.GoiActivity
```

Use a server that checks the sample query and serves a large seekable MP4 with HTTP range support. Seek near the end before the clip is fully buffered. Check the `Range` header without logging the URL. Remove the override with `adb shell run-as io.goi.tvvideo rm files/video-source.txt`, remove the tunnel with `adb reverse --remove tcp:18483`, then restart the app.

## Test asset

Regenerate the 30-second test pattern in `examples/video` with FFmpeg:

```sh
ffmpeg -f lavfi -i 'testsrc=size=640x360:rate=24:duration=30' \
  -f lavfi -i 'aevalsrc=0.035*sin(2*PI*660*t)*lt(mod(t\,1)\,0.07):s=44100:d=30' \
  -f lavfi -i 'aevalsrc=0.035*sin(2*PI*330*t)*(lt(mod(t\,1)\,0.07)+between(mod(t\,1)\,0.16\,0.23)):s=44100:d=30' \
  -map 0:v -map 1:a -map 2:a -metadata:s:a:0 language=eng -metadata:s:a:1 language=deu \
  -disposition:a:0 default -disposition:a:1 0 \
  -vf 'drawbox=x=10:y=10:w=60:h=60:color=white:t=fill:enable=lt(mod(t\,1)\,0.07),format=yuv420p' \
  -c:v libx264 -crf 26 -g 24 -c:a aac -movflags +faststart check.mp4
```
