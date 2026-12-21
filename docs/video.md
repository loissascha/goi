# Video playback (Android, macOS and Web)

The optional `github.com/loissascha/goi/video` package plays one foreground video per window on Android, macOS (Cocoa) and Web. Other targets, including the SDL3 and GoGPU backends, return `video.ErrUnsupported` when opening a player. Android `MediaPlayer`, macOS `AVPlayer` and the browser's HTML video element handle decoding and synchronized audio independently of `goi/sound`. Container and codec support depend on the device.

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

The default Cocoa renderer and Metal both display an `AVPlayerLayer` above the Goi surface. AVFoundation loads on first use. Minimizing or hiding the window releases the player; restoring it prepares the clip paused at the last reported position. Use the green window button to test native fullscreen. See [Cocoa validation](platform-parity.md#cocoa-progress).

## Android

With the [Android toolchain](android.md) configured:

```sh
go run ./cmd/goi-android -tv -abi armeabi-v7a,arm64-v8a,x86_64 \
  -id io.goi.tvvideo -name "TV Video" -o dist/android/tvvideo.apk ./examples/video
adb install -r dist/android/tvvideo.apk
adb shell am start -n io.goi.tvvideo/io.goi.GoiActivity
```

The [example](../examples/video/main.go) starts paused. Select Play, compare the beep with the flashing white square, pause, skip five seconds, then try the slider with Left/Right. Replay after completion. Home releases the decoder and stops audio. Returning to the same process prepares the clip paused at the saved position. Persist watch history separately for process death.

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

Video views scale the picture to fit and sit **above** Goi's drawing surface. Keep controls and popups outside the picture. Removing the view or scrolling it fully out of sight interrupts playback. This prototype does not provide frame extraction, frame-accurate seeking, subtitles, media sessions or background playback.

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
  -vf 'drawbox=x=10:y=10:w=60:h=60:color=white:t=fill:enable=lt(mod(t\,1)\,0.07),format=yuv420p' \
  -c:v libx264 -crf 26 -g 24 -c:a aac -movflags +faststart check.mp4
```
